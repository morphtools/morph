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
	for _, raw := range []string{`{"go.toolsEnvVars":{"GOPACKAGESDRIVER":"custom"}}`, `{"invalid":`, `{"go.toolsEnvVars":false}`} {
		if _, err := configure([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestDriver(t *testing.T) {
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
	if got, err := os.ReadFile(handler); err != nil || bytes.Contains(got, []byte("strings")) {
		t.Fatal("modified user file")
	}
}

func TestInitAndGopls(t *testing.T) {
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
}
