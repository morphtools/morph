package generate

import (
	"bytes"
	"go/format"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/morphtools/morph/internal/contract"
)

func fixture() []contract.Operation {
	status := contract.Type{Kind: "enum", Name: "Status", Identity: "example.com/posts.Status", Values: []string{"draft", "published"}}
	post := contract.Type{Kind: "struct", Name: "Post", Identity: "example.com/posts.Post", Fields: []contract.Field{
		{Name: "state", Source: "json", Type: status},
		{Name: "title", Source: "json", Type: contract.Type{Kind: "string"}},
	}}
	id := contract.Field{Name: "id", Source: "path", Type: contract.Type{Kind: "string"}}
	read := contract.Type{Kind: "struct", Name: "ReadInput", Identity: "app/posts.ReadInput", Fields: []contract.Field{id}}
	batch := contract.Type{Kind: "array", Length: 2, Elem: &post}
	write := contract.Type{Kind: "struct", Name: "UpdateInput", Identity: "app/posts.UpdateInput", Fields: []contract.Field{
		id, {Name: "state", Source: "json", Type: status},
		{Name: "items", Source: "json", Type: contract.Type{Kind: "slice", Elem: &batch}},
	}}
	const dir = "src/app/api/(blog)/posts/[id]/"
	return []contract.Operation{
		{
			Location: contract.Location{Source: dir + "update.go"},
			Name:     "posts.update", Symbol: "update", Package: "posts", Method: "PATCH", Path: "/api/posts/[id]",
			Middleware: true, Context: true, Input: &write, Output: post,
			Doc: "Change the post.\nmorph:PATCH\nKeep */ safe.",
		},
		{
			Location: contract.Location{Source: "app/api/hello.go"},
			Name:     "hello", Symbol: "hello", Package: "route", Method: "GET", Path: "/api",
			Output: contract.Type{Kind: "string"},
		},
		{
			Location: contract.Location{Source: dir + "byId.go"},
			Name:     "posts.byId", Symbol: "byId", Package: "posts", Method: "GET", Path: "/api/posts/[id]",
			Middleware: true, Input: &read, Output: post,
		},
		{
			Location: contract.Location{Source: "app/api/posts/tasks/run.go"},
			Name:     "posts.tasks.run", Symbol: "run", Package: "route", Method: "POST", Path: "/api/posts/tasks",
			Context: true, Output: status,
		},
	}
}

func render(t *testing.T, ops []contract.Operation) map[string][]byte {
	t.Helper()
	files, ds := Render(ops, "src/morph")
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	return files
}

func contains(t *testing.T, source []byte, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !bytes.Contains(source, []byte(part)) {
			t.Errorf("missing %q in:\n%s", part, source)
		}
	}
}

func TestRoutes(t *testing.T) {
	files := render(t, fixture())
	contains(t, files["src/app/api/(blog)/posts/[id]/route.go"],
		"package posts", `"github.com/morphtools/morph"`,
		"var morphGET = Middleware(morph.Handler(byId))",
		`var morphPATCH = Middleware(morph.ContextHandler(update, morph.Enum("state", "draft", "published"), morph.Enum("items.state", "draft", "published")))`,
		"func PATCH(w http.ResponseWriter, r *http.Request) {\n\tmorphPATCH.ServeHTTP(w, r)\n}",
	)
	contains(t, files["app/api/route.go"], "var morphGET = morph.Handler0(hello)")
	contains(t, files["app/api/posts/tasks/route.go"], "var morphPOST = morph.ContextHandler0(run)\n")
	for name, data := range files {
		if bytes.Contains(data, []byte("Code generated")) {
			t.Errorf("unexpected header in %s", name)
		}
		if strings.HasSuffix(name, ".go") {
			if formatted, err := format.Source(data); err != nil || !bytes.Equal(formatted, data) {
				t.Errorf("%s is not formatted: %v", name, err)
			}
		}
	}
}

func TestBindings(t *testing.T) {
	files := render(t, fixture())
	core := files["src/morph/operations.ts"]
	contains(t, core,
		`export type Status = "draft" | "published";`,
		`export type Post = { "state": Status; "title": string; };`,
		`"items": Array<[Post, Post]> | null;`,
		`const contractVersion = 1;`,
		`hello: operation<void, string, "GET">({contractVersion,"name":"hello","method":"GET","path":"/api","output":{"kind":"string"}}, config)`,
		`byId: operation<ReadInput, Post, "GET">`, `update: operation<UpdateInput, Post, "PATCH">`,
		`"source":"path"`, `"values":["draft","published"]`,
	)
	if bytes.Count(core, []byte("export type Post =")) != 1 {
		t.Fatal("expected one shared Post declaration")
	}
	contains(t, files["src/morph/index.ts"], "isMorphError", "MorphError", "type InputOf", "type OutputOf", "export type *", "export const api = createOperations()")
	contains(t, files["src/morph/server.ts"], `import "server-only";`, "createServerApi(config: ServerConfig)", "return createOperations(config)")
	contains(t, files["src/morph/tanstack/server.ts"], `import "server-only";`, "createServerApi(config: ServerConfig)", "const base = createBaseApi(config)")
	for _, file := range []string{"operations.ts", "tanstack.ts", "tanstack/server.ts", "swr.ts"} {
		source := files["src/morph/"+file]
		contains(t, source, " * Change the post.", ` * Keep *\/ safe.`, "@see src/app/api/(blog)/posts/[id]/update.go#update", "posts: {", "tasks: {")
		if bytes.Contains(source, []byte("morph:PATCH")) {
			t.Error("directive leaked into JSDoc")
		}
		if file != "operations.ts" {
			name := "tanstack"
			if file == "swr.ts" {
				name = "swr"
			}
			contains(t, source, "@morphtools/"+name, "run: "+name+"(base.posts.tasks.run)", "update: "+name+"(base.posts.update)")
		}
	}
	for _, file := range []string{"operations.ts", "index.ts", "server.ts"} {
		for _, dep := range []string{"tanstack", "swr", "react"} {
			if bytes.Contains(files["src/morph/"+file], []byte(dep)) {
				t.Errorf("%s imports %s", file, dep)
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	ops := fixture()
	files := render(t, ops)
	if ops[0].Symbol != "update" {
		t.Fatal("modified caller's order")
	}
	slices.Reverse(ops)
	if !maps.EqualFunc(files, render(t, ops), bytes.Equal) {
		t.Fatal("order affected output")
	}
	for i := range ops {
		ops[i].Context = !ops[i].Context
		ops[i].Middleware = !ops[i].Middleware
		ops[i].Line++
	}
	for file, data := range render(t, ops) {
		if strings.HasSuffix(file, ".ts") && !bytes.Equal(data, files[file]) {
			t.Errorf("Go implementation changed %s", file)
		}
	}
	if len(render(t, nil)) != 0 {
		t.Fatal("last operation left stale files")
	}
}

func TestModelNames(t *testing.T) {
	ops := fixture()
	other := contract.Type{Kind: "struct", Name: "Post", Identity: "example.com/archive.Post"}
	ops[1].Output = other
	code := render(t, ops)["src/morph/operations.ts"]
	contains(t, code, "export type ArchivePost =", "export type PostsPost =", "operation<void, ArchivePost,", "operation<ReadInput, PostsPost,", "Array<[PostsPost, PostsPost]>")
	// Same base package name: qualify with more path segments.
	ops[1].Output.Identity = "other.com/posts.Post"
	code = render(t, ops)["src/morph/operations.ts"]
	contains(t, code, "export type ExampleComPostsPost =", "export type OtherComPostsPost =", "operation<void, OtherComPostsPost,", "operation<ReadInput, ExampleComPostsPost,")
	// Paths that still map to one name point at the Go type to rename.
	declared := contract.Location{Source: "other/models.go", Line: 3, Column: 6}
	ops[1].Output = contract.Type{Kind: "struct", Name: "Post", Identity: "example.com/posts_.Post", Declaration: declared}
	files, ds := Render(ops, "src/morph")
	if files != nil || len(ds) != 1 || ds[0].Code != "MORPH312" || ds[0].Location != declared || !strings.Contains(ds[0].Fix, "Rename the Go type Post") {
		t.Fatalf("expected ambiguity diagnostic, got %v", ds)
	}
	// An operation-local name keeps the diagnostic at the operation.
	ops = fixture()
	ops[2].Input.OperationLocal = true
	ops[1].Output = contract.Type{Kind: "struct", Name: "PostsByIdInput", Identity: "aaa.PostsByIdInput", Declaration: declared}
	if _, ds := Render(ops, "src/morph"); len(ds) != 1 || ds[0].Location != ops[2].Location || !strings.Contains(ds[0].Fix, "Rename the operation") {
		t.Fatal(ds)
	}
}

func TestDescriptors(t *testing.T) {
	ops := fixture()
	nullable := ops[0].Output
	nullable.Nullable = true
	ops[1].Output = contract.Type{Kind: "slice", Nullable: true, Elem: &nullable}
	code := string(render(t, ops)["src/morph/operations.ts"])
	if strings.Contains(code, `"identity"`) || strings.Contains(code, `"name":"Post"`) {
		t.Errorf("descriptor carries Go names:\n%s", code)
	}
	// Each model is written once, after the models it uses, and shared by reference.
	contains(t, []byte(code),
		`const StatusDescriptor = {"kind":"enum","values":["draft","published"]} as const;`,
		`const PostDescriptor = {"kind":"struct","fields":[{"name":"state","source":"json","type":StatusDescriptor},{"name":"title","source":"json","type":{"kind":"string"}}]} as const;`,
		`"input":UpdateInputDescriptor,"output":PostDescriptor}`,
		`"output":{"kind":"slice","nullable":true,"elem":{...PostDescriptor,"nullable":true}}}`,
		`"output":StatusDescriptor}`,
	)
	if strings.Count(code, `"kind":"struct","fields":[{"name":"state"`) != 1 || strings.Index(code, "const StatusDescriptor") > strings.Index(code, "const PostDescriptor") {
		t.Errorf("expected one Post descriptor after Status:\n%s", code)
	}
}

func TestOptionalInputsAcceptUndefined(t *testing.T) {
	optional := contract.Field{Name: "wait", Source: "query", Optional: true, Type: contract.Type{Kind: "bool"}}
	shared := contract.Type{Kind: "struct", Name: "Filter", Identity: "pkg.Filter", Fields: []contract.Field{optional}}
	output := contract.Type{Kind: "struct", Name: "Page", Identity: "pkg.Page", Fields: []contract.Field{optional, {Name: "filter", Source: "json", Type: shared}}}
	input := contract.Type{Kind: "struct", Name: "Input", Identity: "pkg.Input", Fields: []contract.Field{optional, {Name: "filter", Source: "json", Type: shared}}}
	ops := []contract.Operation{{Location: contract.Location{Source: "app/api/list.go"}, Name: "list", Symbol: "list", Package: "route", Method: "POST", Path: "/api", Input: &input, Output: output}}
	contains(t, render(t, ops)["src/morph/operations.ts"],
		`export type Input = { "wait"?: boolean | undefined; "filter": Filter; };`,
		`export type Filter = { "wait"?: boolean | undefined; };`,
		`export type Page = { "wait"?: boolean; "filter": Filter; };`,
	)
}

// An optional list is never null: the client leaves it out, and Go omits a nil or empty slice.
func TestOptionalLists(t *testing.T) {
	tags := contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
	named := contract.Type{Kind: "slice", Name: "Tags", Identity: "pkg.Tags", Nullable: true, Elem: &contract.Type{Kind: "string"}}
	optionalNamed := named
	optionalNamed.Nullable = false
	ids := contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "int64"}}
	note := contract.Type{Kind: "struct", Name: "Note", Identity: "pkg.Note", Fields: []contract.Field{
		{Name: "tags", Source: "json", Optional: true, Type: tags},
		{Name: "all", Source: "json", Type: named},
	}}
	input := contract.Type{Kind: "struct", Name: "Input", Identity: "pkg.Input", Fields: []contract.Field{
		{Name: "id", Source: "query", Optional: true, Type: ids},
		{Name: "tags", Source: "json", Optional: true, Type: optionalNamed},
		{Name: "note", Source: "json", Type: note},
	}}
	output := contract.Type{Kind: "struct", Name: "Page", Identity: "pkg.Page", Fields: []contract.Field{
		{Name: "tags", Source: "json", Optional: true, Type: tags},
		{Name: "all", Source: "json", Type: named},
	}}
	ops := []contract.Operation{{Location: contract.Location{Source: "app/api/edit.go"}, Name: "edit", Symbol: "edit", Package: "route", Method: "PATCH", Path: "/api", Input: &input, Output: output}}
	contains(t, render(t, ops)["src/morph/operations.ts"],
		`export type Input = { "id"?: Array<number> | undefined; "tags"?: Tags | undefined; "note": Note; };`,
		`export type Note = { "tags"?: Array<string> | undefined; "all": Tags | null; };`,
		`export type Page = { "tags"?: Array<string>; "all": Tags | null; };`,
		`{"name":"id","source":"query","optional":true,"type":{"kind":"slice","elem":{"kind":"int64"}}}`,
		`{"name":"tags","source":"json","optional":true,"type":{"kind":"slice","elem":{"kind":"string"}}}`,
		// The model is first seen in an optional field, and its descriptor still allows null for "all".
		`const TagsDescriptor = {"kind":"slice","nullable":true,"elem":{"kind":"string"}} as const;`,
	)
}

func TestURLIntegerTypes(t *testing.T) {
	ops := fixture()[2:3]
	ops[0].Input.Fields = []contract.Field{
		{Name: "id", Source: "path", Type: contract.Type{Kind: "uint64", Name: "ID", Identity: "pkg.ID"}},
		{Name: "limit", Source: "query", Optional: true, Type: contract.Type{Kind: "int64"}},
		{Name: "exact", Source: "query", Type: contract.Type{Kind: "uint64", Text: true, Codec: "bigint"}},
	}
	contains(t, render(t, ops)["src/morph/operations.ts"],
		`export type ReadInput = { "id": number; "limit"?: number | undefined; "exact": bigint; };`,
		`{"name":"id","source":"path","type":{"kind":"uint64"}},{"name":"limit","source":"query","optional":true,"type":{"kind":"int64"}},{"name":"exact","source":"query","type":{"kind":"uint64","codec":"bigint","text":true}}`)
}

func TestWireTypes(t *testing.T) {
	fields := []contract.Field{
		{Name: "active", Type: contract.Type{Kind: "bool"}},
		{Name: "user-id", Type: contract.Type{Kind: "string", Name: "UserID", Identity: "pkg.UserID"}},
		{Name: "count", Type: contract.Type{Kind: "int64", Codec: "bigint", Nullable: true}},
		{Name: "expires", Type: contract.Type{Kind: "time", Codec: "date"}, Optional: true},
		{Name: "created", Type: contract.Type{Kind: "time"}},
		{Name: "total", Type: contract.Type{Kind: "uint64"}},
		{Name: "big", Type: contract.Type{Kind: "uint64", Text: true}},
		{Name: "ratio", Type: contract.Type{Kind: "float32"}},
		{Name: "ids", Type: contract.Type{Kind: "array", Length: 2, Elem: &contract.Type{Kind: "int64"}}},
		{Name: "value", Type: contract.Type{Kind: "int32", Nullable: true}},
		{Name: "scores", Type: contract.Type{Kind: "slice", Nullable: true, Elem: &contract.Type{Kind: "float64", Nullable: true}}},
		{Name: "empty", Type: contract.Type{Kind: "array", Elem: &contract.Type{Kind: "uint8"}}},
	}
	ops := fixture()[1:2]
	ops[0].Output = contract.Type{Kind: "struct", Name: "Date", Identity: "pkg.Date", Fields: fields}
	code := render(t, ops)["src/morph/operations.ts"]
	contains(t, code, `export type PkgDate = { "active": boolean; "user-id": string; "count": bigint | null; "expires"?: Date; "created": string; "total": number; "big": string; "ratio": number; "ids": [number, number]; "value": number | null; "scores": Array<number | null> | null; "empty": []; };`,
		`{"name":"total","source":"","type":{"kind":"uint64"}},{"name":"big","source":"","type":{"kind":"uint64","text":true}},{"name":"ratio","source":"","type":{"kind":"float32"}}`)
}

func TestInvalidContract(t *testing.T) {
	for _, typ := range []contract.Type{{Kind: "map"}, {Kind: "enum"}, {Kind: "slice"}, {Kind: "array", Length: 33, Elem: &contract.Type{Kind: "string"}}} {
		ops := fixture()
		ops[0].Output = typ
		if files, ds := Render(ops, "src/morph"); files != nil || len(ds) != 1 || ds[0].Location != ops[0].Location {
			t.Errorf("%s: expected one located diagnostic, got %v", typ.Kind, ds)
		}
	}
}

func TestNamedCollectionsAndNullableReferences(t *testing.T) {
	ops := fixture()
	post := ops[0].Output
	post.Nullable = true
	pair := contract.Type{Kind: "array", Name: "Pair", Identity: "pkg.Pair", Length: 2, Elem: &post}
	ops[1].Output = contract.Type{Kind: "slice", Name: "Pairs", Identity: "pkg.Pairs", Nullable: true, Elem: &pair}
	contains(t, render(t, ops)["src/morph/operations.ts"],
		"export type Pair = [Post | null, Post | null];",
		"export type Pairs = Array<Pair>;",
		"operation<void, Pairs | null,",
		"operation<UpdateInput, Post,",
	)
}

func TestDynamicResourceNames(t *testing.T) {
	var ops []contract.Operation
	for _, resource := range []string{"posts", "books"} {
		ops = append(ops, contract.Operation{Output: contract.Type{Kind: "struct", Name: "RenameInput", Identity: "example.com/" + resource + "/_morph_5b69645d.RenameInput"}})
	}
	all, ds := collectModels(ops)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	if all.ref(ops[0].Output, false) != "PostsRenameInput" || all.ref(ops[1].Output, false) != "BooksRenameInput" {
		t.Fatal(all)
	}
}

func TestCatchAll(t *testing.T) {
	segments := contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
	page := contract.Type{Kind: "struct", Name: "PageInput", Identity: "app/docs.PageInput", OperationLocal: true, Fields: []contract.Field{
		{Name: "slug", Source: "path", Type: segments},
		{Name: "tags", Source: "query", Optional: true, Type: contract.Type{Kind: "string"}},
	}}
	list := contract.Type{Kind: "struct", Name: "ListInput", Identity: "app/files.ListInput", OperationLocal: true, Fields: []contract.Field{
		{Name: "path", Source: "path", Optional: true, Type: segments},
	}}
	ops := []contract.Operation{
		{
			Location: contract.Location{Source: "src/app/api/docs/[...slug]/page.go"},
			Name:     "docs.page", Symbol: "page", Package: "route", Method: "GET", Path: "/api/docs/[...slug]",
			Params: []contract.Param{{Name: "slug", CatchAll: true}}, Input: &page, Output: segments,
		},
		{
			Location: contract.Location{Source: "src/app/api/files/[[...path]]/list.go"},
			Name:     "files.list", Symbol: "list", Package: "route", Method: "GET", Path: "/api/files/[[...path]]",
			Context: true, Input: &list, Output: contract.Type{Kind: "string"},
		},
	}
	files := render(t, ops)
	contains(t, files["src/app/api/docs/[...slug]/route.go"], "var morphGET = morph.Handler(page, morph.PathValues(ParamValues))\n")
	contains(t, files["src/app/api/docs/[...slug]/params.go"], "Slug []string `path:\"slug\"`")
	contains(t, files["src/app/api/files/[[...path]]/route.go"], "var morphGET = morph.ContextHandler(list, morph.PathValues(ParamValues))\n")
	contains(t, files["src/morph/operations.ts"],
		`export type DocsPageInput = { "slug": Array<string>; "tags"?: string | undefined; };`,
		`export type FilesListInput = { "path"?: Array<string> | undefined; };`,
		`{"name":"slug","source":"path","type":{"kind":"slice","elem":{"kind":"string"}}}`,
		`{"name":"path","source":"path","optional":true,"type":{"kind":"slice","elem":{"kind":"string"}}}`,
		`"path":"/api/files/[[...path]]"`,
	)
	// Only routes with a catch-all need ParamValues, which go test and go run do not have.
	if bytes.Contains(render(t, fixture())["src/app/api/(blog)/posts/[id]/route.go"], []byte("ParamValues")) {
		t.Fatal("ParamValues in a route without a catch-all")
	}

	// Next.js sends a URL with one item to a [name] route next to the catch-all, so the list has
	// two or more items. The spec of the operation has the routes that Next.js prefers, which the
	// client checks.
	page.Fields[0].MinItems = 2
	list.Fields[0].MinItems = 2
	ops[0].Competitors = []string{"/api/docs/search", "/api/docs/[id]"}
	files = render(t, ops)
	contains(t, files["src/morph/operations.ts"],
		`export type DocsPageInput = { "slug": [string, string, ...string[]]; "tags"?: string | undefined; };`,
		`export type FilesListInput = { "path"?: [] | [string, string, ...string[]] | undefined; };`,
		`"path":"/api/docs/[...slug]","competitors":["/api/docs/search","/api/docs/[id]"],"input":DocsPageInputDescriptor,`,
		`"path":"/api/files/[[...path]]","input":FilesListInputDescriptor,`,
	)
}

// Operations at different routes can share an input model. The path fields follow the route of
// each operation, but the named type has the path fields of the Go type, whichever operations
// exist and whichever comes first. An operation whose path fields differ gets an inline type.
func TestSharedCatchAllInput(t *testing.T) {
	segments := contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
	input := func(optional bool, minItems int) *contract.Type {
		return &contract.Type{Kind: "struct", Name: "In", Identity: "example.com/shared.In", Fields: []contract.Field{
			{Name: "slug", Source: "path", Optional: optional, MinItems: minItems, Type: segments},
		}}
	}
	op := func(name, path string, in *contract.Type) contract.Operation {
		return contract.Operation{
			Location: contract.Location{Source: "src/app/api/" + name + "/" + path + "/get.go"},
			Name:     name + ".get", Symbol: "get", Package: "route", Method: "GET", Path: "/api/" + name + "/" + path, Input: in, Output: segments,
		}
	}
	// Only /api/pair has an [id] route next to the catch-all. list and plain have no other route,
	// and plain sorts before all others, as a new unrelated route can.
	pair := op("pair", "[...slug]", input(false, 2))
	pair.Competitors = []string{"/api/pair/[id]"}
	list, optional, first := op("list", "[...slug]", input(false, 0)), op("optional", "[[...slug]]", input(true, 0)), op("a", "[...slug]", input(false, 0))
	const model = `export type In = { "slug": Array<string>; };`
	const descriptor = `const InDescriptor = {"kind":"struct","fields":[{"name":"slug","source":"path","type":{"kind":"slice","elem":{"kind":"string"}}}]} as const;`
	for _, ops := range [][]contract.Operation{{pair}, {optional}, {pair, optional}, {optional, pair}, {pair, list, optional}, {first, pair, list, optional}, {optional, list, pair, first}} {
		files := render(t, ops)
		contains(t, files["src/morph/operations.ts"], model, descriptor)
		for _, o := range ops {
			var want string
			switch o.Name {
			case "pair.get":
				want = `get: operation<{ "slug": [string, string, ...string[]]; }, Array<string> | null, "GET">({contractVersion,"name":"pair.get","method":"GET","path":"/api/pair/[...slug]","competitors":["/api/pair/[id]"],"input":{"kind":"struct","fields":[{"name":"slug","source":"path","type":`
			case "optional.get":
				want = `get: operation<{ "slug"?: Array<string> | undefined; }, Array<string> | null, "GET">({contractVersion,"name":"optional.get","method":"GET","path":"/api/optional/[[...slug]]","input":{"kind":"struct","fields":[{"name":"slug","source":"path","optional":true,`
			default:
				want = `get: operation<In, Array<string> | null, "GET">({contractVersion,"name":"` + o.Name + `","method":"GET","path":"` + o.Path + `","input":InDescriptor,`
			}
			contains(t, files["src/morph/operations.ts"], want)
		}
	}
	// An operation-local model has one operation, so its named type has the path fields of its route.
	local := input(false, 2)
	local.Name, local.Identity, local.OperationLocal = "PairGetInput", "example.com/app/api/pair/_morph_slug.PairGetInput", true
	pair.Input = local
	contains(t, render(t, []contract.Operation{pair})["src/morph/operations.ts"],
		`export type PairGetInput = { "slug": [string, string, ...string[]]; };`,
		`get: operation<PairGetInput, Array<string> | null, "GET">(`,
	)
}
