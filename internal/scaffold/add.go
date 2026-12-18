// Package scaffold plans and creates editable Morph operations.
package scaffold

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/contract"
	"github.com/morphtools/morph/internal/layout"
)

type Result struct {
	Code     []byte `json:"-"`
	Method   string `json:"method"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Source   string `json:"source"`
	Example  string `json:"example"`
	Existing bool   `json:"existing"`
	DryRun   bool   `json:"dryRun"`
	// Warnings are about routes that the new route changes, such as a catch-all that loses URLs.
	Warnings []string `json:"-"`
}

func diagnostic(source, message, fix string) []contract.Diagnostic {
	return []contract.Diagnostic{{Location: contract.Location{Source: source, Line: 1, Column: 1}, Code: "MORPH401", Message: message, Fix: fix}}
}

// conflict is a diagnostic at the function of an existing operation that the new route conflicts
// with, so an editor or an agent opens the right line, not the top of the file.
func conflict(op contract.Operation, message, fix string) []contract.Diagnostic {
	if op.Line == 0 {
		return diagnostic(op.Source, message, fix)
	}
	return []contract.Diagnostic{{Location: op.Location, Code: "MORPH401", Message: message, Fix: fix}}
}

// failure is a diagnostic without a file, for a problem of the arguments or of the new route. add
// writes no file when it fails, so it cannot point to the file of the new operation.
func failure(message, fix string) []contract.Diagnostic {
	return []contract.Diagnostic{{Code: "MORPH401", Message: message, Fix: fix}}
}

// Plan uses the caller's validated inventory. The caller holds the generation
// lock across scanning, creation and subsequent generation. nextRoutes are the URL path patterns
// of the Next.js routes that Morph does not manage, see scan.Result.
func Plan(root string, args []string, ops []contract.Operation, nextRoutes []string) (Result, []contract.Diagnostic) {
	p, err := parse(args)
	if err != nil {
		problem, fix := Explain(err)
		return Result{}, failure(problem, cmp.Or(fix, "Use add METHOD /path [--name operation] [--query key:type] [--body key:type]."))
	}
	app, err := os.OpenRoot(root)
	if err != nil {
		return p.Result, diagnostic(".", err.Error(), "Run add from the Next app root.")
	}
	defer app.Close()
	p.dir = layout.Detect(root).App + "/" + p.dir
	filename := p.symbol + ".go"
	// Avoid Go build constraints from suffixes such as _test and _linux.
	if strings.Contains(p.symbol, "_") || p.symbol == "params" {
		filename = p.symbol + ".operation.go"
	}
	p.Source = p.dir + "/" + filename
	p.reusePathTypes(ops)
	routes := slices.Clone(nextRoutes)
	for _, op := range ops {
		routes = append(routes, op.Path)
	}
	example, winner := p.example(contract.Competitors(p.Path, routes))
	p.Example = example
	// Next.js does not build a route with the URL of another one, also in another route group.
	for _, route := range nextRoutes {
		if contract.Shape(route) == contract.Shape(p.Path) {
			return p.Result, failure(fmt.Sprintf("%s conflicts with %s, a Next.js route that Morph does not manage.", p.Path, route), "Choose another path, or move the other route.")
		}
		if catchAll, other := optionalParent(route, p.Path); catchAll != "" {
			return p.Result, failure(fmt.Sprintf("%s also serves %s, the URL of a Next.js route that Morph does not manage.", catchAll, other), "Next.js does not allow a route at the URL of an optional catch-all. Use [...name] for the catch-all, or choose another path.")
		}
		if existing, requested := contract.DynamicConflict(route, p.Path); existing != "" {
			return p.Result, failure(fmt.Sprintf("%s conflicts with %s in %s, a Next.js route that Morph does not manage. %s", requested, existing, route, dynamicRule(existing, requested)), "Use "+existing+" instead of "+requested+".")
		}
	}
	for _, op := range ops {
		if p.same(op) {
			p.Existing = true
			// The scan warns when a route that Next.js tries first takes every URL of the operation.
			p.Source = op.Source
			return p.Result, nil
		}
		if op.Path == p.Path && op.Method == p.Method && op.Name == p.Name {
			return p.Result, conflict(op, fmt.Sprintf("The operation %s already exists in %s, with other input fields, types or --context.", op.Name, op.Source), "Repeat add with flags that match its input, or edit "+op.Source+" yourself. For a new operation, choose another --name, method or path.")
		}
		if op.Path == p.Path && op.Method == p.Method {
			return p.Result, conflict(op, fmt.Sprintf("route conflicts with %s %s, the operation %s in %s.", op.Method, op.Path, op.Name, op.Source), "Choose another method or path, or edit "+op.Source+" yourself.")
		}
		if op.Path == p.Path && path.Dir(op.Source) != p.dir {
			return p.Result, conflict(op, fmt.Sprintf("route conflicts with %s %s in %s, another folder for the same URL.", op.Method, op.Path, op.Source), "Use the folder "+path.Dir(op.Source)+" and its parameter names, or choose another path.")
		}
		if existing, requested := contract.DynamicConflict(op.Path, p.Path); existing != "" {
			return p.Result, conflict(op, fmt.Sprintf("%s conflicts with %s in %s. %s", requested, existing, op.Source, dynamicRule(existing, requested)), "Use "+existing+" instead of "+requested+".")
		}
		if catchAll, other := optionalParent(op.Path, p.Path); catchAll != "" {
			message := fmt.Sprintf("%s also serves %s, the URL of the route %s %s in %s.", catchAll, other, op.Method, op.Path, op.Source)
			if catchAll == op.Path {
				message = fmt.Sprintf("%s in %s also serves %s, the URL of the new route %s %s.", catchAll, op.Source, other, p.Method, p.Path)
			}
			return p.Result, conflict(op, message, "Next.js does not allow a route at the URL of an optional catch-all. Use [...name] for the catch-all, or choose another path.")
		}
		if op.Name == p.Name || strings.HasPrefix(op.Name, p.Name+".") || strings.HasPrefix(p.Name, op.Name+".") {
			message := fmt.Sprintf("The client name %s is already used by the operation in %s.", p.Name, op.Source)
			if op.Name != p.Name {
				message = fmt.Sprintf("The client name %s conflicts with %s in %s: a name cannot also be a namespace.", p.Name, op.Name, op.Source)
			}
			return p.Result, conflict(op, message, "Choose another --name or path.")
		}
	}
	if winner != "" {
		return p.Result, failure(fmt.Sprintf("Next.js serves every URL of %s with another route, such as %s, so the operation is unreachable.", p.Path, winner), "Choose another path, or move or remove the route "+winner+".")
	}
	pkg, ds := p.inspect(app)
	if ds != nil {
		return p.Result, ds
	}
	src, err := p.render(pkg)
	if err != nil {
		return p.Result, failure(err.Error(), "Check the operation name and input fields.")
	}
	p.Code = src
	p.Warnings = p.takenFromCatchAlls(ops, nextRoutes)
	return p.Result, nil
}

// reusePathTypes gives a path field the integer type of the same field in an existing operation
// whose URL has the same segments up to that parameter, such as int64 for [id] when posts.byId
// has ID int `path:"id"`. Without it, the new operation embeds PathParams and gets a string, and
// the client has two types for one URL. The scanner records int as int64 and uint as uint64.
//
// A repeat of an existing operation, with the same method and path, takes the types of that
// operation only, so that it matches the operation and does not conflict with it, see same. Only a
// new operation takes the integer type of another operation.
func (p *plan) reusePathTypes(ops []contract.Operation) {
	if i := slices.IndexFunc(ops, func(op contract.Operation) bool { return op.Method == p.Method && op.Path == p.Path }); i >= 0 {
		ops = ops[i : i+1]
	}
	own := contract.Segments(p.Path)
	for i := range p.fields {
		f := &p.fields[i]
		if f.Source != "path" {
			continue
		}
		at := slices.IndexFunc(own, func(segment string) bool {
			param, ok := contract.ParseSegment(segment)
			return ok && param.Name == f.Name
		})
	search:
		for _, op := range ops {
			other := contract.Segments(op.Path)
			if op.Input == nil || len(other) <= at || !slices.Equal(other[:at+1], own[:at+1]) {
				continue
			}
			for _, g := range op.Input.Fields {
				if g.Source == "path" && g.Name == f.Name && (g.Type.Kind == "int64" || g.Type.Kind == "uint64") {
					f.Type = contract.Type{Kind: g.Type.Kind, Codec: g.Type.Codec}
					p.explicitPath = true
					break search
				}
			}
		}
	}
}

// takenFromCatchAlls warns when the new static route takes URLs from a catch-all route, such as
// /api/files/archive from /api/files/[[...path]]: Next.js then sends those URLs to the new route,
// and the client rejects them for the catch-all. It warns only when the catch-all serves those
// URLs now: not when another route, such as an [id] folder next to the catch-all or a route of
// another method at the same path, takes them first. It checks the URL of the example call, which
// no static route such as /api/teams/foo/files/archive takes, so a route that takes the name for
// one team only does not hide the warning for the others. A route with a dynamic segment after the
// folder of the catch-all is left out, as the docs describe catch-alls next to [id] folders.
//
// Only a catch-all in the API folder counts. A catch-all page outside it, such as /[...slug] of a
// CMS, gets the URLs of the API folder that no route serves, but it serves pages and does not need
// their names, so a warning for every new API route would only be noise.
func (p plan) takenFromCatchAlls(ops []contract.Operation, nextRoutes []string) []string {
	names := map[string][]string{}
	routes := slices.Clone(nextRoutes)
	for _, op := range ops {
		names[op.Path] = append(names[op.Path], op.Name)
		routes = append(routes, op.Path)
	}
	// A URL of the new route that no route tried before it takes, as for the example call.
	values, _ := contract.PathValues(p.Path, contract.Competitors(p.Path, routes))
	if values == nil {
		return nil
	}
	// The route that serves this URL now, before the new route exists.
	slices.SortFunc(routes, func(a, b string) int {
		return cmp.Or(contract.CompareRoutes(contract.Segments(a), contract.Segments(b)), strings.Compare(a, b))
	})
	now := contract.Preferred(contract.CallSegments(p.Path, values), routes)
	param, ok := contract.ParseSegment(path.Base(now))
	if !ok || !param.CatchAll || !strings.HasPrefix(now, "/api/") {
		return nil
	}
	own, at := contract.Segments(p.Path), len(contract.Segments(now))-1
	if at >= len(own) || slices.ContainsFunc(own[at:], func(item string) bool { _, dynamic := contract.ParseSegment(item); return dynamic }) {
		return nil
	}
	items := own[at:]
	name := strings.Join(items, "/")
	effect := " instead of the catch-all"
	if owners := names[now]; len(owners) > 0 {
		effect = fmt.Sprintf(`, and the client rejects %s with %s: ["%s"]`, strings.Join(owners, " and "), param.Name, strings.Join(items, `", "`))
	}
	return []string{fmt.Sprintf("%s takes the name %q from the catch-all %s: Next.js now sends %s to the new route%s. If the catch-all needs this name, choose another path.", p.Path, name, now, p.Path, effect)}
}

// Write creates the validated source exclusively, after checking generated outputs.
func (r Result) Write(root string) error {
	if r.Existing || r.DryRun {
		return nil
	}
	app, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer app.Close()
	p := plan{Result: r, dir: path.Dir(r.Source)}
	return p.create(app, r.Code)
}

// optionalParent reports when one of the paths ends in an optional catch-all and the other path is
// the URL without that segment. It returns the catch-all path first.
func optionalParent(a, b string) (catchAll, other string) {
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		if p, ok := contract.ParseSegment(path.Base(pair[0])); ok && p.Optional && path.Dir(pair[0]) == pair[1] {
			return pair[0], pair[1]
		}
	}
	return "", ""
}

// dynamicRule explains why Next.js does not serve two routes with these dynamic segments at one
// level, see contract.DynamicConflict.
func dynamicRule(existing, requested string) string {
	if strings.HasPrefix(existing, "[[") != strings.HasPrefix(requested, "[[") {
		return "Next.js does not allow a catch-all and an optional catch-all at the same level: next dev and next start stop with an error, also when next build passes."
	}
	return "Next.js requires the same name for a dynamic segment at this level: next dev and next start stop with an error, also when next build passes."
}

// same reports whether op is the operation that the command describes, see matches.
func (p plan) same(op contract.Operation) bool {
	return op.Path == p.Path && op.Method == p.Method && op.Name == p.Name && p.matches(op)
}

// Ignore implementation, result, input declaration order and source filename.
func (p plan) matches(op contract.Operation) bool {
	if op.Context != p.context {
		return false
	}
	if op.Input == nil {
		return len(p.fields) == 0
	}
	if len(p.fields) == 0 || len(op.Input.Fields) != len(p.fields) {
		return false
	}
	byName := make(map[string]contract.Field)
	for _, f := range op.Input.Fields {
		byName[f.Name] = f
	}
	for _, f := range p.fields {
		old := byName[f.Name]
		if old.Source != f.Source || old.Optional != f.Optional || old.Type.Kind != wireKind(f.Type.Kind) || old.Type.Nullable || old.Type.Codec != f.Type.Codec {
			return false
		}
	}
	return true
}

func (p plan) inspect(app *os.Root) (string, []contract.Diagnostic) {
	const fix = "Choose another path or name, or resolve the conflicting file."
	dir := "."
	for _, part := range strings.Split(p.dir, "/") {
		dir = path.Join(dir, part)
		info, err := app.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return "route", nil
		}
		if err != nil {
			return "", diagnostic(dir, err.Error(), fix)
		}
		if !info.IsDir() {
			return "", diagnostic(dir, "expected a directory without symlinks at "+dir, fix)
		}
	}
	if _, err := app.Lstat(p.Source); !errors.Is(err, fs.ErrNotExist) {
		return "", diagnostic(p.Source, "cannot create "+p.Source+" exclusively", fix)
	}
	entries, err := fs.ReadDir(app.FS(), p.dir)
	if err != nil {
		return "", diagnostic(p.dir, err.Error(), fix)
	}
	pkg := "route"
	ctx := build.Default
	ctx.CgoEnabled = false
	ctx.OpenFile = func(name string) (io.ReadCloser, error) { return app.Open(name) }
	for _, entry := range entries {
		name := entry.Name()
		file := p.dir + "/" + name
		// The scan of the proposed source reports a page or route file in the folder, such as
		// route.ts, with the page extensions of the Next.js config. Plan only protects a
		// handwritten route.go here.
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if !entry.Type().IsRegular() {
			return "", diagnostic(file, "expected a regular Go file at "+file, fix)
		}
		if name == "route.go" {
			data, err := app.ReadFile(file)
			first, _, _ := bytes.Cut(data, []byte("\n"))
			if err != nil || strings.TrimSuffix(string(first), "\r") != "// Code generated by Morph. DO NOT EDIT." {
				return "", diagnostic(file, "unmanaged route in "+file, fix)
			}
			continue
		}
		active, err := ctx.MatchFile(p.dir, name)
		if err != nil {
			return "", diagnostic(file, err.Error(), fix)
		}
		if !active {
			continue
		}
		data, err := app.ReadFile(file)
		if err != nil {
			return "", diagnostic(file, err.Error(), fix)
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, data, 0)
		if err != nil {
			return "", diagnostic(file, err.Error(), fix)
		}
		pkg = f.Name.Name
		names := []string{p.symbol, upper(p.symbol) + "Result", p.Method, "morph" + p.Method, "morph", "http"}
		if len(p.fields) > 0 {
			names = append(names, upper(p.symbol)+"Input")
		}
		for _, symbol := range names {
			if f.Scope.Lookup(symbol) != nil {
				return "", diagnostic(file, symbol+" is already declared in "+file, fix)
			}
		}
	}
	return pkg, nil
}

func (p plan) create(app *os.Root, src []byte) error {
	if err := app.MkdirAll(p.dir, 0755); err != nil {
		return err
	}
	f, err := app.OpenFile(p.Source, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(src)
	return errors.Join(writeErr, f.Close())
}

// wireKind gives the kind that the scanner records for a Go scalar. The scanner records int as
// int64 and uint as uint64.
func wireKind(kind string) string {
	switch kind {
	case "int":
		return "int64"
	case "uint":
		return "uint64"
	}
	return kind
}
