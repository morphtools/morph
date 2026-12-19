package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// upgradeApp is an app with Morph v0.1.2: core in dependencies and swr in devDependencies, both
// installed, and pnpm as the package manager.
func upgradeApp(t *testing.T, goVersion, npmVersion string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" "+goVersion+"\ntool "+toolPath+"\n")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"`+npmVersion+`"},"devDependencies":{"@morphtools/swr":"`+npmVersion+`"}}`)
	write(t, root, "pnpm-lock.yaml", "")
	installNpm(t, root, "core", npmVersion)
	installNpm(t, root, "swr", npmVersion)
	return root
}

func installNpm(t *testing.T, root, name, version string) {
	t.Helper()
	write(t, root, "node_modules/@morphtools/"+name+"/package.json", `{"version":"`+version+`"}`)
}

// fakeUpgrade replaces the package manager and Go. installs maps a command to the packages that it
// installs, as name@version. go get writes the version to go.mod.
func fakeUpgrade(t *testing.T, root string, calls *[]string, installs map[string][]string, fail string) func(dir, name string, args ...string) error {
	return func(dir, name string, args ...string) error {
		command := strings.Join(append([]string{name}, args...), " ")
		*calls = append(*calls, command)
		if command == fail {
			return errors.New("failed")
		}
		for _, p := range installs[command] {
			n, v, _ := strings.Cut(p, "@")
			installNpm(t, root, n, v)
			write(t, root, "pnpm-lock.yaml", command)
		}
		if v, ok := strings.CutPrefix(command, "go get -tool "+toolPath+"@"); ok {
			write(t, root, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" "+v+"\ntool "+toolPath+"\n")
		}
		return nil
	}
}

const (
	coreLatest = "pnpm add --save-exact @morphtools/core@latest"
	swrLatest  = "pnpm add -D --save-exact @morphtools/swr@latest"
	goGet013   = "go get -tool " + toolPath + "@v0.1.3"
)

func TestUpgradeLatest(t *testing.T) {
	root := upgradeApp(t, "v0.1.2", "0.1.2")
	var calls []string
	run := fakeUpgrade(t, root, &calls, map[string][]string{coreLatest: {"core@0.1.3"}, swrLatest: {"swr@0.1.3"}}, "")

	preview, err := runUpgrade(root, upgradeOptions{dryRun: true, run: run})
	if err != nil || len(calls) > 0 || preview.To != "" || !slices.Equal(preview.Changes, []string{coreLatest, swrLatest}) || len(preview.Warnings) != 1 {
		t.Fatal(err, calls, preview)
	}

	r, err := runUpgrade(root, upgradeOptions{run: run})
	if err != nil || !slices.Equal(calls, []string{coreLatest, swrLatest, goGet013}) {
		t.Fatal(err, calls)
	}
	if r.From != "v0.1.2" || r.To != "v0.1.3" || !slices.Equal(r.Changes, []string{coreLatest, "pnpm-lock.yaml", swrLatest, goGet013, "go.mod"}) || len(r.Warnings) > 0 {
		t.Fatalf("%+v", r)
	}

	// At the latest release, upgrade asks the package manager again and leaves go.mod alone.
	calls = nil
	r, err = runUpgrade(root, upgradeOptions{run: run})
	if err != nil || !slices.Equal(calls, []string{coreLatest, swrLatest}) || r.From != "v0.1.3" || r.To != "v0.1.3" {
		t.Fatal(err, calls, r)
	}
}

// When the package manager keeps an adapter at another version, upgrade installs it at the version
// of core, so all Morph packages and the Go tool match.
func TestUpgradeAlignsAdapters(t *testing.T) {
	root := upgradeApp(t, "v0.1.2", "0.1.2")
	var calls []string
	const swrExact = "pnpm add -D --save-exact @morphtools/swr@0.1.3"
	run := fakeUpgrade(t, root, &calls, map[string][]string{coreLatest: {"core@0.1.3"}, swrExact: {"swr@0.1.3"}}, "")
	r, err := runUpgrade(root, upgradeOptions{run: run})
	if err != nil || !slices.Equal(calls, []string{coreLatest, swrLatest, swrExact, goGet013}) || r.To != "v0.1.3" {
		t.Fatal(err, calls, r)
	}
}

func TestUpgradeToVersion(t *testing.T) {
	root := upgradeApp(t, "v0.1.2", "0.1.2")
	var calls []string
	const core, swr = "pnpm add --save-exact @morphtools/core@0.1.3", "pnpm add -D --save-exact @morphtools/swr@0.1.3"
	run := fakeUpgrade(t, root, &calls, map[string][]string{core: {"core@0.1.3"}, swr: {"swr@0.1.3"}}, "")

	preview, err := runUpgrade(root, upgradeOptions{version: "0.1.3", dryRun: true, run: run})
	if err != nil || len(calls) > 0 || preview.To != "v0.1.3" || !slices.Equal(preview.Changes, []string{core, swr, goGet013}) {
		t.Fatal(err, calls, preview)
	}
	r, err := runUpgrade(root, upgradeOptions{version: "0.1.3", run: run})
	if err != nil || !slices.Equal(calls, []string{core, swr, goGet013}) || r.To != "v0.1.3" {
		t.Fatal(err, calls, r)
	}
	// The same version again runs nothing.
	calls = nil
	if r, err := runUpgrade(root, upgradeOptions{version: "0.1.3", run: run}); err != nil || len(calls) > 0 || len(r.Changes) > 0 {
		t.Fatal(err, calls, r)
	}
}

// A latest release older than go.mod, as after a prerelease, does not move Morph back.
func TestUpgradeKeepsNewerRelease(t *testing.T) {
	root := upgradeApp(t, "v0.2.0-rc.1", "0.2.0-rc.1")
	var calls []string
	const core, swr = "pnpm add --save-exact @morphtools/core@0.2.0-rc.1", "pnpm add -D --save-exact @morphtools/swr@0.2.0-rc.1"
	run := fakeUpgrade(t, root, &calls, map[string][]string{
		coreLatest: {"core@0.1.9"}, swrLatest: {"swr@0.1.9"},
		core: {"core@0.2.0-rc.1"}, swr: {"swr@0.2.0-rc.1"},
	}, "")
	r, err := runUpgrade(root, upgradeOptions{run: run})
	if err != nil || !slices.Equal(calls, []string{coreLatest, swrLatest, core, swr}) || r.To != "v0.2.0-rc.1" {
		t.Fatal(err, calls, r)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "pnpm exec morph upgrade 0.1.9") {
		t.Fatal(r.Warnings)
	}
}

func TestUpgradeGoGetFails(t *testing.T) {
	root := upgradeApp(t, "v0.1.2", "0.1.2")
	var calls []string
	run := fakeUpgrade(t, root, &calls, map[string][]string{coreLatest: {"core@0.1.3"}, swrLatest: {"swr@0.1.3"}}, goGet013)
	r, err := runUpgrade(root, upgradeOptions{run: run})
	// go.mod still requires v0.1.2, so the report does not name v0.1.3.
	if err == nil || !strings.Contains(err.Error(), "Run "+goGet013+", then run pnpm exec morph init") || !slices.Contains(r.Changes, swrLatest) || r.To != "" {
		t.Fatal(err, r)
	}
}

// In a Go workspace, another module can make Go use another release than go.mod requires. Then
// upgrade stops before morph init.
func TestUpgradeWorkspaceRelease(t *testing.T) {
	for _, tc := range []struct {
		version, work string
		ok            bool
	}{
		{"", "", true},
		{"v0.1.3", "/repo/go.work", true},
		{"v0.1.4", "/repo/go.work", false},
	} {
		root := upgradeApp(t, "v0.1.2", "0.1.2")
		var calls []string
		run := fakeUpgrade(t, root, &calls, map[string][]string{coreLatest: {"core@0.1.3"}, swrLatest: {"swr@0.1.3"}}, "")
		selected := func(string) (string, string, error) { return tc.version, tc.work, nil }
		r, err := runUpgrade(root, upgradeOptions{run: run, selected: selected})
		if tc.ok != (err == nil) || !slices.Contains(calls, goGet013) {
			t.Fatal(tc, err, calls)
		}
		if !tc.ok && (!strings.Contains(err.Error(), "the Go workspace /repo/go.work makes Go use Morph v0.1.4") || r.To != "v0.1.3") {
			t.Fatal(err, r)
		}
	}
}

func TestSelectedMorph(t *testing.T) {
	t.Setenv("GOWORK", "")
	root := t.TempDir()
	app := filepath.Join(root, "app")
	write(t, app, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" v0.1.2\n")
	if version, work, err := selectedMorph(app); err != nil || version != "" || work != "" {
		t.Fatal(version, work, err)
	}
	write(t, root, "morph/go.mod", "module "+modulePath+"\ngo 1.27\n")
	write(t, root, "go.work", "go 1.27\nuse ./app\nreplace "+modulePath+" => ./morph\n")
	version, work, err := selectedMorph(app)
	if err != nil || version != "v0.1.2 => ./morph" || work != filepath.Join(root, "go.work") {
		t.Fatal(version, work, err)
	}
	// The error keeps the explanation of Go, so the user can fix the workspace.
	t.Setenv("GOFLAGS", "-mod=mod")
	if _, _, err := selectedMorph(app); err == nil || !strings.Contains(err.Error(), "-mod may only be set to readonly or vendor when in workspace mode") {
		t.Fatal(err)
	}
}

func TestUpgradeFailedInstall(t *testing.T) {
	root := upgradeApp(t, "v0.1.2", "0.1.2")
	var calls []string
	run := fakeUpgrade(t, root, &calls, nil, coreLatest)
	if _, err := runUpgrade(root, upgradeOptions{run: run}); err == nil || !strings.Contains(err.Error(), "go.mod did not change") || len(calls) != 1 {
		t.Fatal(err, calls)
	}
}

func TestUpgradeNeedsRelease(t *testing.T) {
	never := func(dir, name string, args ...string) error {
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil
	}
	root := upgradeApp(t, "v0.1.2", "0.1.2")
	write(t, root, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" v0.1.2\nreplace "+modulePath+" => ../morph\ntool "+toolPath+"\n")
	if _, err := runUpgrade(root, upgradeOptions{run: never}); err == nil || !strings.Contains(err.Error(), "local copy") {
		t.Fatal(err)
	}

	root = upgradeApp(t, "v0.1.2", "0.1.2")
	write(t, root, "node_modules/@morphtools/core/package.json", "")
	if _, err := runUpgrade(root, upgradeOptions{run: never}); err == nil || !strings.Contains(err.Error(), "Run pnpm install first") {
		t.Fatal(err)
	}

	// An install without devDependencies leaves out the swr adapter, so upgrade could not move it.
	root = upgradeApp(t, "v0.1.2", "0.1.2")
	write(t, root, "node_modules/@morphtools/swr/package.json", "")
	if _, err := runUpgrade(root, upgradeOptions{run: never}); err == nil || !strings.Contains(err.Error(), "version of @morphtools/swr") {
		t.Fatal(err)
	}

	root = upgradeApp(t, "v0.1.2", "0.1.2")
	write(t, root, "go.mod", "module example.test/app\ngo 1.27\n")
	if _, err := runUpgrade(root, upgradeOptions{run: never}); err == nil || !strings.Contains(err.Error(), "Run morph init first") {
		t.Fatal(err)
	}
}

func TestParseUpgradeArgs(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		version string
		dryRun  bool
		err     string
	}{
		{nil, "", false, ""},
		{[]string{"--json", "v0.1.3", "--dry-run"}, "0.1.3", true, ""},
		{[]string{"0.2.0-rc.1"}, "0.2.0-rc.1", false, ""},
		{[]string{"latest"}, "", false, "not a Morph release"},
		{[]string{"0.1.3", "0.1.4"}, "", false, "unexpected arguments"},
		{[]string{"--force"}, "", false, "unknown option"},
	} {
		opts, err := parseUpgradeArgs(tc.args)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%v: %v", tc.args, err)
			}
			continue
		}
		if err != nil || opts.version != tc.version || opts.dryRun != tc.dryRun {
			t.Errorf("%v: %+v %v", tc.args, opts, err)
		}
	}
}

func TestUpgradeUsageErrorJSON(t *testing.T) {
	root := upgradeApp(t, "v0.1.2", "0.1.2")
	stdout, stderr, code := cli(t, root, "upgrade", "next", "--json")
	var r upgradeReport
	if code != 2 || stderr != "" || json.Unmarshal([]byte(stdout), &r) != nil || !strings.Contains(r.Error, "not a Morph release") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}
