package scan

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

var (
	staticSegment = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]*(-[a-zA-Z0-9]+)*$`)
	identifier    = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

func unsafeName(name string) bool {
	switch name {
	case "__proto__", "prototype", "constructor", "then":
		return true
	}
	return false
}

// segmentError is an invalid route folder name with its own fix.
type segmentError struct{ message, fix string }

func (e segmentError) Error() string { return e.message }

func derive(rel string) (url, namespace string, params []contract.Param, err error) {
	url = "/api"
	if rel == "." {
		return
	}
	catchAll := ""
	group := func(part string) bool {
		return strings.HasPrefix(part, "(") && strings.HasSuffix(part, ")") && len(part) > 2 && !strings.ContainsAny(part[1:len(part)-1], "()[]")
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		if group(part) {
			continue
		}
		if catchAll != "" {
			rest := slices.DeleteFunc(slices.Clone(parts[i:]), group)
			err = segmentError{fmt.Sprintf("catch-all segment %q must be the last URL segment", catchAll), contract.CatchAllLastFix(url, rest)}
			return
		}
		url += "/" + part
		if p, ok := contract.ParseSegment(part); ok {
			if problem := contract.NameProblem(p.Name); problem != "" {
				err = segmentError{fmt.Sprintf("Invalid parameter %s: %s.", part, problem), fmt.Sprintf("Rename the folder to %s or another ASCII identifier that is not a reserved JavaScript name.", p.Suggestion())}
				return
			}
			if slices.ContainsFunc(params, func(q contract.Param) bool { return q.Name == p.Name }) {
				err = segmentError{fmt.Sprintf("Duplicate parameter %s: an earlier folder of this route has the name %s.", part, p.Name), "Give each dynamic segment of a route its own name, such as [postId] and [commentId]."}
				return
			}
			params = append(params, p)
			if p.CatchAll {
				catchAll = part
			}
			continue
		}
		if !staticSegment.MatchString(part) {
			err = fmt.Errorf("unsupported route segment %q", part)
			return
		}
		words := strings.Split(part, "-")
		name := strings.ToLower(words[0][:1]) + words[0][1:]
		for _, w := range words[1:] {
			name += strings.ToUpper(w[:1]) + w[1:]
		}
		if unsafeName(name) {
			err = segmentError{fmt.Sprintf("Unsafe namespace %q: %s is a reserved JavaScript name.", name, name), "Rename the folder to a name that is not a reserved JavaScript name."}
			return
		}
		namespace += name + "."
	}
	return
}

// kind replaces the name of a dynamic segment with the marker of its kind: [], [...] or
// [[...]]. Next.js gives each kind its own name at one level. It keeps static segments.
func kind(segment string) string {
	p, ok := contract.ParseSegment(segment)
	switch {
	case !ok:
		return segment
	case p.Optional:
		return "[[...]]"
	case p.CatchAll:
		return "[...]"
	}
	return "[]"
}

// next build checks these rules only for routes with the same URL path pattern, but next dev and
// next start check them for all routes, see contract.DynamicConflict.
const (
	namesRule    = "Next.js does not allow different names for dynamic segments at the same level: next dev and next start stop with an error, also when next build passes."
	catchAllRule = "Next.js does not allow a catch-all and an optional catch-all at the same level: next dev and next start stop with an error, also when next build passes."
)

func (s *scanState) collisions() {
	methods := map[string]contract.Operation{}
	names := map[string]contract.Operation{}
	prefixes := map[string]contract.Operation{}
	urls := map[string]contract.Operation{}
	segments := map[string]contract.Operation{}
	renames := map[string]bool{}
	dirs := map[string]bool{}
	for _, op := range s.operations {
		conflict := func(other contract.Operation, what, fix string) {
			s.report(op.Location, "MORPH105", fmt.Sprintf("%s conflicts with %s at %s:%d:%d.", what, other.Symbol, other.Source, other.Line, other.Column), fix)
		}
		const renameFix = "Rename the file of one operation, or move it to a different route folder. Morph renames the function to match the file."
		key := contract.Shape(op.Path)
		if dir := path.Dir(op.Source); !dirs[dir] {
			dirs[dir] = true
			s.nextConflicts(op, key)
			s.routeConflicts(op, key, urls, segments, renames)
		}
		key = op.Method + " " + key
		// Operations in two folders for one URL already have a folder conflict.
		if other, ok := methods[key]; ok && path.Dir(other.Source) == path.Dir(op.Source) {
			conflict(other, op.Method+" "+op.Path, "Next.js serves one handler for each method and URL. Change the method or the route folder of one operation, or remove one.")
		}
		methods[key] = op
		// The message names the TypeScript name of the client, because the URLs can differ.
		if other, ok := names[op.Name]; ok {
			conflict(other, "The client name "+op.Name, renameFix)
		}
		if other, ok := prefixes[op.Name]; ok {
			conflict(other, "The client name "+op.Name+", also a namespace of "+other.Name+",", renameFix)
		}
		names[op.Name] = op
		for prefix := op.Name; strings.Contains(prefix, "."); {
			prefix = prefix[:strings.LastIndexByte(prefix, '.')]
			if other, ok := names[prefix]; ok {
				conflict(other, "The client namespace "+prefix+" of "+op.Name, renameFix)
			}
			prefixes[prefix] = op
		}
	}
}

// nextConflicts reports a route that Morph does not manage and that Next.js does not serve together
// with the operation folder of op. next build stops on one with the same URL path pattern, with
// the kind of each dynamic segment in place of its name, and on one at the URL of an optional
// catch-all. Route groups and parallel route slots let two folders have one URL. next dev and next
// start stop on another name for a dynamic segment at the same level, or a catch-all next to an
// optional catch-all, see contract.DynamicConflict. key is the shape of the URL of op, see
// contract.Shape. It runs once for each operation folder, and reports one route.
func (s *scanState) nextConflicts(op contract.Operation, key string) {
	dir := path.Dir(op.Source)
	for _, route := range s.nextRoutes {
		other := contract.Shape(route.path)
		mine, theirs := contract.DynamicConflict(op.Path, route.path)
		switch {
		case other == key:
			s.report(op.Location, "MORPH105", fmt.Sprintf("Directory %s resolves to %s like %s.", dir, op.Path, route.source), fmt.Sprintf("Next.js stops the build when two routes have one URL. Move the operation, or move or remove %s.", route.source))
		case other+"/[[...]]" == key:
			s.report(op.Location, "MORPH105", fmt.Sprintf("Directory %s also serves %s, the URL of %s.", dir, path.Dir(op.Path), route.source), "Next.js does not allow a route at the URL of an optional catch-all. Use [...name] for the catch-all, or move one of the routes.")
		case key+"/[[...]]" == other:
			s.report(op.Location, "MORPH105", fmt.Sprintf("%s also serves %s, the URL of %s.", route.source, op.Path, dir), "Next.js does not allow a route at the URL of an optional catch-all. Move the operation, or use [...name] for the catch-all.")
		case mine != "" && strings.HasPrefix(mine, "[[") != strings.HasPrefix(theirs, "[["):
			s.report(op.Location, "MORPH105", fmt.Sprintf("Segment %s conflicts with %s in %s.", mine, theirs, route.source), fmt.Sprintf("%s Use one kind of catch-all at this level, or move the operation or %s.", catchAllRule, route.source))
		case mine != "":
			s.report(op.Location, "MORPH105", fmt.Sprintf("Segment %s conflicts with %s in %s.", mine, theirs, route.source), fmt.Sprintf("%s Rename the folder %s to %s, or move the operation or %s.", namesRule, mine, theirs, route.source))
		default:
			continue
		}
		return
	}
}

// routeConflicts reports directory layouts that Next rejects at build time.
// It runs once for each route directory. key is the URL with the kind of each
// dynamic segment in place of its name, see kind. renames records the names of dynamic segments
// that already have a diagnostic.
func (s *scanState) routeConflicts(op contract.Operation, key string, urls, segments map[string]contract.Operation, renames map[string]bool) {
	dir := path.Dir(op.Source)
	// Next requires one parameter name for each dynamic position and kind. One diagnostic is
	// enough for a directory, even when the same URL or a later position also conflicts.
	parts, normalized := strings.Split(op.Path, "/"), strings.Split(key, "/")
	for i, part := range parts {
		if normalized[i] == part {
			continue
		}
		prefix := strings.Join(normalized[:i+1], "/")
		if _, ok := segments[prefix]; !ok {
			segments[prefix] = op
		}
		// Every other name gets one diagnostic that points at it and asks for the name with the
		// most operations, the first in scan order on a tie.
		names, counts, first := s.segmentNames(prefix, i)
		keep := names[0]
		for _, name := range names[1:] {
			if counts[name] > counts[keep] {
				keep = name
			}
		}
		if part == keep {
			continue
		}
		if !renames[prefix+" "+part] {
			renames[prefix+" "+part] = true
			s.report(op.Location, "MORPH105", fmt.Sprintf("Segment %s conflicts with %s in %s.", part, keep, path.Dir(first[keep].Source)), fmt.Sprintf("%s Rename the folder %s to %s, or move its routes. %s has %s and %s has %s.", namesRule, part, keep, keep, operations(counts[keep]), part, operations(counts[part])))
		}
		return
	}
	// A catch-all ends the URL. Next.js allows only one of [...name] and [[...name]] at a level.
	parent, last := path.Split(key)
	if sibling := map[string]string{"[...]": "[[...]]", "[[...]]": "[...]"}[last]; sibling != "" {
		if other, ok := segments[parent+sibling]; ok {
			s.report(op.Location, "MORPH105", fmt.Sprintf("Segment %s conflicts with %s in %s.", path.Base(op.Path), path.Base(other.Path), path.Dir(other.Source)), catchAllRule+" Keep one of the two folders.")
			return
		}
	}
	// An optional catch-all also matches the URL without its segment.
	optional := func(catchAll, other contract.Operation) {
		s.report(op.Location, "MORPH105", fmt.Sprintf("Directory %s also serves %s, the URL of %s.", path.Dir(catchAll.Source), path.Dir(catchAll.Path), path.Dir(other.Source)), "Next.js does not allow a route at the URL of an optional catch-all. Use [...name] for the catch-all, or move one of the routes.")
	}
	if other, ok := urls[strings.TrimSuffix(parent, "/")]; ok && last == "[[...]]" {
		optional(op, other)
		return
	}
	if other, ok := urls[key+"/[[...]]"]; ok {
		optional(other, op)
		return
	}
	// Route groups let two directories resolve to the same URL.
	if other, ok := urls[key]; ok {
		s.report(op.Location, "MORPH105", fmt.Sprintf("Directory %s resolves to %s like %s.", dir, op.Path, path.Dir(other.Source)), "Keep all operations for one URL in a single directory.")
	} else {
		urls[key] = op
	}
}

// segmentNames returns the names of the dynamic segment at index i of the operations whose URL
// path starts with prefix, with the kind of each dynamic segment in place of its name, see kind.
// names are in scan order. counts has the number of operations for each name, and first the first
// of these operations.
func (s *scanState) segmentNames(prefix string, i int) (names []string, counts map[string]int, first map[string]contract.Operation) {
	counts, first = map[string]int{}, map[string]contract.Operation{}
	for _, op := range s.operations {
		parts := strings.Split(op.Path, "/")
		if len(parts) <= i {
			continue
		}
		normalized := make([]string, i+1)
		for j, part := range parts[:i+1] {
			normalized[j] = kind(part)
		}
		if strings.Join(normalized, "/") != prefix {
			continue
		}
		name := parts[i]
		if counts[name] == 0 {
			names = append(names, name)
			first[name] = op
		}
		counts[name]++
	}
	return names, counts, first
}

func operations(n int) string {
	if n == 1 {
		return "1 operation"
	}
	return fmt.Sprintf("%d operations", n)
}

// competitors records on each operation the routes that Next.js serves some of its URLs with, see
// contract.Competitors. These include the Next.js routes and pages that Morph does not manage. A
// catch-all path field needs two or more items when a [name] route next to it takes every URL
// with one item. An operation whose URLs all go to other routes gets a warning: a route added
// later, also one that Morph does not manage, can take them. The routes of the page and route
// files count only when Morph knows the page extensions, see findNextRoutes.
func (s *scanState) competitors() {
	var routes []string
	for _, route := range s.nextRoutes {
		routes = append(routes, route.path)
	}
	for _, op := range s.operations {
		routes = append(routes, op.Path)
	}
	for i := range s.operations {
		op := &s.operations[i]
		op.Competitors = contract.Competitors(op.Path, routes)
		if _, winner := contract.PathValues(op.Path, op.Competitors); winner != "" {
			s.warnings = append(s.warnings, fmt.Sprintf("%s:%d:%d Next.js serves every URL of %s with another route, such as %s, so the operation %s is unreachable. Move the operation to another path, or move or remove the route %s.", op.Source, op.Line, op.Column, op.Path, winner, op.Name, winner))
		}
		if op.Input == nil || !contract.OneItemTaken(op.Path, op.Competitors) {
			continue
		}
		for j, f := range op.Input.Fields {
			if f.Source == "path" && f.Type.Kind == "slice" {
				op.Input.Fields[j].MinItems = 2
			}
		}
	}
}

func exact(t types.Type, path, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == path && n.Obj().Name() == name
}

func isError(t types.Type) bool { return types.Identical(t, types.Universe.Lookup("error").Type()) }

func (s *scanState) middleware(pkg *types.Package) bool {
	obj := pkg.Scope().Lookup("Middleware")
	if obj == nil {
		return false
	}
	if fn, ok := obj.(*types.Func); ok {
		sig := fn.Signature()
		if sig.TypeParams().Len() == 0 && sig.Params().Len() == 1 && sig.Results().Len() == 1 {
			in, out := sig.Params().At(0).Type(), sig.Results().At(0).Type()
			if exact(in, "net/http", "Handler") && types.Identical(in, out) {
				return true
			}
		}
	}
	s.report(s.at(obj.Pos()), "MORPH106", "Invalid Middleware declaration.", "Use func Middleware(next http.Handler) http.Handler.")
	return false
}

func (s *scanState) operation(r *route, pkg *types.Package, fn *ast.FuncDecl, url, ns string, params []contract.Param, generated, middleware bool) {
	ds, doc := directives(fn.Doc)
	name := fn.Name.Name
	loc := s.at(fn.Name.Pos())
	op := contract.Operation{Location: loc, Name: ns + name, Method: ds[0], Path: url, Symbol: name, Package: pkg.Name(), Doc: doc, Middleware: middleware}
	if generated {
		op.Params = params
	}
	if unsafeName(name) || !identifier.MatchString(name) || name == "_" {
		s.report(loc, "MORPH104", "Unsafe callback name "+name+".", "Choose a safe identifier.")
		return
	}
	for _, generatedName := range []string{op.Method, "morph" + op.Method, "http", "morph"} {
		obj := pkg.Scope().Lookup(generatedName)
		if generatedName == op.Method || generatedName == "morph"+op.Method {
			// A package declaration also conflicts with file-local import names.
			for i := 0; obj == nil && i < pkg.Scope().NumChildren(); i++ {
				obj = pkg.Scope().Child(i).Lookup(generatedName)
			}
		}
		if obj != nil {
			s.report(s.at(obj.Pos()), "MORPH103", fmt.Sprintf("%s conflicts with generated code for %s at %s:%d.", generatedName, name, loc.Source, loc.Line), "Rename the existing declaration.")
		}
	}
	sig := s.info.Defs[fn.Name].(*types.Func).Signature()
	in, out := sig.Params(), sig.Results()
	if fn.Recv != nil || fn.Body == nil || sig.TypeParams().Len() != 0 || sig.Variadic() || in.Len() < 1 || in.Len() > 2 || out.Len() != 2 || !isError(out.At(1).Type()) {
		s.report(loc, "MORPH101", "Invalid operation signature.", "Use func name(r *http.Request, in Input) (Output, error), optionally without input.")
		return
	}
	first := in.At(0)
	ptr, ok := types.Unalias(first.Type()).(*types.Pointer)
	op.Context = ok && exact(ptr.Elem(), sdk, "Context")
	if !op.Context && (!ok || !exact(ptr.Elem(), "net/http", "Request")) {
		s.report(s.at(first.Pos()), "MORPH101", "Invalid request parameter.", "Use *http.Request or *morph.Context.")
		return
	}
	if in.Len() == 2 {
		input := in.At(1)
		n, named := types.Unalias(input.Type()).(*types.Named)
		_, structure := input.Type().Underlying().(*types.Struct)
		if !named || !structure || exact(n, "time", "Time") {
			s.report(s.at(input.Pos()), "MORPH101", "Invalid operation input.", "Use a named struct value.")
			return
		}
		model := s.rootModel(n, input.Pos(), n.Obj().Name(), true)
		if s.recursive(n) && slices.ContainsFunc(model.Fields, func(f contract.Field) bool { return f.Source != "json" }) {
			s.report(s.at(input.Pos()), "MORPH201", n.Obj().Name()+": a recursive input can have only JSON fields.", "Move the recursive JSON fields to their own struct and use it in a field of the input.")
		}
		model.OperationLocal = s.operationType(r, fn, input.Type(), "Input") != nil
		op.Input = &model
		s.validate(n, model, fn)
	} else {
		s.validate(nil, contract.Type{}, fn)
	}
	for _, param := range params {
		i := -1
		if op.Input != nil {
			i = slices.IndexFunc(op.Input.Fields, func(f contract.Field) bool { return f.Source == "path" && f.Name == param.Name })
		}
		if i < 0 {
			s.report(loc, "MORPH102", fmt.Sprintf("Missing path field %q for %s.", param.Name, name), fmt.Sprintf("Embed PathParams in the input or add a field with path:%q.", param.Name))
			continue
		}
		f := &op.Input.Fields[i]
		if slice := f.Type.Kind == "slice"; slice != param.CatchAll {
			fix := "Use a string, enum, int, int64, uint or uint64 field, or a type with an UnmarshalText method such as uuid.UUID."
			if param.CatchAll {
				fix = fmt.Sprintf("Use a []string field with path:%q, or embed PathParams.", param.Name)
			}
			s.report(loc, "MORPH102", fmt.Sprintf("Path field %q of %s does not match the segment %s.", param.Name, name, param.Segment()), fix)
			continue
		}
		f.Optional = param.Optional
	}
	if op.Input != nil {
		for _, f := range op.Input.Fields {
			if f.Source == "path" && !slices.ContainsFunc(params, func(p contract.Param) bool { return p.Name == f.Name }) {
				s.report(loc, "MORPH102", "Unexpected path field "+f.Name+".", "Match path fields to the dynamic segments.")
			}
			if f.Source == "json" && op.Method == "GET" {
				s.report(loc, "MORPH102", "GET cannot declare JSON field "+f.Name+".", "Use a query field or a write method.")
			}
		}
	}
	result := out.At(0)
	op.Output = s.rootModel(result.Type(), result.Pos(), strings.TrimPrefix(label(result.Type()), "*"), false)
	op.Output.OperationLocal = s.operationType(r, fn, result.Type(), "Result") != nil
	s.operations = append(s.operations, op)
}

func (s *scanState) validate(n *types.Named, input contract.Type, fn *ast.FuncDecl) {
	check := func(body *ast.BlockStmt) {
		if body == nil {
			return
		}
		ast.Inspect(body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			var id *ast.Ident
			switch f := call.Fun.(type) {
			case *ast.SelectorExpr:
				id = f.Sel
			case *ast.Ident:
				id = f
			}
			obj, ok := s.info.Uses[id].(*types.Func)
			if !ok || obj.Pkg() == nil || obj.Pkg().Path() != sdk || obj.Name() != "Invalid" || obj.Signature().Recv() != nil {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				field, _ := strconv.Unquote(lit.Value)
				if !slices.ContainsFunc(input.Fields, func(f contract.Field) bool { return f.Name == field }) {
					s.report(s.at(lit.Pos()), "MORPH107", "Unknown validation field "+lit.Value+".", "Use a top-level wire name.")
				}
			}
			return true
		})
	}
	check(fn.Body)
	if n == nil {
		return
	}
	obj, index, _ := types.LookupFieldOrMethod(n, true, nil, "Validate")
	if obj == nil && index != nil && embedsValidate(n, map[types.Type]bool{}) || hidesValidate(n, index) {
		s.report(s.at(n.Obj().Pos()), "MORPH107", n.Obj().Name()+" embeds more than one type with a Validate method, but Go promotes at most one of them.", "Write func (in "+receiver(n)+") Validate() error that calls the Validate method of each embedded type.")
		return
	}
	if _, field := obj.(*types.Var); field && embedsValidate(n, map[types.Type]bool{}) {
		s.report(s.at(n.Obj().Pos()), "MORPH107", n.Obj().Name()+".Validate is a field, so it hides the Validate method of an embedded type, and Go does not promote that method.", "Rename the Go field, for example to Validated. The wire name in the tag can stay. Then the Validate method of the embedded type runs.")
		return
	}
	method, ok := obj.(*types.Func)
	if !ok {
		return
	}
	method = method.Origin() // The declaration of a method of a generic type.
	sig := method.Signature()
	recv := types.Unalias(sig.Recv().Type())
	p, pointer := recv.(*types.Pointer)
	if pointer {
		recv = p.Elem()
	}
	if pointer || sig.Params().Len() != 0 || sig.Results().Len() != 1 || !isError(sig.Results().At(0).Type()) {
		s.report(s.at(method.Pos()), "MORPH107", "Invalid Validate method.", "Use func (in "+receiver(recv)+") Validate() error.")
	} else if decl := s.validators[method]; decl != nil {
		check(decl.Body)
	}
}

// hidesValidate reports whether t gets the Validate method at index from an embedded struct while
// another embedded struct next to it has one too. Go then runs only the first.
func hidesValidate(t types.Type, index []int) bool {
	for ; len(index) > 1; index = index[1:] {
		st, ok := t.Underlying().(*types.Struct)
		if !ok {
			return false
		}
		for i := range st.NumFields() {
			f := st.Field(i)
			if i == index[0] || !f.Embedded() {
				continue
			}
			if obj, _, _ := types.LookupFieldOrMethod(f.Type(), true, nil, "Validate"); obj != nil {
				if _, ok := obj.(*types.Func); ok {
					return true
				}
			}
		}
		t = st.Field(index[0]).Type()
	}
	return false
}

// embedsValidate reports whether a struct embedded in t, at any depth, has a Validate method.
func embedsValidate(t types.Type, seen map[types.Type]bool) bool {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok || seen[t] {
		return false
	}
	seen[t] = true
	for f := range st.Fields() {
		if !f.Embedded() {
			continue
		}
		if obj, _, _ := types.LookupFieldOrMethod(f.Type(), true, nil, "Validate"); obj != nil {
			if _, ok := obj.(*types.Func); ok {
				return true
			}
		}
		if embedsValidate(f.Type(), seen) {
			return true
		}
	}
	return false
}

// receiver returns the type of a method receiver as a method declaration writes it, such as
// ListInput[T].
func receiver(t types.Type) string {
	n, ok := t.(*types.Named)
	if !ok || n.Origin().TypeParams().Len() == 0 {
		return label(t)
	}
	var params []string
	for p := range n.Origin().TypeParams().TypeParams() {
		params = append(params, p.Obj().Name())
	}
	return n.Obj().Name() + "[" + strings.Join(params, ", ") + "]"
}
