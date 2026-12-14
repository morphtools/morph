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
	files, ds := Render(ops)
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
		`hello: operation<void, string, "GET">({"name":"hello","method":"GET","path":"/api","output":{"kind":"string"}}, config)`,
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
	ops[1].Output.Identity = "other.com/posts.Post"
	files, ds := Render(ops)
	if files != nil || len(ds) != 1 || ds[0].Code != "MORPH312" || ds[0].Source == "" || ds[0].Fix == "" {
		t.Fatalf("expected ambiguity diagnostic, got %v", ds)
	}
}

func TestWireTypes(t *testing.T) {
	fields := []contract.Field{
		{Name: "active", Type: contract.Type{Kind: "bool"}},
		{Name: "user-id", Type: contract.Type{Kind: "string", Name: "UserID", Identity: "pkg.UserID"}},
		{Name: "count", Type: contract.Type{Kind: "int64", Codec: "bigint", Nullable: true}},
		{Name: "expires", Type: contract.Type{Kind: "time", Codec: "date"}, Optional: true},
		{Name: "created", Type: contract.Type{Kind: "time"}},
		{Name: "total", Type: contract.Type{Kind: "uint64"}},
		{Name: "value", Type: contract.Type{Kind: "int32", Nullable: true}},
		{Name: "scores", Type: contract.Type{Kind: "slice", Nullable: true, Elem: &contract.Type{Kind: "float64", Nullable: true}}},
		{Name: "empty", Type: contract.Type{Kind: "array", Elem: &contract.Type{Kind: "uint8"}}},
	}
	ops := fixture()[1:2]
	ops[0].Output = contract.Type{Kind: "struct", Name: "Date", Identity: "pkg.Date", Fields: fields}
	code := render(t, ops)["src/morph/operations.ts"]
	contains(t, code, `export type PkgDate = { "active": boolean; "user-id": string; "count": bigint | null; "expires"?: Date; "created": string; "total": string; "value": number | null; "scores": Array<number | null> | null; "empty": []; };`)
}

func TestInvalidContract(t *testing.T) {
	for _, typ := range []contract.Type{{Kind: "map"}, {Kind: "enum"}, {Kind: "slice"}, {Kind: "array", Length: 33, Elem: &contract.Type{Kind: "string"}}} {
		ops := fixture()
		ops[0].Output = typ
		if files, ds := Render(ops); files != nil || len(ds) != 1 || ds[0].Location != ops[0].Location {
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
	if all.ref(ops[0].Output) != "PostsRenameInput" || all.ref(ops[1].Output) != "BooksRenameInput" {
		t.Fatal(all)
	}
}
