package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
			write(t, dir, "go.mod", "module web\ngo 1.27.5\n")
		case "go mod edit -go=1.27":
			write(t, dir, "go.mod", strings.Replace(read(t, dir, "go.mod"), "go 1.27.5", "go 1.27", 1))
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
	const stale = "morph/stale.ts"
	current := read(t, root, file)
	// Simulate older, still owned output and a client file that the new version does not write.
	before := ownedFile("export {}\n")
	write(t, root, file, before)
	write(t, root, stale, before)
	if r := init("--dry-run"); !slices.Equal(r.Changes, []string{file}) || !slices.Equal(r.Removed, []string{stale}) || !exists(root, stale) || read(t, root, file) != before {
		t.Fatal(r)
	}
	if r := init(); !slices.Equal(r.Changes, []string{file}) || !slices.Equal(r.Removed, []string{stale}) || exists(root, stale) || read(t, root, file) != current {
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

// A step by hand for next.config does not change the bindings, so init still generates them and
// morph check passes.
func TestInitGeneratesWithManualSteps(t *testing.T) {
	for _, config := range []string{
		"export default { experimental: { goRoutes: false } };",
		"export default withBundleAnalyzer({ basePath: \"/base\" });",
	} {
		root := readyApp(t, rootApp(t))
		write(t, root, "app/api/posts/list.go", listPosts)
		write(t, root, "next.config.mjs", config)
		r, err := setupApp(root, setupOptions{workspace: root})
		if err != nil || len(r.Manual) != 1 || !strings.HasPrefix(r.Manual[0], "Add experimental: { goRoutes: true } to the configuration in next.config.mjs.") || !exists(root, "morph/operations.ts") || !exists(root, "app/api/posts/route.go") {
			t.Fatal(err, r)
		}
		invoke(t, root, "check")
	}
}

// After the last route is deleted, init removes its output, as generate does, so check passes.
func TestInitRemovesOutputOfLastRoute(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, configFile, `{"agentFiles":false}`)
	const source = "app/api/posts/list.go"
	write(t, root, source, listPosts)
	invoke(t, root, "generate")
	if err := os.Remove(filepath.Join(root, source)); err != nil {
		t.Fatal(err)
	}
	removed := []string{"app/api/posts/route.go", "morph/index.ts", "morph/operations.ts", "morph/server.ts"}
	r, err := setupApp(root, setupOptions{workspace: root, dryRun: true})
	if err != nil || !slices.Equal(r.Removed, removed) || !exists(root, "morph/operations.ts") {
		t.Fatal(err, r)
	}
	r, err = setupApp(root, setupOptions{workspace: root})
	if err != nil || !slices.Equal(r.Removed, removed) || exists(root, "morph/operations.ts") || exists(root, "app/api/posts/route.go") {
		t.Fatal(err, r)
	}
	invoke(t, root, "check")
	out, _, code := cli(t, root, "init")
	if code != 0 || !strings.Contains(out, "already set up") {
		t.Fatalf("exit %d %q", code, out)
	}
}

func TestInitSharedClaudeFile(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "app/api/posts/list.go", listPosts)
	shared := t.TempDir()
	const name = "CLAUDE.md"
	if err := os.Symlink(filepath.Join(shared, name), filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
	// Claude Code reads the import from the folder of the shared file, so a bare @AGENTS.md there
	// is another file.
	app, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(shared)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(dir, filepath.Join(app, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	abs := "@" + filepath.ToSlash(filepath.Join(app, "AGENTS.md"))
	// The path of the app through a symbolic link, as pwd shows it when the shell entered the app
	// through the link. The test makes its own link, because the temporary folder has one only on
	// some systems, such as /var to /private/var on macOS.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Dir(app), link); err != nil {
		t.Fatal(err)
	}
	linkedRoot := filepath.Join(link, filepath.Base(app))
	linked := "@" + filepath.ToSlash(filepath.Join(linkedRoot, "AGENTS.md"))
	// A shell gives the path with the link in PWD, and the CLI uses it as the app folder.
	t.Setenv("PWD", linkedRoot)
	for _, imported := range []string{"", "@AGENTS.md", "@./AGENTS.md", "@" + rel, "@" + rel, abs, linked} {
		data := "# Shared\n\n`@" + rel + "`\n"
		if imported != "" {
			data += "\n" + imported + "\n"
		}
		write(t, shared, name, data)
		out, stderr, code := cli(t, root, "init", "--json")
		var r setupReport
		if stderr != "" || json.Unmarshal([]byte(out), &r) != nil || len(r.Diagnostics) > 0 {
			t.Fatalf("exit %d %q %q", code, out, stderr)
		}
		if imported == "@"+rel || imported == abs || imported == linked {
			if code != 0 || len(r.Manual)+len(r.Changes) != 0 {
				t.Fatal(code, r)
			}
		} else if code != 1 || len(r.Manual) != 1 || !strings.Contains(r.Manual[0], "Add @"+rel+" to the linked file") || !strings.Contains(r.Manual[0], `"agentFiles": false`) {
			t.Fatal(imported, code, r)
		}
		if !exists(root, "morph/operations.ts") || !exists(root, "app/api/posts/route.go") || read(t, shared, name) != data {
			t.Fatal("missing bindings or changed shared file")
		}
	}
}

// A CLAUDE.md link to a file in a subfolder of the app gets the same step, which names the
// folder of the file, not a place outside the app.
func TestInitClaudeLinkToSubfolder(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "docs/claude.md", "# Shared\n")
	if err := os.Symlink(filepath.Join("docs", "claude.md"), filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	out, _, code := cli(t, root, "init", "--json")
	var r setupReport
	if json.Unmarshal([]byte(out), &r) != nil || code != 1 || len(r.Manual) != 1 || !strings.Contains(r.Manual[0], "claude.md, a file in another folder, so morph init does not change it.") || strings.Contains(r.Manual[0], "outside the app") || !strings.Contains(r.Manual[0], "Add @../AGENTS.md to the linked file") {
		t.Fatal(code, out)
	}
}

func TestInitWarnsWhenClientURLsStayStale(t *testing.T) {
	root := readyApp(t, rootApp(t))
	const route = "app/api/posts/list.go"
	write(t, root, route, listPosts)
	invoke(t, root, "generate")
	const client = "morph/operations.ts"
	before := read(t, root, client)
	write(t, root, configFile, "{}")
	write(t, root, "next.config.mjs", `export default { trailingSlash: true, experimental: { goRoutes: true } };`)
	write(t, root, route, strings.Replace(listPosts, "return true", "return 1", 1))
	r, err := setupApp(root, setupOptions{workspace: root})
	if err != nil || read(t, root, client) != before || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "stale") || !strings.Contains(r.Warnings[0], "morph generate") {
		t.Fatal(err, r)
	}
}
