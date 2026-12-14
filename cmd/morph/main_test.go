package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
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
	if read(t, root, "src/app/api/hello/route.go") != "package route\n" {
		t.Fatal("unmanaged file changed")
	}
}

func TestWatchImportedEnum(t *testing.T) {
	root := app(t)
	const model = "models/state.go"
	const source = "package models\n// morph:enum\ntype State string\nconst Draft State = \"draft\"\n"
	write(t, root, model, source)
	write(t, root, "src/app/api/state/list.go", "package route\nimport (\"net/http\"; \"example.com/fixture/models\")\n// morph:GET\nfunc list(*http.Request)(models.State,error){return models.Draft,nil}\n")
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
				r.fail("test", err)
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
	write(t, root, "morph.json", `{"basePath":"/docs"}`)
	invoke(t, root, "add", "GET", "/books")
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), `"path":"/docs/api/books"`) {
		t.Fatal("missing base path")
	}
	if got := invoke(t, root, "routes").Operations[0].Path; got != "/docs/api/books" {
		t.Fatal(got)
	}
	write(t, root, "morph.json", `{"basePath":"//external"}`)
	if _, err := loadConfig(root); err == nil {
		t.Fatal("invalid base path accepted")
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
	if err := initApp(root, root); err != nil {
		t.Fatal(err)
	}
	if cfg, err := loadConfig(root); err != nil || cfg.BasePath != "" {
		t.Fatal(cfg, err)
	}
	before, err := snapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	const custom = `{"basePath":"/docs"}`
	write(t, root, "morph.json", custom)
	after, err := snapshot(root)
	if err != nil || slices.Equal(before, after) {
		t.Fatal("watcher missed morph.json", err)
	}
	if err := initApp(root, root); err != nil || read(t, root, "morph.json") != custom {
		t.Fatal("init did not preserve morph.json", err)
	}
	for _, data := range []string{`{`, `null`, `{"basePath":null}`, `{"basePath":1}`, `{"basePath":"/docs/"}`, `{"basepath":"/docs"}`} {
		write(t, root, "morph.json", data)
		if _, err := loadConfig(root); err == nil || !strings.Contains(err.Error(), "morph.json") {
			t.Errorf("expected morph.json diagnostic for %s, got %v", data, err)
		}
	}
	write(t, root, "morph.json", "{}")
	write(t, root, "package.json", `{"morph":{"basePath":"/docs"}}`)
	if _, err := loadConfig(root); err == nil || !strings.Contains(err.Error(), "move") {
		t.Fatal("missing migration diagnostic", err)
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
		write(t, root, "morph.json", tc.config)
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
		write(t, root, "morph.json", `{"adapters":`+value+`}`)
		if _, err := loadConfig(root); err == nil || !strings.Contains(err.Error(), "adapter") {
			t.Errorf("expected adapter diagnostic for %s, got %v", value, err)
		}
	}
	write(t, root, "package.json", `{"dependencies":{"swr":"2"}}`)
	write(t, root, "morph.json", `{"adapters":["swr"]}`)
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
