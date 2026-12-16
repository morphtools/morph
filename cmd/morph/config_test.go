package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
		"export default { experimental: { goRoutes: true }, ...base };",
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
