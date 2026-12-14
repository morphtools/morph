package scan

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"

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

func (s *scanState) rename(r *route, pkg *types.Package) bool {
	names := map[types.Object]string{}
	for _, fn := range r.handlers {
		loc := s.at(fn.Name.Pos())
		next := operationName(loc.Source)
		old := fn.Name.Name
		if !contract.ValidOperationName(next) || filepath.Base(loc.Source) == "params.go" {
			s.report(loc, "MORPH104", fmt.Sprintf("Invalid operation filename %q.", filepath.Base(loc.Source)), "Use a Go identifier such as getProduct.go. Use params.operation.go for params.")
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

func (s *scanState) renameType(r *route, fn *ast.FuncDecl, t types.Type, next, suffix string, names map[types.Object]string) {
	obj := s.operationType(r, fn, t, suffix)
	if obj != nil && title(next)+suffix != obj.Name() {
		names[obj] = title(next) + suffix
	}
}

// Use the same ownership rule for Go renames and public TypeScript names.
func (s *scanState) operationType(r *route, fn *ast.FuncDecl, t types.Type, suffix string) *types.TypeName {
	n, ok := t.(*types.Named)
	if !ok {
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

func title(name string) string { return strings.ToUpper(name[:1]) + name[1:] }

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
	case interface{ Elem() types.Type }:
		return references(u.Elem(), target, seen)
	}
	return false
}
