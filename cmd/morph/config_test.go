package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/morphtools/morph/internal/editor"
)

// readyApp is an app that init has nothing left to install in.
func readyApp(t *testing.T, root string) string {
	t.Helper()
	write(t, root, "go.mod", read(t, root, "go.mod")+"\ntool github.com/morphtools/morph/cmd/morph\n")
	write(t, root, "package.json", `{"scripts":{"dev":"morph dev","build":"morph check && next build"},"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0"}}`)
	write(t, root, "next.config.mjs", "export default {\n  experimental: { goRoutes: true },\n};\n")
	return root
}

func TestSetupNewConfig(t *testing.T) {
	root := readyApp(t, app(t))
	r, err := setupApp(root, setupOptions{workspace: root, noAgentFiles: true})
	if err != nil || !slices.Contains(r.Changes, "morph.config.json") || len(r.Manual) > 0 {
		t.Fatal(err, r.Changes, r.Manual)
	}
	if !exists(root, "morph.config.json") {
		t.Fatal("init did not create morph.config.json")
	}
}

// The watcher runs again after morph.config.json is created, changed or deleted.
func TestSnapshotConfigFiles(t *testing.T) {
	root := app(t)
	for _, step := range []func(){
		func() { write(t, root, "morph.config.json", "{}") },
		func() { write(t, root, "morph.config.json", `{"basePath":"/docs"}`) },
		func() { os.Remove(filepath.Join(root, "morph.config.json")) },
	} {
		before, err := snapshot(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		step()
		if after, err := snapshot(root, nil); err != nil || sameSources(before, after) {
			t.Fatal("watcher missed a config change", err)
		}
	}
}

// init with only steps by hand left does not say that Morph is set up.
func TestInitManualOnly(t *testing.T) {
	root := readyApp(t, app(t))
	// next.config sets no basePath, so init asks to remove this one by hand.
	write(t, root, "morph.config.json", `{"basePath":"/docs"}`)
	cli(t, root, "init", "--no-agent-files")
	stdout, _, code := cli(t, root, "init", "--no-agent-files")
	if code != 1 || strings.Contains(stdout, "already set up") || !strings.Contains(stdout, "morph init cannot finish the setup of Morph in") || !strings.Contains(stdout, "Do these steps by hand") {
		t.Fatalf("%d %q", code, stdout)
	}
	write(t, root, "morph.config.json", `{}`)
	stdout, _, code = cli(t, root, "init", "--no-agent-files")
	if code != 0 || !strings.Contains(stdout, "Morph is already set up in") {
		t.Fatalf("%d %q", code, stdout)
	}
	// A warning does not fail init.
	write(t, root, "next.config.mjs", "export default {\n  basePath: process.env.BASE_PATH,\n  experimental: { goRoutes: true },\n};\n")
	stdout, stderr, code := cli(t, root, "init", "--no-agent-files")
	if code != 0 || !strings.Contains(stdout, "Morph is already set up in") || !strings.Contains(stderr, "warning: Morph cannot read basePath in next.config.mjs, so init does not copy it to morph.config.json.") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}

func TestAddConfigReport(t *testing.T) {
	root := app(t)
	write(t, root, configFile, `{"basePath":"/docs","trailingSlash":true}`)
	write(t, root, "next.config.ts", "export default { basePath: process.env.BASE_PATH, trailingSlash: true }")
	for _, args := range [][]string{{"--dry-run", "--json"}, {"--json"}, {"--json"}, nil} {
		stdout, stderr, code := cli(t, root, append([]string{"add", "GET", "/books/[id]"}, args...)...)
		const path = "/docs/api/books/[id]/"
		const warning = "Morph cannot read basePath in next.config.ts"
		if args == nil {
			if code != 0 || !strings.HasPrefix(stdout, "GET "+path+" ") || !strings.Contains(stderr, warning) {
				t.Fatalf("%d %q %q", code, stdout, stderr)
			}
			continue
		}
		var r report
		if code != 0 || json.Unmarshal([]byte(stdout), &r) != nil || r.Add == nil || r.Add.Path != path || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], warning) {
			t.Errorf("%d %q %q", code, stdout, stderr)
		}
	}
}

func TestHiddenBasePath(t *testing.T) {
	for _, next := range []string{
		"export default { ...base, experimental: { goRoutes: true } };",
		"const config = { experimental: { goRoutes: true } }; export default withX(config);",
	} {
		root := readyApp(t, app(t))
		write(t, root, "next.config.mjs", "import { base, withX } from './shared.mjs';\n"+next)
		r, err := setupApp(root, setupOptions{workspace: root, noAgentFiles: true})
		if err != nil || len(r.Manual) != 0 || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "basePath") || !strings.Contains(r.Warnings[0], configFile) {
			t.Errorf("%s: %v %+v", next, err, r)
		}
		// check runs on every build, and most wrapped configs set no basePath, so only init warns.
		for _, args := range [][]string{{"check"}, {"generate"}, {"add", "GET", "/books", "--dry-run"}} {
			if r := invoke(t, root, args...); len(r.Warnings) != 0 {
				t.Fatalf("%v: %q", args, r.Warnings)
			}
		}
	}
}

func TestJSONPreservesMarkers(t *testing.T) {
	root := readyApp(t, app(t))
	const marker = "<!-- BEGIN:morph-agent-rules -->"
	write(t, root, "AGENTS.md", marker+"\n")
	stdout, _, code := cli(t, root, "init", "--json")
	if code != 1 || !json.Valid([]byte(stdout)) || !strings.Contains(stdout, marker) {
		t.Fatalf("%d %q", code, stdout)
	}
	stdout, _, code = cli(t, root, "check", "--json", "<a&b>")
	if code != 2 || !json.Valid([]byte(stdout)) || !strings.Contains(stdout, "<a&b>") {
		t.Fatalf("%d %q", code, stdout)
	}
}

// A second Morph app in a workspace whose editor driver serves another app: init does every other
// step and asks for the editor setup by hand, with the reason and the fix. The dry run agrees, also
// before go.mod declares the tool.
func TestSetupSecondApp(t *testing.T) {
	// The real path, as morph sees its working folder.
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sdk, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module example.com/%s\n\ngo 1.27\n\nrequire github.com/morphtools/morph v0.0.0\nreplace github.com/morphtools/morph => " + sdk + "\n"
	newApp := func(name string) string {
		root := filepath.Join(repo, "apps", name)
		write(t, root, "go.mod", fmt.Sprintf(mod, name))
		readyApp(t, root)
		write(t, root, "eslint.config.mjs", "export default defineConfig([\n  globalIgnores([\n    \".next/**\",\n  ]),\n]);\n")
		return root
	}
	web, admin := newApp("web"), newApp("admin")
	if _, err := editor.Init(web, repo, true); err != nil {
		t.Fatal(err)
	}
	driver := read(t, repo, ".vscode/morph-packages")
	const step = "../../.vscode/morph-packages is the Morph editor driver of the app in ../web. VS Code runs one such driver for each workspace folder, so morph init did not set up the editor for this app. For Go editor support in this app, run npx --no morph init --workspace . to set up the editor in this app folder, and open this folder as its own workspace folder in VS Code."
	for _, dryRun := range []bool{true, false} {
		r, err := setupApp(admin, setupOptions{workspace: repo, dryRun: dryRun})
		if err != nil || len(r.Manual) != 0 || !slices.Contains(r.Warnings, step) || !slices.Contains(r.Changes, "eslint.config.mjs") || !slices.Contains(r.Changes, "AGENTS.md") || slices.ContainsFunc(r.Changes, func(c string) bool { return strings.Contains(c, ".vscode") }) {
			t.Fatalf("dry run %v: %v %q %q %q", dryRun, err, r.Changes, r.Manual, r.Warnings)
		}
	}
	if !strings.Contains(read(t, admin, "eslint.config.mjs"), `"src/morph/**"`) || !exists(admin, "AGENTS.md") || read(t, repo, ".vscode/morph-packages") != driver {
		t.Fatal("init skipped a step or changed the driver of the other app")
	}
	stdout, stderr, code := cli(t, admin, "init", "--workspace", repo)
	if code != 0 || !strings.Contains(stdout+stderr, step) {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
	// The fix that the warning names.
	if stdout, _, code := cli(t, admin, "init", "--workspace", "."); code != 0 || !exists(admin, ".vscode/morph-packages") {
		t.Fatalf("%d %q", code, stdout)
	}
	if stdout, _, code := cli(t, admin, "init"); code != 0 || !strings.Contains(stdout, "Morph is already set up in") {
		t.Fatalf("%d %q", code, stdout)
	}
	// Before go.mod declares the tool, the dry run cannot run the editor setup, but it checks the
	// driver.
	shop := newApp("shop")
	write(t, shop, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	r, err := setupApp(shop, setupOptions{workspace: repo, dryRun: true, version: "v1.2.3"})
	if err != nil || len(r.Manual) != 0 || !slices.ContainsFunc(r.Warnings, func(w string) bool {
		return strings.HasPrefix(w, "../../.vscode/morph-packages is the Morph editor driver of the app in ../web.")
	}) {
		t.Fatal(err, r.Manual, r.Warnings)
	}
}

// When Morph cannot tell whether Next.js receives goRoutes: true, init warns and exits with 0, and
// its headline does not say that Morph is set up.
func TestInitUnprovenGoRoutes(t *testing.T) {
	root := readyApp(t, app(t))
	write(t, root, "next.config.mjs", "import shared from \"./shared.mjs\";\nexport default { experimental: { goRoutes: true }, ...shared };\n")
	cli(t, root, "init", "--no-agent-files")
	stdout, stderr, code := cli(t, root, "init", "--no-agent-files")
	if code != 0 || strings.Contains(stdout, "already set up") || !strings.Contains(stdout, "morph init changed nothing in") || !strings.Contains(stdout, "but it cannot tell whether Next.js receives experimental: { goRoutes: true }. See the warning below.") || !strings.Contains(stderr, "warning: Morph cannot prove which settings Next.js receives from next.config.mjs: the spread on line 2 comes after experimental and can override it.") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}
