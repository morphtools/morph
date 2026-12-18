package scaffold

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/morphtools/morph/internal/contract"
)

func add(t *testing.T, root, command string, ops ...contract.Operation) Result {
	t.Helper()
	r, ds := Plan(root, strings.Fields(command), ops, nil)
	if len(ds) > 0 {
		t.Fatalf("%s: %+v", command, ds)
	}
	if err := r.Write(root); err != nil {
		t.Fatal(err)
	}
	return r
}

func reject(t *testing.T, root, command string, ops ...contract.Operation) {
	t.Helper()
	_, ds := Plan(root, strings.Fields(command), ops, nil)
	if len(ds) == 0 || ds[0].Code == "" || ds[0].Message == "" || ds[0].Fix == "" {
		t.Fatalf("%s: expected actionable diagnostic, got %+v", command, ds)
	}
}

func write(t *testing.T, root, name, data string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func empty(t *testing.T, root string) {
	t.Helper()
	if files, err := os.ReadDir(root); err != nil || len(files) > 0 {
		t.Fatalf("expected empty directory, got %v, %v", files, err)
	}
}

func TestPlan(t *testing.T) {
	root := t.TempDir()
	for command, name := range map[string]string{
		"GET /": "index", "get /posts": "posts.list", "Get /posts/[slug]": "posts.bySlug",
		"POST /(private)/user-posts/[id]/likes": "userPosts.likes.create",
		"put /posts":                            "posts.replace", "patch /posts": "posts.update", "delete /posts": "posts.remove",
		"GET /docs/[...slug]": "docs.bySlug", "GET /docs/[[...slug]]": "docs.bySlug", "GET /[[...path]]/(group)": "byPath",
		"PATCH /docs/[...slug]": "docs.update",
		// A GET name that repeats its folder becomes get. Other names stay.
		"GET /posts/by-permalink/[...permalink]": "posts.byPermalink.get", "GET /by-id/[id]": "byId.get",
		"GET /posts/by-slug/[...permalink]": "posts.bySlug.byPermalink", "POST /by-id/[id]": "byId.create",
	} {
		got := add(t, root, "--json "+command+" --dry-run")
		if !got.DryRun || got.Existing || got.Name != name || !strings.HasPrefix(got.Example, "await api."+name+"(") {
			t.Fatalf("%s: %+v", command, got)
		}
	}
	empty(t, root)
}

func TestPostsAndRepeat(t *testing.T) {
	root := t.TempDir()
	get := add(t, root, "GET /posts/[id]")
	if get.Source != "src/app/api/posts/[id]/byId.go" || get.Path != "/api/posts/[id]" || get.Name != "posts.byId" {
		t.Fatal(get)
	}
	code := read(t, root, get.Source)
	for _, part := range []string{"package route", "PathParams", "// morph:GET", "func byId(r *http.Request, in ByIdInput) (ByIdResult, error)", `return ByIdResult{}, morph.Fail(501, "NOT_IMPLEMENTED"`} {
		if !strings.Contains(code, part) {
			t.Fatalf("missing %q in %s", part, code)
		}
	}
	id := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "string"}}
	op := contract.Operation{Location: contract.Location{Source: get.Source}, Name: get.Name, Method: "GET", Path: get.Path, Input: &contract.Type{Kind: "struct", Fields: []contract.Field{id}}}
	command := "PATCH /posts/[id] --name rename --body title:string"
	patch := add(t, root, command, op)
	if patch.Source != "src/app/api/posts/[id]/rename.go" || patch.Name != "posts.rename" || !strings.Contains(read(t, root, patch.Source), "Title string `json:\"title\"`") {
		t.Fatal(patch)
	}
	dir := filepath.Dir(filepath.Join(root, patch.Source))
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Fatalf("expected two editable files, got %v %v", files, err)
	}
	op.Source = "src/app/api/posts/[id]/edited.go"
	if err := os.Rename(filepath.Join(root, patch.Source), filepath.Join(root, op.Source)); err != nil {
		t.Fatal(err)
	}
	write(t, root, op.Source, "package route\n// custom implementation\n")
	op.Name, op.Method = patch.Name, patch.Method
	op.Input.Fields = []contract.Field{{Name: "title", Source: "json", Type: contract.Type{Kind: "string"}}, id}
	got := add(t, root, command, op)
	if !got.Existing || got.Source != op.Source {
		t.Fatal(got)
	}
	for _, conflict := range []string{command + " --context", command + " --query filter:string", strings.Replace(command, "string", "bool", 1), "PATCH /posts/[id] --name other", "GET /posts/[other]", "GET /posts --name rename", "GET /posts/rename", "GET / --name posts"} {
		reject(t, root, conflict, op)
	}
	// A repeat with other flags names the existing operation, not a conflict with another route.
	for _, repeat := range []string{"PATCH /posts/[id] --name rename", command + " --query filter:string", command + " --context"} {
		_, ds := Plan(root, strings.Fields(repeat), []contract.Operation{op}, nil)
		want := "The operation posts.rename already exists in src/app/api/posts/[id]/edited.go, with other input fields, types or --context."
		fix := "Repeat add with flags that match its input, or edit src/app/api/posts/[id]/edited.go yourself. For a new operation, choose another --name, method or path."
		if len(ds) != 1 || ds[0].Message != want || ds[0].Fix != fix {
			t.Errorf("%s: %+v", repeat, ds)
		}
	}
	// Another operation at the same method and path is a route conflict, at the function of the
	// existing operation.
	op.Line, op.Column = 16, 6
	if _, ds := Plan(root, strings.Fields("PATCH /posts/[id] --name other"), []contract.Operation{op}, nil); len(ds) != 1 || ds[0].Message != "route conflicts with PATCH /api/posts/[id], the operation posts.rename in "+op.Source+"." || ds[0].Fix != "Choose another method or path, or edit "+op.Source+" yourself." || ds[0].Location != op.Location {
		t.Errorf("%+v", ds)
	}
	// A client name that is also the namespace of another name is a name conflict.
	if _, ds := Plan(root, strings.Fields("POST /posts/[id]/rename --name rename"), []contract.Operation{op}, nil); len(ds) != 1 || ds[0].Message != "The client name posts.rename.rename conflicts with posts.rename in "+op.Source+": a name cannot also be a namespace." {
		t.Errorf("%+v", ds)
	}
	if _, ds := Plan(root, strings.Fields("POST /posts --name rename"), []contract.Operation{op}, nil); len(ds) != 1 || ds[0].Message != "The client name posts.rename is already used by the operation in "+op.Source+"." {
		t.Errorf("%+v", ds)
	}
	if read(t, root, op.Source) != "package route\n// custom implementation\n" {
		t.Fatal("lost edits")
	}
	if _, err := os.Stat(filepath.Join(root, patch.Source)); !os.IsNotExist(err) {
		t.Fatal("recreated old source")
	}
}

func TestScalarInputs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/api/teams/[team]/posts/[id]/helper.go", "package posts\n")
	got := add(t, root, "POST /teams/[team]/posts/[id] --context --query limit?:int --query active:bool --query page:uint --body=amount:uint64 --body count:int --body ratio:float32 --body stamp:time.Time")
	code := read(t, root, got.Source)
	for _, part := range []string{"package posts", "ctx *morph.Context", "PathParams", "Limit  *int", "`query:\"limit\"`", "`query:\"active\"`", "`json:\"amount\"`", "`json:\"count\"`", "float32", "`query:\"page\"`", "time.Time"} {
		if !strings.Contains(code, part) {
			t.Fatalf("missing %q in %s", part, code)
		}
	}
	if !strings.Contains(got.Example, `limit: 1, active: true, page: 1, amount: 1, count: 1, ratio: 1`) {
		t.Fatal(got.Example)
	}
	r := add(t, root, "GET / --name hello --context")
	if r.Example != "await api.hello()" || !strings.Contains(read(t, root, r.Source), "func hello(ctx *morph.Context)") {
		t.Fatal(r)
	}
}

func TestInvalidPlans(t *testing.T) {
	root := t.TempDir()
	for _, command := range []string{
		"", "GET", "HEAD /", "GET / --unknown", "GET / --name", "GET / --name=", "GET / --name bad-name", "GET / --name func", "GET / --name route", "GET / --name morphGET",
		"GET / --body id:string", "GET ../posts", "GET /../escape", "GET /a//b", "GET /a/", "GET /[...all]/more", "GET /[[...all]]/(group)/more", "GET /[[id]]", "GET /[...]", "GET /[...a-b]", "GET /[id]/[...id]", "GET /[id]/[id]", "GET /[]", "GET /a%2fb", "GET /constructor", "GET /a\\b",
		"PUT /[id] --body id:int32", "POST / --query a:string --body A:string", "POST / --body id?:string", "POST / --body x:uintptr", "GET / --query since:time.Time", "GET / --query bad", "GET / --query x:complex64",
	} {
		reject(t, root, command)
	}
	empty(t, root)
}

func TestNameErrors(t *testing.T) {
	for command, want := range map[string]string{
		"GET /ctor/[...constructor]":         "invalid parameter [...constructor]: constructor is a reserved JavaScript name. Use an ASCII identifier that is not a reserved JavaScript name, such as [...slug]",
		"GET /proto/[...__proto__]":          "__proto__ is a reserved JavaScript name",
		"GET /special/[[...toString]]":       "invalid parameter [[...toString]]: toString is a reserved JavaScript name. Use an ASCII identifier that is not a reserved JavaScript name, such as [[...slug]]",
		"GET /intl/[...café]":                `invalid parameter [...café]: "café" has the non-ASCII character 'é'.`,
		"GET /x/[_x]":                        `invalid parameter [_x]: "_x" starts with _. Use an ASCII identifier that is not a reserved JavaScript name, such as [id]`,
		"GET /[id]/x/[id]":                   "duplicate parameter [id]: it gives the Go field ID, like the earlier parameter id",
		"GET /[id]/x/[...iD]":                "duplicate parameter [...iD]: it gives the Go field ID, like the earlier parameter id",
		"GET /x --query valueOf:string":      `invalid field name "valueOf": valueOf is a reserved JavaScript name`,
		"POST /x --body hasOwnProperty:int":  `invalid field name "hasOwnProperty": hasOwnProperty is a reserved JavaScript name`,
		"POST /x --query a:int --body A:int": `duplicate field "A": it has the Go field name A, like "a"`,
		"GET /x --name range":                `invalid operation name "range": range is a Go keyword. Choose another --name`,
		"GET /x --name len":                  "len is a predeclared Go identifier",
		"GET /x --name GET":                  "GET is reserved for the generated route.go",
	} {
		err := Check(strings.Fields(command))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", command, err)
		}
	}
	// A Go keyword is a valid parameter: its Go field starts with an upper case letter.
	if err := Check([]string{"GET", "/kw/[...type]"}); err != nil {
		t.Error(err)
	}
}

func TestCatchAllExample(t *testing.T) {
	op := func(path string) contract.Operation {
		return contract.Operation{Location: contract.Location{Source: "app/api" + path + "/get.go"}, Name: "other." + path, Method: "GET", Path: "/api" + path}
	}
	for paths, want := range map[string]string{
		"":                           `{ slug: ["example"] }`,
		"/docs/[id]":                 `{ slug: ["example", "path"] }`,
		"/docs/example":              `{ slug: ["example2"] }`,
		"/docs/search /docs/example": `{ slug: ["example2"] }`,
		"/docs/[id] /docs/[id]/path": `{ slug: ["example", "path2"] }`,
		"/other/[id]":                `{ slug: ["example"] }`,
	} {
		var ops []contract.Operation
		for _, path := range strings.Fields(paths) {
			ops = append(ops, op(path))
		}
		for _, segment := range []string{"[...slug]", "[[...slug]]"} {
			r, ds := Plan(t.TempDir(), []string{"GET", "/docs/" + segment, "--dry-run"}, ops, nil)
			if len(ds) != 0 || r.Example != "await api.docs.bySlug("+want+")" {
				t.Errorf("%s %s: %+v %+v", paths, segment, r, ds)
			}
		}
	}

	// The Next.js routes that Morph does not manage count too, such as a page at /docs/[id], and
	// a path value avoids their static segments.
	for routes, want := range map[string]string{
		"/api/docs/[id]":                                        `docs.bySlug({ slug: ["example", "path"] })`,
		"/api/docs/example/[[...rest]]":                         `docs.bySlug({ slug: ["example2"] })`,
		"/api/docs/[id] /api/docs/example/[[...rest]]":          `docs.bySlug({ slug: ["example2", "path"] })`,
		"/api/[org]/docs /api/example/[...rest] /api/docs/[id]": `bySlug({ org: "example2", slug: ["example"] })`,
	} {
		path := "/docs/[...slug]"
		if strings.Contains(routes, "[org]") {
			path = "/[org]/[...slug]"
		}
		r, ds := Plan(t.TempDir(), []string{"GET", path, "--dry-run"}, nil, strings.Fields(routes))
		if len(ds) != 0 || r.Example != "await api."+want {
			t.Errorf("%s: %s %+v", routes, r.Example, ds)
		}
	}

	// An optional catch-all without items is the only URL that reaches the route.
	r, ds := Plan(t.TempDir(), []string{"GET", "/docs/[[...slug]]", "--dry-run"}, nil, []string{"/api/docs/[id]/[[...rest]]"})
	if len(ds) != 0 || r.Example != "await api.docs.bySlug({ slug: [] })" {
		t.Errorf("%+v %+v", r, ds)
	}
	// Next.js serves every URL of the route with another route. The diagnostic points to no file:
	// add does not create the file of the operation.
	_, ds = Plan(t.TempDir(), []string{"GET", "/docs/[...slug]", "--dry-run"}, nil, []string{"/api/docs/[id]", "/api/docs/[id]/[[...rest]]"})
	if len(ds) != 1 || ds[0].Location != (contract.Location{}) || ds[0].Message != "Next.js serves every URL of /api/docs/[...slug] with another route, such as /api/docs/[id]/[[...rest]], so the operation is unreachable." || ds[0].Fix != "Choose another path, or move or remove the route /api/docs/[id]/[[...rest]]." {
		t.Errorf("%+v", ds)
	}
	// A repeat for an existing operation that no URL reaches succeeds without an example. The scan
	// warns about it.
	slug := contract.Field{Name: "slug", Source: "path", Type: contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}}
	existing := contract.Operation{Location: contract.Location{Source: "app/api/docs/[...slug]/bySlug.go", Line: 5, Column: 6}, Name: "docs.bySlug", Method: "GET", Path: "/api/docs/[...slug]", Input: &contract.Type{Kind: "struct", Fields: []contract.Field{slug}}}
	r, ds = Plan(t.TempDir(), []string{"GET", "/docs/[...slug]"}, []contract.Operation{existing}, []string{"/api/docs/[id]", "/api/docs/[id]/[[...rest]]"})
	if len(ds) != 0 || !r.Existing || r.Example != "" {
		t.Errorf("%+v %+v", r, ds)
	}
}

// A diagnostic gives the fix of a known problem in the arguments, such as a reserved name.
func TestArgumentFix(t *testing.T) {
	for command, fix := range map[string]string{
		"GET /rs/[then]":                "Use an ASCII identifier that is not a reserved JavaScript name, such as [id].",
		"GET /x --query valueOf:string": "Use an ASCII identifier that is not a reserved JavaScript name, such as limit.",
		"GET /constructor":              "Choose another path segment.",
		"POST /x --body opt?:string":    "Use --body opt:string, then make the field a pointer with omitempty in the Go file.",
		"GET /docs/[...slug]/x":         "Next.js requires a catch-all folder to be the last folder of the URL. Move x out of [...slug]: before it, as in /docs/x/[...slug], or next to it, as in /docs/x.",
		"GET /[[...rest]]/(g)/edit":     "Next.js requires a catch-all folder to be the last folder of the URL. Move edit out of [[...rest]]: before it, as in /edit/[[...rest]], or next to it, as in /edit.",
		// Every folder after the catch-all moves, not only the first one.
		"GET /docs/[[...slug]]/x/(g)/y": "Next.js requires a catch-all folder to be the last folder of the URL. Move x/y out of [[...slug]]: before it, as in /docs/x/y/[[...slug]], or next to it, as in /docs/x/y.",
	} {
		err := Check(strings.Fields(command))
		problem, got := Explain(err)
		if got != fix || strings.Contains(problem, fix) {
			t.Errorf("%s: %q %q", command, problem, got)
		}
		// The text output ends with a period, as the other messages do.
		if err.Error() != problem+". "+fix {
			t.Errorf("%s: %q", command, err)
		}
	}
	if problem, fix := Explain(Check([]string{"GET"})); problem != "expected METHOD PATH" || fix != "" {
		t.Errorf("%q %q", problem, fix)
	}
	_, ds := Plan(t.TempDir(), strings.Fields("GET /rs/[then] --dry-run"), nil, nil)
	if len(ds) != 1 || ds[0].Message != "invalid parameter [then]: then is a reserved JavaScript name" || ds[0].Fix != "Use an ASCII identifier that is not a reserved JavaScript name, such as [id]." {
		t.Errorf("%+v", ds)
	}
	// Next.js does not build a route with the URL of another one, such as one in a route group.
	for path, message := range map[string]string{
		"/docs/[...slug]":   "/api/docs/[...slug] conflicts with /api/docs/[...path], a Next.js route that Morph does not manage.",
		"/blog":             "/api/blog/[[...rest]] also serves /api/blog, the URL of a Next.js route that Morph does not manage.",
		"/news/[[...slug]]": "/api/news/[[...slug]] also serves /api/news, the URL of a Next.js route that Morph does not manage.",
	} {
		_, ds = Plan(t.TempDir(), []string{"GET", path, "--dry-run"}, nil, []string{"/api/docs/[...path]", "/api/blog/[[...rest]]", "/api/news"})
		if len(ds) != 1 || ds[0].Message != message || ds[0].Source != "" {
			t.Errorf("%s: %+v", path, ds)
		}
	}
}

func TestOptionalBodyFieldError(t *testing.T) {
	err := Check(strings.Fields("POST /types --body opt?:string"))
	if err == nil || !strings.Contains(err.Error(), "--query") || !strings.Contains(err.Error(), "omitempty") {
		t.Fatal(err)
	}
}

func TestExistingFiles(t *testing.T) {
	for name, data := range map[string]string{"route.go": "package route", "list.go": "package route", "helpers.go": "package route\ntype ListResult struct{}", "other.go": "package route\nfunc list(){}"} {
		root := t.TempDir()
		file := "src/app/api/posts/" + name
		write(t, root, file, data)
		reject(t, root, "GET /posts --dry-run")
		reject(t, root, "GET /posts")
		if read(t, root, file) != data {
			t.Fatal("modified " + name)
		}
	}
}

// Next.js serves a route.ts only with a page extension of its config, which the scan knows: Plan
// rejects it as one of the Next.js routes of the scan, not by its name.
func TestNextRouteInFolder(t *testing.T) {
	root := t.TempDir()
	write(t, root, "src/app/api/posts/route.ts", "export {}")
	if _, ds := Plan(root, strings.Fields("GET /posts --dry-run"), nil, nil); len(ds) > 0 {
		t.Fatal(ds)
	}
	if _, ds := Plan(root, strings.Fields("GET /posts --dry-run"), nil, []string{"/api/posts"}); len(ds) == 0 || !strings.Contains(ds[0].Message, "a Next.js route that Morph does not manage") {
		t.Fatal(ds)
	}
}

func TestSymlinkEscape(t *testing.T) {
	for _, name := range []string{"src", "src/app/api/posts", "src/app/api/posts/list.go"} {
		root, outside := t.TempDir(), t.TempDir()
		link := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, link); err != nil {
			t.Fatal(err)
		}
		reject(t, root, "GET /posts --dry-run")
		reject(t, root, "GET /posts")
		empty(t, outside)
	}
}

func TestGeneratedRouteAndExclusiveCreation(t *testing.T) {
	root := t.TempDir()
	const route = "app/api/posts/route.go"
	const entry = "// Code generated by Morph. DO NOT EDIT.\npackage route\n"
	write(t, root, route, entry)
	r := add(t, root, "GET /posts --dry-run")
	if r.Source != "app/api/posts/list.go" {
		t.Fatal(r)
	}

	// A file can appear between validation and creation.
	write(t, root, r.Source, "package route\n")
	app, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	p := plan{Result: r, dir: "app/api/posts"}
	if err := p.create(app, []byte("replacement")); !os.IsExist(err) {
		t.Fatalf("expected exclusive creation error, got %v", err)
	}
	if read(t, root, r.Source) != "package route\n" || read(t, root, route) != entry {
		t.Fatal("modified existing source")
	}
}

func TestCatchAll(t *testing.T) {
	root := t.TempDir()
	required := add(t, root, "GET /docs/[...slug] --query lang?:string")
	if required.Source != "src/app/api/docs/[...slug]/bySlug.go" || required.Path != "/api/docs/[...slug]" || required.Example != `await api.docs.bySlug({ slug: ["example"], lang: "example" })` {
		t.Fatalf("%+v", required)
	}
	code := read(t, root, required.Source)
	for _, part := range []string{"type BySlugInput struct {\n\tPathParams\n\tLang *string `query:\"lang\"`\n}", "func bySlug(r *http.Request, in BySlugInput) (BySlugResult, error)"} {
		if !strings.Contains(code, part) {
			t.Fatalf("missing %q in %s", part, code)
		}
	}
	optional := add(t, root, "DELETE /files/[[...path]]")
	if optional.Source != "src/app/api/files/[[...path]]/remove.go" || optional.Name != "files.remove" || optional.Example != `await api.files.remove({ path: ["example"] })` {
		t.Fatalf("%+v", optional)
	}

	// The scanner reports a catch-all as a []string path field, optional for [[...name]].
	field := func(name string, optional bool) contract.Field {
		return contract.Field{Name: name, Source: "path", Optional: optional, Type: contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}}
	}
	lang := contract.Field{Name: "lang", Source: "query", Optional: true, Type: contract.Type{Kind: "string"}}
	ops := []contract.Operation{
		{Location: contract.Location{Source: required.Source}, Name: required.Name, Method: "GET", Path: required.Path, Input: &contract.Type{Kind: "struct", Fields: []contract.Field{field("slug", false), lang}}},
		{Location: contract.Location{Source: optional.Source}, Name: optional.Name, Method: "DELETE", Path: optional.Path, Input: &contract.Type{Kind: "struct", Fields: []contract.Field{field("path", true)}}},
	}
	if got := add(t, root, "GET /docs/[...slug] --query lang?:string", ops...); !got.Existing {
		t.Fatalf("%+v", got)
	}
	if got := add(t, root, "DELETE /files/[[...path]]", ops...); !got.Existing {
		t.Fatalf("%+v", got)
	}
	reject(t, root, "GET /docs/[...slug]", ops...)
	ops[1].Input.Fields[0].Optional = false
	reject(t, root, "DELETE /files/[[...path]]", ops...)
}

func TestCatchAllConflict(t *testing.T) {
	op := func(segment string) contract.Operation {
		return contract.Operation{
			Location: contract.Location{Source: "app/api/posts/" + segment + "/getPost.go"},
			Path:     "/api/posts/" + segment, Method: "GET", Name: "posts.getPost",
		}
	}
	for _, pair := range [][2]string{
		{"[...slug]", "[...path]"}, {"[[...slug]]", "[[...path]]"}, {"[...slug]", "[[...slug]]"}, {"[[...slug]]", "[...path]"},
	} {
		existing, requested := pair[0], pair[1]
		_, ds := Plan(t.TempDir(), []string{"POST", "/posts/" + requested}, []contract.Operation{op(existing)}, nil)
		if len(ds) != 1 || ds[0].Source != op(existing).Source || !strings.Contains(ds[0].Message, requested+" conflicts with "+existing) || ds[0].Fix != "Use "+existing+" instead of "+requested+"." {
			t.Errorf("%s %s: %+v", existing, requested, ds)
		}
	}
	// Next.js allows a [name] and a catch-all at the same level.
	for existing, requested := range map[string]string{"[...slug]": "[id]", "[id]": "[[...slug]]"} {
		if _, ds := Plan(t.TempDir(), []string{"POST", "/posts/" + requested}, []contract.Operation{op(existing)}, nil); len(ds) != 0 {
			t.Errorf("%s %s: %+v", existing, requested, ds)
		}
		if _, ds := Plan(t.TempDir(), []string{"POST", "/posts/" + requested}, nil, []string{"/api/posts/" + existing}); len(ds) != 0 {
			t.Errorf("%s %s: %+v", existing, requested, ds)
		}
	}
	// The same rules hold for the Next.js routes that Morph does not manage, also deeper: next dev
	// and next start stop on them, although next build passes.
	routes := []string{"/api/posts/[id]/edit", "/api/files/[...path]"}
	for requested, want := range map[string][2]string{
		"/posts/[slug]/view": {"[slug] conflicts with [id] in /api/posts/[id]/edit, a Next.js route that Morph does not manage. Next.js requires the same name for a dynamic segment at this level: next dev and next start stop with an error, also when next build passes.", "Use [id] instead of [slug]."},
		"/files/[[...rest]]": {"[[...rest]] conflicts with [...path] in /api/files/[...path], a Next.js route that Morph does not manage. Next.js does not allow a catch-all and an optional catch-all at the same level: next dev and next start stop with an error, also when next build passes.", "Use [...path] instead of [[...rest]]."},
	} {
		_, ds := Plan(t.TempDir(), []string{"GET", requested, "--dry-run"}, nil, routes)
		if len(ds) != 1 || ds[0].Source != "" || ds[0].Message != want[0] || ds[0].Fix != want[1] {
			t.Errorf("%s: %+v", requested, ds)
		}
	}
}

func TestOptionalCatchAllParentConflict(t *testing.T) {
	op := func(dir string) contract.Operation {
		return contract.Operation{Location: contract.Location{Source: "app/api/" + dir + "/list.go"}, Path: "/api/" + dir, Method: "GET", Name: "list"}
	}
	for existing, requested := range map[string]string{"docs": "/docs/[[...slug]]", "docs/[[...slug]]": "/docs", "(group)/docs": "/(other)/docs/[[...slug]]"} {
		root := t.TempDir()
		existing := op(existing)
		existing.Path = strings.Replace(existing.Path, "/(group)", "", 1)
		_, ds := Plan(root, []string{"POST", requested}, []contract.Operation{existing}, nil)
		if len(ds) != 1 || ds[0].Code != "MORPH401" || !strings.Contains(ds[0].Message, "also serves") || !strings.Contains(ds[0].Fix, "optional catch-all") {
			t.Errorf("%s %s: %+v", existing.Path, requested, ds)
		}
		empty(t, root)
	}
	// A required catch-all does not match the URL without its segment.
	if _, ds := Plan(t.TempDir(), []string{"POST", "/docs/[...slug]"}, []contract.Operation{op("docs")}, nil); len(ds) != 0 {
		t.Errorf("%+v", ds)
	}
	// The message names the new route, not the existing catch-all, as the route at the URL.
	for requested, want := range map[string]string{
		"/docs":             "/api/docs/[[...slug]] in app/api/docs/[[...slug]]/list.go also serves /api/docs, the URL of the new route POST /api/docs.",
		"/docs/[[...slug]]": "/api/docs/[[...slug]] also serves /api/docs, the URL of the route GET /api/docs in app/api/docs/list.go.",
	} {
		existing := op("docs/[[...slug]]")
		if requested != "/docs" {
			existing = op("docs")
		}
		_, ds := Plan(t.TempDir(), []string{"POST", requested}, []contract.Operation{existing}, nil)
		if len(ds) != 1 || ds[0].Message != want {
			t.Errorf("%s: %+v", requested, ds)
		}
	}
}

func TestRepeatWithIntFields(t *testing.T) {
	root := t.TempDir()
	command := "GET /stats --query n:int --query m?:uint"
	got := add(t, root, command)
	// The scanner records int as int64 and uint as uint64.
	op := contract.Operation{Location: contract.Location{Source: got.Source}, Name: got.Name, Method: "GET", Path: got.Path, Input: &contract.Type{Kind: "struct", Fields: []contract.Field{
		{Name: "n", Source: "query", Type: contract.Type{Kind: "int64"}},
		{Name: "m", Source: "query", Optional: true, Type: contract.Type{Kind: "uint64"}},
	}}}
	if again := add(t, root, command, op); !again.Existing {
		t.Fatalf("%+v", again)
	}
}

func TestDynamicSegmentConflict(t *testing.T) {
	op := contract.Operation{
		Location: contract.Location{Source: "app/api/posts/[id]/getPost.go"},
		Path:     "/api/posts/[id]", Method: "GET", Name: "posts.getPost",
	}
	_, ds := Plan(t.TempDir(), []string{"GET", "/posts/[postId]/comments"}, []contract.Operation{op}, nil)
	if len(ds) != 1 || ds[0].Code != "MORPH401" || ds[0].Source != op.Source || !strings.Contains(ds[0].Message, "[postId]") || !strings.Contains(ds[0].Message, "dynamic segment") || !strings.Contains(ds[0].Fix, "Use [id]") {
		t.Fatalf("%+v", ds)
	}
}

// A new operation reuses the integer type of a path parameter that an existing operation in the
// same folder gives it, so the client has one type for one URL. Every path field is then written
// in the input, because PathParams has only strings.
func TestReusePathTypes(t *testing.T) {
	op := func(path, name string, fields ...contract.Field) contract.Operation {
		return contract.Operation{Location: contract.Location{Source: "src/app" + path + "/" + name + ".go"}, Name: name, Method: "GET", Path: path, Input: &contract.Type{Kind: "struct", Fields: fields}}
	}
	id := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "int64"}}
	big := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "uint64", Codec: "bigint", Text: true}}
	slug := contract.Field{Name: "slug", Source: "path", Type: contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}}
	for _, tc := range []struct {
		command  string
		existing contract.Operation
		input    string
		example  string
	}{
		{"DELETE /posts/[id]", op("/api/posts/[id]", "posts.byId", id), "type RemoveInput struct {\n\tID int64 `path:\"id\"`\n}", "await api.posts.remove({ id: 1 })"},
		{"DELETE /posts/[id]", op("/api/posts/[id]", "posts.byId", big), "type RemoveInput struct {\n\tID uint64 `path:\"id\" morph:\"bigint\"`\n}", "await api.posts.remove({ id: BigInt(1) })"},
		// A deeper route keeps the type of the parent folder and writes the other path fields too.
		{"POST /posts/[id]/files/[...slug] --body title:string", op("/api/posts/[id]", "posts.byId", id), "type CreateInput struct {\n\tID    int64    `path:\"id\"`\n\tSlug  []string `path:\"slug\"`\n\tTitle string   `json:\"title\"`\n}", `await api.posts.files.create({ id: 1, slug: ["example"], title: "example" })`},
		// A string parameter, or one of another folder, keeps PathParams.
		{"DELETE /posts/[id]", op("/api/posts/[id]", "posts.byId", contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "string"}}), "type RemoveInput struct {\n\tPathParams\n}", `await api.posts.remove({ id: "example" })`},
		{"DELETE /posts/[id]", op("/api/users/[id]", "users.byId", id), "type RemoveInput struct {\n\tPathParams\n}", `await api.posts.remove({ id: "example" })`},
		{"DELETE /docs/[...slug]", op("/api/docs/[...slug]", "docs.bySlug", slug), "type RemoveInput struct {\n\tPathParams\n}", `await api.docs.remove({ slug: ["example"] })`},
	} {
		root := t.TempDir()
		got := add(t, root, tc.command, tc.existing)
		if code := read(t, root, got.Source); !strings.Contains(code, tc.input) || got.Example != tc.example {
			t.Errorf("%s with %s: %q\n%s", tc.command, tc.existing.Path, got.Example, code)
		}
	}
	// A repeat of the same route with the reused type is the existing operation.
	root := t.TempDir()
	first := add(t, root, "DELETE /posts/[id]", op("/api/posts/[id]", "posts.byId", id))
	removed := contract.Operation{Location: contract.Location{Source: first.Source}, Name: first.Name, Method: "DELETE", Path: first.Path, Input: &contract.Type{Kind: "struct", Fields: []contract.Field{id}}}
	if again := add(t, root, "DELETE /posts/[id]", op("/api/posts/[id]", "posts.byId", id), removed); !again.Existing {
		t.Fatalf("%+v", again)
	}
	// The repeat keeps its own type when the other operation later changes to another integer type
	// or adds morph:"bigint": it matches the operation with the same method and path first.
	bigInt := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "int64", Codec: "bigint", Text: true}}
	unsigned := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "uint64"}}
	for _, changed := range []contract.Field{bigInt, unsigned, big} {
		again := add(t, root, "DELETE /posts/[id]", op("/api/posts/[id]", "posts.byId", changed), removed)
		if !again.Existing || again.Source != first.Source || again.Example != "await api.posts.remove({ id: 1 })" {
			t.Errorf("%+v: %+v", changed.Type, again)
		}
	}
	// Another method at the path still takes the changed type.
	if got := add(t, root, "PUT /posts/[id]", op("/api/posts/[id]", "posts.byId", bigInt), removed); !strings.Contains(read(t, root, got.Source), "ID int64 `path:\"id\" morph:\"bigint\"`") {
		t.Errorf("%+v\n%s", got, read(t, root, got.Source))
	}
	// A repeat of an operation with a string parameter stays the existing operation after another
	// operation changes the parameter to an integer, in a parent folder or in the same folder.
	str := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "string"}}
	for _, tc := range []struct{ command, other string }{
		{"GET /projects/[id]/notes", "GET /projects/[id]"},
		{"POST /projects/[id]", "GET /projects/[id]"},
	} {
		root := t.TempDir()
		first := add(t, root, tc.command)
		existing := contract.Operation{Location: contract.Location{Source: first.Source}, Name: first.Name, Method: first.Method, Path: first.Path, Input: &contract.Type{Kind: "struct", Fields: []contract.Field{str}}}
		method, url, _ := strings.Cut(tc.other, " ")
		other := op("/api"+url, "projects.byId", id)
		other.Method = method
		again := add(t, root, tc.command, other, existing)
		if !again.Existing || again.Source != first.Source || !strings.Contains(again.Example, `id: "example"`) {
			t.Errorf("%s: %+v", tc.command, again)
		}
	}
}

// A static route that takes a name from a catch-all route gets a warning that names both.
func TestStaticRouteNextToCatchAll(t *testing.T) {
	docs := func(folder, method, name string) contract.Operation {
		return contract.Operation{Location: contract.Location{Source: "src/app/api/docs/" + folder + "/" + name + ".go"}, Name: "docs." + name, Method: method, Path: "/api/docs/" + folder}
	}
	byPath := contract.Operation{Location: contract.Location{Source: "src/app/api/files/[[...path]]/byPath.go"}, Name: "files.byPath", Method: "GET", Path: "/api/files/[[...path]]"}
	teams := func(folder, name string) contract.Operation {
		return contract.Operation{Location: contract.Location{Source: "src/app/api/teams/" + folder + "/" + name + ".go"}, Name: "teams." + name, Method: "GET", Path: "/api/teams/" + folder}
	}
	for _, tc := range []struct {
		command string
		ops     []contract.Operation
		routes  []string
		want    []string
	}{
		{"GET /files/archive --name list --dry-run", []contract.Operation{byPath}, nil, []string{`/api/files/archive takes the name "archive" from the catch-all /api/files/[[...path]]: Next.js now sends /api/files/archive to the new route, and the client rejects files.byPath with path: ["archive"]. If the catch-all needs this name, choose another path.`}},
		{"POST /docs/a/b", nil, []string{"/api/docs/[...slug]"}, []string{`/api/docs/a/b takes the name "a/b" from the catch-all /api/docs/[...slug]: Next.js now sends /api/docs/a/b to the new route instead of the catch-all. If the catch-all needs this name, choose another path.`}},
		// A [name] route next to the catch-all and a route elsewhere get no warning.
		{"GET /files/[id]", []contract.Operation{byPath}, nil, nil},
		{"GET /other", []contract.Operation{byPath}, nil, nil},
		// The catch-all does not get the name now: an [id] folder next to it takes one-item URLs,
		// or a route of another method has the path.
		{"GET /docs/archive --dry-run", []contract.Operation{docs("[id]", "GET", "byId"), docs("[...slug]", "GET", "bySlug")}, nil, nil},
		{"POST /docs/archive --dry-run", []contract.Operation{docs("archive", "GET", "list"), docs("[...slug]", "GET", "bySlug")}, nil, nil},
		// A static route for one team does not hide the URLs that the catch-all serves for the
		// other teams, and a route for one team takes the name from the catch-all for that team.
		{"GET /teams/[team]/files/archive --dry-run", []contract.Operation{teams("[team]/files/[...path]", "byPath"), teams("foo/files/archive", "list")}, nil, []string{`/api/teams/[team]/files/archive takes the name "archive" from the catch-all /api/teams/[team]/files/[...path]: Next.js now sends /api/teams/[team]/files/archive to the new route, and the client rejects teams.byPath with path: ["archive"]. If the catch-all needs this name, choose another path.`}},
		{"GET /teams/foo/files/archive --dry-run", []contract.Operation{teams("[team]/files/[...path]", "byPath")}, nil, []string{`/api/teams/foo/files/archive takes the name "archive" from the catch-all /api/teams/[team]/files/[...path]: Next.js now sends /api/teams/foo/files/archive to the new route, and the client rejects teams.byPath with path: ["archive"]. If the catch-all needs this name, choose another path.`}},
		{"GET /teams/[team]/files/archive --dry-run", []contract.Operation{teams("[team]/files/[...path]", "byPath"), teams("[team]/files/[name]", "byName")}, nil, nil},
		// A catch-all page outside the API folder, as in a CMS, does not need the names of API
		// routes. One in the API folder does.
		{"GET /items", nil, []string{"/[...slug]"}, nil},
		{"GET /items", nil, []string{"/[[...slug]]", "/docs/[...slug]"}, nil},
		{"GET /items", nil, []string{"/[...slug]", "/api/[...all]"}, []string{`/api/items takes the name "items" from the catch-all /api/[...all]: Next.js now sends /api/items to the new route instead of the catch-all. If the catch-all needs this name, choose another path.`}},
	} {
		r, ds := Plan(t.TempDir(), strings.Fields(tc.command), tc.ops, tc.routes)
		if len(ds) != 0 || !slices.Equal(r.Warnings, tc.want) {
			t.Errorf("%s: %q %+v", tc.command, r.Warnings, ds)
		}
	}
}

// The example of an integer path field uses a number that reaches the route, such as 2 when a
// static route takes /api/posts/1.
func TestIntegerExampleReachesRoute(t *testing.T) {
	op := func(kind, codec string) contract.Operation {
		id := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: kind, Codec: codec}}
		return contract.Operation{Location: contract.Location{Source: "src/app/api/posts/[id]/byId.go"}, Name: "posts.byId", Method: "GET", Path: "/api/posts/[id]", Input: &contract.Type{Kind: "struct", Fields: []contract.Field{id}}}
	}
	for _, tc := range []struct {
		op     contract.Operation
		routes []string
		want   string
	}{
		{op("int64", ""), nil, "await api.posts.remove({ id: 1 })"},
		{op("int64", ""), []string{"/api/posts/1"}, "await api.posts.remove({ id: 2 })"},
		{op("uint64", "bigint"), []string{"/api/posts/1", "/api/posts/2"}, "await api.posts.remove({ id: BigInt(3) })"},
		{op("int64", ""), []string{"/api/posts/search"}, "await api.posts.remove({ id: 1 })"},
	} {
		r, ds := Plan(t.TempDir(), strings.Fields("DELETE /posts/[id] --name remove --dry-run"), []contract.Operation{tc.op}, tc.routes)
		if len(ds) != 0 || r.Example != tc.want {
			t.Errorf("%v: %q %+v", tc.routes, r.Example, ds)
		}
	}
}
