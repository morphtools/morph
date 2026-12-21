package scan

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/morphtools/morph/internal/contract"
)

// A .operation suffix lets scaffolds avoid Go platform and test suffixes.
func operationName(source string) string {
	name := strings.TrimSuffix(filepath.Base(source), ".go")
	return strings.TrimSuffix(name, ".operation")
}

// Only load active same-package tests when a rename needs their references.
// Drop them before extracting the production contract.
func (s *scanState) includeTests(r *route) {
	for _, path := range r.tests {
		active, err := s.build.MatchFile(r.dir, filepath.Base(path))
		if err != nil {
			s.report(s.location(path, 1, 1), "MORPH002", err.Error(), "Fix the build constraint.")
			continue
		}
		if !active {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			s.report(s.location(path, 1, 1), "MORPH001", err.Error(), "Check source permissions.")
			continue
		}
		f := s.parse(path, data)
		if f != nil && f.Name.Name == r.files[0].Name.Name {
			r.files = append(r.files, f)
			s.sources[f] = data
		}
	}
}

func (s *scanState) rename(r *route, pkg *types.Package, mod module) bool {
	names := map[types.Object]string{}
	for _, fn := range r.handlers {
		loc := s.at(fn.Name.Pos())
		next := operationName(loc.Source)
		old := fn.Name.Name
		problem := contract.OperationNameProblem(next)
		fix := "Rename the file to a Go identifier that is not reserved, such as getProduct.go."
		if filepath.Base(loc.Source) == "params.go" {
			// Only the filename is taken: the .operation suffix keeps the operation name params.
			problem = "Morph generates params.go for PathParams"
			fix = "Rename the file to params.operation.go to keep the operation name params, or choose another name, such as getParams.go."
		}
		if problem != "" {
			s.report(loc, "MORPH104", fmt.Sprintf("Invalid operation filename %q: %s.", filepath.Base(loc.Source), problem), fix)
			continue
		}
		if old == next {
			continue
		}
		obj := s.info.Defs[fn.Name].(*types.Func)
		names[obj] = next
		sig := obj.Signature()
		if sig.Params().Len() == 2 {
			s.renameType(r, fn, sig.Params().At(1).Type(), next, "Input", names)
		}
		if sig.Results().Len() > 0 {
			s.renameType(r, fn, sig.Results().At(0).Type(), next, "Result", names)
		}
	}
	if len(names) == 0 || len(s.diagnostics) > 0 {
		return false
	}
	// An embedded field takes the name of its type. Rename the field with the
	// type so that selectors and composite literal keys follow.
	for id, obj := range s.info.Defs {
		if v, ok := obj.(*types.Var); ok && v.Embedded() && v.Pkg() == pkg {
			if next, ok := names[s.info.Uses[id]]; ok {
				names[v] = next
			}
		}
	}
	if s.renameBlocked(r, names, mod) {
		return false
	}
	// Replace only resolved identifiers. Keep comments, strings and formatting intact.
	var handlers []*ast.FuncDecl
	for i, file := range r.files {
		data, ok := s.sources[file]
		if !ok {
			// Synthetic PathParams.
			continue
		}
		var b bytes.Buffer
		offset := 0
		for node := range ast.Preorder(file) {
			id, ok := node.(*ast.Ident)
			if !ok {
				continue
			}
			obj := s.info.ObjectOf(id)
			next, ok := names[obj]
			if !ok {
				continue
			}
			if scope := pkg.Scope().Innermost(id.Pos()); scope != nil {
				if _, other := scope.LookupParent(next, id.Pos()); other != nil && other != obj {
					s.report(s.at(id.Pos()), "MORPH108", fmt.Sprintf("Cannot rename %s to %s. The name is already in scope at %s.", id.Name, next, s.at(other.Pos()).Source), "Choose another filename or rename the conflicting declaration.")
					return false
				}
			}
			pos := s.files.PositionFor(id.Pos(), false).Offset
			b.Write(data[offset:pos])
			b.WriteString(next)
			offset = pos + len(id.Name)
		}
		if offset != 0 {
			if ast.IsGenerated(file) {
				s.report(s.at(file.Pos()), "MORPH108", "Rename would modify generated Go code.", "Update the source generator first.")
				return false
			}
			b.Write(data[offset:])
			path := s.files.PositionFor(file.Pos(), false).Filename
			s.edits = append(s.edits, contract.SourceEdit{Path: s.at(file.Pos()).Source, Before: data, After: b.Bytes()})
			file = s.parse(path, b.Bytes())
			if file == nil {
				return false
			}
			r.files[i] = file
		}
		if strings.HasSuffix(s.at(file.Pos()).Source, "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				if ds, _ := directives(fn.Doc); len(ds) > 0 {
					handlers = append(handlers, fn)
				}
			}
		}
	}
	r.files = slices.DeleteFunc(r.files, func(f *ast.File) bool { return strings.HasSuffix(s.at(f.Pos()).Source, "_test.go") })
	r.handlers = handlers
	return true
}

// renameBlocked refuses a rename that would leave old names in files the
// rename cannot rewrite: files excluded by build constraints, external test
// packages and, for an importable route directory, other packages that import it.
func (s *scanState) renameBlocked(r *route, names map[types.Object]string, mod module) bool {
	old, exported := map[string]string{}, map[string]string{}
	for obj, next := range names {
		old[obj.Name()] = next
		if obj.Exported() {
			exported[obj.Name()] = next
		}
	}
	rewritten := map[string]bool{}
	for _, f := range r.files {
		if _, ok := s.sources[f]; ok {
			rewritten[s.files.PositionFor(f.Pos(), false).Filename] = true
		}
	}
	rel, err := filepath.Rel(mod.Dir, r.dir)
	rel = filepath.ToSlash(rel)
	importPath := ""
	if err == nil && !strings.HasPrefix(rel, "../") && contract.VirtualPath(rel) == rel {
		// Next route groups and dynamic segments are not importable.
		importPath = mod.Path + "/" + rel
	}
	pkg := r.files[0].Name.Name
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		s.report(s.location(r.dir, 1, 1), "MORPH001", err.Error(), "Check API directory permissions.")
		return true
	}
	for _, e := range entries {
		path := filepath.Join(r.dir, e.Name())
		// Go itself ignores files that start with _ or a dot.
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".go") || strings.HasPrefix(e.Name(), "_") || strings.HasPrefix(e.Name(), ".") || rewritten[path] {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			s.report(s.location(path, 1, 1), "MORPH001", err.Error(), "Check source permissions.")
			return true
		}
		if !generatedRoute(e.Name(), data) && s.mentions(path, data, old, pkg, importPath, "build constraints exclude it or it is an external test package") {
			return true
		}
	}
	if importPath == "" || len(exported) == 0 {
		return false
	}
	blocked := false
	filepath.WalkDir(mod.Dir, func(path string, d fs.DirEntry, err error) error {
		if blocked {
			return filepath.SkipAll
		}
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != mod.Dir && (path == r.dir || name == "node_modules" || name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil && path != mod.Dir {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, data, parser.ImportsOnly)
		if err != nil {
			return nil
		}
		for _, i := range f.Imports {
			if p, _ := strconv.Unquote(i.Path.Value); p == importPath {
				blocked = s.mentions(path, data, exported, pkg, importPath, "it imports "+importPath)
				break
			}
		}
		return nil
	})
	return blocked
}

// mentions reports the first reference in a file that the rename would
// change. It parses without type information, so it ignores build constraints.
// A file of the route package refers to package-level names it does not
// declare itself. Any other file refers to them through the route import.
// Local variables with the same name as an operation are not references.
func (s *scanState) mentions(path string, data []byte, old map[string]string, pkg, importPath, reason string) bool {
	fset := token.NewFileSet()
	// Syntactic object resolution is deprecated in favor of go/types, but
	// these files cannot be type-checked: build constraints exclude them or
	// they belong to another package.
	f, err := parser.ParseFile(fset, path, data, 0)
	if err != nil {
		return false
	}
	var refs []*ast.Ident
	if f.Name.Name == pkg {
		refs = f.Unresolved
	} else {
		for _, i := range f.Imports {
			if p, _ := strconv.Unquote(i.Path.Value); importPath == "" || p != importPath {
				continue
			}
			name := pkg
			if i.Name != nil {
				name = i.Name.Name
			}
			if name == "." {
				refs = append(refs, f.Unresolved...)
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == name && x.Obj == nil {
						refs = append(refs, sel.Sel)
					}
				}
				return true
			})
		}
	}
	for _, id := range refs {
		if next, ok := old[id.Name]; ok {
			p := fset.Position(id.Pos())
			s.report(s.location(path, p.Line, p.Column), "MORPH109",
				fmt.Sprintf("Cannot rename %s to %s. Morph does not rewrite %s because %s.", id.Name, next, filepath.Base(path), reason),
				fmt.Sprintf("Rename %s to %s in this file yourself and generate again, or restore the operation filename.", id.Name, next))
			return true
		}
	}
	return false
}

func (s *scanState) renameType(r *route, fn *ast.FuncDecl, t types.Type, next, suffix string, names map[types.Object]string) {
	obj := s.operationType(r, fn, t, suffix)
	if obj != nil && title(next)+suffix != obj.Name() {
		names[obj] = title(next) + suffix
	}
}

// Use the same ownership rule for Go renames and public TypeScript names.
// A result can be a pointer. An instance of a generic type is never owned by one operation.
func (s *scanState) operationType(r *route, fn *ast.FuncDecl, t types.Type, suffix string) *types.TypeName {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.TypeArgs().Len() > 0 {
		return nil
	}
	obj := n.Obj()
	if obj.Pkg() != s.info.Defs[fn.Name].Pkg() || !obj.Exported() {
		return nil
	}
	base, ok := strings.CutSuffix(obj.Name(), suffix)
	if !ok || !strings.EqualFold(base, fn.Name.Name) {
		return nil
	}
	for _, other := range r.handlers {
		if other == fn {
			continue
		}
		sig := s.info.Defs[other.Name].Type().(*types.Signature)
		seen := map[types.Type]bool{}
		if sig.Params().Len() == 2 && references(sig.Params().At(1).Type(), n, seen) {
			return nil
		}
		if sig.Results().Len() > 0 && references(sig.Results().At(0).Type(), n, seen) {
			return nil
		}
	}
	return obj
}

func title(name string) string {
	first, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(first)) + name[size:]
}

// Preserve a model used directly or nested in another operation's contract.
func references(t, target types.Type, seen map[types.Type]bool) bool {
	t = types.Unalias(t)
	if t == target {
		return true
	}
	if seen[t] {
		return false
	}
	seen[t] = true
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for f := range u.Fields() {
			if references(f.Type(), target, seen) {
				return true
			}
		}
	case *types.Map:
		return references(u.Key(), target, seen) || references(u.Elem(), target, seen)
	case interface{ Elem() types.Type }:
		return references(u.Elem(), target, seen)
	}
	return false
}
