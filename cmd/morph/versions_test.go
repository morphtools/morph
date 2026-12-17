package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSetupUnknownInstalledVersions(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" v0.1.2\ntool "+toolPath+"\n")
	write(t, root, "yarn.lock", "")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"0.1.1"},"devDependencies":{"@morphtools/swr":"0.1.1"}}`)
	opts := setupOptions{workspace: root, run: func(dir, name string, args ...string) error {
		t.Fatalf("unexpected command: %s %v", name, args)
		return nil
	}}
	if r, err := setupApp(root, opts); err != nil || len(r.Manual) != 0 {
		t.Fatal(err, r)
	}
	if r, err := setupApp(root, opts); err != nil || len(r.Changes) != 0 {
		t.Fatal(err, r)
	}
	invoke(t, root, "check")
}

func TestVersionFix(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		got, want string
		upgrade   bool
	}{
		{"0.1.10", "v0.1.2", true},
		{"0.1.2", "v0.1.10", false},
		{"0.1.2", "v0.1.2-rc.1", true},
		{"0.1.2-rc.1", "v0.1.2", false},
		{"0.1.2-rc.10", "v0.1.2-rc.2", true},
		{"workspace:*", "v0.1.2", false},
	} {
		write(t, root, "node_modules/"+corePkg+"/package.json", `{"version":"`+tc.got+`"}`)
		ds := (packageJSON{}).versionDiagnostics(root, tc.want)
		if len(ds) != 1 || !strings.Contains(ds[0].Fix, "morph init") || strings.Contains(ds[0].Fix, "go get -tool "+toolPath+"@v"+tc.got) != tc.upgrade {
			t.Errorf("%+v: %+v", tc, ds)
		}
	}
}

func TestGenerateStopsOnVersionMismatch(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "go.mod", "module web\ngo 1.27\nrequire "+modulePath+" v0.1.2\ntool "+toolPath+"\n")
	write(t, root, "app/api/posts/list.go", listPosts)
	for _, version := range []string{"0.1.1", "0.1.3"} {
		write(t, root, "node_modules/"+corePkg+"/package.json", `{"version":"`+version+`"}`)
		stdout, stderr, code := cli(t, root, "generate", "--json")
		var r report
		if code != 1 || stderr != "" || json.Unmarshal([]byte(stdout), &r) != nil || len(r.Diagnostics) != 1 {
			t.Fatalf("exit %d %q %q", code, stdout, stderr)
		}
		d := r.Diagnostics[0]
		if d.Code != "MORPH502" || !strings.Contains(d.Message, version) || !strings.Contains(d.Fix, "morph init") {
			t.Fatal(d)
		}
		if len(r.Changes) > 0 || exists(root, "morph") || exists(root, "app/api/posts/route.go") {
			t.Fatal("generated with mismatched versions")
		}
	}
}

// The first run of morph watch and morph dev checks the versions as generate does, so they do not
// write a client that the installed npm package cannot use.
func TestWatchStopsOnVersionMismatch(t *testing.T) {
	root := readyApp(t, rootApp(t))
	write(t, root, "go.mod", "module web\ngo 1.27\nrequire "+modulePath+" v0.1.2\ntool "+toolPath+"\n")
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, "node_modules/"+corePkg+"/package.json", `{"version":"0.1.1"}`)
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\necho started > next-started\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, command := range []string{"watch", "dev"} {
		_, stderr, code := cli(t, root, command)
		if code != 1 || !strings.Contains(stderr, "MORPH502 "+corePkg+" 0.1.1 is installed, but go.mod requires Morph v0.1.2.") || !strings.Contains(stderr, "Fix them and start it again.") || strings.Contains(stderr, "Bindings may be stale") {
			t.Fatalf("%s: exit %d: %s", command, code, stderr)
		}
		if exists(root, "next-started") || exists(root, "morph") || exists(root, "app/api/posts/route.go") {
			t.Fatalf("%s: generated or started next dev with mismatched versions", command)
		}
	}
}

func TestMorphPackageVersions(t *testing.T) {
	workspace := t.TempDir()
	root := filepath.Join(workspace, "apps/web")
	write(t, workspace, "pnpm-lock.yaml", "")
	write(t, root, "go.mod", "module example.test/app\ngo 1.27\nrequire "+modulePath+" v0.1.2\ntool "+toolPath+"\n")
	write(t, root, "package.json", `{"dependencies":{"next":"16.5.1","@morphtools/core":"^0.1.1","@morphtools/swr":"^0.1.0"},"devDependencies":{"@morphtools/tanstack":"0.1.1"}}`)
	install := func(dir, name, version string) {
		write(t, dir, "node_modules/@morphtools/"+name+"/package.json", `{"version":"`+version+`"}`)
	}
	install(workspace, "core", "0.1.2")
	install(root, "core", "0.1.1")
	install(workspace, "tanstack", "0.1.1")
	install(root, "swr", "0.1.2")
	stdout, stderr, code := cli(t, root, "check", "--json")
	var r report
	if code != 1 || stderr != "" || json.Unmarshal([]byte(stdout), &r) != nil || len(r.Diagnostics) != 2 {
		t.Fatalf("check: %d %q %q", code, stdout, stderr)
	}
	wantNames := []string{corePkg, "@morphtools/tanstack"}
	for i, d := range r.Diagnostics {
		if d.Code != "MORPH502" || !strings.Contains(d.Message, wantNames[i]) || !strings.Contains(d.Message, "0.1.1") || !strings.Contains(d.Message, "0.1.2") || !strings.Contains(d.Fix, "morph init") {
			t.Fatal(d)
		}
	}
	want := []string{"pnpm add --save-exact @morphtools/core@0.1.2", "pnpm add -D --save-exact @morphtools/tanstack@0.1.2"}
	var commands []string
	opts := setupOptions{workspace: workspace, version: "v0.1.3", noAgentFiles: true, dryRun: true, run: func(dir, name string, args ...string) error {
		commands = append(commands, name+" "+strings.Join(args, " "))
		write(t, workspace, "pnpm-lock.yaml", "updated")
		write(t, workspace, "pnpm-workspace.yaml", "minimumReleaseAgeExclude: []")
		install(root, "core", "0.1.2")
		install(root, "tanstack", "0.1.2")
		return nil
	}}
	if r, err := setupApp(root, opts); err != nil || len(commands) != 0 || len(r.Changes) < len(want) || !slices.Equal(r.Changes[:len(want)], want) {
		t.Errorf("dry run: %v %+v", err, r)
	}
	opts.dryRun = false
	if r, err := setupApp(root, opts); err != nil || !slices.Equal(commands, want) || !slices.Contains(r.Changes, "../../pnpm-lock.yaml") || !slices.Contains(r.Changes, "../../pnpm-workspace.yaml") {
		t.Fatal(err, r, commands)
	}
	invoke(t, root, "check")
	if r, err := setupApp(root, opts); err != nil || len(r.Changes) != 0 {
		t.Fatal(err, r)
	}
}

func TestInitFixUsesAppPackageManager(t *testing.T) {
	for lock, command := range map[string]string{
		"package-lock.json": "npx --no morph init",
		"pnpm-lock.yaml":    "pnpm exec morph init",
		"yarn.lock":         "yarn morph init",
		"bun.lock":          "bun run morph init",
	} {
		t.Run(lock, func(t *testing.T) {
			workspace := t.TempDir()
			root := filepath.Join(workspace, "apps/web")
			write(t, workspace, lock, "")
			write(t, root, "node_modules/"+corePkg+"/package.json", `{"version":"0.1.1"}`)
			ds := (packageJSON{}).versionDiagnostics(root, "v0.1.2")
			if len(ds) != 1 || ds[0].Code != "MORPH502" || ds[0].Fix != "Run "+command+" to install @morphtools/core@0.1.2." {
				t.Fatal(ds)
			}
			if got, want := morphCommand(root, "generate"), strings.TrimSuffix(command, "init")+"generate"; got != want {
				t.Fatalf("generate command: got %q, want %q", got, want)
			}
		})
	}
}
