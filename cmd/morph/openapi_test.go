package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morphtools/morph/internal/contract"
)

const publicDocument = "public/openapi.json"

const catchAllSource = "app/api/docs/[...slug]/bySlug.go"
const catchAll = "package route\nimport \"net/http\"\ntype Input struct { Slug []string `path:\"slug\"` }\n// morph:GET\nfunc bySlug(*http.Request, Input)(bool,error){return true,nil}\n"

// openAPIFile has the parts of the document that the CLI chooses. TestOpenAPI in internal/generate
// covers the other parts.
type openAPIFile struct {
	Info    struct{ Title, Version string }
	Servers []struct{ URL string }
	Paths   map[string]any
}

func readDocument(t *testing.T, root, name string) openAPIFile {
	t.Helper()
	var d openAPIFile
	if err := json.Unmarshal([]byte(read(t, root, name)), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func remove(t *testing.T, root, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
}

func TestOpenAPICommand(t *testing.T) {
	root := app(t)
	invoke(t, root, "add", "GET", "/posts")
	invoke(t, root, "generate")
	if exists(root, defaultDocument) {
		t.Fatal("a command without the key wrote the document")
	}
	if r := invoke(t, root, "openapi"); !slices.Equal(r.Changes, []string{defaultDocument}) || len(r.Removed) != 0 {
		t.Fatal(r)
	}
	d := readDocument(t, root, defaultDocument)
	if d.Info.Title != "API" || d.Info.Version != "0.0.0" || len(d.Servers) != 1 || d.Servers[0].URL != "/" || !slices.Equal(slices.Collect(maps.Keys(d.Paths)), []string{"/api/posts"}) {
		t.Fatal(d)
	}
	if r := invoke(t, root, "openapi"); len(r.Changes) != 0 {
		t.Fatal(r)
	}

	// Without the key, the other commands ignore an old document.
	before := read(t, root, defaultDocument)
	if r := invoke(t, root, "add", "GET", "/users"); slices.Contains(r.Changes, defaultDocument) {
		t.Fatal(r)
	}
	invoke(t, root, "generate")
	invoke(t, root, "check")
	if read(t, root, defaultDocument) != before {
		t.Fatal("a command without the key changed the document")
	}

	write(t, root, "package.json", `{"name":"shop","version":"1.2.0"}`)
	remove(t, root, "src/morph")
	invoke(t, root, "openapi")
	if d := readDocument(t, root, defaultDocument); d.Info.Title != "shop" || d.Info.Version != "1.2.0" || len(d.Paths) != 2 {
		t.Fatal(d)
	}
	if exists(root, "src/morph") {
		t.Fatal("openapi wrote the client")
	}
}

// A Go file that generate renames an identifier in stays as it is.
func TestOpenAPICommandKeepsSources(t *testing.T) {
	root := rootApp(t)
	const source = "app/api/posts/all.go"
	write(t, root, source, listPosts)
	if r := invoke(t, root, "openapi"); !slices.Equal(r.Changes, []string{defaultDocument}) || read(t, root, source) != listPosts {
		t.Fatal(r, read(t, root, source))
	}
	before := read(t, root, defaultDocument)
	invoke(t, root, "generate")
	if read(t, root, source) == listPosts {
		t.Fatal("generate did not rename the function, so this test checks nothing")
	}
	if invoke(t, root, "openapi"); read(t, root, defaultDocument) != before {
		t.Fatal("the document changed with the rename")
	}
}

// A version that is not a string fails no command, because only the document uses it.
func TestOpenAPIPackageVersion(t *testing.T) {
	root := app(t)
	for _, version := range []string{"2", "null", "{}", "1e999"} {
		write(t, root, "package.json", `{"name":"shop","version":`+version+`}`)
		invoke(t, root, "generate")
		invoke(t, root, "openapi")
		if d := readDocument(t, root, defaultDocument); d.Info.Title != "shop" || d.Info.Version != "0.0.0" {
			t.Fatal(version, d)
		}
	}
}

func TestOpenAPIConfig(t *testing.T) {
	root := app(t)
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	add := []string{"add", "GET", "/posts/[id]"}
	if r := invoke(t, root, append(add, "--dry-run")...); !slices.Contains(r.Changes, publicDocument) || exists(root, "public") {
		t.Fatal(r)
	}
	if r := invoke(t, root, add...); !slices.Contains(r.Changes, publicDocument) || readDocument(t, root, publicDocument).Paths["/api/posts/{id}"] == nil {
		t.Fatal(r)
	}
	invoke(t, root, "check")

	const source = "src/app/api/posts/[id]/byId.go"
	write(t, root, source, strings.Replace(read(t, root, source), "// morph:GET", "// Returns one post.\n//\n// morph:GET", 1))
	before := read(t, root, publicDocument)
	// The comment is also in the client.
	const client = "src/morph/operations.ts"
	var stale report
	if err := run(root, []string{"check"}, nil, &stale); err != nil || len(stale.Diagnostics) != 2 || stale.Diagnostics[0].Source != client || stale.Diagnostics[1].Source != publicDocument || stale.Diagnostics[1].Code != "MORPH301" || read(t, root, publicDocument) != before {
		t.Fatal(err, stale)
	}
	if r := invoke(t, root, "generate"); !slices.Equal(r.Changes, []string{client, publicDocument}) || !strings.Contains(read(t, root, publicDocument), `"summary": "Returns one post."`) {
		t.Fatal(r)
	}
	invoke(t, root, "check")

	// The command uses the configured path.
	remove(t, root, publicDocument)
	if r := invoke(t, root, "openapi"); !slices.Equal(r.Changes, []string{publicDocument}) || !exists(root, publicDocument) || exists(root, defaultDocument) {
		t.Fatal(r)
	}

	remove(t, root, source)
	if invoke(t, root, "generate"); !strings.Contains(read(t, root, publicDocument), `"paths": {}`) || exists(root, client) {
		t.Fatal(read(t, root, publicDocument))
	}
	invoke(t, root, "check")

	write(t, root, configFile, `{}`)
	if r := invoke(t, root, "generate"); len(r.Changes)+len(r.Removed) != 0 || !exists(root, publicDocument) {
		t.Fatal(r)
	}
}

// The document can be next to a handwritten route that serves it, also in the API folder.
func TestOpenAPIRouteFolder(t *testing.T) {
	for _, dir := range []string{"src/app/openapi.json/", "src/app/api/openapi.json/"} {
		root := app(t)
		const handler = "import document from \"./document.json\";\nexport const GET = () => Response.json(document);\n"
		write(t, root, dir+"route.ts", handler)
		write(t, root, configFile, `{"openapi":"`+dir+`document.json"}`)
		write(t, root, "src/app/api/posts/list.go", listPosts)
		if r := invoke(t, root, "generate"); !slices.Contains(r.Changes, dir+"document.json") || len(r.Warnings) != 0 {
			t.Fatal(r)
		}
		invoke(t, root, "check")
		// The routes that generate removes do not take the document with them.
		remove(t, root, "src/app/api/posts/list.go")
		invoke(t, root, "generate")
		invoke(t, root, "check")
		if read(t, root, dir+"route.ts") != handler {
			t.Fatal("generate changed the handwritten route")
		}
	}
}

func TestOpenAPIURLs(t *testing.T) {
	// The start of /api-v2 looks like a route URL without its base path.
	for _, base := range []string{"/blog", "/api-v2"} {
		root := app(t)
		write(t, root, configFile, `{"openapi":"public/openapi.json","basePath":"`+base+`","trailingSlash":true}`)
		write(t, root, "next.config.mjs", `export default { basePath: "`+base+`", trailingSlash: true };`)
		invoke(t, root, "add", "GET", "/posts/[id]")
		r := invoke(t, root, "add", "GET", "/docs/[...slug]")
		d := readDocument(t, root, publicDocument)
		if len(d.Servers) != 1 || d.Servers[0].URL != base || !slices.Equal(slices.Collect(maps.Keys(d.Paths)), []string{"/api/posts/{id}/"}) {
			t.Fatal(d)
		}
		if len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], "GET "+base+"/api/docs/[...slug]/ (docs.bySlug) is not in the OpenAPI document") {
			t.Fatalf("%q", r.Warnings)
		}
	}
}

// foreignDocument is the diagnostic of a document that Morph does not replace. next ends its fix.
func foreignDocument(next string) contract.Diagnostic {
	return contract.Diagnostic{
		Location: contract.Location{Source: publicDocument, Line: 1, Column: 1},
		Code:     "MORPH303",
		Message:  "Morph did not write this file, or it was edited after Morph wrote it.",
		Fix:      `Move or delete the file, or set another path in "openapi" in morph.config.json. Then run ` + next + ".",
	}
}

const sameCommand = "the same command again"

func TestOpenAPIForeignFile(t *testing.T) {
	root := app(t)
	const foreign = "{\"openapi\":\"3.1.0\"}\n"
	const source = "src/app/api/posts/list.go"
	write(t, root, source, listPosts)
	invoke(t, root, "generate")
	client := read(t, root, "src/morph/operations.ts")
	changed := strings.Replace(listPosts, "bool", "string", 1)
	changed = strings.Replace(changed, "true", `"a"`, 1)
	write(t, root, source, changed)
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, publicDocument, foreign)
	for _, args := range [][]string{{"add", "GET", "/users"}, {"generate"}, {"check"}, {"openapi"}} {
		var r report
		if err := run(root, args, nil, &r); err != nil {
			t.Fatal(args, err)
		}
		next := map[string]string{"add": sameCommand, "generate": "morph generate", "check": "morph generate", "openapi": "morph openapi"}
		want := foreignDocument(next[args[0]])
		if !slices.Equal(r.Diagnostics, []contract.Diagnostic{want}) || len(r.Changes)+len(r.Removed) != 0 {
			t.Fatalf("%v: %+v", args, r)
		}
		if exists(root, "src/app/api/users") || read(t, root, source) != changed || read(t, root, "src/morph/operations.ts") != client || read(t, root, publicDocument) != foreign {
			t.Fatal(args, "wrote a file")
		}
	}
}

// morph generate does not finish the work of these commands, but the same command does.
func TestOpenAPIForeignFileRetry(t *testing.T) {
	const foreign = "{}\n"
	const swr = `"@morphtools/swr":"0.1.0"`
	packages := func(more string) string {
		return `{"scripts":{"dev":"morph dev","build":"morph check && next build"},"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0","swr":"2.3.0"` + more + `}}`
	}
	setUp := func(t *testing.T, adapters, more string) string {
		root := readyApp(t, app(t))
		write(t, root, "package.json", packages(more))
		write(t, root, "package-lock.json", "{}")
		write(t, root, "src/app/api/posts/list.go", listPosts)
		write(t, root, configFile, `{"openapi":"public/openapi.json","adapters":[`+adapters+`]}`)
		invoke(t, root, "generate")
		write(t, root, publicDocument, foreign)
		return root
	}
	// retry runs the command with the foreign document, and again without it.
	retry := func(t *testing.T, root string, command func() ([]contract.Diagnostic, error)) {
		t.Helper()
		if ds, err := command(); err != nil || !slices.Equal(ds, []contract.Diagnostic{foreignDocument(sameCommand)}) || read(t, root, publicDocument) != foreign {
			t.Fatal(err, ds)
		}
		remove(t, root, publicDocument)
		if ds, err := command(); err != nil || len(ds) != 0 || readDocument(t, root, publicDocument).Paths["/api/posts"] == nil {
			t.Fatal(err, ds)
		}
		invoke(t, root, "check")
	}

	t.Run("add", func(t *testing.T) {
		root := setUp(t, "", "")
		retry(t, root, func() ([]contract.Diagnostic, error) {
			var r report
			err := run(root, []string{"add", "GET", "/users"}, nil, &r)
			if created := exists(root, "src/app/api/users/list.go"); created != (len(r.Diagnostics) == 0) {
				t.Fatal("created the Go file:", created)
			}
			return r.Diagnostics, err
		})
		if readDocument(t, root, publicDocument).Paths["/api/users"] == nil {
			t.Fatal("the document does not have the route")
		}
	})
	t.Run("init", func(t *testing.T) {
		root := setUp(t, "", "")
		remove(t, root, "src/morph")
		retry(t, root, func() ([]contract.Diagnostic, error) {
			r, err := setupApp(root, setupOptions{workspace: root, noAgentFiles: true})
			return r.Diagnostics, err
		})
	})
	t.Run("adapter add", func(t *testing.T) {
		root := setUp(t, "", ","+swr)
		retry(t, root, func() ([]contract.Diagnostic, error) {
			r, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}}, func(_, name string, args ...string) error {
				t.Fatalf("unexpected command: %s %v", name, args)
				return nil
			})
			return r.Diagnostics, err
		})
		if !exists(root, "src/morph/swr.ts") {
			t.Fatal("no adapter file")
		}
	})
	t.Run("adapter remove", func(t *testing.T) {
		root := setUp(t, `"swr"`, ","+swr)
		retry(t, root, func() ([]contract.Diagnostic, error) {
			r, _, err := runAdapter(root, adapterArgs{sub: "remove", names: []string{"swr"}}, func(string, string, ...string) error {
				write(t, root, "package.json", packages(""))
				return nil
			})
			return r.Diagnostics, err
		})
		if exists(root, "src/morph/swr.ts") || strings.Contains(read(t, root, "package.json"), swr) {
			t.Fatal("the adapter is still there")
		}
	})
}

func TestOpenAPIConfigErrors(t *testing.T) {
	root := app(t)
	const want = "morph.config.json: openapi must be the path of a .json file in the app, such as public/openapi.json"
	for _, value := range []string{`true`, `null`, `""`, `"/tmp/a.json"`, `"../a.json"`, `"a/../b.json"`, `"public\\a.json"`, `"public/openapi.yaml"`, `".json"`, `"public/.json"`} {
		write(t, root, configFile, `{"openapi":`+value+`}`)
		if _, err := loadConfig(root); err == nil || err.Error() != want {
			t.Errorf("%s: %v", value, err)
		}
	}
}

// A document in a root app or pages folder would create that folder, and the layout of the app would
// change: Next.js then serves no route in src/app.
func TestOpenAPIConfigLayout(t *testing.T) {
	for value, folder := range map[string]string{"app/openapi.json/document.json": "app", "pages/openapi.json": "pages", "App/openapi.json": "App"} {
		root := app(t)
		write(t, root, "src/app/api/posts/list.go", listPosts)
		write(t, root, configFile, `{"openapi":"`+value+`"}`)
		want := fmt.Sprintf(`morph.config.json: openapi must not be in %q, because Next.js does not serve src/app in an app with a root app or pages folder. Use a path such as "src/app/openapi.json/document.json" or "public/openapi.json"`, folder)
		for _, command := range []string{"generate", "openapi", "check"} {
			if err := run(root, []string{command}, nil, &report{}); err == nil || err.Error() != want {
				t.Errorf("%s %s: %v", command, value, err)
			}
		}
		if exists(root, folder) {
			t.Errorf("%s: created the folder %s", value, folder)
		}
	}
	// These folders keep the layout.
	for _, value := range []string{"src/app/openapi.json/document.json", "application/openapi.json", "app.json"} {
		root := app(t)
		write(t, root, configFile, `{"openapi":"`+value+`"}`)
		invoke(t, root, "generate")
	}
	root := rootApp(t)
	write(t, root, configFile, `{"openapi":"app/openapi.json/document.json"}`)
	invoke(t, root, "generate")
}

// morph generate does not create the route of a failed add, so the fix asks for add again. After a
// failure that comes when the Go file exists, only generation is left.
func TestAddErrorFix(t *testing.T) {
	root := app(t)
	fix := func() string {
		t.Helper()
		stdout, _, code := cli(t, root, "add", "GET", "/users", "--json")
		var r report
		if json.Unmarshal([]byte(stdout), &r) != nil || code != 1 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH500" {
			t.Fatalf("exit %d %q", code, stdout)
		}
		return r.Diagnostics[0].Fix
	}
	write(t, root, configFile, `{"openapi":true}`)
	if got := fix(); got != "Correct the issue and run the same command again." {
		t.Error(got)
	}
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, publicDocument+"/a.txt", "")
	if got := fix(); got != "Correct the issue and run the same command again." {
		t.Error(got)
	}
	remove(t, root, "public")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "public")); err != nil {
		t.Fatal(err)
	}
	if got := fix(); got != "Replace the link with a regular folder or file. Then run the same command again." {
		t.Error(got)
	}
	remove(t, root, "public")
	if exists(root, "src/app/api/users") {
		t.Fatal("created the route")
	}
	if err := os.Mkdir(filepath.Join(root, "public"), 0555); err != nil {
		t.Fatal(err)
	}
	if got := fix(); got != "Correct the issue and run morph generate." || !exists(root, "src/app/api/users/list.go") {
		t.Error(got)
	}
}

// An error names the command that failed, and wrong arguments give the usual report.
func TestOpenAPICommandErrors(t *testing.T) {
	root := app(t)
	fix := func(code int, args ...string) string {
		t.Helper()
		stdout, stderr, got := cli(t, root, append([]string{"openapi", "--json"}, args...)...)
		var r report
		if json.Unmarshal([]byte(stdout), &r) != nil || got != code || stderr != "" || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH500" {
			t.Fatalf("exit %d %q %q", got, stdout, stderr)
		}
		return r.Diagnostics[0].Fix
	}
	if got := fix(2, "--bad"); got != "Run morph openapi --help." {
		t.Error(got)
	}
	write(t, root, configFile, `{"openapi":true}`)
	if got := fix(1); got != "Correct the issue and run morph openapi." {
		t.Error(got)
	}
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "public")); err != nil {
		t.Fatal(err)
	}
	if got := fix(1); got != "Replace the link with a regular folder or file. Then run morph openapi." {
		t.Error(got)
	}
}

func TestOpenAPIWatchRun(t *testing.T) {
	root := rootApp(t)
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, "app/api/posts/list.go", listPosts)
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := &watchState{before: before}
	if !execute(root, []string{"generate"}, state) || !slices.Contains(state.outputs, publicDocument) || !exists(root, publicDocument) {
		t.Fatal("run did not record the document", state.outputs)
	}
	// The document is output, so writing it does not start another run.
	if after, err := snapshot(root, nil); err != nil || !sameSources(before, after) {
		t.Fatal("the document counts as a source", err)
	}
	remove(t, root, publicDocument)
	write(t, root, "app/api/posts/list.go", listPosts+"\n")
	if !execute(root, []string{"generate"}, state) || exists(root, publicDocument) {
		t.Fatal("run wrote after a source change")
	}
}

// Each change of the document starts a run, but it is not a source: it does not stop a run, and the
// document that a run writes does not start another one.
func TestSnapshotDocument(t *testing.T) {
	root := app(t)
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	take := func() []byte {
		t.Helper()
		b, err := snapshot(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	last := take()
	for _, step := range []struct {
		name   string
		change func()
	}{
		{"created", func() { write(t, root, publicDocument, "{}") }},
		{"edited", func() { write(t, root, publicDocument, "[]") }},
		{"deleted", func() { remove(t, root, publicDocument) }},
		{"folder in its place", func() { write(t, root, publicDocument+"/a.txt", "") }},
		{"folder removed", func() { remove(t, root, publicDocument) }},
	} {
		step.change()
		now := take()
		if slices.Equal(last, now) || !sameSources(last, now) {
			t.Errorf("%s: changed %t, same sources %t", step.name, !slices.Equal(last, now), sameSources(last, now))
		}
		if !slices.Equal(now, take()) {
			t.Errorf("%s: a snapshot without a change differs", step.name)
		}
		last = now
	}
}

// The watcher sees when the user moves or restores a foreign document, so it generates again without
// a change of a route, and it reports the next foreign document although the error is the same.
func TestWatchForeignDocument(t *testing.T) {
	root := rootApp(t)
	const source = "app/api/posts/list.go"
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, source, listPosts)
	logs, waitFor := startWatch(t, root)
	waitFor(publicDocument, "posts.list")
	// waitForCount waits until a log contains text n times.
	waitForCount := func(name, text string, n int) {
		t.Helper()
		got := 0
		for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			if got = strings.Count(read(t, logs, name), text); got >= n {
				break
			}
		}
		if got != n {
			t.Fatalf("%s has %q %d times, want %d:\n%s", name, text, got, n, read(t, logs, name))
		}
	}
	for i, fix := range []func(good string){
		func(string) { remove(t, root, publicDocument) },
		func(good string) { write(t, root, publicDocument, good) },
		func(string) {
			remove(t, root, publicDocument)
			invoke(t, root, "generate")
		},
	} {
		good := read(t, root, publicDocument)
		write(t, root, publicDocument, strings.Replace(good, "3.1.0", "3.0.0", 1))
		waitForCount("stderr", "MORPH303", i+1)
		fix(good)
		waitForCount("stdout", "Errors fixed. Bindings are up to date.", i+1)
		invoke(t, root, "check")
	}
	log := read(t, logs, "stderr")
	if want := "in morph.config.json. The watcher then generates again.\n"; strings.Count(log, want) != 3 || strings.Contains(log, "run morph generate") {
		t.Fatal(log)
	}
	// A document that the user deletes comes back, as the other generated files do.
	remove(t, root, publicDocument)
	waitFor(publicDocument, "posts.list")
}

// Morph refuses a document behind a link. The document that is there is the same before and after the
// user replaces the link, so the snapshot tells them apart by the refusal, and the watcher recovers.
func TestSnapshotLinkedDocument(t *testing.T) {
	for _, linked := range []string{"public", publicDocument} {
		root := app(t)
		write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
		write(t, root, publicDocument, "{}")
		take := func() []byte {
			t.Helper()
			b, err := snapshot(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		regular := take()
		restore := linkAway(t, root, linked)
		link := take()
		if slices.Equal(regular, link) || !sameSources(regular, link) {
			t.Errorf("%s linked: changed %t, same sources %t", linked, !slices.Equal(regular, link), sameSources(regular, link))
		}
		// The snapshot does not read the document through the link.
		write(t, root, publicDocument, "[]")
		if !slices.Equal(link, take()) {
			t.Errorf("%s: the content behind the link counts", linked)
		}
		write(t, root, publicDocument, "{}")
		restore()
		if !slices.Equal(regular, take()) {
			t.Errorf("%s: the snapshot after the fix differs from the one before the link", linked)
		}
	}
}

func TestWatchLinkedDocument(t *testing.T) {
	root := rootApp(t)
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, "app/api/posts/list.go", listPosts)
	_, waitFor := startWatch(t, root)
	waitFor(publicDocument, "posts.list")
	restore := linkAway(t, root, "public")
	write(t, root, "app/api/users/list.go", listPosts)
	waitFor("stderr", "MORPH500 public is a symbolic link")
	// The watcher takes the snapshot that it compares the next ones with after it prints the error.
	time.Sleep(time.Second)
	restore()
	waitFor("stdout", "Errors fixed. Bindings are up to date.")
	waitFor(publicDocument, "users.list")
	invoke(t, root, "check")
}

// linkAway moves the file or folder name out of root and puts a link to it in its place. restore
// moves it back.
func linkAway(t *testing.T, root, name string) (restore func()) {
	t.Helper()
	path, target := filepath.Join(root, name), filepath.Join(t.TempDir(), "target")
	if err := os.Rename(path, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(target, path); err != nil {
			t.Fatal(err)
		}
	}
}

// The watcher prints a warning once while it persists. A failed run can stop before it has all
// warnings, so it does not end one.
func TestOpenAPIWatchWarnings(t *testing.T) {
	root := rootApp(t)
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, catchAllSource, catchAll)
	log, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	old := os.Stderr
	os.Stderr = log
	defer func() { os.Stderr = old }()
	state := &watchState{}
	generate := func(step string, ok bool, printed int) {
		t.Helper()
		if got := execute(root, []string{"generate"}, state); got != ok {
			t.Fatalf("%s: got %t, want %t", step, got, ok)
		}
		b, err := os.ReadFile(log.Name())
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(string(b), "(docs.bySlug) is not in the OpenAPI document"); got != printed {
			t.Fatalf("%s: the warning is there %d times, want %d:\n%s", step, got, printed, b)
		}
	}
	generate("first run", true, 1)
	write(t, root, "app/api/posts/list.go", listPosts+"func broken(\n")
	generate("syntax error", false, 1)
	write(t, root, "app/api/posts/list.go", listPosts)
	generate("repair", true, 1)

	remove(t, root, catchAllSource)
	generate("without the route", true, 1)
	write(t, root, catchAllSource, catchAll)
	generate("with the route again", true, 2)

	// A run that stops because a source changed has all warnings.
	if state.before, err = snapshot(root, nil); err != nil {
		t.Fatal(err)
	}
	write(t, root, "app/api/posts/list.go", listPosts+"\n")
	generate("abandoned run", true, 2)
	if state.outputs != nil {
		t.Fatal("the run did not stop")
	}
	state.before = nil
	generate("run after it", true, 2)

	// Failed runs that report the warning again keep it once.
	write(t, root, publicDocument, "{}")
	generate("foreign document", false, 2)
	generate("foreign document again", false, 2)
	if len(state.warnings) != 1 {
		t.Fatalf("got %d warnings, want 1: %q", len(state.warnings), state.warnings)
	}
}

func TestOpenAPIInit(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, "app/api/posts/list.go", listPosts)
	r, err := setupApp(root, setupOptions{workspace: root, dryRun: true, noAgentFiles: true})
	if err != nil || len(r.Diagnostics) != 0 || !slices.Contains(r.Changes, publicDocument) || exists(root, "public") {
		t.Fatal(err, r)
	}
	r, err = setupApp(root, setupOptions{workspace: root, noAgentFiles: true})
	if err != nil || len(r.Diagnostics) != 0 || !slices.Contains(r.Changes, publicDocument) || readDocument(t, root, publicDocument).Paths["/api/posts"] == nil {
		t.Fatal(err, r)
	}
	invoke(t, root, "check")
}

func TestOpenAPIAdapter(t *testing.T) {
	root := rootApp(t)
	write(t, root, "package.json", `{"dependencies":{"@morphtools/swr":"0.1.0","swr":"2.0.0"}}`)
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, "app/api/posts/list.go", listPosts)
	for _, dryRun := range []bool{true, false} {
		var r report
		err := applyAdapters(root, adapterArgs{sub: "add", names: []string{"swr"}, dryRun: dryRun}, nil, func(string) {}, &r)
		if err != nil || len(r.Diagnostics) != 0 || !slices.Contains(r.Changes, publicDocument) || exists(root, publicDocument) == dryRun {
			t.Fatal(dryRun, err, r)
		}
	}
	// remove also updates an old document.
	before := read(t, root, publicDocument)
	write(t, root, "app/api/users/list.go", listPosts)
	var r report
	err := applyAdapters(root, adapterArgs{sub: "remove", names: []string{"swr"}}, nil, func(string) {}, &r)
	if err != nil || len(r.Diagnostics) != 0 || !slices.Contains(r.Changes, publicDocument) || !slices.Contains(r.Removed, "morph/swr.ts") || read(t, root, publicDocument) == before {
		t.Fatal(err, r)
	}
	invoke(t, root, "check")
}

// Agents read the comments of the routes from routes --json.
func TestRoutesJSONHasDocs(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", `package route
import "net/http"
type ListInput struct {
	// Most posts to return.
	Limit *int32 `+"`query:\"limit\"`"+`
}
// morph:GET
func list(*http.Request, ListInput) (bool, error) { return true, nil }
`)
	data, err := json.Marshal(invoke(t, root, "routes"))
	if err != nil || !strings.Contains(string(data), `"doc":"Most posts to return."`) {
		t.Fatal(err, string(data))
	}
}
