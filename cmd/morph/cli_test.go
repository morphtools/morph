package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morphtools/morph/internal/contract"
	"github.com/morphtools/morph/internal/output"
)

// TestMain runs the command itself when a test starts the test binary as morph.
func TestMain(m *testing.M) {
	if os.Getenv("MORPH_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	// init creates CLAUDE.md when Claude Code runs it. Tests that need that set these again.
	os.Unsetenv("CLAUDECODE")
	os.Unsetenv("AI_AGENT")
	os.Exit(m.Run())
}

// cli runs morph with args in dir and returns standard output, standard error and the exit code.
func cli(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), code
}

func TestUsage(t *testing.T) {
	root := app(t)
	for _, tc := range []struct {
		args   []string
		code   int
		stdout string
	}{
		{[]string{"version"}, 0, "morph "},
		{[]string{"--version"}, 0, "morph "},
		{[]string{"help", "check"}, 0, "Usage: morph check [--json]"},
		{[]string{"watch", "--help"}, 0, "Usage: morph watch"},
		{[]string{"dev", "-h"}, 0, "Usage: morph dev"},
		{[]string{"add", "--help"}, 0, "Usage: morph add METHOD PATH"},
		{[]string{"init", "--help"}, 0, "Usage: morph init"},
		{[]string{"generate", "--help"}, 0, "Usage: morph generate"},
		{[]string{"watch", "extra"}, 2, ""},
		{[]string{"version", "extra"}, 2, ""},
		{[]string{"generate", "--dry-run"}, 2, ""},
		{[]string{"routes", "extra"}, 2, ""},
		{[]string{"add", "GET"}, 2, ""},
		{[]string{"add", "GET", "/books", "--body", "title:string"}, 2, ""},
		{[]string{"init", "--bogus"}, 2, ""},
		{[]string{"bogus"}, 2, ""},
	} {
		stdout, stderr, code := cli(t, root, tc.args...)
		if code != tc.code || !strings.HasPrefix(stdout, tc.stdout) || strings.Contains(stderr, "MORPH") || strings.Contains(stderr, "Bindings may be stale") {
			t.Errorf("%v: exit %d\nstdout: %s\nstderr: %s", tc.args, code, stdout, stderr)
		}
		if code == 2 && !strings.Contains(stderr, "Usage: morph") {
			t.Errorf("%v: no usage on standard error: %s", tc.args, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "src/morph")); !os.IsNotExist(err) {
		t.Fatal("a usage error generated files")
	}

	// With --json, a usage error is still one JSON object on standard output.
	for _, args := range [][]string{{"init", "--json", "--bogus"}, {"init", "--bogus", "--json"}, {"generate", "--dry-run", "--json"}, {"add", "GET", "--json"}} {
		stdout, _, code := cli(t, root, args...)
		var r struct {
			Error       string
			Diagnostics []struct{ Code, Message string }
		}
		if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 2 || r.Error == "" && len(r.Diagnostics) != 1 {
			t.Errorf("%v: exit %d, %v: %s", args, code, err, stdout)
		}
	}
	// The fix of a known problem is the advice of the message.
	stdout, _, _ := cli(t, root, "add", "GET", "/rs/[then]", "--json")
	if !strings.Contains(stdout, `"message":"invalid parameter [then]: then is a reserved JavaScript name","fix":"Use an ASCII identifier that is not a reserved JavaScript name, such as [id]."`) {
		t.Errorf("%s", stdout)
	}
}

func TestDevExitCode(t *testing.T) {
	root := app(t)
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\nexit 3\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if _, stderr, code := cli(t, root, "dev"); code != 3 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestWatchRecreatesOutputs(t *testing.T) {
	root := app(t)
	invoke(t, root, "add", "GET", "/books/[id]")
	// A database container can own a folder that the user cannot read.
	locked := filepath.Join(root, "postgres-data")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0755) })
	first, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- watch(ctx, root, []string{"watch"}) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitFor := func(path string) {
		t.Helper()
		for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(root, path)); err == nil {
				return
			}
		}
		t.Fatalf("watch did not create %s again", path)
	}
	for _, path := range []string{"src/app/api/books/[id]/route.go", "src/morph"} {
		if err := os.RemoveAll(filepath.Join(root, path)); err != nil {
			t.Fatal(err)
		}
		after, err := snapshot(root, nil)
		if err != nil || slices.Equal(first, after) || !sameSources(first, after) {
			t.Fatalf("snapshot did not see the removal of %s: %v", path, err)
		}
		waitFor(path)
	}
	invoke(t, root, "check")
}

// checkURLs runs morph check, which fails with MORPH500 on a basePath or trailingSlash mismatch.
func checkURLs(t *testing.T, root string) report {
	t.Helper()
	var r report
	if err := run(root, []string{"check"}, nil, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTrailingSlash(t *testing.T) {
	root := app(t)
	write(t, root, "next.config.mjs", "export default {\n  trailingSlash: true,\n};\n")
	r := checkURLs(t, root)
	if len(r.Warnings) != 0 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH500" || !strings.Contains(r.Diagnostics[0].Message, "trailingSlash") {
		t.Fatal(r.Diagnostics, r.Warnings)
	}
	write(t, root, "next.config.mjs", "export default {\n  basePath: '/docs',\n  trailingSlash: true,\n};\n")
	write(t, root, "morph.config.json", `{"basePath":"/docs","trailingSlash":true}`)
	invoke(t, root, "add", "GET", "/books/[id]")
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), `"path":"/docs/api/books/[id]/"`) {
		t.Fatal("missing trailing slash")
	}
	if r := invoke(t, root, "check"); len(r.Warnings) != 0 {
		t.Fatal(r.Warnings)
	}
	// Next.js serves a route whose last segment looks like a file name without the slash, so the
	// client names it that way when it rejects a call.
	write(t, root, "src/app/api/books/v1.0/route.ts", "export function GET() {}\n")
	write(t, root, "src/app/api/books/new/route.ts", "export function GET() {}\n")
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), `"path":"/docs/api/books/[id]/"`) {
		t.Fatal("missing trailing slash")
	}
	invoke(t, root, "generate")
	if ops := invoke(t, root, "routes").Operations; len(ops) != 1 || !slices.Equal(ops[0].Competitors, []string{"/docs/api/books/new/", "/docs/api/books/v1.0"}) {
		t.Fatal(ops)
	}
	if !strings.Contains(read(t, root, "src/morph/operations.ts"), `"competitors":["/docs/api/books/new/","/docs/api/books/v1.0"]`) {
		t.Fatal("wrong competitors")
	}
	for _, data := range []string{`{"trailingSlash":null}`, `{"trailingSlash":"yes"}`} {
		write(t, root, "morph.config.json", data)
		if _, err := loadConfig(root); err == nil || !strings.Contains(err.Error(), "trailingSlash") {
			t.Errorf("%s: %v", data, err)
		}
	}
}

func TestRouteConfigWarnings(t *testing.T) {
	root := app(t)
	write(t, root, "next.config.ts", "export default { basePath: '/docs', trailingSlash: true }")
	for _, args := range [][]string{{"add", "GET", "/books", "--dry-run"}, {"add", "GET", "/books"}, {"generate"}} {
		r := invoke(t, root, args...)
		if len(r.Warnings) != 2 || !strings.Contains(r.Warnings[0], "trailingSlash") || !strings.Contains(r.Warnings[1], "basePath") {
			t.Errorf("%v: %q", args, r.Warnings)
		}
	}
	// check fails on a mismatch that it is certain about, so that next build stops.
	r := checkURLs(t, root)
	if len(r.Warnings) != 0 || len(r.Diagnostics) != 2 || !strings.Contains(r.Diagnostics[0].Message, "trailingSlash") || !strings.Contains(r.Diagnostics[1].Message, "basePath") {
		t.Errorf("check: %v %q", r.Diagnostics, r.Warnings)
	}
	if _, stderr, code := cli(t, root, "check"); code != 1 || !strings.Contains(stderr, "MORPH500 next.config.ts sets basePath") {
		t.Errorf("check: %d %q", code, stderr)
	}
}

// Morph reads the config file that Next.js reads: next.config.js before next.config.ts.
func TestNextConfigChoice(t *testing.T) {
	root := app(t)
	write(t, root, "next.config.ts", "export default { trailingSlash: true }")
	write(t, root, "next.config.js", "module.exports = {}")
	write(t, root, "next.config.cjs", "module.exports = { basePath: '/docs' }")
	r := invoke(t, root, "check")
	if len(r.Warnings) != 1 || r.Warnings[0] != "Next.js reads next.config.js and ignores next.config.ts. Morph reads the same file. Remove the config files that Next.js ignores." {
		t.Fatal(r.Warnings)
	}
	if err := os.Remove(filepath.Join(root, "next.config.js")); err != nil {
		t.Fatal(err)
	}
	if r := checkURLs(t, root); len(r.Warnings) != 0 || len(r.Diagnostics) != 1 || !strings.HasPrefix(r.Diagnostics[0].Message, "next.config.ts sets trailingSlash: true") {
		t.Fatal(r.Diagnostics, r.Warnings)
	}
}

func TestCheckBasePath(t *testing.T) {
	root := app(t)
	write(t, root, "next.config.ts", "export default {\n  basePath: '/docs',\n};\n")
	r := checkURLs(t, root)
	want := contract.Diagnostic{Code: "MORPH500", Message: `next.config.ts sets basePath: "/docs", but morph.config.json sets "basePath": "". The generated client calls the wrong URLs and they fail with 404.`, Fix: `Set "basePath": "/docs" in morph.config.json and run morph generate.`}
	if len(r.Warnings) != 0 || len(r.Diagnostics) != 1 || r.Diagnostics[0] != want {
		t.Fatal(r.Diagnostics, r.Warnings)
	}
	// The other commands only warn, with the same text.
	if r := invoke(t, root, "generate"); len(r.Warnings) != 1 || r.Warnings[0] != want.Message+" "+want.Fix {
		t.Fatal(r.Warnings)
	}
	write(t, root, "morph.config.json", `{"basePath":"/docs"}`)
	if r := invoke(t, root, "check"); len(r.Warnings) != 0 {
		t.Fatal(r.Warnings)
	}
	// A value that morph.config.json does not accept gives no advice to copy it.
	write(t, root, "next.config.ts", "export default { basePath: '/~team' };\n")
	if r := invoke(t, root, "check"); len(r.Warnings) != 1 || r.Warnings[0] != `next.config.ts sets basePath: "/~team", which Morph does not support. Morph supports only basePath segments with letters, digits, "_" and "-", such as "/docs". The generated client calls the wrong URLs and they fail with 404.` {
		t.Fatal(r.Warnings)
	}
	// A value that check cannot read cannot be compared.
	write(t, root, "next.config.ts", "export default { basePath: process.env.BASE_PATH };\n")
	write(t, root, "morph.config.json", `{}`)
	if r := invoke(t, root, "check"); len(r.Warnings) != 1 || r.Warnings[0] != `Morph cannot read basePath in next.config.ts, so it cannot compare it with "basePath" in morph.config.json. Keep both equal: if they differ, the generated client calls the wrong URLs and they fail with 404. Morph reads a setting only as a literal in a plain object literal that the file exports, directly or through a const that the file uses nowhere else, with no spread, plugin call, condition, template substitution or other change of the object. The only other top-level statements can be imports and const, type and interface declarations. Code outside strings, template literals, regular expressions and comments must be ASCII, with no backslash, and U+2028 and U+2029 can appear only in strings and template literals. A slash right after }, !, of, await or yield makes the file unreadable, because it can be a division or start a regular expression.` {
		t.Fatal(r.Warnings)
	}
	// A base path in morph.config.json only.
	write(t, root, "next.config.ts", "export default {};\n")
	write(t, root, "morph.config.json", `{"basePath":"/docs"}`)
	want = contract.Diagnostic{Code: "MORPH500", Message: `morph.config.json sets "basePath": "/docs", but next.config.ts sets no basePath. The generated client calls the wrong URLs and they fail with 404.`, Fix: `Remove "basePath" from morph.config.json and run morph generate.`}
	if r := checkURLs(t, root); len(r.Warnings) != 0 || len(r.Diagnostics) != 1 || r.Diagnostics[0] != want {
		t.Fatal(r.Diagnostics, r.Warnings)
	}
	if r := invoke(t, root, "generate"); len(r.Warnings) != 1 || r.Warnings[0] != want.Message+" "+want.Fix {
		t.Fatal(r.Warnings)
	}
	// A config that can get basePath from elsewhere cannot be compared, in a spread or a plugin.
	for _, next := range []string{"export default { ...shared };\n", "export default withPlugin({});\n"} {
		write(t, root, "next.config.ts", next)
		if r := invoke(t, root, "check"); len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], `Morph cannot read basePath in next.config.ts`) {
			t.Fatal(next, r.Warnings)
		}
	}
	// A conditional spread, which the value can come from, is only a warning, for both settings.
	write(t, root, "next.config.ts", "export default {\n  ...(process.env.USE_DOCS === \"true\" ? { basePath: \"/docs\", trailingSlash: true } : {}),\n};\n")
	write(t, root, "morph.config.json", `{}`)
	if r := invoke(t, root, "check"); len(r.Diagnostics) != 0 || len(r.Warnings) != 2 || !strings.HasPrefix(r.Warnings[0], `Morph cannot read trailingSlash in next.config.ts`) || !strings.HasPrefix(r.Warnings[1], `Morph cannot read basePath in next.config.ts`) {
		t.Fatal(r.Diagnostics, r.Warnings)
	}
}

func TestInitFailedInstall(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" v0.1.2\ntool "+toolPath+"\n")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1"}}`)
	write(t, root, "pnpm-lock.yaml", "")
	// A failed install shows the output of the package manager.
	write(t, root, "pnpm", "#!/bin/sh\necho 'ERR_PNPM_FETCH_404' >&2\nexit 1\n")
	if err := os.Chmod(filepath.Join(root, "pnpm"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	const command = "pnpm add --save-exact @morphtools/core@0.1.2"
	if out, stderr, code := cli(t, root, "init"); code != 1 || out != "" || !strings.Contains(stderr, command) || !strings.Contains(stderr, "ERR_PNPM_FETCH_404") {
		t.Errorf("text: %d %q %q", code, out, stderr)
	}
	for _, partial := range []bool{false, true} {
		var want []string
		if partial {
			write(t, root, "pnpm", "#!/bin/sh\necho changed > pnpm-lock.yaml\nexit 1\n")
			want = []string{"pnpm-lock.yaml"}
		}
		out, stderr, code := cli(t, root, "init", "--json")
		var r setupReport
		// Only the output of the package manager goes to standard error. The error is in the report.
		if code != 1 || strings.TrimSpace(strings.ReplaceAll(stderr, "ERR_PNPM_FETCH_404", "")) != "" || json.Unmarshal([]byte(out), &r) != nil || !strings.Contains(r.Error, command) || !slices.Equal(r.Changes, want) {
			t.Errorf("partial %v: %d %q %q", partial, code, out, stderr)
		}
	}
}

// An init error goes to standard error, or with --json only to the JSON report.
func TestInitError(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := cli(t, dir, "init")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "Run morph init from the root of the Next.js app") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
	stdout, stderr, code = cli(t, dir, "init", "--json")
	var r setupReport
	if code != 1 || stderr != "" || json.Unmarshal([]byte(stdout), &r) != nil || !strings.Contains(r.Error, "package.json not found") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}

func TestWriteFailureAsksToRegenerate(t *testing.T) {
	root := app(t)
	invoke(t, root, "add", "GET", "/books")
	dir := filepath.Join(root, "src/morph")
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0755)
	var r report
	err := run(root, []string{"add", "GET", "/authors"}, nil, &r)
	if err == nil || !strings.Contains(err.Error(), "run morph generate again") {
		t.Fatal(err)
	}
}

func TestSetupEdgeCases(t *testing.T) {
	root := app(t)
	write(t, root, "go.mod", read(t, root, "go.mod")+"\ntool github.com/morphtools/morph/cmd/morph\n")
	// A byte order mark, CRLF line endings and no scripts object.
	write(t, root, "package.json", "\xEF\xBB\xBF{\r\n  \"name\": \"web\",\r\n  \"dependencies\": {\r\n    \"next\": \"16.5.1\",\r\n    \"@morphtools/core\": \"0.1.0\"\r\n  }\r\n}\r\n")
	write(t, root, "next.config.mjs", "export default {\n  trailingSlash: true,\n  experimental: { goRoutes: false },\n};\n")
	write(t, root, ".vscode/settings.json", " \n")
	shared := filepath.Join(t.TempDir(), "prettierignore")
	write(t, filepath.Dir(shared), "prettierignore", "dist\n")
	if err := os.Symlink(shared, filepath.Join(root, ".prettierignore")); err != nil {
		t.Fatal(err)
	}
	r, err := setupApp(root, setupOptions{workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Manual) != 2 || !strings.Contains(r.Manual[0], "goRoutes") || !strings.Contains(r.Manual[1], "symbolic link") {
		t.Fatalf("%q", r.Manual)
	}
	if read(t, root, ".prettierignore") != "dist\n" || !strings.HasPrefix(read(t, root, ".prettierignore"), "dist") {
		t.Fatal("changed the shared target")
	}
	if info, err := os.Lstat(filepath.Join(root, ".prettierignore")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("replaced the symbolic link")
	}
	pkg := read(t, root, "package.json")
	if !strings.HasPrefix(pkg, "\xEF\xBB\xBF{\r\n  \"name\": \"web\",\r\n  \"scripts\": {\r\n    \"dev\": \"morph dev\",") {
		t.Fatalf("%q", pkg)
	}
	if got := read(t, root, "morph.config.json"); got != "{\n  \"basePath\": \"\",\n  \"trailingSlash\": true,\n  \"adapters\": []\n}\n" {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(read(t, root, ".vscode/settings.json"), "GOPACKAGESDRIVER") {
		t.Fatal("settings.json not configured")
	}
	if _, err := loadConfig(root); err != nil {
		t.Fatal(err)
	}

	// An existing morph.config.json gets the trailing slash too.
	write(t, root, "morph.config.json", "{\n  \"adapters\": []\n}\n")
	if _, err := setupApp(root, setupOptions{workspace: root}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "morph.config.json"); got != "{\n  \"trailingSlash\": true,\n  \"adapters\": []\n}\n" {
		t.Fatalf("%q", got)
	}
}

// morph dev and morph watch stop when their first run fails, so their output asks to run a command
// again.
func TestFirstRunFailureWording(t *testing.T) {
	root := app(t)
	write(t, root, "src/app/api/posts/list.go", "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){return 1,nil}\n")
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\necho started > next-started\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, command := range []string{"dev", "watch"} {
		_, stderr, code := cli(t, root, command)
		if code != 1 || exists(root, "next-started") || !strings.Contains(stderr, "Bindings may be stale. Fix errors and run morph generate.") || !strings.Contains(stderr, "morph "+command) || !strings.Contains(stderr, "Fix them and start it again.\n") || strings.Contains(stderr, "save") || strings.Contains(stderr, "watcher") {
			t.Fatalf("%s: exit %d: %s", command, code, stderr)
		}
	}
}

// A config error at the start stops morph watch too, as the docs say.
func TestWatchStopsOnConfigError(t *testing.T) {
	root := app(t)
	write(t, root, configFile, "{\n")
	_, stderr, code := cli(t, root, "watch")
	if code != 1 || !strings.Contains(stderr, "MORPH500 morph.config.json: ") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestGoModInitOutput(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/api/list.go", "package route\n")
	log, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	old := os.Stderr
	os.Stderr = log
	defer func() { os.Stderr = old }()
	// A successful command prints nothing, so a tool that reads both streams of init --json gets one JSON object.
	if err := runCommand(root, "go", "mod", "init", "example.test/app"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(log.Name()); err != nil || len(data) != 0 {
		t.Fatalf("%v %q", err, data)
	}
	// A failed command shows the output of Go, without the go mod tidy suggestion.
	if err := runCommand(root, "go", "mod", "init", "example.test/app"); err == nil {
		t.Fatal("expected an error on the second init")
	}
	data, err := os.ReadFile(log.Name())
	if err != nil || !bytes.Contains(data, []byte("already exists")) || bytes.Contains(data, []byte("to add module")) || bytes.Contains(data, []byte("go mod tidy")) {
		t.Fatalf("%v %q", err, data)
	}
}

func TestStaleBindingsHint(t *testing.T) {
	root := rootApp(t)
	write(t, root, "src/app/api/posts/list.go", listPosts)
	for _, args := range [][]string{{"routes"}, {"add", "GET", "/x", "--dry-run"}, {"generate"}, {"check"}} {
		_, stderr, code := cli(t, root, args...)
		want := args[0] == "generate" || args[0] == "check"
		if code != 1 || !strings.Contains(stderr, "MORPH110") || strings.Contains(stderr, "Bindings may be stale") != want {
			t.Errorf("%v: exit %d, %q", args, code, stderr)
		}
	}
}

func TestGenerateReportsRemovals(t *testing.T) {
	const removed = "app/api/posts/route.go"
	for _, jsonOut := range []bool{true, false} {
		root := rootApp(t)
		write(t, root, "app/api/posts/list.go", listPosts)
		invoke(t, root, "generate")
		if err := os.Remove(filepath.Join(root, "app/api/posts/list.go")); err != nil {
			t.Fatal(err)
		}
		write(t, root, "app/api/items/list.go", listPosts)
		args := []string{"generate"}
		if jsonOut {
			args = append(args, "--json")
		}
		out, stderr, code := cli(t, root, args...)
		if code != 0 || stderr != "" || exists(root, removed) {
			t.Fatalf("%v: exit %d %q %q", args, code, out, stderr)
		}
		if jsonOut {
			var r report
			if json.Unmarshal([]byte(out), &r) != nil || !slices.Equal(r.Removed, []string{removed}) || slices.Contains(r.Changes, removed) || !slices.Contains(r.Changes, "morph/operations.ts") {
				t.Fatal(out)
			}
		} else if !strings.Contains(out, "Removed "+removed+"\n") || !strings.Contains(out, "morph/operations.ts\n") || strings.Count(out, removed) != 1 {
			t.Fatal(out)
		}
	}
}

// The text output of check names each stale file only in its diagnostic, never on a bare line.
func TestCheckTextNamesStaleFilesInDiagnostics(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	stdout, stderr, code := cli(t, root, "check")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "morph/operations.ts:1:1 MORPH301 Generated output is stale.\n") {
		t.Fatalf("exit %d %q %q", code, stdout, stderr)
	}
}

// A link to a file that Morph never writes does not stop generation. A refused link gets a fix
// that says what to do with it.
func TestLinksInTheAPIFolder(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, "shared/README.md", "notes\n")
	write(t, root, "shared/folder/notes.md", "notes\n")
	for name, target := range map[string]string{"app/api/posts/README.md": "../../../shared/README.md", "app/api/posts/layout.tsx": "missing.tsx"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	invoke(t, root, "generate")
	if err := os.Symlink("../../shared/folder", filepath.Join(root, "app/api/alias")); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := cli(t, root, "check", "--json")
	var r report
	if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Diagnostics) != 1 {
		t.Fatalf("exit %d %q", code, stdout)
	}
	want := contract.Diagnostic{
		Code:    "MORPH500",
		Message: "app/api/alias is a symbolic link to a folder. Morph does not follow links in app/api, so it cannot see the Go routes and the generated files in that folder.",
		Fix:     "Replace the link with a regular folder, or move the link out of app/api. Then run morph generate.",
	}
	if r.Diagnostics[0] != want {
		t.Fatalf("%+v", r.Diagnostics[0])
	}
}

// A linked Go file in the API folder stops every command with a link diagnostic before Morph removes
// the generated files of its operation. Before, the scan skipped it, and generate and init removed
// route.go and the client while check passed.
func TestLinkedGoFiles(t *testing.T) {
	const probe = "package route\nimport \"net/http\"\n// morph:GET\nfunc probe(*http.Request)(Thing,error){return Thing{},nil}\n"
	const thing = "package route\ntype Thing struct{ Name string `json:\"name\"` }\n"
	for _, c := range []struct{ link, target string }{
		{"app/api/probe/probe.go", "../../../outside/probe.go"}, // The operation
		{"app/api/probe/types.go", "../../../outside/types.go"}, // A helper: before, MORPH002 undefined: Thing
		{"app/api/probe/route.go", "../../../outside/route.go"}, // Before, MORPH103 handwritten route
	} {
		root := readyApp(t, rootApp(t))
		write(t, root, "app/api/probe/probe.go", probe)
		write(t, root, "app/api/probe/types.go", thing)
		invoke(t, root, "generate")
		name := filepath.Base(c.link)
		write(t, root, "outside/"+name, read(t, root, c.link))
		if err := os.Remove(filepath.Join(root, c.link)); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(c.target, filepath.Join(root, c.link)); err != nil {
			t.Fatal(err)
		}
		problem := c.link + " is a symbolic link. Morph reads the Go files in app/api and generates route.go and params.go there, and it does not read or write Go files through a link."
		const fix = "Replace the link with a regular copy of its target."
		for _, cmd := range []string{"generate", "check", "routes", "add"} {
			args, next := []string{cmd, "--json"}, "morph generate"
			if cmd == "add" {
				args, next = []string{cmd, "POST", "/probe", "--json"}, sameCommand
			}
			stdout, _, code := cli(t, root, args...)
			var r report
			if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Diagnostics) != 1 {
				t.Fatalf("%s %s: exit %d %q", c.link, cmd, code, stdout)
			}
			if d := r.Diagnostics[0]; d.Code != "MORPH500" || d.Message != problem || d.Fix != fix+" Then run "+next+"." {
				t.Fatalf("%s %s: %+v", c.link, cmd, d)
			}
		}
		stdout, _, code := cli(t, root, "init", "--json", "--no-agent-files")
		var r setupReport
		if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || r.Error != "" || len(r.Diagnostics) != 1 || r.Diagnostics[0] != (contract.Diagnostic{Code: "MORPH500", Message: problem, Fix: fix + " Then run morph init again."}) || len(r.Removed) != 0 {
			t.Fatalf("%s init: exit %d %q", c.link, code, stdout)
		}
		for _, generated := range []string{"app/api/probe/route.go", "morph/operations.ts"} {
			if generated != c.link && !strings.HasPrefix(read(t, root, generated), output.Marker) {
				t.Fatalf("%s: %s removed", c.link, generated)
			}
		}
	}
}

// init gives the fix of a refused link, as generate and check do. A linked app folder is refused also
// when the app has no operations and no generated files yet.
func TestInitLinkFix(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "tempDir/notes.md", "notes\n")
	write(t, root, "app/api/.keep", "")
	if err := os.Symlink("../../tempDir", filepath.Join(root, "app/api/dir")); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := cli(t, root, "init", "--json", "--no-agent-files")
	var r setupReport
	want := contract.Diagnostic{
		Code:    "MORPH500",
		Message: "app/api/dir is a symbolic link to a folder. Morph does not follow links in app/api, so it cannot see the Go routes and the generated files in that folder.",
		Fix:     "Replace the link with a regular folder, or move the link out of app/api. Then run morph init again.",
	}
	if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || r.Error != "" || len(r.Diagnostics) != 1 || r.Diagnostics[0] != want {
		t.Fatalf("exit %d %q", code, stdout)
	}
	_, stderr, code := cli(t, root, "init", "--no-agent-files")
	if code != 1 || !strings.Contains(stderr, "MORPH500 "+want.Message+"\n"+want.Fix+"\n") {
		t.Fatalf("exit %d %q", code, stderr)
	}

	root = readyApp(t, rootApp(t))
	if err := os.Rename(filepath.Join(root, "app"), filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("moved", filepath.Join(root, "app")); err != nil {
		t.Fatal(err)
	}
	linkedApp := "app is a symbolic link, and Morph does not read or write the Go routes in app/api through a link."
	for _, cmd := range []string{"check", "generate"} {
		stdout, _, code := cli(t, root, cmd, "--json")
		var r report
		if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Message != linkedApp {
			t.Fatalf("%s: exit %d %q", cmd, code, stdout)
		}
	}
	stdout, _, code = cli(t, root, "init", "--json", "--no-agent-files")
	r = setupReport{}
	if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Diagnostics) != 1 || r.Diagnostics[0] != (contract.Diagnostic{Code: "MORPH500", Message: linkedApp, Fix: "Replace the link with the folder that it points to. Then run morph init again."}) {
		t.Fatalf("init: exit %d %q", code, stdout)
	}
}

// A link without a target in place of a base folder is refused too, before Morph removes the
// generated files of a deleted route, and add does not switch to the src layout.
func TestDanglingBaseLinks(t *testing.T) {
	// A root app with src/app/api, which Next.js does not serve, as a link without a target.
	root := readyApp(t, rootApp(t))
	write(t, root, "app/api/old/list.go", listPosts)
	invoke(t, root, "generate")
	if err := os.Remove(filepath.Join(root, "app/api/old/list.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "src/app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(root, "src/app/api")); err != nil {
		t.Fatal(err)
	}
	const unserved = "src/app/api is a symbolic link, and Morph does not read or write the Go routes in src/app/api through a link."
	for _, cmd := range []string{"check", "generate"} {
		stdout, _, code := cli(t, root, cmd, "--json")
		var r report
		if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Message != unserved {
			t.Fatalf("%s: exit %d %q", cmd, code, stdout)
		}
	}
	for _, args := range [][]string{{"init", "--dry-run", "--json", "--no-agent-files"}, {"init", "--json", "--no-agent-files"}} {
		stdout, _, code := cli(t, root, args...)
		var r setupReport
		if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Removed) != 0 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Message != unserved {
			t.Fatalf("%v: exit %d %q", args, code, stdout)
		}
	}
	if !strings.HasPrefix(read(t, root, "app/api/old/route.go"), output.Marker) {
		t.Fatal("removed the generated route")
	}

	// A src app with a root app folder as a link without a target: add does not use src/app.
	root = readyApp(t, app(t))
	if err := os.Symlink("missing", filepath.Join(root, "app")); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := cli(t, root, "add", "GET", "/x", "--json")
	var r report
	if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Message != "app is a symbolic link, and Morph does not read or write the Go routes in app/api through a link." || exists(root, "src/app/api/x") {
		t.Fatalf("add: exit %d %q", code, stdout)
	}
}

// init refuses a link without a target in place of the root app folder of a src app before it
// writes any file: such a link sets the root layout, and the ESLint ignore and the AGENTS.md section
// of that layout are wrong for the app.
func TestInitLinkBeforeWrites(t *testing.T) {
	root := readyApp(t, app(t))
	write(t, root, "morph.config.json", "{}")
	const eslint = "export default defineConfig([\n  globalIgnores([\n    \".next/**\",\n  ]),\n]);\n"
	write(t, root, "eslint.config.mjs", eslint)
	if err := os.Symlink("missing", filepath.Join(root, "app")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "--dry-run", "--json"}, {"init", "--json"}} {
		stdout, _, code := cli(t, root, args...)
		var r setupReport
		if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Changes) != 0 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH500" {
			t.Fatalf("%v: exit %d %q", args, code, stdout)
		}
	}
	if read(t, root, "eslint.config.mjs") != eslint || exists(root, "AGENTS.md") {
		t.Fatal("init wrote files for the root layout")
	}
}

// In a root app, a link in place of src or src/app is refused before init removes generated files,
// also when src/app/api does not exist behind it: without a target, or with a target folder that
// has no api folder.
func TestUnservedParentLinks(t *testing.T) {
	for _, tc := range []struct{ link, target, folder string }{
		{"src/app", "missing", ""},
		{"src", "missing", ""},
		{"src", "real", "real"},
		{"src/app", "../real", "real"},
	} {
		root := readyApp(t, rootApp(t))
		write(t, root, "app/api/old/list.go", listPosts)
		invoke(t, root, "generate")
		if err := os.Remove(filepath.Join(root, "app/api/old/list.go")); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{path.Dir(tc.link), tc.folder} {
			if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(tc.target, filepath.Join(root, tc.link)); err != nil {
			t.Fatal(err)
		}
		message := tc.link + " is a symbolic link, and Morph does not read or write the Go routes in src/app/api through a link."
		for _, args := range [][]string{{"init", "--dry-run", "--json", "--no-agent-files"}, {"init", "--json", "--no-agent-files"}} {
			stdout, _, code := cli(t, root, args...)
			var r setupReport
			if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Removed) != 0 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH500" || r.Diagnostics[0].Message != message {
				t.Fatalf("%s -> %s %v: exit %d %q", tc.link, tc.target, args, code, stdout)
			}
		}
		for _, cmd := range []string{"check", "generate"} {
			stdout, _, code := cli(t, root, cmd, "--json")
			var r report
			if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 1 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Message != message {
				t.Fatalf("%s -> %s %s: exit %d %q", tc.link, tc.target, cmd, code, stdout)
			}
		}
		if !strings.HasPrefix(read(t, root, "app/api/old/route.go"), output.Marker) {
			t.Fatalf("%s -> %s: removed the generated route", tc.link, tc.target)
		}
	}
}

// A repeat of add for an operation with an integer parameter is the existing operation after the
// operation that gave it the type changes to morph:"bigint" or to uint64.
func TestAddRepeatAfterSiblingTypeChange(t *testing.T) {
	root := rootApp(t)
	const get = "package route\nimport \"net/http\"\ntype ByIdInput struct{ ID %s }\n// morph:GET\nfunc byId(r *http.Request, in ByIdInput)(bool,error){return true,nil}\n"
	write(t, root, "app/api/groups/[id]/byId.go", fmt.Sprintf(get, "int64 `path:\"id\"`"))
	invoke(t, root, "generate")
	first := invoke(t, root, "add", "DELETE", "/groups/[id]")
	if r := invoke(t, root, "add", "DELETE", "/groups/[id]"); !r.Add.Existing {
		t.Fatalf("%+v", r.Add)
	}
	for _, field := range []string{"int64 `path:\"id\" morph:\"bigint\"`", "uint64 `path:\"id\"`"} {
		write(t, root, "app/api/groups/[id]/byId.go", fmt.Sprintf(get, field))
		invoke(t, root, "generate")
		r := invoke(t, root, "add", "DELETE", "/groups/[id]")
		if !r.Add.Existing || r.Add.Source != first.Add.Source || r.Add.Example != "await api.groups.remove({ id: 1 })" {
			t.Fatalf("%s: %+v", field, r.Add)
		}
		invoke(t, root, "check")
	}
}

// add reuses the integer type of a path parameter and warns when a static route takes a name from
// a catch-all route. The generated route compiles and check passes.
func TestAddPathTypesAndCatchAllWarning(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/[id]/byId.go", "package route\nimport \"net/http\"\ntype ByIdInput struct{ ID int `path:\"id\"` }\n// morph:GET\nfunc byId(r *http.Request, in ByIdInput)(bool,error){return true,nil}\n")
	write(t, root, "app/api/files/[[...path]]/byPath.go", "package route\nimport \"net/http\"\ntype ByPathInput struct{ PathParams }\n// morph:GET\nfunc byPath(r *http.Request, in ByPathInput)(bool,error){return true,nil}\n")
	invoke(t, root, "generate")
	r := invoke(t, root, "add", "DELETE", "/posts/[id]")
	if r.Add.Example != "await api.posts.remove({ id: 1 })" || !strings.Contains(read(t, root, "app/api/posts/[id]/remove.go"), "ID int64 `path:\"id\"`") {
		t.Fatalf("%+v", r.Add)
	}
	invoke(t, root, "check")
	r = invoke(t, root, "add", "GET", "/files/archive", "--name", "list", "--dry-run")
	if len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], `/api/files/archive takes the name "archive" from the catch-all /api/files/[[...path]]`) {
		t.Fatal(r.Warnings)
	}
}

func TestInitPackageUpdateMessage(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" v0.1.2\ntool "+toolPath+"\n")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.1"}}`)
	write(t, root, "package-lock.json", "{}")
	if r, err := setupApp(root, setupOptions{workspace: root}); err != nil || len(r.Manual) != 0 {
		t.Fatal(err, r)
	}
	write(t, root, "node_modules/"+corePkg+"/package.json", `{"version":"0.1.1"}`)
	// A successful install prints nothing: its warnings are about the other dependencies of the app.
	write(t, root, "npm", "#!/bin/sh\necho 'npm warn ERESOLVE overriding peer dependency' >&2\necho 'added 1 package'\nexit 0\n")
	if err := os.Chmod(filepath.Join(root, "npm"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, stderr, code := cli(t, root, "init", "--workspace", ".")
	if code != 0 || stderr != "" || !strings.HasPrefix(out, "Updated Morph in ") || !strings.Contains(out, "npm install --save-exact @morphtools/core@0.1.2") {
		t.Fatalf("exit %d %q %q", code, out, stderr)
	}
}

func TestWebpackWarnings(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "package.json", `{"scripts":{"dev":"next dev --port 3001 --webpack","build":"next build --webpack --debug"},"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0"}}`)
	want := []string{
		`Go routes require Turbopack. Remove --webpack from the "dev" script in package.json.`,
		`Go routes require Turbopack. Remove --webpack from the "build" script in package.json.`,
	}
	for _, args := range [][]string{{"init", "--dry-run"}, {"init"}, {"init"}, {"check"}} {
		out, stderr, code := cli(t, root, append(args, "--json")...)
		var r report
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &r) != nil || !slices.Equal(r.Warnings, want) {
			t.Fatalf("%v: exit %d %q %q", args, code, out, stderr)
		}
	}
	if pkg := read(t, root, "package.json"); !strings.Contains(pkg, "morph dev --port 3001 --webpack") || !strings.Contains(pkg, "morph check && next build --webpack --debug") {
		t.Fatal(pkg)
	}
	write(t, root, "package.json", `{"scripts":{"dev":"morph dev --webpack-test","build":"next build && other --webpack","test":"next dev --webpack"}}`)
	if r := invoke(t, root, "check"); len(r.Warnings) != 0 {
		t.Fatal(r.Warnings)
	}
}

func TestMessagesWithBasePath(t *testing.T) {
	root := app(t)
	write(t, root, "next.config.ts", "export default {\n  basePath: '/docs',\n};\n")
	write(t, root, "morph.config.json", `{"basePath":"/docs"}`)
	invoke(t, root, "add", "POST", "/books", "--name", "save")
	// A message names the URL that Next.js serves, with the base path, but a file path stays as it is.
	var r report
	if err := run(root, []string{"add", "POST", "/books", "--name", "other"}, nil, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Message != "route conflicts with POST /docs/api/books, the operation books.save in src/app/api/books/save.go." {
		t.Fatal(r.Diagnostics)
	}
	if got := apiURL.ReplaceAllString("/api/a (/api/b) app/api/c /apix", "${1}/docs/api"); got != "/docs/api/a (/docs/api/b) app/api/c /apix" {
		t.Fatal(got)
	}
}
