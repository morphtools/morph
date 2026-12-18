package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/morphtools/morph/internal/agents"
	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/setup"
)

func app(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	sdk, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module example.com/fixture\n\ngo 1.27\n\nrequire github.com/morphtools/morph v0.0.0\nreplace github.com/morphtools/morph => " + sdk + "\n"
	write(t, root, "go.mod", mod)
	write(t, root, "package.json", "{}")
	write(t, root, "src/app/api/hello/route.go", "package route\n")
	return root
}
func write(t *testing.T, root, path, contents string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, root, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
func invoke(t *testing.T, root string, args ...string) report {
	t.Helper()
	var r report
	if err := run(root, args, nil, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Diagnostics) > 0 {
		t.Fatal(r.Diagnostics)
	}
	return r
}

func TestScaffoldAndCheck(t *testing.T) {
	root := app(t)
	const path = "/posts/[id]"
	const dir = "src/app/api/posts/[id]/"
	get := []string{"add", "GET", path}
	patch := []string{"add", "PATCH", path, "--name", "rename", "--body", "title:string"}
	preview := invoke(t, root, append(get, "--dry-run")...)
	if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
		t.Fatal("dry run wrote files")
	}
	added := invoke(t, root, get...)
	if !slices.Equal(preview.Changes, added.Changes) || !slices.Contains(preview.Changes, dir+"route.go") {
		t.Fatal(preview, added)
	}
	invoke(t, root, patch...)
	route := read(t, root, dir+"route.go")
	if !strings.Contains(route, "func GET(") || !strings.Contains(route, "func PATCH(") {
		t.Fatal(route)
	}
	for _, name := range []string{"swr.ts", "tanstack.ts", "tanstack/server.ts"} {
		if _, err := os.Stat(filepath.Join(root, "src/morph", name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected adapter %s", name)
		}
	}
	src := read(t, root, dir+"rename.go") + "\n// Application edit.\n"
	write(t, root, dir+"rename.go", src)
	if !invoke(t, root, patch...).Add.Existing || read(t, root, dir+"rename.go") != src {
		t.Fatal("lost edit")
	}
	invoke(t, root, "check")
	if err := os.Remove(filepath.Join(root, dir+"rename.go")); err != nil {
		t.Fatal(err)
	}
	var stale report
	if err := run(root, []string{"check"}, nil, &stale); err != nil || len(stale.Diagnostics) == 0 {
		t.Fatal(err, stale)
	}
	if read(t, root, dir+"route.go") != route {
		t.Fatal("check wrote files")
	}
	if err := os.Remove(filepath.Join(root, dir+"byId.go")); err != nil {
		t.Fatal(err)
	}
	invoke(t, root, "generate")
	if _, err := os.Stat(filepath.Join(root, dir+"route.go")); !os.IsNotExist(err) {
		t.Fatal("stale route")
	}
	if _, err := os.Stat(filepath.Join(root, dir+"params.go")); !os.IsNotExist(err) {
		t.Fatal("stale path parameters")
	}
	// The parents that the route folder leaves empty go too, up to the API folder.
	if exists(root, dir) || exists(root, "src/app/api/posts") || !exists(root, "src/app/api") {
		t.Fatal("generate should remove the empty route folder and its empty parents only")
	}
	if read(t, root, "src/app/api/hello/route.go") != "package route\n" {
		t.Fatal("unmanaged file changed")
	}
}

func TestWatchImportedEnum(t *testing.T) {
	root := app(t)
	// A shared package in a folder such as internal/dist is a source too.
	const model = "internal/dist/state.go"
	const source = "package dist\n// morph:enum\ntype State string\nconst Draft State = \"draft\"\n"
	write(t, root, model, source)
	write(t, root, "src/app/api/state/list.go", "package route\nimport (\"net/http\"; \"example.com/fixture/internal/dist\")\n// morph:GET\nfunc list(*http.Request)(dist.State,error){return dist.Draft,nil}\n")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- watch(ctx, root, []string{"watch"}) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitFor := func(value string) {
		t.Helper()
		until := time.Now().Add(20 * time.Second)
		for time.Now().Before(until) {
			matches, _ := filepath.Glob(filepath.Join(root, "src/morph/*.ts"))
			for _, file := range matches {
				b, _ := os.ReadFile(file)
				if strings.Contains(string(b), value) {
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("watch did not emit %s", value)
	}
	waitFor("draft")
	write(t, root, model, source+"invalid go\n")
	time.Sleep(time.Second)
	waitFor("draft")
	write(t, root, model, source+"const Published State = \"published\"\n")
	waitFor("published")
}

func TestDevSupervision(t *testing.T) {
	root := app(t)
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\nprintf '%s' \"$*\" > args\necho $$ > pid\nexec sleep 30\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	// morph dev starts next through this binary, which must then run main.
	t.Setenv("MORPH_TEST_MAIN", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- watch(ctx, root, []string{"dev", "--", "--port", "3333"}) }()
	var pid int
	for ctx.Err() == nil {
		select {
		case err := <-done:
			t.Fatalf("dev exited too early: %v", err)
		default:
		}
		raw, _ := os.ReadFile(filepath.Join(root, "pid"))
		if _, err := fmt.Sscan(string(raw), &pid); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if pid <= 0 || syscall.Kill(pid, 0) != syscall.ESRCH {
		t.Fatalf("expected terminated child, pid %d", pid)
	}
	if got := read(t, root, "args"); got != "dev --port 3333" {
		t.Fatal(got)
	}
}

func TestConcurrentAdd(t *testing.T) {
	root := app(t)
	results := make(chan report, 2)
	for _, method := range []string{"GET", "DELETE"} {
		go func() {
			var r report
			if err := run(root, []string{"add", method, "/books/[id]"}, nil, &r); err != nil {
				t.Error(err)
			}
			results <- r
		}()
	}
	for range 2 {
		if r := <-results; len(r.Diagnostics) != 0 {
			t.Error(r.Diagnostics)
		}
	}
	invoke(t, root, "check")
	if got := invoke(t, root, "routes").Operations; len(got) != 2 {
		t.Fatal(got)
	}
}

func TestBasePath(t *testing.T) {
	root := app(t)
	write(t, root, "morph.config.json", `{"basePath":"/docs"}`)
	invoke(t, root, "add", "GET", "/books")
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), `"path":"/docs/api/books"`) {
		t.Fatal("missing base path")
	}
	if got := invoke(t, root, "routes").Operations[0].Path; got != "/docs/api/books" {
		t.Fatal(got)
	}
	// The client compares the URL that it builds, with the base path, with the competing routes.
	invoke(t, root, "add", "GET", "/books/[...slug]")
	invoke(t, root, "add", "GET", "/books/new")
	for _, op := range invoke(t, root, "routes").Operations {
		if op.Path == "/docs/api/books/[...slug]" && !slices.Equal(op.Competitors, []string{"/docs/api/books/new"}) {
			t.Fatal(op.Competitors)
		}
	}
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), `"competitors":["/docs/api/books/new"]`) {
		t.Fatal("missing base path in competitors")
	}
	write(t, root, "morph.config.json", `{"basePath":"//external"}`)
	if _, err := loadConfig(root); err == nil {
		t.Fatal("invalid base path accepted")
	}
}

// The example of morph add gives a URL that Next.js serves with the new operation, also next to a
// Next.js page that Morph does not manage.
func TestAddExample(t *testing.T) {
	root := app(t)
	write(t, root, "src/app/api/docs/[id]/page.tsx", "export default function Page() { return null; }\n")
	write(t, root, "src/app/(site)/api/docs/example/[[...rest]]/page.tsx", "export default function Page() { return null; }\n")
	if got := invoke(t, root, "add", "GET", "/docs/[...slug]").Add.Example; got != `await api.docs.bySlug({ slug: ["example2", "path"] })` {
		t.Fatal(got)
	}
	write(t, root, "src/app/api/files/[id]/[[...rest]]/page.tsx", "export default function Page() { return null; }\n")
	var r report
	if err := run(root, []string{"add", "GET", "/files/[...path]"}, nil, &r); err != nil || len(r.Diagnostics) != 1 || !strings.Contains(r.Diagnostics[0].Message, "the operation is unreachable") {
		t.Fatal(err, r.Diagnostics)
	}
	if exists(root, "src/app/api/files/[...path]") {
		t.Fatal("created an unreachable operation")
	}
	// The diagnostic names the route, not the file that add did not create.
	_, stderr, code := cli(t, root, "add", "GET", "/files/[...path]")
	if code != 1 || !strings.HasPrefix(stderr, "MORPH401 Next.js serves every URL of /api/files/[...path] with another route, such as /api/files/[id]/[[...rest]], so the operation is unreachable.\n") {
		t.Fatal(code, stderr)
	}
	// A repeat for an existing operation that a new route makes unreachable warns.
	invoke(t, root, "add", "GET", "/notes/[...path]")
	write(t, root, "src/app/api/notes/[id]/[[...rest]]/page.tsx", "export default function Page() { return null; }\n")
	stdout, stderr, code := cli(t, root, "add", "GET", "/notes/[...path]")
	if code != 0 || !strings.HasPrefix(stdout, "GET /api/notes/[...path] api.notes.byPath  src/app/api/notes/[...path]/byPath.go\nOperation already exists.\n") || stderr != "warning: "+unreachableNotes+"\n" {
		t.Fatalf("%d\n%s\n%s", code, stdout, stderr)
	}
}

const unreachableNotes = "src/app/api/notes/[...path]/byPath.go:16:6 Next.js serves every URL of /api/notes/[...path] with another route, such as /api/notes/[id]/[[...rest]], so the operation notes.byPath is unreachable. Move the operation to another path, or move or remove the route /api/notes/[id]/[[...rest]]."

// Every command warns about an operation that a later route makes unreachable, but only when
// Morph is sure that Next.js serves that route.
func TestUnreachableWarning(t *testing.T) {
	root := app(t)
	invoke(t, root, "add", "GET", "/notes/[...path]")
	invoke(t, root, "add", "GET", "/books/[...path]")
	for _, args := range [][]string{{"generate"}, {"check"}, {"routes"}} {
		if r := invoke(t, root, args...); len(r.Warnings) != 0 {
			t.Fatalf("%v: %q", args, r.Warnings)
		}
	}
	page := "src/app/api/notes/[id]/[[...rest]]/page.tsx"
	write(t, root, page, "export default function Page() { return null; }\n")
	for _, args := range [][]string{{"generate"}, {"check"}, {"routes"}} {
		if r := invoke(t, root, args...); !slices.Equal(r.Warnings, []string{unreachableNotes}) {
			t.Errorf("%v: %q", args, r.Warnings)
		}
	}
	for _, args := range [][]string{{"generate"}, {"check"}} {
		if _, stderr, code := cli(t, root, args...); code != 0 || stderr != "warning: "+unreachableNotes+"\n" {
			t.Errorf("%v: exit %d: %s", args, code, stderr)
		}
	}
	// A Morph operation can take the URLs too. The warning names the operation whose URLs it takes.
	invoke(t, root, "add", "POST", "/books/[id]/[[...rest]]")
	if r := invoke(t, root, "check"); len(r.Warnings) != 2 || !strings.Contains(r.Warnings[0], "/api/books/[...path] with another route, such as /api/books/[id]/[[...rest]], so the operation books.byPath is unreachable.") {
		t.Errorf("%q", r.Warnings)
	}
	// Morph does not know whether Next.js serves the page when it cannot read pageExtensions. The
	// warning about pageExtensions covers it.
	write(t, root, "next.config.ts", "export default { pageExtensions: process.env.MDX ? [\"tsx\", \"mdx\"] : [\"tsx\"] };\n")
	if r := invoke(t, root, "generate"); !slices.ContainsFunc(r.Warnings, func(w string) bool { return strings.Contains(w, "Morph cannot read pageExtensions") }) || slices.ContainsFunc(r.Warnings, func(w string) bool { return strings.Contains(w, "notes.byPath is unreachable") }) {
		t.Errorf("%q", r.Warnings)
	}
}

func TestAddPreflight(t *testing.T) {
	root := app(t)
	write(t, root, "src/morph/index.ts", "// Handwritten file.\n")
	var r report
	if err := run(root, []string{"add", "GET", "/books"}, nil, &r); err == nil {
		t.Fatal("expected ownership conflict")
	}
	if _, err := os.Stat(filepath.Join(root, "src/app/api/books")); !os.IsNotExist(err) {
		t.Fatal("created source before checking outputs")
	}
}

func TestSharedPathParams(t *testing.T) {
	root := app(t)
	const path = "/teams/[team]/products/[id]"
	const dir = "src/app/api" + path
	invoke(t, root, "add", "GET", path, "--query", "limit?:int32")
	invoke(t, root, "add", "PATCH", path, "--name", "rename", "--body", "title:string")
	get := read(t, root, dir+"/byId.go")
	patch := read(t, root, dir+"/rename.go")
	for _, file := range []string{get, patch} {
		if !strings.Contains(file, "PathParams") || strings.Contains(file, "path:") {
			t.Fatal(file)
		}
	}
	const moved = "src/app/api/teams/[team]/products/[hello]"
	if err := os.Rename(filepath.Join(root, dir), filepath.Join(root, moved)); err != nil {
		t.Fatal(err)
	}
	invoke(t, root, "generate")
	if read(t, root, moved+"/byId.go") != get || read(t, root, moved+"/rename.go") != patch {
		t.Fatal("modified application code")
	}
	params := read(t, root, moved+"/params.go")
	if !strings.Contains(params, `path:"team"`) || !strings.Contains(params, `path:"hello"`) || strings.Contains(params, `path:"id"`) {
		t.Fatal(params)
	}
	ops := invoke(t, root, "routes").Operations
	if len(ops) != 2 {
		t.Fatal(ops)
	}
	for _, op := range ops {
		fields := op.Input.Fields
		if len(fields) != 3 || fields[0].Name != "team" || fields[1].Name != "hello" || fields[2].Source == "path" {
			t.Fatal(fields)
		}
	}
	code := read(t, root, "src/morph/operations.ts")
	if strings.Contains(code, "PathParams") || strings.Count(code, `"hello": string`) != 2 || strings.Contains(code, `"id": string`) {
		t.Fatal(code)
	}
	if err := os.Remove(filepath.Join(root, moved, "params.go")); err != nil {
		t.Fatal(err)
	}
	invoke(t, root, "generate")
	if read(t, root, moved+"/params.go") != params {
		t.Fatal("missing params.go did not recover")
	}
	write(t, root, moved+"/params.go", params+"// manual edit\n")
	if err := run(root, []string{"generate"}, nil, &report{}); err == nil {
		t.Fatal("overwriting edited params.go")
	}
}

func TestOperationFileRename(t *testing.T) {
	root := app(t)
	const dir = "src/app/api/products/[id]/"
	invoke(t, root, "add", "GET", "/products/[id]")
	before := read(t, root, dir+"byId.go")
	const moved = dir + "getProduct.go"
	if err := os.Rename(filepath.Join(root, dir+"byId.go"), filepath.Join(root, moved)); err != nil {
		t.Fatal(err)
	}
	const helper = `package route
import "net/http"
// byId ByIdInput ByIdResult
func (in ByIdInput) Validate() error {return nil}
func helper(r *http.Request, in ByIdInput) (ByIdResult,error) {
 return byId(r,in)
}
func unrelated()string{byId:="ByIdInput";return byId}
`
	write(t, root, dir+"helper.go", helper)
	write(t, root, dir+"ops_test.go", `package route
import "testing"
func TestRead(t *testing.T){_,_=byId(nil,ByIdInput{})}
`)
	ops := invoke(t, root, "routes").Operations
	if len(ops) != 1 || ops[0].Name != "products.getProduct" || ops[0].Input.Name != "GetProductInput" || ops[0].Output.Name != "GetProductResult" || ops[0].Path != "/api/products/[id]" {
		t.Fatal(ops)
	}
	var stale report
	if err := run(root, []string{"check"}, nil, &stale); err != nil || len(stale.Diagnostics) == 0 {
		t.Fatal(err, stale)
	}
	if read(t, root, moved) != before || read(t, root, dir+"helper.go") != helper {
		t.Fatal("read-only command modified source")
	}
	invoke(t, root, "generate")
	if got := read(t, root, moved); got != strings.NewReplacer("byId", "getProduct", "ById", "GetProduct").Replace(before) {
		t.Fatal(got)
	}
	if !strings.Contains(read(t, root, dir+"ops_test.go"), "getProduct(nil,GetProductInput{})") {
		t.Fatal("stale test references")
	}
	got := read(t, root, dir+"helper.go")
	for _, want := range []string{"(in GetProductInput) Validate", "return getProduct(r,in)", "(GetProductResult,error)", "// byId ByIdInput ByIdResult", `byId:="ByIdInput";return byId`} {
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	if !strings.Contains(read(t, root, dir+"route.go"), "morph.Handler(getProduct)") {
		t.Fatal("old handler")
	}
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), "getProduct: operation<ProductsGetProductInput, ProductsGetProductResult") {
		t.Fatal("old TS operation")
	}
	if r := invoke(t, root, "generate"); len(r.Changes) > 0 {
		t.Fatal(r)
	}
}

func TestRenameConflict(t *testing.T) {
	for _, conflict := range []string{"func fetch(){}", "type FetchResult struct{}", "func other(){ fetch:=byId; _=fetch; _=byId }"} {
		root := app(t)
		const dir = "src/app/api/products/"
		invoke(t, root, "add", "GET", "/products", "--name", "byId")
		if err := os.Rename(filepath.Join(root, dir+"byId.go"), filepath.Join(root, dir+"fetch.go")); err != nil {
			t.Fatal(err)
		}
		write(t, root, dir+"helper.go", "package route\n"+conflict+"\n")
		before := read(t, root, dir+"fetch.go")
		var r report
		if err := run(root, []string{"generate"}, nil, &r); err != nil || len(r.Diagnostics) == 0 {
			t.Fatalf("%s: %v %+v", conflict, err, r)
		}
		if read(t, root, dir+"fetch.go") != before {
			t.Fatal("modified source on conflict")
		}
	}
}

func TestAppConfig(t *testing.T) {
	root := app(t)
	write(t, root, "go.mod", read(t, root, "go.mod")+"\ntool github.com/morphtools/morph/cmd/morph\n")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0"}}`)
	initApp := func(root, workspace string) error {
		_, err := setupApp(root, setupOptions{workspace: workspace})
		return err
	}
	if err := initApp(root, root); err != nil {
		t.Fatal(err)
	}
	if cfg, err := loadConfig(root); err != nil || cfg.BasePath != "" {
		t.Fatal(cfg, err)
	}
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	const custom = `{"basePath":"/docs"}`
	write(t, root, "morph.config.json", custom)
	after, err := snapshot(root, nil)
	if err != nil || slices.Equal(before, after) {
		t.Fatal("watcher missed morph.config.json", err)
	}
	if err := initApp(root, root); err != nil || read(t, root, "morph.config.json") != custom {
		t.Fatal("init did not preserve morph.config.json", err)
	}
	for _, data := range []string{`{`, `null`, `{"basePath":null}`, `{"basePath":1}`, `{"basePath":"/docs/"}`, `{"basepath":"/docs"}`} {
		write(t, root, "morph.config.json", data)
		if _, err := loadConfig(root); err == nil || !strings.Contains(err.Error(), "morph.config.json") {
			t.Errorf("expected morph.config.json diagnostic for %s, got %v", data, err)
		}
	}
}

func TestAdapterSelection(t *testing.T) {
	root := app(t)
	const pkg = `{"dependencies":{"@morphtools/tanstack":"1","@tanstack/react-query":"5","swr":"2"},"devDependencies":{"@morphtools/swr":"1"}}`
	write(t, root, "package.json", pkg)
	invoke(t, root, "add", "GET", "/books")
	for _, tc := range []struct {
		config        string
		tanstack, swr bool
	}{
		{`{}`, false, false},
		{`{"adapters":["tanstack"]}`, true, false},
		{`{"adapters":["swr","tanstack"]}`, true, true},
		{`{"adapters":["swr"]}`, false, true},
		{`{"adapters":[]}`, false, false},
	} {
		write(t, root, "morph.config.json", tc.config)
		invoke(t, root, "generate")
		invoke(t, root, "check")
		for path, want := range map[string]bool{"index.ts": true, "tanstack.ts": tc.tanstack, "tanstack/server.ts": tc.tanstack, "swr.ts": tc.swr} {
			_, err := os.Stat(filepath.Join(root, "src/morph", path))
			if (want && err != nil) || (!want && !os.IsNotExist(err)) {
				t.Fatalf("%s: %s wanted=%t, err=%v", tc.config, path, want, err)
			}
		}
	}
	if read(t, root, "package.json") != pkg {
		t.Fatal("generation changed dependencies")
	}
	for _, value := range []string{`null`, `"swr"`, `["other"]`, `["swr","swr"]`, `[null]`} {
		write(t, root, "morph.config.json", `{"adapters":`+value+`}`)
		if _, err := loadConfig(root); err == nil || !strings.Contains(err.Error(), "adapter") {
			t.Errorf("expected adapter diagnostic for %s, got %v", value, err)
		}
	}
	write(t, root, "package.json", `{"dependencies":{"swr":"2"}}`)
	write(t, root, "morph.config.json", `{"adapters":["swr"]}`)
	if _, err := loadConfig(root); err == nil || !strings.Contains(err.Error(), "@morphtools/swr") {
		t.Fatal("missing dependency diagnostic", err)
	}
}

func TestOperationTypeNamespaces(t *testing.T) {
	root := app(t)
	const file = "src/morph/operations.ts"
	invoke(t, root, "add", "GET", "/posts/[id]")
	const post = "byId: operation<PostsByIdInput, PostsByIdResult,"
	if !strings.Contains(read(t, root, file), post) {
		t.Fatal("single operation missing namespace")
	}
	invoke(t, root, "add", "GET", "/products/[id]")
	invoke(t, root, "add", "GET", "/admin/users/[id]")
	code := read(t, root, file)
	for _, want := range []string{post, "byId: operation<ProductsByIdInput, ProductsByIdResult,", "byId: operation<AdminUsersByIdInput, AdminUsersByIdResult,"} {
		if !strings.Contains(code, want) {
			t.Fatal(want, code)
		}
	}
	var report report
	if err := run(root, []string{"add", "GET", "/admin-users/[id]"}, nil, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Diagnostics) == 0 {
		t.Fatal("expected a collision after PascalCase conversion")
	}
	d := report.Diagnostics[0]
	paths := d.Source + " " + d.Message
	if d.Code != "MORPH312" || !strings.Contains(paths, "admin/users/[id]/byId.go") || !strings.Contains(paths, "admin-users/[id]/byId.go") {
		t.Fatal(d)
	}
	if read(t, root, file) != code {
		t.Fatal("collision changed the generated client")
	}
}

func TestSetup(t *testing.T) {
	root := t.TempDir()
	sdk, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "package.json", "{\n  \"name\": \"@acme/Web App\",\n  \"scripts\": {\n    \"dev\": \"next dev --turbopack\",\n    \"build\": \"next build\",\n    \"start\": \"next start\"\n  },\n  \"dependencies\": {\n    \"next\": \"16.5.1\"\n  }\n}\n")
	write(t, root, "package-lock.json", "{}")
	write(t, root, "tsconfig.json", "{}")
	write(t, root, "next.config.ts", "import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  /* config options here */\n};\n\nexport default nextConfig;\n")
	write(t, root, "eslint.config.mjs", "export default defineConfig([\n  globalIgnores([\n    \".next/**\",\n  ]),\n]);\n")
	var commands []string
	// The fake runner works offline: it declares the tool with a replacement for this repository
	// and adds the npm package to package.json the way npm does.
	fake := func(dir, name string, args ...string) error {
		command := strings.Join(append([]string{name}, args...), " ")
		commands = append(commands, command)
		switch command {
		case "go mod init acme/web-app", "go mod edit -go=1.27":
			return runCommand(dir, name, args...)
		case "go get -tool github.com/morphtools/morph/cmd/morph@v1.2.3":
			write(t, dir, "go.sum", "")
			return runCommand(dir, "go", "mod", "edit", "-require=github.com/morphtools/morph@v0.0.0", "-replace=github.com/morphtools/morph="+sdk, "-tool=github.com/morphtools/morph/cmd/morph")
		case "npm install --save-exact @morphtools/core@1.2.3":
			write(t, dir, "package-lock.json", "{ }")
			var pkg map[string]any
			if err := json.Unmarshal([]byte(read(t, dir, "package.json")), &pkg); err != nil {
				return err
			}
			pkg["dependencies"].(map[string]any)["@morphtools/core"] = "1.2.3"
			data, err := json.MarshalIndent(pkg, "", "  ")
			write(t, dir, "package.json", string(data)+"\n")
			return err
		}
		return fmt.Errorf("unexpected command %s", command)
	}
	opts := setupOptions{workspace: root, version: "v1.2.3", run: fake}
	want := []string{
		"npm install --save-exact @morphtools/core@1.2.3",
		"go mod init acme/web-app",
		"go get -tool github.com/morphtools/morph/cmd/morph@v1.2.3",
		"next.config.ts", "package.json", "morph.config.json", ".vscode/morph-packages", ".vscode/settings.json", "eslint.config.mjs", "AGENTS.md",
	}

	opts.dryRun = true
	r, err := setupApp(root, opts)
	if err != nil || !slices.Equal(r.Changes, want) || len(r.Manual) > 0 || len(commands) > 0 {
		t.Fatalf("dry run: %v %q %q %q", err, r.Changes, r.Manual, commands)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "lockfiles and Go module files") {
		t.Fatal(r.Warnings)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); !os.IsNotExist(err) || strings.Contains(read(t, root, "next.config.ts"), "goRoutes") {
		t.Fatal("the dry run changed the app")
	}

	opts.dryRun = false
	r, err = setupApp(root, opts)
	files := append(slices.Clone(want), "package-lock.json", "go.mod", "go.sum")
	slices.Sort(files)
	got := slices.Sorted(slices.Values(r.Changes))
	if err != nil || !slices.Equal(got, files) || len(r.Warnings) > 0 || len(r.Manual) > 0 || !slices.Equal(commands, []string{want[0], want[1], "go mod edit -go=1.27", want[2]}) {
		t.Fatalf("setup: %v %q %q %q", err, r.Changes, r.Manual, commands)
	}
	pkg := read(t, root, "package.json")
	for file, text := range map[string]string{
		"package.json":           `"dev": "morph dev --turbopack"`,
		"next.config.ts":         "/* config options here */\n  experimental: { goRoutes: true }\n",
		"go.mod":                 "\ngo 1.27\n",
		"eslint.config.mjs":      `"src/morph/**",`,
		"morph.config.json":      `"adapters": []`,
		".vscode/morph-packages": "go tool morph packages",
		"AGENTS.md":              "The API routes in `src/app/api` are Go functions.",
	} {
		if !strings.Contains(read(t, root, file), text) {
			t.Errorf("%s does not contain %s", file, text)
		}
	}
	if !strings.Contains(pkg, `"build": "morph check && next build"`) || !strings.Contains(pkg, `"@morphtools/core": "1.2.3"`) {
		t.Fatal(pkg)
	}

	commands = nil
	if r, err := setupApp(root, opts); err != nil || len(r.Changes) > 0 || len(commands) > 0 {
		t.Fatalf("second run: %v %q %q", err, r.Changes, commands)
	}

	write(t, root, "package.json", `{"scripts":{"dev":"concurrently next-dev"},"dependencies":{"next":"16.5.1","@morphtools/core":"1.2.3"}}`)
	if r, err := setupApp(root, opts); err != nil || len(r.Manual) != 1 || !strings.Contains(r.Manual[0], `"dev" script`) {
		t.Fatalf("custom script: %v %q", err, r.Manual)
	}
	write(t, root, "package.json", `{"dependencies":{"react":"19.3.1"}}`)
	if _, err := setupApp(root, opts); err == nil || !strings.Contains(err.Error(), "does not list next") {
		t.Fatal("expected a Next.js app error", err)
	}
}

func TestModuleName(t *testing.T) {
	for _, tc := range []struct{ pkg, dir, want string }{
		{"@acme/web", "/x/web", "acme/web"},
		{"my_app", "/x/y", "my_app"},
		{"", "/x/My App!", "my-app"},
		{"", "/x/!!!", "app"},
	} {
		if got := moduleName(tc.pkg, tc.dir); got != tc.want {
			t.Errorf("moduleName(%q, %q) = %q, want %q", tc.pkg, tc.dir, got, tc.want)
		}
	}
	for v, want := range map[string]bool{"v0.1.0": true, "v1.2.3-beta.1": true, "v0.0.0-20260101000000-abcdef123456": false, "(devel)": false, "": false} {
		if isRelease(v) != want {
			t.Errorf("isRelease(%q) != %v", v, want)
		}
	}
}

func TestOlderThanMinNext(t *testing.T) {
	for version, want := range map[string]bool{
		"15.3.2":           true,
		"16.4.6":           true,
		"16.5.0-canary.30": true,
		"^16.4.0":          true,
		"~16.4":            true,
		">=16.0.0":         true,
		"16.x":             true,
		"16":               true,
		"16.5.0":           false,
		"16.5.1":           false,
		"^16.5.1":          false,
		" ~16.5.0 ":        false,
		"16.6.0-canary.20": false,
		"v17.0.0":          false,
		"latest":           false,
		"canary":           false,
		"catalog:":         false,
		"workspace:*":      false,
		"^15 || ^16.5":     false,
		"":                 false,
	} {
		if got := olderThanMinNext(version); got != want {
			t.Errorf("olderThanMinNext(%q) = %v, want %v", version, got, want)
		}
	}
}

// Next.js reads the config file of a parent folder when the app has none. init asks to change it
// by hand: other apps can share it, and a new file in the app would hide it.
func TestNextConfigInParent(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "app")
	write(t, root, "package.json", "{}")
	write(t, parent, "next.config.js", "module.exports = {};\n")
	var changed []string
	change := func(name string, apply func() error) error {
		changed = append(changed, name)
		return apply()
	}
	var r setupReport
	if err := nextConfig(root, &r, change); err != nil || changed != nil || !slices.Equal(r.Manual, []string{"Add experimental: { goRoutes: true } to the configuration in ../next.config.js."}) {
		t.Fatal(err, changed, r.Manual)
	}
	write(t, parent, "next.config.js", "module.exports = { experimental: { goRoutes: true } };\n")
	r = setupReport{}
	if err := nextConfig(root, &r, change); err != nil || changed != nil || r.Manual != nil {
		t.Fatal(err, changed, r.Manual)
	}
}

// init does not change a config that it cannot read. If the file names goRoutes, it may enable it,
// so init warns. Otherwise init asks to add it.
func TestNextConfigUnreadable(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", "{}")
	const enabled = "module.exports = {\u00a0experimental: { goRoutes: true } };\n"
	write(t, root, "next.config.js", enabled)
	change := func(name string, apply func() error) error {
		t.Fatal("changed", name)
		return nil
	}
	var r setupReport
	if err := nextConfig(root, &r, change); err != nil || r.Manual != nil || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "Morph cannot read next.config.js") {
		t.Fatal(err, r.Manual, r.Warnings)
	}
	write(t, root, "next.config.js", "module.exports = {\u00a0reactStrictMode: true };\n")
	r = setupReport{}
	if err := nextConfig(root, &r, change); err != nil || r.Warnings != nil || !slices.Equal(r.Manual, []string{"Add experimental: { goRoutes: true } to the configuration in next.config.js. Morph cannot read next.config.js: line 1 has a character that is not ASCII outside strings, template literals, regular expressions and comments."}) {
		t.Fatal(err, r.Manual, r.Warnings)
	}
	if read(t, root, "next.config.js") != "module.exports = {\u00a0reactStrictMode: true };\n" {
		t.Fatal("changed next.config.js")
	}
}

// init edits only the object that next.config provably exports, where nothing can override the
// setting. In any other shape it asks for the step by hand, or warns when the code names goRoutes.
func TestNextConfigExportedObject(t *testing.T) {
	const fix = "Add experimental: { goRoutes: true } to the configuration in next.config.mjs."
	step := func(why string) string {
		return fix + " Morph cannot prove which settings Next.js receives from next.config.mjs: " + why + ". " + unknownGoRoutes
	}
	const unknown = " So morph init cannot tell whether the file sets experimental: { goRoutes: true }, and does not change it. If it does not, add it by hand."
	warn := func(why string) string {
		return "Morph cannot prove which settings Next.js receives from next.config.mjs: " + why + "." + unknown
	}
	warnRead := func(why string) string { return "Morph cannot read next.config.mjs: " + why + "." + unknown }
	for _, tc := range []struct{ name, in, want, manual, warning string }{
		{"unrelated object", "const sample = { experimental: { goRoutes: true } };\nconst nextConfig = {};\nexport default nextConfig;\n", "const sample = { experimental: { goRoutes: true } };\nconst nextConfig = { experimental: { goRoutes: true } };\nexport default nextConfig;\n", "", ""},
		{"spread", "import shared from \"./shared.mjs\";\nexport default { ...shared };\n", "", step("the spread on line 2 can set experimental, and a setting before it does not override it"), ""},
		{"conditional export", "const c = { basePath: \"/base\" };\nif (process.env.X) module.exports = { basePath: \"/x\" };\nelse module.exports = c;\n", "", step("the export on line 2 does not start a statement that always runs, as after if or in an expression"), ""},
		{"inline plugin object", "export default withBundleAnalyzer({ basePath: \"/base\" });\n", "", step("the plugin call on line 1 has the config object written inside it"), ""},
		{"spread after goRoutes", "export default { experimental: { goRoutes: true }, ...shared };\n", "", "", warn("the spread on line 1 comes after experimental and can override it")},
		{"unreadable with a string", "const città = \"goRoutes: true\";\nexport default {};\n", "", fix + " Morph cannot read next.config.mjs: line 1 has a character that is not ASCII outside strings, template literals, regular expressions and comments.", ""},
		{"unreadable with code", "const città = 1;\nexport default { experimental: { goRoutes: true } };\n", "", "", warnRead("line 1 has a character that is not ASCII outside strings, template literals, regular expressions and comments")},
		// The repros of the review: plugin options, factory inputs and Object.assign arguments are
		// not the config.
		{"plugin options const", "const withPlugin = (cfg, opts) => cfg;\nconst options = {};\nexport default withPlugin({reactStrictMode: true}, options);\n", "", step("the plugin call on line 3 has more than one argument, so Morph cannot tell which one is the config"), ""},
		{"plugin factory input", "const makePlugin = opts => config => config;\nconst options = {silent: true};\nexport default makePlugin(options)({reactStrictMode: true});\n", "", step("the plugin call on line 3 has the config object written inside it"), ""},
		{"Object.assign", "const base = {reactStrictMode: true};\nexport default Object.assign({}, base, {experimental: {typedEnv: true}});\n", "", step("the plugin call on line 2 has more than one argument, so Morph cannot tell which one is the config"), ""},
		{"curried plugin with inline config", "const withPWAInit = (options) => (config) => ({ ...config });\nconst pwaOptions = { dest: \"public\" };\nexport default withPWAInit(pwaOptions)({ reactStrictMode: true });\n", "", step("the plugin call on line 3 has the config object written inside it"), ""},
		{"plugin with options", "const nextConfig = {};\nexport default withSentryConfig(nextConfig, { silent: true });\n", "", step("the plugin call on line 2 has more than one argument, so Morph cannot tell which one is the config"), ""},
		{"only argument", "const nextConfig = {};\nexport default withA(withB(nextConfig));\n", "const nextConfig = { experimental: { goRoutes: true } };\nexport default withA(withB(nextConfig));\n", "", ""},
		{"exported function", "const withMDX = () => (config) => config;\nconst nextConfig = { reactStrictMode: true };\nexport default function config(phase) {\n  if (phase === \"phase-production-build\") return {};\n  return withMDX()(nextConfig);\n}\n", "", step("line 3 exports a function, and Morph cannot tell which object it returns"), ""},
		{"template substitution", "const config = {experimental: {typedEnv: true}};\nconst x = `${delete config.experimental}`;\nexport default config;\n", "", step("the template literal on line 2 has a substitution, whose code can change the object"), ""},
		// Text is not code: only code that names goRoutes turns the step into a warning.
		{"array string", "const labels = [\"goRoutes\"];\nexport default () => ({});\n", "", step("line 2 exports a function, and Morph cannot tell which object it returns"), ""},
		{"regular expression", "const re = /goRoutes/;\nexport default () => ({});\n", "", step("line 2 exports a function, and Morph cannot tell which object it returns"), ""},
		{"template", "const t = `goRoutes`;\nexport default () => ({});\n", "", step("line 2 exports a function, and Morph cannot tell which object it returns"), ""},
		{"conditional string", "const label = process.env.X ? \"goRoutes\" : \"test\";\nexport default () => ({});\n", "", step("line 2 exports a function, and Morph cannot tell which object it returns"), ""},
		{"template with spread", "import shared from \"./shared.mjs\"; const note = `goRoutes`; export default { ...shared };\n", "", step("the spread on line 1 can set experimental, and a setting before it does not override it"), ""},
		{"function with code", "export default () => ({ experimental: { goRoutes: true } });\n", "", "", warn("line 1 exports a function, and Morph cannot tell which object it returns")},
		// A type and a label are not an object literal.
		{"parameter type", "export default (c: { goRoutes: boolean }) => ({});\n", "", step("line 1 exports a function, and Morph cannot tell which object it returns"), ""},
		{"label after a ternary", "const flag = process.env.X ? 1 : 0\nouter: { goRoutes: for (;;) break goRoutes }\nexport default () => ({});\n", "", step("line 3 exports a function, and Morph cannot tell which object it returns"), ""},
		// An early return in a block ends a CommonJS file before the export.
		{"early return", "if (process.env.NODE_ENV === \"production\") {\n  return;\n}\nmodule.exports = {};\n", "", step("line 1 has top-level code at \"if\" that is not an import, the export or a const, type or interface declaration, and such code can skip the export or change the object"), ""},
		// A statement follows the condition of if and a function declaration: the name in a regular
		// expression or an array there is text.
		{"regular expression after if", "if (process.env.DEBUG) /goRoutes/.test(\"x\");\nexport default () => ({});\n", "", step("line 2 exports a function, and Morph cannot tell which object it returns"), ""},
		{"array after if", "if (process.env.DEBUG) [\"goRoutes\"].forEach(console.log);\nexport default () => ({});\n", "", step("line 2 exports a function, and Morph cannot tell which object it returns"), ""},
		{"array after a function declaration", "function f() {}\n[\"goRoutes\"].forEach(console.log);\nexport default () => ({});\n", "", step("line 3 exports a function, and Morph cannot tell which object it returns"), ""},
		{"regular expression after a function declaration", "function f() {}\n/goRoutes/.test(\"x\");\nexport default () => ({});\n", "", fix + " Morph cannot read next.config.mjs: the slash after } on line 2 can be a division or start a regular expression.", ""},
		{"plugin call with a trailing comma", "const withPlugin = config => config;\nconst nextConfig = {};\nexport default withPlugin(\n  nextConfig,\n);\n", "const withPlugin = config => config;\nconst nextConfig = { experimental: { goRoutes: true } };\nexport default withPlugin(\n  nextConfig,\n);\n", "", ""},
	} {
		root := t.TempDir()
		write(t, root, "next.config.mjs", tc.in)
		var r setupReport
		err := nextConfig(root, &r, func(name string, apply func() error) error { return apply() })
		got := read(t, root, "next.config.mjs")
		want := cmp.Or(tc.want, tc.in)
		if err != nil || got != want || strings.Join(r.Manual, "") != tc.manual || strings.Join(r.Warnings, "") != tc.warning {
			t.Errorf("%s: %v %q %q\n%s", tc.name, err, r.Manual, r.Warnings, got)
		}
	}
	if !strings.Contains(unknownGoRoutes, "for withPlugin({ ... }), inside that object") {
		t.Error(unknownGoRoutes)
	}
}

// init asks for the goRoutes step by hand and keeps the file when a top-level statement can skip
// the export, however Morph splits the file into statements, and when only text names goRoutes.
// It edits an import or an interface that is split over two lines.
func TestInitConfigStatements(t *testing.T) {
	for _, tc := range []struct{ name, file, in, want string }{
		{"property default before an early return", "next.config.js", "const plugin = require(\"node:path\").default\nif (process.env.NODE_ENV === \"production\") { return; }\nmodule.exports = {};\n", ""},
		{"property default before an early return on three lines", "next.config.js", "const sep = require(\"node:path\").default\nif (process.env.NODE_ENV === \"production\") {\n  return;\n}\nmodule.exports = {};\n", ""},
		{"postfix increment before an early return", "next.config.js", "const count = { n: 0 }\nconst n = count.n++\nif (process.env.NODE_ENV === \"production\") { return; }\nmodule.exports = {};\n", ""},
		{"block after a property default", "next.config.js", "const sep = require(\"node:path\").default\n{ if (process.env.NODE_ENV === \"production\") return }\nmodule.exports = {};\n", ""},
		{"block after a contextual keyword", "next.config.js", "const as = 1\nconst a = as\n{ if (process.env.NODE_ENV === \"production\") return }\nmodule.exports = {};\n", ""},
		{"regular expression after an import", "next.config.mjs", "import \"node:path\"\n/goRoutes/.test(\"x\");\nexport default () => ({});\n", ""},
		{"array after an import", "next.config.mjs", "import \"node:path\"\n[\"goRoutes\"].forEach(() => {});\nexport default () => ({});\n", ""},
		{"regular expression after break", "next.config.mjs", "for (;;) { break\n/goRoutes/.test(\"x\") }\nexport default () => ({});\n", ""},
		{"key in a regular expression after an import", "next.config.mjs", "import \"node:path\"\n/a.goRoutes/.test(\"x\");\nexport default () => ({});\n", ""},
		{"split import", "next.config.ts", "import type { NextConfig } from\n  \"next\";\nconst config = {} satisfies NextConfig;\nexport default config;\n", "import type { NextConfig } from\n  \"next\";\nconst config = { experimental: { goRoutes: true } } satisfies NextConfig;\nexport default config;\n"},
		{"interface body on the next line", "next.config.ts", "import type { NextConfig } from \"next\";\ninterface Extra\n{\n  a: string;\n}\nconst config: NextConfig = {};\nexport default config;\n", "import type { NextConfig } from \"next\";\ninterface Extra\n{\n  a: string;\n}\nconst config: NextConfig = { experimental: { goRoutes: true } };\nexport default config;\n"},
		{"property default before the export", "next.config.js", "const sep = require(\"node:path\").default\nmodule.exports = {};\n", "const sep = require(\"node:path\").default\nmodule.exports = { experimental: { goRoutes: true } };\n"},
		// The repros of round 4: a division after a variable named of hides an early return, a
		// name in import or export braces or in a block label is not a property, and import type
		// can end its line before the braces.
		{"division after a variable named of", "next.config.js", "const of = 1;\nconst value = of / 2; if (process.env.NODE_ENV === \"production\") return; // skip production\nmodule.exports = {};\n", ""},
		{"division after a variable named await", "next.config.js", "const { await, g } = { await: 4, g: 2 }\nconst half = (await / g); if (process.env.NODE_ENV === \"production\") { return } void (0 / 1)\nmodule.exports = {}\n", ""},
		{"named import", "next.config.mjs", "import { goRoutes } from \"./flags.mjs\";\nexport default () => ({});\n", ""},
		{"named export", "next.config.mjs", "const goRoutes = false;\nexport { goRoutes };\nexport default () => ({});\n", ""},
		{"block label", "next.config.mjs", "import \"node:path\"\nif (process.env.X) { goRoutes: for (;;) break goRoutes }\nexport default () => ({})\n", ""},
		{"import type before a line break", "next.config.ts", "import type\n{ NextConfig } from \"next\";\nconst config = {} satisfies NextConfig;\nexport default config;\n", "import type\n{ NextConfig } from \"next\";\nconst config = { experimental: { goRoutes: true } } satisfies NextConfig;\nexport default config;\n"},
	} {
		root := readyApp(t, app(t))
		if err := os.Remove(filepath.Join(root, "next.config.mjs")); err != nil {
			t.Fatal(err)
		}
		write(t, root, tc.file, tc.in)
		stdout, _, code := cli(t, root, "init", "--json", "--no-agent-files")
		var r setupReport
		if err := json.Unmarshal([]byte(stdout), &r); err != nil {
			t.Fatalf("%s: %v %q", tc.name, err, stdout)
		}
		for _, w := range r.Warnings {
			if strings.Contains(w, "goRoutes") {
				t.Errorf("%s: warning %q", tc.name, w)
			}
		}
		got := read(t, root, tc.file)
		if tc.want == "" {
			fix := "Add experimental: { goRoutes: true } to the configuration in " + tc.file + "."
			if code != 1 || len(r.Manual) != 1 || !strings.HasPrefix(r.Manual[0], fix) || got != tc.in {
				t.Errorf("%s: exit %d %q\n%s", tc.name, code, r.Manual, got)
			}
			continue
		}
		if code != 0 || len(r.Manual) != 0 || got != tc.want {
			t.Errorf("%s: exit %d %q\n%s", tc.name, code, r.Manual, got)
		}
	}
}

// Next.js reads no next.config.cjs or next.config.cts, so init warns that their settings do
// nothing: when it creates a config, and when one exists, also in a parent folder.
func TestNextConfigIgnoredCJS(t *testing.T) {
	root := t.TempDir()
	write(t, root, "tsconfig.json", "{}")
	write(t, root, "next.config.cjs", "module.exports = { basePath: \"/base\" };\n")
	var r setupReport
	apply := func(name string, apply func() error) error { return apply() }
	if err := nextConfig(root, &r, apply); err != nil {
		t.Fatal(err)
	}
	want := "Next.js does not read next.config.cjs, so its settings have no effect. morph init creates next.config.ts for Next.js to read. Move your settings from next.config.cjs to next.config.ts, then remove next.config.cjs."
	if !slices.Equal(r.Warnings, []string{want}) || !strings.Contains(read(t, root, "next.config.ts"), "goRoutes: true") {
		t.Fatal(r.Warnings)
	}
	// The second run still warns.
	write(t, root, "next.config.cts", "export default {};\n")
	r = setupReport{}
	if err := nextConfig(root, &r, apply); err != nil {
		t.Fatal(err)
	}
	want = "Next.js does not read next.config.cjs, so its settings have no effect. Next.js reads next.config.ts. Move your settings from next.config.cjs to next.config.ts, then remove next.config.cjs."
	if len(r.Warnings) != 2 || r.Warnings[0] != want || !strings.HasPrefix(r.Warnings[1], "Next.js does not read next.config.cts,") || r.Manual != nil {
		t.Fatal(r.Warnings, r.Manual)
	}
	// Next.js reads the config of a parent folder and ignores the files next to it and in the app.
	parent := t.TempDir()
	root = filepath.Join(parent, "web")
	write(t, parent, "next.config.mjs", "export default { experimental: { goRoutes: true } };\n")
	write(t, parent, "next.config.cjs", "module.exports = {};\n")
	write(t, root, "next.config.cjs", "module.exports = {};\n")
	r = setupReport{}
	if err := nextConfig(root, &r, apply); err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 2 || !strings.HasPrefix(r.Warnings[0], "Next.js does not read next.config.cjs, so its settings have no effect. Next.js reads ../next.config.mjs. Move your settings from next.config.cjs to ../next.config.mjs") || !strings.HasPrefix(r.Warnings[1], "Next.js does not read ../next.config.cjs,") || r.Manual != nil {
		t.Fatal(r.Warnings, r.Manual)
	}
}

// When next.config.mts sets a literal basePath and a parent config sets another, the scan warns
// that Next.js reads next.config.mts only when Node.js supports TypeScript. init adds no second
// warning about the same files.
// Next.js reads the parent config in place of next.config.mts when Node.js runs without TypeScript
// support. init changes next.config.mts and asks to enable goRoutes in the parent config by hand,
// unless the parent provably enables it, without changing the parent: other apps can share it.
func TestNextConfigFallbackGoRoutes(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "app")
	write(t, root, "package.json", "{}")
	const step = "Add experimental: { goRoutes: true } to the configuration in ../next.config.mjs. Next.js reads it in place of next.config.mts when Node.js runs without TypeScript support, for example on Node.js 20 or with --no-strip-types."
	for _, tc := range []struct {
		parent   string
		manual   []string
		warnings int
	}{
		{"export default {};\n", []string{step}, 0},
		{"export default { experimental: { goRoutes: false } };\n", []string{step}, 0},
		{"export default withX({});\n", []string{step}, 0},
		{"export default { experimental: { goRoutes: true } };\n", nil, 0},
		{"export default withX({ experimental: { goRoutes: true } });\n", nil, 1},
	} {
		write(t, parent, "next.config.mjs", tc.parent)
		write(t, root, "next.config.mts", "export default {};\n")
		var changed []string
		change := func(name string, apply func() error) error {
			changed = append(changed, name)
			return apply()
		}
		var r setupReport
		if err := nextConfig(root, &r, change); err != nil || !slices.Equal(changed, []string{"next.config.mts"}) {
			t.Fatal(tc.parent, err, changed)
		}
		if !slices.Equal(r.Manual, tc.manual) || len(r.Warnings) != tc.warnings {
			t.Fatalf("%q: %q %q", tc.parent, r.Manual, r.Warnings)
		}
		if tc.warnings > 0 && !strings.Contains(r.Warnings[0], "../next.config.mjs") {
			t.Fatal(r.Warnings)
		}
		if read(t, parent, "next.config.mjs") != tc.parent || !strings.Contains(read(t, root, "next.config.mts"), "goRoutes: true") {
			t.Fatal(read(t, parent, "next.config.mjs"), read(t, root, "next.config.mts"))
		}
	}
}

// The repro of the review: on Node.js 20, Next.js reads the parent next.config.mjs, so init must not
// report success after it changes only next.config.mts.
func TestInitFallbackGoRoutes(t *testing.T) {
	root := readyApp(t, app(t))
	os.Remove(filepath.Join(root, "next.config.mjs"))
	write(t, root, "next.config.mts", "export default {};\n")
	write(t, filepath.Dir(root), "next.config.mjs", "export default {};\n")
	stdout, _, code := cli(t, root, "init", "--no-agent-files")
	if code != 1 || !strings.Contains(stdout, "../next.config.mjs. Next.js reads it in place of next.config.mts when Node.js runs without TypeScript support") {
		t.Fatalf("%d %q", code, stdout)
	}
	if read(t, filepath.Dir(root), "next.config.mjs") != "export default {};\n" || !strings.Contains(read(t, root, "next.config.mts"), "goRoutes: true") {
		t.Fatal("init changed the wrong file")
	}
	write(t, filepath.Dir(root), "next.config.mjs", "export default { experimental: { goRoutes: true } };\n")
	if stdout, _, code := cli(t, root, "init", "--no-agent-files"); code != 0 || !strings.Contains(stdout, "Morph is already set up in") {
		t.Fatalf("%d %q", code, stdout)
	}
}

func TestUnknownInitSettingsFallback(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "app")
	write(t, parent, "next.config.mjs", "export default { basePath: \"/par\" };\n")
	write(t, root, "next.config.mts", "export default { basePath: \"/mts\" };\n")
	next := setup.FindNextConfig(root)
	if warnings := unknownInitSettings(next, next.Settings()); warnings != nil {
		t.Fatal(warnings)
	}
	write(t, root, "next.config.mts", "export default withX({ basePath: \"/mts\" });\n")
	next = setup.FindNextConfig(root)
	if warnings := unknownInitSettings(next, next.Settings()); len(warnings) != 1 || !strings.HasPrefix(warnings[0], "Morph cannot read basePath and trailingSlash in next.config.mts") {
		t.Fatal(warnings)
	}
}

func TestInitFallbackWarnsOnce(t *testing.T) {
	root := app(t)
	write(t, root, "go.mod", read(t, root, "go.mod")+"\ntool github.com/morphtools/morph/cmd/morph\n")
	write(t, root, "package.json", "{\"scripts\": {\"dev\": \"morph dev\", \"build\": \"morph check && next build\"}, \"dependencies\": {\"next\": \"16.5.1\", \"@morphtools/core\": \"0.1.0\"}}\n")
	write(t, filepath.Dir(root), "next.config.mjs", "export default { basePath: \"/par\", experimental: { goRoutes: true } };\n")
	write(t, root, "next.config.mts", "export default { basePath: \"/mts\", experimental: { goRoutes: true } };\n")
	r, err := setupApp(root, setupOptions{workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, w := range r.Warnings {
		if strings.Contains(w, "only when Node.js supports TypeScript") {
			n++
		}
	}
	if n != 1 {
		t.Fatal(r.Warnings)
	}
}

// generate and check give one warning when next.config.mts sets a literal basePath and the parent
// config that Next.js reads without TypeScript support sets another: the warning of the scan, with
// the real reason, and not a second one that says that Morph cannot read the file.
func TestGenerateFallbackWarnsOnce(t *testing.T) {
	root := app(t)
	write(t, filepath.Dir(root), "next.config.mjs", "export default { basePath: \"/a\" };\n")
	write(t, root, "next.config.mts", "export default { basePath: \"/b\" };\n")
	write(t, root, "morph.config.json", "{\"basePath\": \"/b\"}\n")
	for _, cmd := range []string{"generate", "check"} {
		r := invoke(t, root, cmd)
		if len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], "Next.js reads next.config.mts only when Node.js supports TypeScript, and ../next.config.mjs otherwise.") {
			t.Fatalf("%s: %q", cmd, r.Warnings)
		}
	}
	// A parent config that Morph cannot read does not set the values differently: both files can
	// set the same basePath. The warning says that Morph cannot read it, for every command.
	write(t, filepath.Dir(root), "next.config.mjs", "const withX = (c) => c;\nexport default withX({ basePath: \"/b\" });\n")
	write(t, root, "next.config.mts", "export default { experimental: { goRoutes: true }, basePath: \"/b\" };\n")
	for _, cmd := range []string{"generate", "check"} {
		r := invoke(t, root, cmd)
		if len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], "Next.js reads next.config.mts only when Node.js supports TypeScript, and ../next.config.mjs otherwise. Morph cannot read pageExtensions, basePath and trailingSlash in ../next.config.mjs, so it cannot tell which values the app has") || strings.Contains(r.Warnings[0], "differently") {
			t.Fatalf("%s: %q", cmd, r.Warnings)
		}
	}
	readyApp(t, root)
	if err := os.Remove(filepath.Join(root, "next.config.mjs")); err != nil {
		t.Fatal(err)
	}
	r, err := setupApp(root, setupOptions{workspace: root, noAgentFiles: true})
	if err != nil || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "Morph cannot read pageExtensions, basePath and trailingSlash in ../next.config.mjs") || strings.Contains(r.Warnings[0], "differently") {
		t.Fatal(err, r.Warnings)
	}
	// A file that Morph cannot read still gets the warning.
	write(t, filepath.Dir(root), "next.config.mjs", "export default { basePath: \"/a\" };\n")
	write(t, root, "next.config.mts", "export default withX({ basePath: \"/b\" });\n")
	if r := invoke(t, root, "generate"); len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], "Morph cannot read basePath in next.config.mts") {
		t.Fatalf("%q", r.Warnings)
	}
}

func TestSetupOldNext(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"scripts":{"dev":"next dev"},"dependencies":{"next":"^16.5.1"}}`)
	write(t, root, "next.config.mjs", "export default {};\n")
	write(t, root, "node_modules/next/package.json", `{"name":"next","version":"15.3.2"}`)
	var commands []string
	opts := setupOptions{workspace: root, version: "v1.2.3", run: func(dir, name string, args ...string) error {
		commands = append(commands, name)
		return nil
	}}
	// The installed version decides, also when package.json allows a newer one.
	for _, dryRun := range []bool{true, false} {
		opts.dryRun = dryRun
		r, err := setupApp(root, opts)
		if err == nil || !strings.Contains(err.Error(), "Next.js 15.3.2 is installed, but Morph needs Next.js 16.5.0 or later") {
			t.Fatalf("dry run %v: %v", dryRun, err)
		}
		if len(r.Changes) > 0 || len(commands) > 0 || read(t, root, "next.config.mjs") != "export default {};\n" {
			t.Fatalf("dry run %v: changed the app: %q %q", dryRun, r.Changes, commands)
		}
	}

	// Without an installed package, the lowest version that package.json allows decides.
	if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "package.json", `{"devDependencies":{"next":"^16.4.0"}}`)
	write(t, root, "pnpm-lock.yaml", "")
	if _, err := setupApp(root, opts); err == nil || !strings.Contains(err.Error(), `package.json allows next "^16.4.0"`) || !strings.Contains(err.Error(), "^16.5.0") || !strings.Contains(err.Error(), "pnpm install") {
		t.Fatal(err)
	}
	write(t, root, "package.json", `{"dependencies":{"next":"^16.5.1"}}`)
	if err := checkNext(root, mustPackage(t, root)); err != nil {
		t.Fatal(err)
	}
}

// A range that init cannot read stops init before any change, because the package manager could
// install any version, also one without Go routes.
func TestSetupUnreadableNext(t *testing.T) {
	for _, version := range []string{"*", "latest", "github:vercel/next.js", "https://registry.npmjs.org/next/-/next-16.5.1.tgz", "catalog:", ">=16 <17"} {
		root := t.TempDir()
		pkg := `{"scripts":{"dev":"next dev"},"dependencies":{"next":"` + version + `"}}`
		write(t, root, "package.json", pkg)
		write(t, root, "pnpm-lock.yaml", "")
		write(t, root, "next.config.mjs", "export default {};\n")
		var commands []string
		opts := setupOptions{workspace: root, version: "v1.2.3", run: func(dir, name string, args ...string) error {
			commands = append(commands, name)
			return nil
		}}
		for _, dryRun := range []bool{true, false} {
			opts.dryRun = dryRun
			r, err := setupApp(root, opts)
			want := fmt.Sprintf("Next.js is not installed, and morph init cannot tell which version package.json allows with next %q.", version)
			if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Run pnpm install to install the dependencies, then run morph init again") {
				t.Fatalf("%s: %v", version, err)
			}
			entries, _ := os.ReadDir(root)
			if len(r.Changes) > 0 || len(commands) > 0 || len(entries) != 3 || read(t, root, "package.json") != pkg {
				t.Fatalf("%s: changed the app: %q %q %d", version, r.Changes, commands, len(entries))
			}
		}
	}
}

func TestInstalledNext(t *testing.T) {
	root := t.TempDir()
	// The installed version decides, also when package.json has a range that init cannot read.
	write(t, root, "package.json", `{"dependencies":{"next":"*"}}`)
	for version, want := range map[string]string{
		"16.4.6":           "Next.js 16.4.6 is installed, but Morph needs Next.js 16.5.0 or later",
		"16.5.0-rc.6":      "Prereleases of 16.5.0, such as canary and rc versions, are older than 16.5.0.",
		"16.5.0-canary.30": "Prereleases of 16.5.0",
		"16.5.0":           "",
		"16.6.0-canary.20": "",
	} {
		write(t, root, "node_modules/next/package.json", `{"name":"next","version":"`+version+`"}`)
		err := checkNext(root, mustPackage(t, root))
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", version, err)
		}
		if version == "16.4.6" && strings.Contains(err.Error(), "Prereleases") {
			t.Errorf("%s: %v", version, err)
		}
	}
}

// A failing package manager leaves go.mod as it was, because it runs first.
func TestSetupPackageManagerFails(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1"}}`)
	write(t, root, "pnpm-lock.yaml", "")
	var commands []string
	opts := setupOptions{workspace: root, version: "v1.2.3", run: func(dir, name string, args ...string) error {
		commands = append(commands, strings.Join(append([]string{name}, args...), " "))
		return fmt.Errorf("%s: exit status 1", name)
	}}
	if _, err := setupApp(root, opts); err == nil || !slices.Equal(commands, []string{"pnpm add --save-exact @morphtools/core@1.2.3"}) {
		t.Fatalf("%v %q", err, commands)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); !os.IsNotExist(err) {
		t.Fatal("created go.mod", err)
	}
}

func TestSetupSubfolder(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1"}}`)
	write(t, root, "app/page.tsx", "")
	_, err := setupApp(filepath.Join(root, "app"), setupOptions{workspace: root})
	want := "package.json not found in " + filepath.Join(root, "app") + ". Run morph init from the root of the Next.js app, the folder with package.json. The Next.js app is in " + root + ": run morph init there"
	if err == nil || err.Error() != want {
		t.Fatalf("%v\nwant %s", err, want)
	}
	if _, err := setupApp(t.TempDir(), setupOptions{}); err == nil || strings.Contains(err.Error(), "The Next.js app is in") {
		t.Fatal(err)
	}
}

func TestSetupStaleClient(t *testing.T) {
	for _, existingConfig := range []bool{false, true} {
		root := readyApp(t, app(t))
		write(t, root, "src/app/api/posts/list.go", listPosts)
		if existingConfig {
			write(t, root, configFile, `{"basePath":"/docs"}`)
		}
		invoke(t, root, "generate")
		const client = "src/morph/operations.ts"
		before := read(t, root, client)
		write(t, root, "next.config.mjs", `export default { basePath: "/docs", trailingSlash: true, experimental: { goRoutes: true } };`)
		for _, dryRun := range []bool{true, false} {
			r, err := setupApp(root, setupOptions{workspace: root, dryRun: dryRun})
			if err != nil || len(r.Manual)+len(r.Warnings)+len(r.Diagnostics) > 0 || !slices.Contains(r.Changes, client) {
				t.Fatal(err, r)
			}
			if dryRun && read(t, root, client) != before {
				t.Fatal("dry run changed the client")
			}
		}
		if !strings.Contains(read(t, root, client), `"path":"/docs/api/posts/"`) {
			t.Fatal("init did not use the updated config")
		}
		invoke(t, root, "check")
	}
}

func TestSetupBasePath(t *testing.T) {
	root := app(t)
	write(t, root, "go.mod", read(t, root, "go.mod")+"\ntool github.com/morphtools/morph/cmd/morph\n")
	write(t, root, "package.json", `{"scripts":{"dev":"morph dev","build":"morph check && next build"},"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0"}}`)

	// A new morph.config.json gets the base path of next.config.
	write(t, root, "next.config.mjs", "export default {\n  basePath: \"/docs\",\n  experimental: { goRoutes: true },\n};\n")
	r, err := setupApp(root, setupOptions{workspace: root})
	if err != nil || len(r.Manual) > 0 {
		t.Fatal(err, r.Manual)
	}
	if got := read(t, root, "morph.config.json"); got != "{\n  \"basePath\": \"/docs\",\n  \"adapters\": []\n}\n" {
		t.Fatalf("%q", got)
	}

	// An existing morph.config.json does not change, and init asks to set the base path by hand.
	write(t, root, "morph.config.json", `{"basePath":"/old"}`)
	r, err = setupApp(root, setupOptions{workspace: root})
	if err != nil || len(r.Manual) != 1 || r.Manual[0] != `Set "basePath": "/docs" in morph.config.json, because next.config.mjs sets basePath: "/docs".` {
		t.Fatal(err, r.Manual)
	}
	if read(t, root, "morph.config.json") != `{"basePath":"/old"}` {
		t.Fatal("changed morph.config.json")
	}

	// A base path that init cannot read gives an empty one and a warning, on every run, as in
	// morph check.
	if err := os.Remove(filepath.Join(root, "morph.config.json")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "next.config.mjs", "export default {\n  basePath: process.env.BASE_PATH,\n  experimental: { goRoutes: true },\n};\n")
	const unreadable = `Morph cannot read basePath in next.config.mjs, so init does not copy it to morph.config.json. If Next.js uses a basePath, set the same "basePath" in morph.config.json by hand and run morph generate. Morph reads a setting only as a literal in a plain object literal that the file exports, directly or through a const that the file uses nowhere else, with no spread, plugin call, condition, template substitution or other change of the object. The only other top-level statements can be imports and const, type and interface declarations. Code outside strings, template literals, regular expressions and comments must be ASCII, with no backslash, and U+2028 and U+2029 can appear only in strings and template literals. A slash right after }, !, of, await or yield makes the file unreadable, because it can be a division or start a regular expression.`
	for range 2 {
		r, err = setupApp(root, setupOptions{workspace: root})
		if err != nil || len(r.Manual) != 0 || !slices.Equal(r.Warnings, []string{unreadable}) {
			t.Fatal(err, r.Manual, r.Warnings)
		}
		if !strings.Contains(read(t, root, "morph.config.json"), `"basePath": ""`) {
			t.Fatal(read(t, root, "morph.config.json"))
		}
	}

	// A base path in morph.config.json only is a step by hand when next.config is a plain object
	// without basePath, and a warning on every run when next.config can get its basePath from a
	// shared config or a plugin, where init cannot see it.
	write(t, root, "next.config.mjs", "export default {\n  experimental: { goRoutes: true },\n};\n")
	write(t, root, "morph.config.json", `{"basePath":"/docs"}`)
	r, err = setupApp(root, setupOptions{workspace: root})
	if err != nil || !slices.Equal(r.Manual, []string{`Remove "basePath" from morph.config.json, because next.config.mjs sets no basePath.`}) || len(r.Warnings) != 0 {
		t.Fatal(err, r.Manual, r.Warnings)
	}
	const hidden = `Morph cannot read basePath and trailingSlash in next.config.mjs, so init does not copy them to morph.config.json. If Next.js uses a basePath or trailingSlash: true, set the same "basePath" and "trailingSlash" in morph.config.json by hand and run morph generate. Morph reads a setting only as a literal in a plain object literal that the file exports, directly or through a const that the file uses nowhere else, with no spread, plugin call, condition, template substitution or other change of the object. The only other top-level statements can be imports and const, type and interface declarations. Code outside strings, template literals, regular expressions and comments must be ASCII, with no backslash, and U+2028 and U+2029 can appear only in strings and template literals. A slash right after }, !, of, await or yield makes the file unreadable, because it can be a division or start a regular expression.`
	write(t, root, "next.config.mjs", "import base from \"./base.mjs\";\nexport default {\n  ...base,\n  experimental: { goRoutes: true },\n};\n")
	for range 2 {
		r, err = setupApp(root, setupOptions{workspace: root})
		if err != nil || len(r.Manual) != 0 || !slices.Equal(r.Warnings, []string{hidden}) {
			t.Fatal(err, r.Manual, r.Warnings)
		}
	}
	// A conditional spread does not give its values to a new morph.config.json: Next.js uses them only
	// when the condition holds.
	if err := os.Remove(filepath.Join(root, "morph.config.json")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "next.config.mjs", "export default {\n  ...(process.env.USE_DOCS === \"true\" ? { basePath: \"/docs\", trailingSlash: true } : {}),\n  experimental: { goRoutes: true },\n};\n")
	r, err = setupApp(root, setupOptions{workspace: root})
	if err != nil || len(r.Manual) != 0 || !slices.Equal(r.Warnings, []string{hidden}) {
		t.Fatal(err, r.Manual, r.Warnings)
	}
	if got := read(t, root, "morph.config.json"); !strings.Contains(got, `"basePath": ""`) || strings.Contains(got, "trailingSlash") {
		t.Fatal(got)
	}

	// A base path that Next.js accepts but morph.config.json does not is not copied, and init does not
	// ask to copy it by hand, which would make morph.config.json invalid.
	const unsupported = `next.config.mjs sets basePath: "/v1.0", which Morph does not support. Morph supports only basePath segments with letters, digits, "_" and "-", such as "/docs". The generated client calls the wrong URLs and they fail with 404.`
	write(t, root, "next.config.mjs", "export default {\n  basePath: \"/v1.0\",\n  experimental: { goRoutes: true },\n};\n")
	for _, existing := range []bool{false, true} {
		if !existing {
			if err := os.Remove(filepath.Join(root, "morph.config.json")); err != nil {
				t.Fatal(err)
			}
		}
		r, err = setupApp(root, setupOptions{workspace: root})
		if err != nil || len(r.Manual) != 1 || r.Manual[0] != unsupported {
			t.Fatal(existing, err, r.Manual)
		}
		if _, err := loadConfig(root); err != nil || !strings.Contains(read(t, root, "morph.config.json"), `"basePath": ""`) {
			t.Fatal(existing, err, read(t, root, "morph.config.json"))
		}
	}
}

func mustPackage(t *testing.T, root string) packageJSON {
	t.Helper()
	pkg, err := readPackage(root)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestSetupAgentFiles(t *testing.T) {
	ready := func(t *testing.T) string {
		root := app(t)
		write(t, root, "go.mod", read(t, root, "go.mod")+"\ntool github.com/morphtools/morph/cmd/morph\n")
		write(t, root, "package.json", `{"scripts":{"dev":"morph dev","build":"morph check && next build"},"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0"}}`)
		write(t, root, "next.config.mjs", "export default {\n  experimental: { goRoutes: true },\n};\n")
		write(t, root, "morph.config.json", `{"basePath":""}`)
		if _, err := setupApp(root, setupOptions{workspace: root, noAgentFiles: true}); err != nil {
			t.Fatal(err)
		}
		return root
	}
	run := func(t *testing.T, root string, opts setupOptions) setupReport {
		t.Helper()
		opts.workspace = root
		r, err := setupApp(root, opts)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	block := agents.Block(layout.Detect(t.TempDir()), "")
	const next = "<!-- BEGIN:nextjs-agent-rules -->\nNext.js rules\n<!-- END:nextjs-agent-rules -->\n"

	t.Run("keeps the text of the user", func(t *testing.T) {
		root := ready(t)
		write(t, root, "AGENTS.md", "# My rules\n\n"+next)
		write(t, root, "CLAUDE.md", "# Claude rules\n")
		r := run(t, root, setupOptions{})
		if !slices.Equal(r.Changes, []string{"AGENTS.md", "CLAUDE.md"}) || len(r.Manual) > 0 {
			t.Fatal(r.Changes, r.Manual)
		}
		if got := read(t, root, "AGENTS.md"); got != "# My rules\n\n"+next+"\n"+block+"\n" {
			t.Fatalf("%q", got)
		}
		if got := read(t, root, "CLAUDE.md"); got != "# Claude rules\n\n@AGENTS.md\n" {
			t.Fatalf("%q", got)
		}
		if r := run(t, root, setupOptions{}); len(r.Changes) > 0 {
			t.Fatal("second run", r.Changes)
		}
		// An old section is replaced in place.
		write(t, root, "AGENTS.md", "# My rules\n\n"+agents.Begin+"\nold\n"+agents.End+"\n\n# More\n")
		if r := run(t, root, setupOptions{}); !slices.Equal(r.Changes, []string{"AGENTS.md"}) {
			t.Fatal(r.Changes)
		}
		if got := read(t, root, "AGENTS.md"); got != "# My rules\n\n"+block+"\n\n# More\n" {
			t.Fatalf("%q", got)
		}
	})

	t.Run("uses the package manager of the lockfile", func(t *testing.T) {
		root := ready(t)
		write(t, root, "pnpm-lock.yaml", "lockfileVersion: '9.0'\n")
		// The command that started morph does not change the section, so init and dev agree.
		t.Setenv("npm_config_user_agent", "npm/10.0.0 node/v22.0.0")
		run(t, root, setupOptions{})
		pnpm := agents.Block(layout.Detect(root), "pnpm")
		if got := read(t, root, "AGENTS.md"); got != pnpm+"\n" {
			t.Fatalf("%q", got)
		}
		for _, sub := range []string{"routes --json", "generate --json", "generate"} {
			if !strings.Contains(pnpm, "`"+morphCommand(root, sub)+"`") {
				t.Errorf("the section does not use %s", morphCommand(root, sub))
			}
		}
		if strings.Contains(pnpm, "npx") || !strings.Contains(pnpm, "`pnpm exec tsc --noEmit`") || !strings.Contains(pnpm, "`pnpm exec next typegen`") {
			t.Fatal(pnpm)
		}
		// morph dev refreshes the section with the same manager, so it does not change.
		t.Setenv("npm_config_user_agent", "yarn/4.0.0 npm/? node/v22.0.0")
		if changed, err := agents.Refresh(root, layout.Detect(root), agentManager(root)); err != nil || len(changed) > 0 {
			t.Fatal(changed, err)
		}
		if r := run(t, root, setupOptions{}); len(r.Changes) > 0 {
			t.Fatal("second run", r.Changes)
		}
		// Without a lockfile the section uses npx, whatever started morph.
		root = ready(t)
		t.Setenv("npm_config_user_agent", "pnpm/9.0.0 npm/? node/v22.0.0")
		run(t, root, setupOptions{})
		if got := read(t, root, "AGENTS.md"); got != block+"\n" {
			t.Fatalf("%q", got)
		}
	})

	t.Run("creates CLAUDE.md only for Claude Code", func(t *testing.T) {
		root := ready(t)
		if r := run(t, root, setupOptions{}); !slices.Equal(r.Changes, []string{"AGENTS.md"}) {
			t.Fatal(r.Changes)
		}
		if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); !os.IsNotExist(err) {
			t.Fatal("created CLAUDE.md")
		}
		write(t, root, ".claude/settings.json", "{}")
		if r := run(t, root, setupOptions{}); !slices.Equal(r.Changes, []string{"CLAUDE.md"}) || read(t, root, "CLAUDE.md") != "@AGENTS.md\n" {
			t.Fatal(r.Changes)
		}
		root = ready(t)
		t.Setenv("CLAUDECODE", "1")
		if r := run(t, root, setupOptions{}); !slices.Equal(r.Changes, []string{"AGENTS.md", "CLAUDE.md"}) {
			t.Fatal(r.Changes)
		}
	})

	t.Run("dry run and opt out change nothing", func(t *testing.T) {
		root := ready(t)
		write(t, root, "CLAUDE.md", "# Claude rules\n")
		if r := run(t, root, setupOptions{dryRun: true}); !slices.Equal(r.Changes, []string{"AGENTS.md", "CLAUDE.md"}) {
			t.Fatal(r.Changes)
		}
		if r := run(t, root, setupOptions{noAgentFiles: true}); len(r.Changes) > 0 {
			t.Fatal(r.Changes)
		}
		write(t, root, "morph.config.json", `{"basePath":"","agentFiles":false}`)
		if r := run(t, root, setupOptions{}); len(r.Changes) > 0 {
			t.Fatal("agentFiles false", r.Changes)
		}
		if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); !os.IsNotExist(err) || read(t, root, "CLAUDE.md") != "# Claude rules\n" {
			t.Fatal("changed the agent files")
		}
	})

	t.Run("imports a protected Morph section", func(t *testing.T) {
		for _, hardLink := range []bool{false, true} {
			root := ready(t)
			const stale = agents.Begin + "\nold\n" + agents.End + "\n"
			write(t, root, "AGENTS.md", stale)
			write(t, root, "CLAUDE.md", "")
			path := filepath.Join(root, "AGENTS.md")
			if hardLink {
				if err := os.Link(path, filepath.Join(root, "RULES.md")); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Chmod(path, 0444); err != nil {
				t.Fatal(err)
			}
			r := run(t, root, setupOptions{})
			if len(r.Manual) != 1 || !slices.Equal(r.Changes, []string{"CLAUDE.md"}) || read(t, root, "AGENTS.md") != stale || read(t, root, "CLAUDE.md") != "@AGENTS.md\n" {
				t.Errorf("hard link %v: %+v", hardLink, r)
			}
		}
	})

	t.Run("broken markers and links", func(t *testing.T) {
		root := ready(t)
		broken := "# Mine\n" + agents.Begin + "\n"
		write(t, root, "AGENTS.md", broken)
		write(t, root, "CLAUDE.md", "")
		if r := run(t, root, setupOptions{}); len(r.Changes) > 0 || len(r.Manual) != 1 || !strings.Contains(r.Manual[0], "broken Morph section") {
			t.Fatal(r.Changes, r.Manual)
		}
		if read(t, root, "AGENTS.md") != broken {
			t.Fatal("changed a broken AGENTS.md")
		}

		// Markers inside a sentence, a hard link, a read-only file and UTF-16 are not changed.
		for name, data := range map[string]string{
			"sentence": "Morph owns `" + agents.Begin + "` to `" + agents.End + "`.\n",
			"UTF-16":   "\xFF\xFE#\x00\n\x00",
		} {
			write(t, root, "AGENTS.md", data)
			if r := run(t, root, setupOptions{}); len(r.Changes) > 0 || len(r.Manual) != 1 || read(t, root, "AGENTS.md") != data {
				t.Fatal(name, r.Changes, r.Manual)
			}
		}
		write(t, root, "AGENTS.md", "# Mine\n")
		if err := os.Link(filepath.Join(root, "AGENTS.md"), filepath.Join(root, "RULES.md")); err != nil {
			t.Fatal(err)
		}
		if r := run(t, root, setupOptions{}); len(r.Changes) > 0 || len(r.Manual) != 1 || !strings.Contains(r.Manual[0], "hard link") {
			t.Fatal(r.Changes, r.Manual)
		}
		os.Remove(filepath.Join(root, "RULES.md"))
		os.Chmod(filepath.Join(root, "AGENTS.md"), 0444)
		if r := run(t, root, setupOptions{}); len(r.Changes) > 0 || len(r.Manual) != 1 || !strings.Contains(r.Manual[0], "read-only") {
			t.Fatal(r.Changes, r.Manual)
		}
		if read(t, root, "AGENTS.md") != "# Mine\n" {
			t.Fatal("changed AGENTS.md")
		}

		// CLAUDE.md links to an AGENTS.md that init creates: the dry run and the run agree.
		root = ready(t)
		if err := os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md")); err != nil {
			t.Fatal(err)
		}
		for _, dryRun := range []bool{true, false} {
			if r := run(t, root, setupOptions{dryRun: dryRun}); !slices.Equal(r.Changes, []string{"AGENTS.md"}) || len(r.Manual) > 0 {
				t.Fatal(dryRun, r.Changes, r.Manual)
			}
		}

		// AGENTS.md links to CLAUDE.md in the same folder: the section goes to CLAUDE.md, with no import.
		root = ready(t)
		write(t, root, "CLAUDE.md", "# Shared\n")
		if err := os.Symlink("CLAUDE.md", filepath.Join(root, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		if r := run(t, root, setupOptions{}); !slices.Equal(r.Changes, []string{"CLAUDE.md"}) || len(r.Manual) > 0 {
			t.Fatal(r.Changes, r.Manual)
		}
		if got := read(t, root, "CLAUDE.md"); got != "# Shared\n\n"+block+"\n" {
			t.Fatalf("%q", got)
		}

		// A link to another folder is not changed.
		root = ready(t)
		outside := filepath.Join(t.TempDir(), "AGENTS.md")
		write(t, filepath.Dir(outside), "AGENTS.md", "# Elsewhere\n")
		if err := os.Symlink(outside, filepath.Join(root, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		if r := run(t, root, setupOptions{}); len(r.Changes) > 0 || len(r.Manual) != 1 || !strings.Contains(r.Manual[0], "symbolic link") {
			t.Fatal(r.Changes, r.Manual)
		}
		if read(t, filepath.Dir(outside), "AGENTS.md") != "# Elsewhere\n" {
			t.Fatal("changed the linked file")
		}
	})
}
