package generate

import (
	"bytes"
	"go/format"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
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
		`"items": Array<[Post, Post]>;`,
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
	ops[1].Output = contract.Type{Kind: "slice", Elem: &nullable}
	code := string(render(t, ops)["src/morph/operations.ts"])
	if strings.Contains(code, `"identity"`) || strings.Contains(code, `"name":"Post"`) {
		t.Errorf("descriptor carries Go names:\n%s", code)
	}
	// Each model is written once, after the models it uses, and shared by reference.
	contains(t, []byte(code),
		`const StatusDescriptor = {"kind":"enum","values":["draft","published"]} as const;`,
		`const PostDescriptor = {"kind":"struct","fields":[{"name":"state","source":"json","type":StatusDescriptor},{"name":"title","source":"json","type":{"kind":"string"}}]} as const;`,
		`"input":UpdateInputDescriptor,"output":PostDescriptor}`,
		`"output":{"kind":"slice","elem":{...PostDescriptor,"nullable":true}}}`,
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

// A list is never null: Morph sends a nil slice as [], and leaves out a nil optional list.
func TestOptionalLists(t *testing.T) {
	tags := contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
	named := contract.Type{Kind: "slice", Name: "Tags", Identity: "pkg.Tags", Elem: &contract.Type{Kind: "string"}}
	ids := contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "int64"}}
	note := contract.Type{Kind: "struct", Name: "Note", Identity: "pkg.Note", Fields: []contract.Field{
		{Name: "tags", Source: "json", Optional: true, Type: tags},
		{Name: "all", Source: "json", Type: named},
	}}
	input := contract.Type{Kind: "struct", Name: "Input", Identity: "pkg.Input", Fields: []contract.Field{
		{Name: "id", Source: "query", Optional: true, Type: ids},
		{Name: "tags", Source: "json", Optional: true, Type: named},
		{Name: "note", Source: "json", Type: note},
	}}
	output := contract.Type{Kind: "struct", Name: "Page", Identity: "pkg.Page", Fields: []contract.Field{
		{Name: "tags", Source: "json", Optional: true, Type: tags},
		{Name: "all", Source: "json", Type: named},
	}}
	ops := []contract.Operation{{Location: contract.Location{Source: "app/api/edit.go"}, Name: "edit", Symbol: "edit", Package: "route", Method: "PATCH", Path: "/api", Input: &input, Output: output}}
	contains(t, render(t, ops)["src/morph/operations.ts"],
		`export type Input = { "id"?: Array<number> | undefined; "tags"?: Tags | undefined; "note": Note; };`,
		`export type Note = { "tags"?: Array<string> | undefined; "all": Tags; };`,
		`export type Page = { "tags"?: Array<string>; "all": Tags; };`,
		`{"name":"id","source":"query","optional":true,"type":{"kind":"slice","elem":{"kind":"int64"}}}`,
		`{"name":"tags","source":"json","optional":true,"type":{"kind":"slice","elem":{"kind":"string"}}}`,
		`const TagsDescriptor = {"kind":"slice","elem":{"kind":"string"}} as const;`,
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
		{Name: "scores", Type: contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "float64", Nullable: true}}},
		{Name: "empty", Type: contract.Type{Kind: "array", Elem: &contract.Type{Kind: "uint8"}}},
	}
	ops := fixture()[1:2]
	ops[0].Output = contract.Type{Kind: "struct", Name: "Date", Identity: "pkg.Date", Fields: fields}
	code := render(t, ops)["src/morph/operations.ts"]
	contains(t, code, `export type PkgDate = { "active": boolean; "user-id": string; "count": bigint | null; "expires"?: Date; "created": string; "total": number; "big": string; "ratio": number; "ids": [number, number]; "value": number | null; "scores": Array<number | null>; "empty": []; };`,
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
	ops[1].Output = contract.Type{Kind: "slice", Name: "Pairs", Identity: "pkg.Pairs", Elem: &pair}
	contains(t, render(t, ops)["src/morph/operations.ts"],
		"export type Pair = [Post | null, Post | null];",
		"export type Pairs = Array<Pair>;",
		"operation<void, Pairs,",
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
				want = `get: operation<{ "slug": [string, string, ...string[]]; }, Array<string>, "GET">({contractVersion,"name":"pair.get","method":"GET","path":"/api/pair/[...slug]","competitors":["/api/pair/[id]"],"input":{"kind":"struct","fields":[{"name":"slug","source":"path","type":`
			case "optional.get":
				want = `get: operation<{ "slug"?: Array<string> | undefined; }, Array<string>, "GET">({contractVersion,"name":"optional.get","method":"GET","path":"/api/optional/[[...slug]]","input":{"kind":"struct","fields":[{"name":"slug","source":"path","optional":true,`
			default:
				want = `get: operation<In, Array<string>, "GET">({contractVersion,"name":"` + o.Name + `","method":"GET","path":"` + o.Path + `","input":InDescriptor,`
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
		`get: operation<PairGetInput, Array<string>, "GET">(`,
	)
}

// everyType has one operation with a field of every kind that is not a plain scalar, list or tuple,
// in its input and output, and operations with recursive and nullable results.
func everyType() []contract.Operation {
	text := contract.Type{Kind: "string"}
	list := func(elem contract.Type) contract.Type { return contract.Type{Kind: "slice", Elem: &elem} }
	dict := func(key, elem contract.Type) contract.Type { return contract.Type{Kind: "map", Key: &key, Elem: &elem} }
	field := func(name string, typ contract.Type) contract.Field {
		return contract.Field{Name: name, Source: "json", Type: typ}
	}
	optional := func(name string, typ contract.Type) contract.Field {
		return contract.Field{Name: name, Source: "json", Optional: true, Type: typ}
	}
	ref := func(kind, name string) contract.Type {
		return contract.Type{Kind: kind, Name: name, Identity: "app/models." + name, Ref: true}
	}
	nullable := func(typ contract.Type) contract.Type { typ.Nullable = true; return typ }

	status := contract.Type{Kind: "enum", Name: "Status", Identity: "app/models.Status", Values: []string{"draft", "published"}}
	comment := contract.Type{Kind: "struct", Name: "Comment", Identity: "app/models.Comment", Fields: []contract.Field{
		field("text", text), field("state", status), field("replies", list(ref("struct", "Comment"))), field("parent", nullable(ref("struct", "Comment"))),
	}}
	tree := dict(text, ref("map", "Tree"))
	tree.Name, tree.Identity = "Tree", "app/models.Tree"
	forest := list(ref("slice", "Forest"))
	forest.Name, forest.Identity = "Forest", "app/models.Forest"
	// type Pair [2]*Branch and type Branch struct{ Same *Pair }: neither can be written before the other.
	node := contract.Type{Kind: "struct", Name: "Branch", Identity: "app/models.Branch", Nullable: true, Fields: []contract.Field{optional("pair", ref("array", "Pair")), field("same", nullable(ref("array", "Pair")))}}
	pair := contract.Type{Kind: "array", Length: 2, Name: "Pair", Identity: "app/models.Pair", Elem: &node}
	self := nullable(ref("array", "Self"))
	loop := contract.Type{Kind: "array", Length: 1, Name: "Self", Identity: "app/models.Self", Elem: &self}
	page := contract.Type{Kind: "struct", Name: "PageComment", Identity: "app/models.PageComment[app/models.Comment]", Fields: []contract.Field{field("items", list(ref("struct", "Comment")))}}

	// Generated code uses only lowercase names, so these models keep theirs.
	descriptor := contract.Type{Kind: "struct", Name: "Descriptor", Identity: "app/models.Descriptor", Fields: []contract.Field{field("kind", text)}}
	k := contract.Type{Kind: "struct", Name: "K", Identity: "app/models.K", Fields: []contract.Field{field("by", dict(status, ref("struct", "K")))}}

	model := contract.Type{Kind: "struct", Name: "Every", Identity: "app/models.Every", Fields: []contract.Field{
		field("id", contract.Type{Kind: "string", Name: "UUID", Identity: "uuid.UUID"}),
		field("counts", dict(contract.Type{Kind: "int64"}, contract.Type{Kind: "int32"})),
		field("byStatus", dict(status, text)),
		field("thumbnail", contract.Type{Kind: "bytes"}),
		field("raw", contract.Type{Kind: "bytes", Codec: "base64"}),
		field("meta", contract.Type{Kind: "json"}),
		optional("extra", contract.Type{Kind: "json"}),
		optional("labels", dict(text, list(status))),
		field("comment", comment), field("tree", tree), field("forest", forest), field("pair", pair), field("self", loop), field("page", page),
		field("descriptor", descriptor), optional("k", k),
	}}
	output := model
	output.Name, output.Identity = "Output", "app/models.Output"
	output.Fields = slices.Clone(output.Fields)
	op := func(name, method string, input *contract.Type, output contract.Type) contract.Operation {
		return contract.Operation{Location: contract.Location{Source: "app/api/" + name + "/" + name + ".go"}, Name: name, Symbol: name, Package: "route", Method: method, Path: "/api/" + name, Input: input, Output: output}
	}
	return []contract.Operation{
		op("save", "POST", &model, output),
		op("find", "GET", nil, nullable(comment)),
		// Only an output uses this map.
		op("names", "GET", nil, dict(contract.Type{Kind: "enum", Name: "Color", Identity: "app/models.Color", Values: []string{"red"}}, text)),
	}
}

func TestEveryType(t *testing.T) {
	files := render(t, everyType())
	code := files["src/morph/operations.ts"]
	contains(t, code,
		"import { operation, type Descriptor as descriptor, type JsonValue, type ServerConfig } from \"@morphtools/core\";\n",
		`"id": string; "counts": { [key: string]: number }; "byStatus": { [key in Status]?: string | undefined }; "thumbnail": Uint8Array<ArrayBuffer>; "raw": string; "meta": JsonValue; "extra"?: JsonValue | undefined; "labels"?: { [key: string]: Array<Status> } | undefined; "comment": Comment;`,
		`export type Comment = { "text": string; "state": Status; "replies": Array<Comment>; "parent": Comment | null; };`,
		`export type Tree = { [key: string]: Tree };`,
		`export type Forest = Array<Forest>;`,
		`export type Descriptor = { "kind": string; };`,
		`export type K = { "by": { [key in Status]?: K | undefined }; };`,
		`export type Pair = [Branch | null, Branch | null];`,
		`export type Branch = { "pair"?: Pair | undefined; "same": Pair | null; };`,
		`export type PageComment = { "items": Array<Comment>; };`,
		`operation<void, { [key in Color]?: string }, "GET">`,
		`operation<void, Comment | null, "GET">`,
		`"output":{...CommentDescriptor,"nullable":true}}`,
		`{"name":"counts","source":"json","type":{"kind":"map","key":{"kind":"int64"},"elem":{"kind":"int32"}}}`,
		`"type":{"kind":"map","key":StatusDescriptor,"elem":{"kind":"string"}}`,
		`"type":{"kind":"bytes"}}`, `"type":{"kind":"bytes","codec":"base64"}}`, `"type":{"kind":"json"}}`,
		`const CommentDescriptor: descriptor = {"kind":"struct","fields":[{"name":"text","source":"json","type":{"kind":"string"}},{"name":"state","source":"json","type":StatusDescriptor},{"name":"replies","source":"json","type":{"kind":"slice",get "elem"() { return CommentDescriptor; }}},{"name":"parent","source":"json",get "type"() { return {...CommentDescriptor,"nullable":true}; }}]};`,
		`const TreeDescriptor: descriptor = {"kind":"map","key":{"kind":"string"},get "elem"() { return TreeDescriptor; }};`,
		`const PageCommentDescriptor = {"kind":"struct","fields":[{"name":"items","source":"json","type":{"kind":"slice","elem":CommentDescriptor}}]} as const;`,
	)
	contains(t, files["src/morph/index.ts"], "type JsonValue")
	contains(t, files["app/api/save/route.go"], `morph.Handler(save, morph.Enum("byStatus,key", "draft", "published"), morph.Enum("labels,value", "draft", "published"), morph.Enum("comment.state", "draft", "published"), morph.Enum("k.by,key", "draft", "published"))`)
	// The other apps import neither type, which noUnusedLocals reports.
	contains(t, render(t, fixture())["src/morph/operations.ts"], "import { operation, type ServerConfig } from")

	ops := everyType()
	slices.Reverse(ops)
	if !maps.EqualFunc(files, render(t, ops), bytes.Equal) {
		t.Fatal("order affected output")
	}
}

// A reference that has no definition is an error of the scanner, not an empty type.
func TestUndefinedReference(t *testing.T) {
	ops := fixture()
	ops[0].Output = contract.Type{Kind: "struct", Name: "Branch", Identity: "pkg.Node", Ref: true}
	if _, ds := Render(ops, "src/morph"); len(ds) != 1 || ds[0].Code != "MORPH313" {
		t.Fatal(ds)
	}
}

func TestEnumPathsInMaps(t *testing.T) {
	status := contract.Type{Kind: "enum", Name: "Status", Identity: "pkg.Status", Values: []string{"a"}}
	item := contract.Type{Kind: "struct", Name: "Item", Identity: "pkg.Item", Fields: []contract.Field{{Name: "status", Source: "json", Type: status}}}
	items := contract.Type{Kind: "slice", Elem: &item}
	inner := contract.Type{Kind: "map", Key: &status, Elem: &items}
	outer := contract.Type{Kind: "map", Key: &status, Elem: &inner}
	input := contract.Type{Kind: "struct", Name: "Input", Identity: "pkg.Input", Fields: []contract.Field{{Name: "meta", Source: "json", Type: outer}}}
	ops := []contract.Operation{{Location: contract.Location{Source: "app/api/edit.go"}, Name: "edit", Symbol: "edit", Package: "route", Method: "PATCH", Path: "/api", Input: &input, Output: status}}
	contains(t, render(t, ops)["app/api/route.go"],
		`morph.Handler(edit, morph.Enum("meta,key", "a"), morph.Enum("meta,value,key", "a"), morph.Enum("meta,value,value.status", "a"))`)
}

func TestReservedNames(t *testing.T) {
	for _, name := range []string{"JsonValue", "Uint8Array", "ArrayBuffer"} {
		ops := fixture()
		ops[1].Output = contract.Type{Kind: "struct", Name: name, Identity: "app/models." + name}
		contains(t, render(t, ops)["src/morph/operations.ts"], "export type Models"+name+" =")
	}
}

func TestGenericNames(t *testing.T) {
	declared := contract.Location{Source: "models/page.go", Line: 3, Column: 6}
	page := func(pkg, argument string) contract.Type {
		return contract.Type{Kind: "struct", Name: "PageUser", Identity: pkg + ".PageUser[" + argument + "]", Declaration: declared}
	}
	for _, test := range []struct {
		first, second contract.Type
		names         [2]string
	}{
		{page("app/models", "app/models.User"), page("app/other", "app/models.User"), [2]string{"ModelsPageUser", "OtherPageUser"}},
		// The packages of the type arguments tell two instances of one generic type apart.
		{page("app/models", "app/admin.User"), page("app/models", "app/shop.User"), [2]string{"ModelsAdminPageUser", "ModelsShopPageUser"}},
		{page("app/models", "app/x/a.User"), page("app/models", "app/y/a.User"), [2]string{"AppModelsXAPageUser", "AppModelsYAPageUser"}},
		{page("app/models", "app/models.Box[[]*app/admin.User,string]"), page("app/models", "app/models.Box[[]*app/shop.User,string]"), [2]string{"ModelsModelsAdminPageUser", "ModelsModelsShopPageUser"}},
	} {
		ops := fixture()[1:3]
		ops[0].Output, ops[1].Output = test.first, test.second
		contains(t, render(t, ops)["src/morph/operations.ts"], "operation<void, "+test.names[0]+",", "operation<ReadInput, "+test.names[1]+",")
	}
	// The package paths give one name.
	ops := fixture()[1:3]
	ops[0].Output, ops[1].Output = page("app/models", "app/a.User"), page("app/models", "app/a_.User")
	_, ds := Render(ops, "src/morph")
	if len(ds) != 1 || ds[0].Code != "MORPH312" || ds[0].Location != declared || !strings.HasPrefix(ds[0].Fix, "Rename one of the type argument types") {
		t.Fatal(ds)
	}
}

// The TypeScript compiler accepts the bindings with the strictest options of an app, and Node.js can
// read every descriptor: a constant that comes too late or a getter that never ends would fail here.
func TestGeneratedTypeScript(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	tsc := filepath.Join(root, "node_modules/.bin/tsc")
	if _, err := os.Stat(tsc); err != nil {
		t.Skip("run pnpm install to check the generated TypeScript")
	}
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		core := filepath.ToSlash(filepath.Join(root, "packages/core/src/index.ts"))
		if err := os.WriteFile(filepath.Join(dir, name), bytes.ReplaceAll(data, []byte("@morphtools/core"), []byte(core)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files := render(t, everyType())
	write("operations.ts", files["src/morph/operations.ts"])
	write("index.ts", files["src/morph/index.ts"])
	write("tsconfig.json", []byte(`{"compilerOptions":{"target":"ESNext","module":"ESNext","moduleResolution":"Bundler","lib":["ESNext","DOM","DOM.Iterable"],"types":[],"strict":true,"exactOptionalPropertyTypes":true,"noUncheckedIndexedAccess":true,"noUnusedLocals":true,"isolatedModules":true,"allowImportingTsExtensions":true,"noEmit":true}}`))
	write("check.ts", []byte(`import type { JsonValue } from "@morphtools/core";
import { createOperations, type Comment, type Every } from "./operations.ts";

const api = createOperations();
const comment: Comment = { text: "a", state: "draft", replies: [{ text: "b", state: "draft", replies: [], parent: null }], parent: null };
const meta: JsonValue = { a: [1, null, { b: "c" }] };
const every: Every = {
	id: "4e1f0c8e-2f63-4a7f-8a55-5d9d5d0b7f11",
	counts: { "-1": 1 },
	byStatus: { draft: "a", published: undefined },
	thumbnail: new Uint8Array([1]),
	raw: "AQ==",
	meta,
	extra: null,
	labels: { a: ["draft"] },
	comment,
	tree: { a: { b: {} } },
	forest: [[], [[]]],
	pair: [null, { pair: [null, null], same: [{ same: null }, null] }],
	self: [[[null]]],
	page: { items: [comment] },
	descriptor: { kind: "a" },
	k: { by: { draft: { by: {} } } },
};
const saved = async () => {
	const output = await api.save(every);
	output.thumbnail satisfies Uint8Array<ArrayBuffer>;
	output.byStatus.draft satisfies string | undefined;
	// @ts-expect-error an index signature can miss a key
	output.counts["1"] satisfies number;
	// @ts-expect-error not a Status
	output.byStatus.other;
	// @ts-expect-error the result can be null
	(await api.find()).text;
};
void saved;
for (const result of [api.save.inputSchema.safeParse(every), api.find.outputSchema.safeParse(null)]) {
	if (!result.success) throw new Error(JSON.stringify(result.issues));
}
const bad = api.save.inputSchema.safeParse({ ...every, self: [[[1]]], pair: [null, { same: [1, null] }] });
if (bad.success || bad.issues.map((issue) => issue.path.join()).join(" ") !== "pair,1,same,0 self,0,0,0") {
	throw new Error(JSON.stringify(bad));
}
`))
	for _, command := range [][]string{{tsc, "-p", dir}, {"node", filepath.Join(dir, "check.ts")}} {
		if out, err := exec.Command(command[0], command[1:]...).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", filepath.Base(command[0]), err, out)
		}
	}
}
