package main

import (
	"encoding/json"
	"errors"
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
	if exists(root, "morph.json") || !exists(root, "morph.config.json") {
		t.Fatal("init did not create morph.config.json")
	}
}

func TestSetupValidatesBeforeRename(t *testing.T) {
	root := readyApp(t, app(t))
	const legacy = `{"adapters":["tanstack"]}`
	write(t, root, legacyConfigFile, legacy)
	for _, dryRun := range []bool{true, false} {
		r, err := setupApp(root, setupOptions{workspace: root, dryRun: dryRun})
		if err == nil || !strings.Contains(err.Error(), `morph.json: adapter "tanstack" requires @morphtools/tanstack`) || len(r.Changes) > 0 || exists(root, configFile) || read(t, root, legacyConfigFile) != legacy {
			t.Errorf("dry run %v: %v %+v", dryRun, err, r)
		}
	}
}

// Morph 0.1.1 and earlier read morph.json.
func TestSetupRenamesLegacyConfig(t *testing.T) {
	root := readyApp(t, rootApp(t))
	// A byte order mark, CRLF and an unusual layout stay as they are.
	const legacy = "\xEF\xBB\xBF{ \"basePath\" : \"\",\r\n\t\"adapters\":[ ] }"
	write(t, root, "morph.json", legacy)
	opts := setupOptions{workspace: root, noAgentFiles: true, dryRun: true}
	r, err := setupApp(root, opts)
	if err != nil || len(r.Changes) == 0 || r.Changes[0] != "rename morph.json to morph.config.json" || slices.Contains(r.Changes, "morph.config.json") || len(r.Manual) > 0 {
		t.Fatal("dry run", err, r.Changes, r.Manual)
	}
	if !exists(root, "morph.json") || exists(root, "morph.config.json") {
		t.Fatal("the dry run renamed the file")
	}
	opts.dryRun = false
	r, err = setupApp(root, opts)
	if err != nil || r.Changes[0] != "rename morph.json to morph.config.json" || len(r.Manual) > 0 {
		t.Fatal(err, r.Changes, r.Manual)
	}
	if exists(root, "morph.json") || read(t, root, "morph.config.json") != legacy {
		t.Fatalf("%q", read(t, root, "morph.config.json"))
	}
	if r, err := setupApp(root, opts); err != nil || len(r.Changes) > 0 || len(r.Manual) > 0 {
		t.Fatal("second run", err, r.Changes, r.Manual)
	}
	invoke(t, root, "generate")
}

func TestSetupLegacyTrailingSlash(t *testing.T) {
	for _, both := range []bool{false, true} {
		root := readyApp(t, app(t))
		const legacy = "\xEF\xBB\xBF{ \"adapters\": [] }\r\n"
		write(t, root, "morph.json", legacy)
		write(t, root, "next.config.mjs", "export default { trailingSlash: true, experimental: { goRoutes: true } };")
		if both {
			write(t, root, "morph.config.json", "{}")
		}
		for _, dry := range []bool{true, false} {
			r, err := setupApp(root, setupOptions{workspace: root, noAgentFiles: true, dryRun: dry})
			if err != nil || slices.Contains(r.Changes, configFile) || !strings.Contains(strings.Join(r.Manual, " "), `"trailingSlash": true`) {
				t.Fatalf("both=%v dry=%v: %v %+v", both, dry, err, r)
			}
			if both || dry {
				if read(t, root, legacyConfigFile) != legacy || exists(root, configFile) != both || both && read(t, root, configFile) != "{}" {
					t.Fatal("changed a config during a dry run or conflict")
				}
			} else if read(t, root, configFile) != legacy || exists(root, legacyConfigFile) {
				t.Fatal("rename did not preserve the file")
			}
		}
	}
}

func TestSetupBothConfigs(t *testing.T) {
	root := readyApp(t, app(t))
	write(t, root, "morph.json", `{"basePath":"/old"}`)
	write(t, root, "morph.config.json", `{}`)
	r, err := setupApp(root, setupOptions{workspace: root, noAgentFiles: true})
	want := "morph.json and morph.config.json both exist. Morph reads morph.config.json and ignores morph.json. Move the options that you need from morph.json to morph.config.json, then delete morph.json."
	if err != nil || !slices.Equal(r.Manual, []string{want}) {
		t.Fatal(err, r.Manual)
	}
	if read(t, root, "morph.json") != `{"basePath":"/old"}` || read(t, root, "morph.config.json") != `{}` {
		t.Fatal("init changed the config files")
	}
}

// Every other command stops in an app with only morph.json, because Morph must not read it.
func TestLegacyConfigOnly(t *testing.T) {
	t.Setenv("npm_config_user_agent", "")
	for _, root := range []string{app(t), rootApp(t)} {
		write(t, root, "morph.json", `{"basePath":"/docs"}`)
		for _, args := range [][]string{{"generate"}, {"check"}, {"routes"}, {"add", "GET", "/books"}} {
			var r report
			err := run(root, args, nil, &r)
			var d diagnosticError
			if !errors.As(err, &d) || d.code != "MORPH501" || d.message != "morph.json is the old name of the Morph config file. Morph reads only morph.config.json." || d.fix != "Run npx --no morph init to rename morph.json to morph.config.json." {
				t.Fatal(args, err)
			}
		}
		if exists(root, "app/api/books") || exists(root, "src/app/api/books") {
			t.Fatal("add wrote a route")
		}
		stdout, stderr, code := cli(t, root, "generate", "--json")
		var r report
		if code != 1 || stderr != "" || json.Unmarshal([]byte(stdout), &r) != nil || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH501" || !strings.Contains(r.Diagnostics[0].Fix, "npx --no morph init") {
			t.Fatalf("%d %q %q", code, stdout, stderr)
		}
		_, stderr, code = cli(t, root, "check")
		if code != 1 || !strings.Contains(stderr, "MORPH501 morph.json is the old name") || !strings.HasSuffix(stderr, "Run npx --no morph init to rename morph.json to morph.config.json.\n") {
			t.Fatalf("%d %q", code, stderr)
		}
	}
}

// Next to morph.config.json, morph.json is a warning in the src layout. In the root layout it is an
// error, because Next.js resolves "@/morph" to it.
func TestLegacyConfigNextToConfig(t *testing.T) {
	root := app(t)
	write(t, root, "src/app/api/posts/list.go", listPosts)
	write(t, root, "morph.json", `{"basePath":"/docs"}`)
	write(t, root, "morph.config.json", `{}`)
	r := invoke(t, root, "generate")
	if !slices.Equal(r.Warnings, []string{"Morph reads morph.config.json and ignores morph.json. Move the options that you need from morph.json to morph.config.json, then delete morph.json."}) {
		t.Fatalf("%q", r.Warnings)
	}
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), `"path":"/api/posts"`) {
		t.Fatal("generate read morph.json")
	}

	root = rootApp(t)
	write(t, root, "morph.json", `{}`)
	write(t, root, "morph.config.json", `{}`)
	var rr report
	err := run(root, []string{"generate"}, nil, &rr)
	var d diagnosticError
	if !errors.As(err, &d) || d.code != "MORPH501" || d.message != `Morph reads morph.config.json and ignores morph.json. Next.js resolves the import "@/morph" to morph.json instead of the generated client in morph, so api is undefined at runtime.` || d.fix != "Move the options that you need from morph.json to morph.config.json, then delete morph.json." {
		t.Fatal(err)
	}
	_, stderr, code := cli(t, root, "generate")
	if code != 1 || !strings.HasSuffix(stderr, d.fix+"\n") {
		t.Fatalf("%d %q", code, stderr)
	}
	if exists(root, "morph") {
		t.Fatal("generate wrote the client")
	}
}

// The watcher sees a change of either name, so it runs again after the rename or the delete.
func TestSnapshotConfigFiles(t *testing.T) {
	root := app(t)
	for _, step := range []func(){
		func() { write(t, root, "morph.json", "{}") },
		func() { write(t, root, "morph.config.json", "{}") },
		func() { write(t, root, "morph.config.json", `{"basePath":"/docs"}`) },
		func() { os.Remove(filepath.Join(root, "morph.json")) },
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
	write(t, root, "morph.json", `{}`)
	write(t, root, "morph.config.json", `{}`)
	cli(t, root, "init", "--no-agent-files")
	stdout, _, code := cli(t, root, "init", "--no-agent-files")
	if code != 1 || strings.Contains(stdout, "already set up") || !strings.Contains(stdout, "morph init cannot finish the setup of Morph in") || !strings.Contains(stdout, "Do these steps by hand") {
		t.Fatalf("%d %q", code, stdout)
	}
	if err := os.Remove(filepath.Join(root, "morph.json")); err != nil {
		t.Fatal(err)
	}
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
	write(t, root, legacyConfigFile, "{}")
	write(t, root, configFile, `{"basePath":"/docs","trailingSlash":true}`)
	write(t, root, "next.config.ts", "export default { basePath: '/docs', trailingSlash: true }")
	for _, args := range [][]string{{"--dry-run", "--json"}, {"--json"}, {"--json"}, nil} {
		stdout, stderr, code := cli(t, root, append([]string{"add", "GET", "/books/[id]"}, args...)...)
		const path = "/docs/api/books/[id]/"
		const warning = "ignores morph.json"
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
