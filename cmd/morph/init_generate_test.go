package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSetupGeneratesExistingRoutes(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"name":"web","dependencies":{"next":"16.5.1","@morphtools/core":"0.1.4"}}`)
	const dir = "app/api/docs/[...slug]/"
	write(t, root, dir+"read.go", `package route
import "net/http"
type ReadInput struct { PathParams }
// morph:GET
func read(r *http.Request, in ReadInput) ([]string, error) { return in.Slug, nil }
`)
	opts := setupOptions{workspace: root, dryRun: true, version: "v0.1.4", noAgentFiles: true}
	r, err := setupApp(root, opts)
	if err != nil || len(r.Manual)+len(r.Diagnostics) > 0 {
		t.Fatal(err, r)
	}
	files := []string{dir + "params.go", dir + "route.go", "morph/index.ts", "morph/operations.ts", "morph/server.ts"}
	checkFiles := func(changes []string) {
		t.Helper()
		for _, file := range files {
			if !slices.Contains(changes, file) {
				t.Fatalf("missing %s in %q", file, changes)
			}
		}
	}
	checkFiles(r.Changes)
	for _, name := range append(files, "go.mod", "go.sum", "morph", configFile, ".vscode") {
		if exists(root, name) {
			t.Fatal("dry run wrote", name)
		}
	}

	opts.dryRun = false
	opts.run = func(dir, name string, args ...string) error {
		switch strings.Join(append([]string{name}, args...), " ") {
		case "go mod init web":
			write(t, dir, "go.mod", "module web\ngo 1.27\n")
		case "go get -tool " + toolPath + "@v0.1.4":
			write(t, dir, "go.mod", read(t, dir, "go.mod")+"require "+modulePath+" v0.1.4\ntool "+toolPath+"\n")
		default:
			t.Fatal(name, args)
		}
		return nil
	}
	r, err = setupApp(root, opts)
	if err != nil || len(r.Manual)+len(r.Warnings)+len(r.Diagnostics) > 0 {
		t.Fatal(err, r)
	}
	checkFiles(r.Changes)
	invoke(t, root, "check")
	if r := invoke(t, root, "generate"); len(r.Changes)+len(r.Removed) > 0 {
		t.Fatal(r)
	}
}

func TestSetupPreviewsExistingModuleWithoutTool(t *testing.T) {
	root := rootApp(t)
	// Keep the local replacement so the preview works with an empty module cache.
	mod := strings.Replace(read(t, root, "go.mod"), "require "+modulePath+" v0.0.0\n", "", 1)
	write(t, root, "go.mod", mod)
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.4"}}`)
	write(t, root, "app/api/posts/list.go", `package route
import (
	"net/http"
	"github.com/morphtools/morph"
)
// morph:GET
func list(*http.Request) (bool, error) { return false, morph.Fail(400, "X", "x") }
`)
	opts := setupOptions{workspace: root, dryRun: true, version: "v0.1.4", noAgentFiles: true}
	r, err := setupApp(root, opts)
	if err != nil || len(r.Manual)+len(r.Diagnostics) > 0 || !slices.Contains(r.Changes, "morph/operations.ts") {
		t.Fatal(err, r)
	}
	if read(t, root, "go.mod") != mod || exists(root, "go.sum") || exists(root, "morph") || exists(root, "app/api/posts/route.go") {
		t.Fatal("dry run changed the app")
	}
}

func TestInitRegeneratesOnUpgrade(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, configFile, `{"agentFiles":false}`)
	init := func(args ...string) setupReport {
		t.Helper()
		out, stderr, code := cli(t, root, append([]string{"init", "--json"}, args...)...)
		var r setupReport
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &r) != nil || len(r.Diagnostics)+len(r.Warnings) != 0 {
			t.Fatalf("exit %d %q %q", code, out, stderr)
		}
		return r
	}
	init()
	const file = "morph/operations.ts"
	const legacy = "src/morph/operations.ts"
	current := read(t, root, file)
	// Simulate older, still owned output and an obsolete client in the 0.1.0 location.
	before := ownedFile("export {}\n")
	write(t, root, file, before)
	write(t, root, legacy, before)
	if r := init("--dry-run"); !slices.Equal(r.Changes, []string{file}) || !slices.Equal(r.Removed, []string{legacy}) || !exists(root, legacy) || read(t, root, file) != before {
		t.Fatal(r)
	}
	if r := init(); !slices.Equal(r.Changes, []string{file}) || !slices.Equal(r.Removed, []string{legacy}) || exists(root, legacy) || read(t, root, file) != current {
		t.Fatal(r)
	}
	invoke(t, root, "check")
	if r := init(); len(r.Changes) != 0 || exists(root, "AGENTS.md") {
		t.Fatal(r)
	}
}

func TestInitGenerationDiagnostics(t *testing.T) {
	root := readyApp(t, rootApp(t))
	const source = "app/api/posts/list.go"
	write(t, root, source, strings.Replace(listPosts, "return true", "return 1", 1))
	out, stderr, code := cli(t, root, "init", "--json")
	var r setupReport
	if code != 1 || stderr != "" || json.Unmarshal([]byte(out), &r) != nil || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH002" || r.Diagnostics[0].Source != source || !slices.Contains(r.Changes, configFile) {
		t.Fatalf("exit %d %q %q", code, out, stderr)
	}
	out, stderr, code = cli(t, root, "init")
	if code != 1 || !strings.Contains(stderr, source+":") || !strings.Contains(stderr, "MORPH002") || strings.Contains(out, "already set up") || exists(root, "morph") {
		t.Fatalf("exit %d %q %q", code, out, stderr)
	}
	write(t, root, source, listPosts)
	write(t, root, "app/api/admin/middleware.go", "package route\nimport \"net/http\"\nfunc Middleware(next http.Handler) http.Handler { return next }\n")
	out, stderr, code = cli(t, root, "init")
	if code != 0 || !strings.Contains(stderr, "Middleware runs for no route") || !strings.Contains(out, "morph/operations.ts") {
		t.Fatalf("exit %d %q %q", code, out, stderr)
	}
	write(t, root, "morph/operations.ts", "my file")
	out, stderr, code = cli(t, root, "init", "--json")
	r = setupReport{}
	if code != 1 || stderr != "" || json.Unmarshal([]byte(out), &r) != nil || !strings.Contains(r.Error, "unowned or modified file") || read(t, root, "morph/operations.ts") != "my file" {
		t.Fatalf("exit %d %q %q", code, out, stderr)
	}
}

func TestInitSkipsGenerationWithManualSteps(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, "next.config.mjs", "export default { experimental: { goRoutes: false } };")
	r, err := setupApp(root, setupOptions{workspace: root})
	if err != nil || len(r.Manual) == 0 || exists(root, "morph") || exists(root, "app/api/posts/route.go") {
		t.Fatal(err, r)
	}
}
