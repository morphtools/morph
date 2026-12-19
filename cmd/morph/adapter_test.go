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

// releaseApp is an app without Go routes whose go.mod requires a Morph release, so morph adapter
// installs packages at that version.
func releaseApp(t *testing.T, dir string) string {
	t.Helper()
	write(t, dir, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" v0.1.2\ntool "+toolPath+"\n")
	write(t, dir, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.2"}}`)
	return dir
}

// fakeInstall replaces the package manager: it records each command and writes deps as the
// dependencies of package.json.
func fakeInstall(t *testing.T, root string, calls *[]string, deps func(command string) string) func(dir, name string, args ...string) error {
	return func(dir, name string, args ...string) error {
		command := strings.Join(append([]string{name}, args...), " ")
		if dir != root {
			t.Errorf("%s runs in %s, want %s", command, dir, root)
		}
		*calls = append(*calls, command)
		write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.2"`+deps(command)+`}}`)
		return nil
	}
}

func TestAdapterAddAndRemove(t *testing.T) {
	root := releaseApp(t, t.TempDir())
	write(t, root, "pnpm-lock.yaml", "")
	var calls []string
	run := fakeInstall(t, root, &calls, func(command string) string {
		if strings.HasPrefix(command, "pnpm add") {
			return `,"@morphtools/tanstack":"0.1.2","@tanstack/react-query":"5.0.0"`
		}
		return `,"@tanstack/react-query":"5.0.0"`
	})
	const install = "pnpm add --save-exact @morphtools/tanstack@0.1.2 @tanstack/react-query"

	preview, notes, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"tanstack"}, dryRun: true}, run)
	if err != nil || len(preview.Diagnostics) > 0 || len(calls) > 0 || exists(root, configFile) {
		t.Fatal(err, preview, calls)
	}
	if !slices.Equal(preview.Changes, []string{install, configFile}) || !slices.Equal(notes, []string{"Dry run. No files written."}) {
		t.Fatal(preview.Changes, notes)
	}

	r, notes, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"tanstack"}}, run)
	if err != nil || len(r.Diagnostics) > 0 || !slices.Equal(calls, []string{install}) {
		t.Fatal(err, r, calls)
	}
	if !slices.Equal(r.Changes, []string{install, "package.json", configFile}) || !slices.Equal(notes, []string{"Enabled adapter tanstack."}) {
		t.Fatal(r.Changes, notes)
	}
	if got := read(t, root, configFile); got != "{\n  \"adapters\": [\"tanstack\"]\n}\n" {
		t.Fatalf("%q", got)
	}
	invoke(t, root, "check")

	// A second run changes nothing.
	r, notes, err = runAdapter(root, adapterArgs{sub: "add", names: []string{"tanstack"}}, run)
	if err != nil || len(r.Changes) > 0 || len(calls) != 1 || !slices.Equal(notes, []string{"Adapter tanstack is already enabled."}) {
		t.Fatal(err, r, calls, notes)
	}

	r, _, err = runAdapter(root, adapterArgs{sub: "list"}, run)
	want := []adapterStatus{
		{Name: "tanstack", Enabled: true, Package: "@morphtools/tanstack", Declared: true, Peer: "@tanstack/react-query"},
		{Name: "swr", Package: "@morphtools/swr", Peer: "swr"},
	}
	if err != nil || !slices.Equal(r.Adapters, want) || len(r.Warnings) > 0 {
		t.Fatal(err, r)
	}

	r, notes, err = runAdapter(root, adapterArgs{sub: "remove", names: []string{"tanstack"}}, run)
	if err != nil || len(r.Diagnostics) > 0 || calls[len(calls)-1] != "pnpm remove @morphtools/tanstack" {
		t.Fatal(err, r, calls)
	}
	if !slices.Equal(r.Changes, []string{configFile, "pnpm remove @morphtools/tanstack", "package.json"}) || !slices.Equal(notes, []string{"Disabled adapter tanstack."}) {
		t.Fatal(r, notes)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "does not uninstall @tanstack/react-query") {
		t.Fatal(r.Warnings)
	}
	if got := read(t, root, configFile); got != "{\n  \"adapters\": []\n}\n" {
		t.Fatalf("%q", got)
	}
	invoke(t, root, "check")
	r, notes, err = runAdapter(root, adapterArgs{sub: "remove", names: []string{"tanstack"}}, run)
	if err != nil || len(r.Changes)+len(r.Removed) > 0 || !slices.Equal(notes, []string{"Adapter tanstack is not enabled."}) {
		t.Fatal(err, r, notes)
	}
}

// A failed install leaves morph.config.json as it was, so check still passes.
func TestAdapterFailedInstall(t *testing.T) {
	root := releaseApp(t, t.TempDir())
	write(t, root, "package-lock.json", "{}")
	const config = "{\n  \"basePath\": \"\",\n  \"adapters\": []\n}\n"
	write(t, root, configFile, config)
	run := func(dir, name string, args ...string) error {
		write(t, root, "package-lock.json", `{"changed":true}`)
		return errors.New("npm install failed")
	}
	r, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}}, run)
	if err == nil || !strings.Contains(err.Error(), "morph.config.json did not change") || !slices.Equal(r.Changes, []string{"package-lock.json"}) {
		t.Fatal(err, r.Changes)
	}
	if read(t, root, configFile) != config {
		t.Fatal("config changed")
	}
	invoke(t, root, "check")
}

// In a monorepo, the adapter goes into the package.json of the app even when the workspace root has
// it, because the generated client imports it from the app. The peer library comes from the root.
func TestAdapterMonorepo(t *testing.T) {
	workspace := t.TempDir()
	root := releaseApp(t, workspace+"/apps/web")
	write(t, workspace, "pnpm-lock.yaml", "")
	write(t, workspace, "node_modules/@morphtools/swr/package.json", `{"version":"0.1.2"}`)
	write(t, workspace, "node_modules/swr/package.json", `{"version":"2.3.0"}`)
	write(t, root, configFile, "{\"basePath\": \"\", \"adapters\": [\"tanstack\"]}")
	var calls []string
	run := fakeInstall(t, root, &calls, func(string) string { return `,"@morphtools/swr":"0.1.2"` })
	r, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}}, run)
	// The listed tanstack has no package, so generation fails, but the config keeps both.
	if err == nil || !strings.Contains(err.Error(), "morph adapter add tanstack") || !slices.Equal(calls, []string{"pnpm add --save-exact @morphtools/swr@0.1.2"}) {
		t.Fatal(err, r, calls)
	}
	if got := read(t, root, configFile); got != "{\"basePath\": \"\", \"adapters\": [\"tanstack\", \"swr\"]}" {
		t.Fatalf("%q", got)
	}
	r, _, _ = runAdapter(root, adapterArgs{sub: "list"}, run)
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "pnpm exec morph adapter add tanstack") || r.Adapters[1].PeerVersion != "2.3.0" {
		t.Fatal(r)
	}
}

// With a local copy of Morph in go.mod, morph adapter cannot choose the npm version. An adapter
// that the app already declares still works, and the generated files follow the config.
func TestAdapterLocalCopy(t *testing.T) {
	root := readyApp(t, app(t))
	write(t, root, "package-lock.json", "{}")
	var calls []string
	run := func(dir, name string, args ...string) error {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		return nil
	}
	if _, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}}, run); err == nil || !strings.Contains(err.Error(), "local copy") || len(calls) > 0 {
		t.Fatal(err, calls)
	}
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0","@morphtools/swr":"0.1.0","swr":"2.3.0"}}`)
	invoke(t, root, "add", "GET", "/books")
	preview, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}, dryRun: true}, run)
	if err != nil || len(preview.Diagnostics) > 0 || !slices.Equal(preview.Changes, []string{configFile, "src/morph/swr.ts"}) || exists(root, "src/morph/swr.ts") || exists(root, configFile) {
		t.Fatal(err, preview)
	}
	r, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}}, run)
	if err != nil || len(r.Diagnostics) > 0 || !slices.Equal(r.Changes, preview.Changes) || !exists(root, "src/morph/swr.ts") || len(calls) > 0 {
		t.Fatal(err, r, calls)
	}
	invoke(t, root, "check")
	preview, _, err = runAdapter(root, adapterArgs{sub: "remove", names: []string{"swr"}, dryRun: true}, run)
	if err != nil || !slices.Equal(preview.Changes, []string{configFile, "npm uninstall @morphtools/swr"}) || !slices.Equal(preview.Removed, []string{"src/morph/swr.ts"}) || len(calls) > 0 {
		t.Fatal(err, preview, calls)
	}
	r, _, err = runAdapter(root, adapterArgs{sub: "remove", names: []string{"swr"}}, run)
	if err != nil || !slices.Equal(r.Removed, preview.Removed) || exists(root, "src/morph/swr.ts") || !slices.Equal(calls, []string{"npm uninstall @morphtools/swr"}) {
		t.Fatal(err, r, calls)
	}
	invoke(t, root, "check")
}

func TestAdapterArgs(t *testing.T) {
	root := app(t)
	for _, args := range [][]string{
		{"adapter", "add", "react-query", "--json"},
		{"adapter", "add", "--json"},
		{"adapter", "enable", "swr", "--json"},
		{"adapter", "list", "swr", "--json"},
		{"adapter", "list", "--dry-run", "--json"},
		{"adapter", "add", "swr", "--force", "--json"},
	} {
		stdout, stderr, code := cli(t, root, args...)
		var r report
		if code != 2 || stderr != "" || json.Unmarshal([]byte(stdout), &r) != nil || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH402" {
			t.Errorf("%v: %d %q %q", args, code, stdout, stderr)
		}
	}
	if _, stderr, code := cli(t, root, "adapter", "add", "react-query"); code != 2 || !strings.Contains(stderr, `unknown adapter "react-query"`) {
		t.Errorf("%d %q", code, stderr)
	}
	a, err := parseAdapterArgs([]string{"--dry-run", "add", "swr", "tanstack", "swr"})
	if err != nil || a.sub != "add" || !a.dryRun || !slices.Equal(a.names, []string{"swr", "tanstack"}) {
		t.Fatal(a, err)
	}
	stdout, _, code := cli(t, root, "adapter")
	if code != 0 || stdout != "tanstack  disabled  @morphtools/tanstack not installed  @tanstack/react-query not installed\nswr       disabled  @morphtools/swr not installed  swr not installed\n" {
		t.Fatalf("%d %q", code, stdout)
	}
	stdout, _, code = cli(t, root, "adapter", "list", "--json")
	var r report
	if code != 0 || json.Unmarshal([]byte(stdout), &r) != nil || len(r.Adapters) != 2 || len(r.Diagnostics) != 0 {
		t.Fatalf("%d %q", code, stdout)
	}
	// An app without the Morph tool gets an error, not a change.
	stdout, _, code = cli(t, root, "adapter", "add", "swr", "--json")
	if code != 1 || json.Unmarshal([]byte(stdout), &r) != nil || len(r.Diagnostics) != 1 || !strings.Contains(r.Diagnostics[0].Message, "does not declare the Morph tool") {
		t.Fatalf("%d %q", code, stdout)
	}
	if _, err := os.Stat(root + "/" + configFile); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// After a failed generation, the same command finishes the work. A repeat with current files
// changes nothing.
func TestAdapterRetryAfterFailedGeneration(t *testing.T) {
	root := readyApp(t, app(t))
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0","@morphtools/swr":"0.1.0","swr":"2.3.0"}}`)
	invoke(t, root, "add", "GET", "/books")
	const broken = "src/app/api/maps/list.go"
	write(t, root, broken, "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(map[string]string,error){return nil,nil}\n")
	run := func(dir, name string, args ...string) error {
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil
	}
	add := adapterArgs{sub: "add", names: []string{"swr"}}
	r, _, err := runAdapter(root, add, run)
	if err != nil || len(r.Diagnostics) == 0 || !slices.Equal(r.Changes, []string{configFile}) || exists(root, "src/morph/swr.ts") {
		t.Fatal(err, r)
	}
	if err := os.RemoveAll(filepath.Join(root, "src/app/api/maps")); err != nil {
		t.Fatal(err)
	}
	r, notes, err := runAdapter(root, add, run)
	if err != nil || len(r.Diagnostics) > 0 || !slices.Equal(r.Changes, []string{"src/morph/swr.ts"}) || !slices.Equal(notes, []string{"Adapter swr is already enabled."}) {
		t.Fatal(err, r, notes)
	}
	invoke(t, root, "check")
	if r, _, err = runAdapter(root, add, run); err != nil || len(r.Changes)+len(r.Removed)+len(r.Diagnostics) > 0 {
		t.Fatal(err, r)
	}
}

// remove uninstalls an adapter whose installed version differs from the Go tool. The version of
// the other Morph packages still counts.
func TestAdapterRemoveVersionMismatch(t *testing.T) {
	root := releaseApp(t, t.TempDir())
	write(t, root, "package-lock.json", "{}")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.2","@morphtools/swr":"0.1.1"}}`)
	write(t, root, "node_modules/@morphtools/swr/package.json", `{"version":"0.1.1"}`)
	write(t, root, configFile, `{"adapters": ["swr"]}`)
	var calls []string
	run := fakeInstall(t, root, &calls, func(string) string { return "" })
	r, _, err := runAdapter(root, adapterArgs{sub: "remove", names: []string{"swr"}}, run)
	if err != nil || len(r.Diagnostics) > 0 || !slices.Equal(calls, []string{"npm uninstall @morphtools/swr"}) {
		t.Fatal(err, r, calls)
	}
	write(t, root, "node_modules/@morphtools/core/package.json", `{"version":"0.1.1"}`)
	r, _, err = runAdapter(root, adapterArgs{sub: "add", names: []string{"tanstack"}}, fakeInstall(t, root, &calls, func(string) string { return `,"@morphtools/tanstack":"0.1.2","@tanstack/react-query":"5.0.0"` }))
	if err != nil || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH502" {
		t.Fatal(err, r)
	}
}

// The config is read again after the package manager runs, so a change from another command in
// that time stays.
func TestAdapterKeepsConcurrentConfigChange(t *testing.T) {
	root := releaseApp(t, t.TempDir())
	write(t, root, "package-lock.json", "{}")
	write(t, root, configFile, "{\n  \"adapters\": []\n}\n")
	run := func(dir, name string, args ...string) error {
		write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.2","@morphtools/tanstack":"0.1.2","@tanstack/react-query":"5.0.0","@morphtools/swr":"0.1.2","swr":"2.3.0"}}`)
		write(t, root, configFile, "{\n  \"adapters\": [\"tanstack\"]\n}\n")
		return nil
	}
	if _, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}}, run); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, configFile); got != "{\n  \"adapters\": [\"tanstack\", \"swr\"]\n}\n" {
		t.Fatalf("%q", got)
	}
}

// A command that does not change the list of adapters does not rewrite the config.
func TestAdapterKeepsConfigLayout(t *testing.T) {
	root := releaseApp(t, t.TempDir())
	write(t, root, "package-lock.json", "{}")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.2","@morphtools/swr":"0.1.2","swr":"2.3.0"}}`)
	const listed = "{\n  \"adapters\": [\n    \"swr\"\n  ]\n}\n"
	write(t, root, configFile, listed)
	var calls []string
	run := fakeInstall(t, root, &calls, func(string) string { return "" })
	if r, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}}, run); err != nil || len(r.Changes) > 0 || read(t, root, configFile) != listed {
		t.Fatal(err, r, read(t, root, configFile))
	}
	const unlisted = "{\n  \"basePath\": \"\"\n}\n"
	write(t, root, configFile, unlisted)
	r, _, err := runAdapter(root, adapterArgs{sub: "remove", names: []string{"swr"}}, run)
	if err != nil || slices.Contains(r.Changes, configFile) || read(t, root, configFile) != unlisted || !slices.Equal(calls, []string{"npm uninstall @morphtools/swr"}) {
		t.Fatal(err, r, calls)
	}
}

// Like generate, morph adapter warns when the URL settings of next.config and morph.config.json
// differ, because the generated adapter calls then fail.
func TestAdapterURLSettings(t *testing.T) {
	root := readyApp(t, app(t))
	write(t, root, "package-lock.json", "{}")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.0","@morphtools/swr":"0.1.0","swr":"2.3.0"}}`)
	write(t, root, "next.config.mjs", "export default {\n  experimental: { goRoutes: true },\n  basePath: '/docs',\n  trailingSlash: true,\n};\n")
	invoke(t, root, "add", "GET", "/books")
	run := func(dir, name string, args ...string) error {
		t.Fatalf("unexpected command %s %v", name, args)
		return nil
	}
	for _, dryRun := range []bool{true, false} {
		r, _, err := runAdapter(root, adapterArgs{sub: "add", names: []string{"swr"}, dryRun: dryRun}, run)
		if err != nil || len(r.Diagnostics) > 0 || !slices.ContainsFunc(r.Warnings, func(w string) bool { return strings.Contains(w, "trailingSlash: true") }) || !slices.ContainsFunc(r.Warnings, func(w string) bool { return strings.Contains(w, "basePath: \"/docs\"") }) {
			t.Fatal(dryRun, err, r)
		}
	}
}
