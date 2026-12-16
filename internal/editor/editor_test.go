package editor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, root, path, body string) string {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestSettings(t *testing.T) {
	for _, raw := range []string{
		`{}`,
		`{"go.toolsEnvVars":{}}`,
		`{"other":{"x":1}, "go.toolsEnvVars":{"GOPATH":"test"}, "arr":[1,2]}`,
		`// { comment
  {"url":"https://example.test/a//b", /* keep me */ "go.toolsEnvVars":{"X":"\"\"//",},}`,
	} {
		got, err := configure([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		again, err := configure(got)
		if err != nil || !bytes.Equal(again, got) || !bytes.Contains(got, []byte(driverPath)) {
			t.Fatalf("%s: %v", got, err)
		}
		if strings.Contains(raw, "keep me") && !bytes.Contains(got, []byte("/* keep me */")) {
			t.Fatal("comment lost")
		}
	}
	for _, raw := range []string{`{"go.toolsEnvVars":{"GOPACKAGESDRIVER":"custom"}}`, `{"invalid":`, `{"go.toolsEnvVars":false}`, `[]`} {
		if _, err := configure([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	const setting = `"GOPACKAGESDRIVER": "${workspaceFolder}/.vscode/morph-packages"`
	for raw, want := range map[string]string{
		"":                                "{\n\t\"go.toolsEnvVars\": {\n\t\t" + setting + "\n\t}\n}\n",
		" \n\t\n":                         "{\n\t\"go.toolsEnvVars\": {\n\t\t" + setting + "\n\t}\n}\n",
		"// none\n":                       "// none\n{\n\t\"go.toolsEnvVars\": {\n\t\t" + setting + "\n\t}\n}\n",
		"{\n  \"editor.tabSize\": 2\n}\n": "{\n  \"go.toolsEnvVars\": {\n    " + setting + "\n  },\n  \"editor.tabSize\": 2\n}\n",
		"{\n  \"go.toolsEnvVars\": {\n    \"X\": \"1\"\n  }\n}\n": "{\n  \"go.toolsEnvVars\": {\n    " + setting + ",\n    \"X\": \"1\"\n  }\n}\n",
		"{\n  \"go.toolsEnvVars\": {}\n}\n":                       "{\n  \"go.toolsEnvVars\": {\n    " + setting + "\n  }\n}\n",
		"{\r\n  \"a\": 1\r\n}\r\n":                                "{\r\n  \"go.toolsEnvVars\": {\r\n    " + setting + "\r\n  },\r\n  \"a\": 1\r\n}\r\n",
		"\xEF\xBB\xBF{}":                                          "\xEF\xBB\xBF{\n\t\"go.toolsEnvVars\": {\n\t\t" + setting + "\n\t}\n}",
	} {
		got, err := configure([]byte(raw))
		if err != nil || string(got) != want {
			t.Errorf("configure(%q) = %v\n%q", raw, err, got)
		}
	}
}

func TestWorkspace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// VS Code keeps its extensions in ~/.vscode. That folder is not a workspace.
	write(t, home, ".vscode/extensions/extensions.json", "[]")
	app := filepath.Join(home, "projects", "app")
	write(t, app, "package.json", "{}")
	if got := Workspace(app); got != app {
		t.Fatalf("app without git: %s", got)
	}
	write(t, home, "projects/.git/HEAD", "")
	if got := Workspace(app); got != filepath.Join(home, "projects") {
		t.Fatalf("git root: %s", got)
	}
	if got := Workspace(home); got != home {
		t.Fatalf("home app: %s", got)
	}
}

// isolateCache moves the user cache, where the driver writes ParamValues stubs, to a temporary
// folder. It keeps the Go caches.
func isolateCache(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, strings.TrimSpace(string(out)))
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	return cache
}

func TestDriver(t *testing.T) {
	cache := isolateCache(t)
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/sdk\n\ngo 1.27\n")
	sdk := write(t, root, "sdk.go", "package sdk\n")
	app := filepath.Join(root, "apps", "web")
	write(t, app, "go.mod", "module example.com/web\n\ngo 1.27\n")
	const dir = "src/app/api/(group)/products/[id]/"
	handler := write(t, app, dir+"byId.go", "package route\nfunc byId(p PathParams) string{return p.ID}\n")
	params := write(t, app, dir+"params.go", "package route\ntype PathParams struct{ID string}\n")
	plain := write(t, app, "src/app/api/hello/route.go", "package hello\n")
	write(t, app, dir+"skip.go", "//go:build ignore\n\npackage wrong\n")
	overlay := request{Tests: true, Overlay: map[string][]byte{handler: []byte("package route\nimport \"strings\"\nfunc byId(p PathParams)string{return strings.TrimSpace(p.ID)}\n")}}
	query := func(patterns ...string) response {
		t.Helper()
		data, _ := json.Marshal(overlay)
		var out bytes.Buffer
		if err := Packages(app, root, root, patterns, bytes.NewReader(data), &out); err != nil {
			t.Fatal(err)
		}
		var result response
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	for _, q := range [][]string{{"./...", "builtin"}, {"file=" + handler}, {"pattern=file=" + handler}} {
		r := query(q...)
		files := map[string]*metadata{}
		seen := map[string]bool{}
		for _, p := range r.Packages {
			if seen[p.ID] {
				t.Fatal("duplicate package", p.ID)
			}
			seen[p.ID] = true
			for _, name := range p.CompiledGoFiles {
				files[name] = p
			}
		}
		m := files[handler]
		if m == nil || m != files[params] || len(m.CompiledGoFiles) != 2 || m.Imports["strings"] != "strings" || !slices.Contains(r.Roots, m.ID) || len(m.Errors) != 0 || strings.ContainsAny(m.PkgPath, "[]()") {
			t.Fatalf("%v: %+v", q, m)
		}
		if q[0] == "./..." && (files[plain] == nil || files[sdk] == nil || !seen["builtin"]) {
			t.Fatal("missing ordinary Go files", r.Roots)
		}
	}
	if !query("fmt").NotHandled {
		t.Fatal("failed to delegate unrelated query")
	}

	// Next.js generates ParamValues in each route package. The driver adds a stub from the cache.
	catchAll := write(t, app, "src/app/api/docs/[...slug]/route.go", "package docs\nimport \"net/http\"\nfunc GET(w http.ResponseWriter, r *http.Request) { _ = ParamValues(r, \"slug\") }\n")
	for _, mode := range []int{needDeps | needTypes, needExportFile} {
		overlay.Mode = mode
		var m *metadata
		for _, p := range query("file=" + catchAll).Packages {
			if slices.Contains(p.CompiledGoFiles, catchAll) {
				m = p
			}
		}
		if m == nil || len(m.Errors) != 0 || len(m.CompiledGoFiles) != 2 || !slices.Equal(m.GoFiles, m.CompiledGoFiles) {
			t.Fatalf("mode %d: %+v", mode, m)
		}
		stub := m.CompiledGoFiles[1]
		data, err := os.ReadFile(stub)
		if !strings.HasPrefix(stub, cache+string(filepath.Separator)) || filepath.Base(stub) != "zz_next_route_handler.go" || err != nil || !bytes.HasPrefix(data, []byte("package docs\n")) {
			t.Fatalf("stub %s: %v\n%s", stub, err, data)
		}
	}
	overlay.Mode = 0
	if _, err := os.Stat(filepath.Join(filepath.Dir(catchAll), "zz_next_route_handler.go")); !os.IsNotExist(err) {
		t.Fatal("wrote the stub to the route folder", err)
	}
	os.RemoveAll(filepath.Dir(catchAll))

	// gopls type-checks the sources itself. A compile error must not become an error without a
	// position on the package, and the driver builds export data only when the client needs it.
	broken := write(t, app, "src/app/api/broken/route.go", "package broken\nimport \"strings\"\nvar _ = strings.ToUpper\nfunc f() string { return 1 }\n")
	overlay.Overlay = nil
	for _, mode := range []int{needDeps | needTypes, needExportFile} {
		overlay.Mode = mode
		for _, p := range query("file=" + broken).Packages {
			if slices.Contains(p.CompiledGoFiles, broken) && (len(p.Errors) != 0) != (mode == needExportFile) {
				t.Fatalf("mode %d: %+v", mode, p.Errors)
			}
			if (p.ExportFile != "") != (mode == needExportFile) && (p.ID == "strings" || mode != needExportFile) {
				t.Fatalf("mode %d: export file %q for %s", mode, p.ExportFile, p.ID)
			}
		}
	}
	if got, err := os.ReadFile(handler); err != nil || bytes.Contains(got, []byte("strings")) {
		t.Fatal("modified user file")
	}
}

func TestInitAndGopls(t *testing.T) {
	isolateCache(t)
	root := t.TempDir()
	app := filepath.Join(root, "apps", "web app")
	sdk, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".vscode/settings.json", `{"keep":true}`)
	write(t, app, "go.mod", fmt.Sprintf("module example.com/web\n\ngo 1.27\nrequire github.com/morphtools/morph v0.0.0\nreplace github.com/morphtools/morph => %q\ntool github.com/morphtools/morph/cmd/morph\n", sdk))
	if Workspace(app) != root {
		t.Fatal(Workspace(app))
	}
	if changes, err := Init(app, root, false); err != nil || len(changes) != 2 {
		t.Fatal(changes, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".vscode", "morph-packages")); !os.IsNotExist(err) {
		t.Fatal("a dry run wrote the launcher", err)
	}
	for i := range 2 {
		changes, err := Init(app, root, true)
		if err != nil || len(changes) != 2*(1-i) {
			t.Fatal(i, changes, err)
		}
	}
	launcher := filepath.Join(root, ".vscode", "morph-packages")
	if info, err := os.Stat(launcher); err != nil || info.Mode().Perm()&0111 == 0 {
		t.Fatal(info, err)
	}
	gopls, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("gopls is not on PATH")
	}
	const dir = "src/app/api/products/[id]/"
	handler := write(t, app, dir+"byId.go", "package route\ntype Input struct{PathParams}\nfunc byId(in Input)string{return in.ID}\n")
	write(t, app, dir+"params.go", "package route\ntype PathParams struct{ID string}\n")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(gopls, args...)
		cmd.Dir = root
		cmd.Env = append(cmd.Environ(), "GOPACKAGESDRIVER="+launcher)
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, data)
		}
		return string(data)
	}
	if got := run("definition", handler+":2:22"); !strings.Contains(got, "params.go:2:") {
		t.Fatal(got)
	}
	if got := run("check", handler); got != "" {
		t.Fatal(got)
	}
	write(t, app, dir+"byId.go", "package route\ntype Input struct{PathParams}\nfunc byId(in Input)string{return in.Missing}\n")
	if got := run("check", handler); !strings.Contains(got, "Missing") {
		t.Fatal(got)
	}
	route := write(t, app, "src/app/api/docs/[[...slug]]/route.go", "package route\n\nimport \"net/http\"\n\nfunc GET(w http.ResponseWriter, r *http.Request) { _ = ParamValues(r, \"slug\") }\n")
	if got := run("check", route); got != "" {
		t.Fatal(got)
	}
	if got := run("definition", route+":5:63"); !strings.Contains(got, "zz_next_route_handler.go:") {
		t.Fatal(got)
	}
}

// Without a writable user cache folder, as in a systemd unit without HOME or with a read-only
// cache, the driver adds no stub and reports no error, so gopls still gets every package.
func TestStubWithoutUserCache(t *testing.T) {
	app := t.TempDir()
	route := write(t, app, "src/app/api/docs/[...slug]/route.go", "package docs\n")
	addStub := func() map[string]string {
		t.Helper()
		o := &overlay{Replace: map[string]string{}, dirs: map[string]string{}, stubs: map[string]string{}}
		o.addStub(app, route)
		return o.stubs
	}
	t.Run("no cache folder", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("XDG_CACHE_HOME", "")
		if _, err := os.UserCacheDir(); err == nil {
			t.Skip("the user cache folder is still available")
		}
		if stubs := addStub(); len(stubs) != 0 {
			t.Fatal(stubs)
		}
	})
	t.Run("read-only cache folder", func(t *testing.T) {
		cache := isolateCache(t)
		if err := os.MkdirAll(cache, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(cache, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(cache, 0700) })
		if os.WriteFile(filepath.Join(cache, "probe"), nil, 0600) == nil {
			t.Skip("the cache folder is still writable, for example as root")
		}
		if stubs := addStub(); len(stubs) != 0 {
			t.Fatal(stubs)
		}
		// The whole query still succeeds and lists the route package without the stub.
		write(t, app, "go.mod", "module example.com/web\n\ngo 1.27\n")
		var out bytes.Buffer
		if err := Packages(app, app, app, []string{"file=" + route}, strings.NewReader("{}"), &out); err != nil {
			t.Fatal(err)
		}
		var result response
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, p := range result.Packages {
			if slices.Contains(p.CompiledGoFiles, route) {
				found = len(p.CompiledGoFiles) == 1
			}
		}
		if !found {
			t.Fatalf("%+v", result)
		}
	})
}

// One workspace folder has one driver, for one app. A second app in the workspace gets an
// *OtherAppError that names the first app, also from Check, and the files stay as they are. The
// driver of an older release for the same app is replaced.
func TestInitOtherApp(t *testing.T) {
	root := t.TempDir()
	const mod = "module example.com/%s\n\ngo 1.27\ntool github.com/morphtools/morph/cmd/morph\n"
	web := filepath.Join(root, "apps", "web")
	admin := filepath.Join(root, "apps", "admin")
	write(t, web, "go.mod", fmt.Sprintf(mod, "web"))
	write(t, admin, "go.mod", fmt.Sprintf(mod, "admin"))
	if _, err := Init(web, root, true); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(root, ".vscode", "morph-packages")
	before, err := os.ReadFile(launcher)
	if err != nil {
		t.Fatal(err)
	}
	for _, write := range []bool{false, true} {
		changes, err := Init(admin, root, write)
		other, ok := err.(*OtherAppError)
		if !ok || other.App != web || other.Launcher != launcher || changes != nil {
			t.Fatal(write, changes, err)
		}
	}
	if other, ok := Check(admin, root).(*OtherAppError); !ok || other.App != web {
		t.Fatal(other)
	}
	if err := Check(web, root); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(launcher); !bytes.Equal(after, before) {
		t.Fatal("changed the driver of the other app")
	}
	// The app folder of a script with a quote in its path.
	if got, ok := scriptApp(launcherScript("apps/it's")); !ok || got != "apps/it's" {
		t.Fatal(got, ok)
	}
	// An older script for the same app.
	old := bytes.Replace(before, []byte("set -eu\n"), []byte("set -e\n"), 1)
	if err := os.WriteFile(launcher, old, 0755); err != nil {
		t.Fatal(err)
	}
	if changes, err := Init(web, root, true); err != nil || !slices.Equal(changes, []string{launcher}) {
		t.Fatal(changes, err)
	}
	if after, _ := os.ReadFile(launcher); !bytes.Equal(after, before) {
		t.Fatalf("%s", after)
	}
}
