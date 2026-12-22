package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/morphtools/morph/internal/output"
)

func TestSnapshotSkips(t *testing.T) {
	root := rootApp(t)
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	for path, seen := range map[string]bool{
		"app/api/dist/list.go":                   true,
		"app/api/vendor/list.go":                 true,
		"app/api/.hidden/list.go":                true,
		"src/app/api/.hidden/list.go":            true,
		"dist/main.go":                           true,
		"internal/dist/info.go":                  true,
		"lib/_shared/info.go":                    true,
		"vendor/example.com/x/x.go":              false,
		"internal/vendor/x/info.go":              false,
		"lib/.shared/info.go":                    false,
		"app/.gopath/pkg/mod/example.com/x/x.go": false,
		"app/vendor/x/info.go":                   false,
		// Next.js serves the pages and routes in these folders of the app folder.
		"app/(g)/api/b/vendor/page.tsx":             true,
		"app/(g)/api/false/.well-known/route.js":    true,
		"app/node_modules/x/route.go":               true,
		"app/_lib/page.tsx":                         false,
		".claude/worktrees/x/app/api/posts/list.go": false,
		"node_modules/pkg/main.go":                  false,
		"lib/node_modules/x/main.go":                false,
		".next/server/main.go":                      false,
		".git/hooks/main.go":                        false,
	} {
		write(t, root, path, "package x\n")
		after, err := snapshot(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		if sameSources(before, after) == seen {
			t.Errorf("%s: seen %v, want %v", path, !seen, seen)
		}
		if err := os.Remove(filepath.Join(root, path)); err != nil {
			t.Fatal(err)
		}
	}

	// The folders of imported packages that the walk skips are watched too, without subfolders.
	var dirs []string
	for _, dir := range []string{"lib/.shared", "vendor/example.com/x", "internal/dist", "app/api/.hidden", "."} {
		dirs = append(dirs, filepath.Join(root, dir))
	}
	packages := skippedDirs(root, dirs)
	if want := []string{filepath.Join(root, "lib/.shared"), filepath.Join(root, "vendor/example.com/x")}; !slices.Equal(packages, want) {
		t.Fatalf("skipped %q, want %q", packages, want)
	}
	before, err = snapshot(root, packages)
	if err != nil {
		t.Fatal(err)
	}
	for path, seen := range map[string]bool{
		"lib/.shared/info.go":         true,
		"vendor/example.com/x/x.go":   true,
		"lib/.shared/sub/info.go":     false,
		"vendor/example.com/y/y.go":   false,
		"lib/.shared/notes.txt":       false,
		".claude/worktrees/x/main.go": false,
	} {
		write(t, root, path, "package x\n")
		after, err := snapshot(root, packages)
		if err != nil {
			t.Fatal(err)
		}
		if sameSources(before, after) == seen {
			t.Errorf("%s with packages: seen %v, want %v", path, !seen, seen)
		}
		if err := os.Remove(filepath.Join(root, path)); err != nil {
			t.Fatal(err)
		}
	}
}

// A link counts as a page or route file while its target is a regular file, as in the scan, so the
// watcher generates again when the link or its target appears or disappears.
func TestSnapshotSymlinkedNextRoutes(t *testing.T) {
	root := rootApp(t)
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	step := func(what string, change func(), seen bool) {
		t.Helper()
		change()
		after, err := snapshot(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		if sameSources(before, after) == seen {
			t.Fatalf("%s: seen %v, want %v", what, !seen, seen)
		}
		before = after
	}
	link := filepath.Join(root, "app/api/docs/search/route.ts")
	target := filepath.Join(root, "shared/route.ts")
	step("dangling link", func() {
		os.MkdirAll(filepath.Dir(link), 0755)
		if err := os.Symlink("../../../../shared/route.ts", link); err != nil {
			t.Skip(err)
		}
	}, false)
	step("target", func() { write(t, root, "shared/route.ts", "export {}\n") }, true)
	step("target edit", func() { write(t, root, "shared/route.ts", "export const GET = () => null;\n") }, false)
	step("target removal", func() { os.Remove(target) }, true)
	step("target again", func() { write(t, root, "shared/route.ts", "export {}\n") }, true)
	step("link removal", func() { os.Remove(link) }, true)
}

// Next.js reads the config file of a parent folder in place of next.config.mts when Node.js does
// not support TypeScript, so the watcher generates again when that file changes.
func TestSnapshotTypeScriptConfigFallback(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "app")
	write(t, root, "package.json", "{}")
	write(t, root, "next.config.mts", "export default {};\n")
	write(t, parent, "next.config.mjs", "export default {};\n")
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, parent, "next.config.mjs", "export default { basePath: \"/docs\" };\n")
	if after, err := snapshot(root, nil); err != nil || sameSources(before, after) {
		t.Fatal("watcher missed a change of the parent config", err)
	}
}

// Next.js reads a next.config that is a link, so the watcher generates again when the link or its
// target changes.
func TestSnapshotLinkedNextConfig(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "app")
	write(t, root, "package.json", "{}")
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	step := func(what string, change func(), seen bool) {
		t.Helper()
		change()
		after, err := snapshot(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		if sameSources(before, after) == seen {
			t.Fatalf("%s: seen %v, want %v", what, !seen, seen)
		}
		before = after
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skip(err)
		}
	}
	write(t, root, "config.cjs", "module.exports = { pageExtensions: [\"jsx\"] };\n")
	step("link", func() { link("config.cjs", "next.config.js") }, true)
	step("target edit", func() { write(t, root, "config.cjs", "module.exports = { pageExtensions: [\"js\"] };\n") }, true)
	step("target edit back", func() { write(t, root, "config.cjs", "module.exports = { pageExtensions: [\"jsx\"] };\n") }, true)
	step("ignored file", func() { write(t, root, "next.config.ts", "export default {};\n") }, true)
	step("ignored file edit", func() { write(t, root, "next.config.ts", "export default { basePath: \"/docs\" };\n") }, false)
	step("link removal", func() { os.Remove(filepath.Join(root, "next.config.js")) }, true)
	// The fallback of next.config.mts, as a link in the parent folder.
	step("mts", func() {
		os.Remove(filepath.Join(root, "next.config.ts"))
		write(t, root, "next.config.mts", "export default {};\n")
		write(t, parent, "shared.mjs", "export default {};\n")
		if err := os.Symlink("shared.mjs", filepath.Join(parent, "next.config.mjs")); err != nil {
			t.Skip(err)
		}
	}, true)
	step("fallback target edit", func() { write(t, parent, "shared.mjs", "export default { basePath: \"/docs\" };\n") }, true)
}

// A Next.js page or route next to an operation can take some of its URLs, so the watcher generates
// again when one is created, renamed or deleted, or when next.config changes.
func TestSnapshotNextRoutes(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/docs/[...slug]/list.go", "package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc list(*http.Request,In)(bool,error){panic(0)}\n")
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	step := func(what string, change func(), seen bool) {
		t.Helper()
		change()
		after, err := snapshot(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		if sameSources(before, after) == seen {
			t.Fatalf("%s: seen %v, want %v", what, !seen, seen)
		}
		before = after
	}
	move := func(from, to string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, to)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
			t.Fatal(err)
		}
	}
	step("create", func() { write(t, root, "app/api/docs/search/route.ts", "export {}\n") }, true)
	step("edit", func() { write(t, root, "app/api/docs/search/route.ts", "export const GET = () => null;\n") }, false)
	step("rename", func() { move("app/api/docs/search/route.ts", "app/api/docs/search/page.tsx") }, true)
	step("move", func() { move("app/api/docs/search", "app/(shop)/api/docs/find") }, true)
	step("delete", func() { os.RemoveAll(filepath.Join(root, "app/(shop)")) }, true)
	step("other file", func() { write(t, root, "app/api/docs/notes.md", "notes\n") }, false)
	step("vendor", func() { write(t, root, "app/(g)/api/docs/vendor/page.tsx", "export {}\n") }, true)
	step("delete vendor", func() { os.RemoveAll(filepath.Join(root, "app/(g)")) }, true)
	step("config", func() { write(t, root, "next.config.ts", "export default { pageExtensions: [\"tsx\", \"mdx\"] };\n") }, true)
	step("config edit", func() { write(t, root, "next.config.ts", "export default { pageExtensions: [\"tsx\"] };\n") }, true)

	// The watcher writes the competing route into the client, and removes it again.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- watch(ctx, root, []string{"watch"}) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitFor := func(text string, want bool) {
		t.Helper()
		for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			if b, err := os.ReadFile(filepath.Join(root, "morph/operations.ts")); err == nil && strings.Contains(string(b), text) == want {
				return
			}
		}
		t.Fatalf("morph/operations.ts: contains %q is not %v", text, want)
	}
	waitFor(`"name":"docs.list"`, true)
	write(t, root, "app/(shop)/api/docs/search/page.tsx", "export default function Page() { return null; }\n")
	waitFor(`"competitors":["/api/docs/search"]`, true)
	if err := os.RemoveAll(filepath.Join(root, "app/(shop)")); err != nil {
		t.Fatal(err)
	}
	waitFor(`"competitors"`, false)
}

// sharedModule makes the app import example.com/shared, a module in the dot folder .shared, which
// the snapshot walk skips. It returns the source of its enum.
func sharedModule(t *testing.T, root string) string {
	t.Helper()
	mod := read(t, root, "go.mod")
	write(t, root, "go.mod", mod+"require example.com/shared v0.0.0\nreplace example.com/shared => ./.shared\n")
	write(t, root, ".shared/go.mod", "module example.com/shared\n\ngo 1.27\n")
	const source = "package shared\n// morph:enum\ntype State string\nconst Draft State = \"draft\"\n"
	write(t, root, ".shared/state.go", source)
	return source
}

// Folders that the routes do not import, such as a copy of the app in .claude/worktrees or a Go
// module cache in the app, do not start a generation run. An imported module in a dot folder does.
func TestWatchSkipsUnimportedFolders(t *testing.T) {
	root := rootApp(t)
	source := sharedModule(t, root)
	route := "package route\nimport (\"net/http\"; \"example.com/shared\")\n// morph:GET\nfunc list(*http.Request)(shared.State,error){return shared.Draft,nil}\n"
	write(t, root, "app/api/posts/list.go", route)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- watch(ctx, root, []string{"watch"}) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitFor := func(text string, want bool) {
		t.Helper()
		for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			if b, _ := os.ReadFile(filepath.Join(root, "morph/operations.ts")); strings.Contains(string(b), text) == want {
				return
			}
		}
		t.Fatalf("morph/operations.ts: contains %q is not %v", text, want)
	}
	waitFor("draft", true)
	// A generation run would write the file again. It stays a valid generated file, and the
	// snapshot sees only the paths of generated files.
	const mark = "// not generated again\n"
	parts := strings.SplitN(read(t, root, "morph/operations.ts"), "\n", 3)
	body := parts[2] + mark
	write(t, root, "morph/operations.ts", fmt.Sprintf("%s\n// SHA256: %x\n%s", output.Marker, sha256.Sum256([]byte(body)), body))
	write(t, root, ".claude/worktrees/x/app/api/posts/list.go", strings.Replace(route, "Draft", "Other", 2))
	write(t, root, ".claude/worktrees/x/app/api/posts/other.go", "package route\n")
	write(t, root, "app/.gopath/pkg/mod/example.com/x@v1.0.0/x.go", "package x\n")
	write(t, root, ".unused/x.go", "package x\n")
	time.Sleep(1500 * time.Millisecond)
	waitFor(mark, true)
	write(t, root, ".shared/state.go", source+"const Published State = \"published\"\n")
	waitFor("published", true)
	waitFor(mark, false)
}

func TestRecovered(t *testing.T) {
	failed := false
	for i, step := range []struct{ ok, same, want, failed bool }{
		{ok: true, same: true, want: false, failed: false},
		// A failed run counts even when a source changed meanwhile.
		{ok: false, same: false, want: false, failed: true},
		// A run that saw a source change may not have generated anything.
		{ok: true, same: false, want: false, failed: true},
		{ok: true, same: true, want: true, failed: false},
		{ok: true, same: true, want: false, failed: false},
	} {
		if got := recovered(&failed, step.ok, step.same); got != step.want || failed != step.failed {
			t.Fatalf("step %d: recovered %v, failed %v", i, got, failed)
		}
	}
}

// A watcher run generates a deleted client file again, even if the deletion happened after the
// snapshot of the watcher.
func TestWatchRunRestoresGeneratedFile(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	invoke(t, root, "generate")
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "morph/operations.ts")); err != nil {
		t.Fatal(err)
	}
	var r report
	if err := run(root, []string{"generate"}, &watchState{before: before}, &r); err != nil || len(r.Diagnostics) > 0 {
		t.Fatal(err, r.Diagnostics)
	}
	if !exists(root, "morph/operations.ts") {
		t.Fatal("run did not generate morph/operations.ts again")
	}
	// A changed source still stops the run before it writes.
	if err := os.Remove(filepath.Join(root, "morph/operations.ts")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "app/api/posts/list.go", listPosts+"\n")
	if err := run(root, []string{"generate"}, &watchState{before: before}, &r); err != nil || exists(root, "morph/operations.ts") {
		t.Fatal(err, "run wrote after a source change")
	}
}

// A generated file that is removed after a watcher run wrote it and before settle takes its
// snapshot is not taken in as output of the run: settle gives a snapshot that no later one equals,
// so the watcher generates again. This is the window in which TestWatchRecreatesOutputs failed
// now and then.
func TestSettleSeesRemovedOutput(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	before, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := &watchState{}
	if !execute(root, []string{"generate"}, state) || !slices.Contains(state.outputs, "morph/operations.ts") {
		t.Fatal("run did not record its output", state.outputs)
	}
	if err := os.Remove(filepath.Join(root, "morph/operations.ts")); err != nil {
		t.Fatal(err)
	}
	prev, same := settle(root, before, nil, state.packages, state.outputs)
	now, err := snapshot(root, state.packages)
	if err != nil || same || slices.Equal(prev, now) {
		t.Fatal("settle took in the removal of morph/operations.ts", err, same)
	}
	// The next run writes the file again, and settle takes in its output.
	state.before = now
	if !execute(root, []string{"generate"}, state) || !exists(root, "morph/operations.ts") {
		t.Fatal("run did not generate morph/operations.ts again")
	}
	prev, same = settle(root, now, state.packages, state.packages, state.outputs)
	if now, err = snapshot(root, state.packages); err != nil || !same || !slices.Equal(prev, now) {
		t.Fatal("settle did not take in the output of the run", err, same)
	}
	// A failed run records no output, so a missing file does not start a run after each one.
	write(t, root, "app/api/posts/list.go", "package posts\n\nfunc broken(\n")
	if execute(root, []string{"generate"}, state) || state.outputs != nil {
		t.Fatal("failed run recorded output", state.outputs)
	}
}

// startWatch runs morph watch in root until the test ends. waitFor waits until a file of the app, or
// stdout or stderr in the folder logs, contains text.
func startWatch(t *testing.T, root string) (logs string, waitFor func(path, text string)) {
	t.Helper()
	logs = t.TempDir()
	stdout, err := os.Create(filepath.Join(logs, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	stderr, err := os.Create(filepath.Join(logs, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	cmd := exec.Command(os.Args[0], "watch")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1")
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	})
	return logs, func(path, text string) {
		t.Helper()
		for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			if b, _ := os.ReadFile(filepath.Join(root, path)); strings.Contains(string(b), text) {
				return
			}
			if b, _ := os.ReadFile(filepath.Join(logs, path)); strings.Contains(string(b), text) {
				return
			}
		}
		t.Fatalf("watch did not write %q to %s", text, path)
	}
}

func TestWatchReportsRecovery(t *testing.T) {
	root := rootApp(t)
	write(t, root, "next.config.ts", "export default { basePath: process.env.BASE_PATH }")
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, "app/api/admin/middleware.go", "package route\nimport \"net/http\"\nfunc Middleware(next http.Handler) http.Handler { return next }\n")
	write(t, root, configFile, `{"openapi":"public/openapi.json"}`)
	write(t, root, catchAllSource, catchAll)
	logs, waitFor := startWatch(t, root)
	waitFor("morph/operations.ts", "list")
	broken := strings.Replace(listPosts, "bool", "int", 1)
	write(t, root, "app/api/posts/list.go", broken)
	time.Sleep(2 * time.Second)
	// A save that keeps the same errors prints nothing again.
	write(t, root, "app/api/posts/list.go", broken+"\n")
	time.Sleep(2 * time.Second)
	write(t, root, "app/api/posts/list.go", listPosts)
	waitFor("stdout", "Errors fixed. Bindings are up to date.")
	if b, _ := os.ReadFile(filepath.Join(logs, "stdout")); strings.Count(string(b), "Errors fixed") != 1 {
		t.Fatal(string(b))
	}
	// The watcher prints a warning once, and it never asks to run morph generate.
	b, _ := os.ReadFile(filepath.Join(logs, "stderr"))
	if log := string(b); strings.Count(log, "Morph cannot read basePath") != 1 || strings.Count(log, "Middleware runs for no route") != 1 || strings.Count(log, "is not in the OpenAPI document") != 1 || strings.Contains(log, "morph generate") || strings.Count(log, "Bindings may be stale. Fix the errors and save to update them.") != 1 {
		t.Fatal(log)
	}
}

// When morph dev dies without its cleanup, as on SIGKILL, the helper stops next dev and the
// processes that next started, even one that ignores SIGTERM.
func TestDevStopsNextWhenKilled(t *testing.T) {
	root := app(t)
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\n(trap '' TERM; exec sleep 60) &\necho $! > route\necho $$ > pid\nwait\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "dev")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1", "PATH="+bin+":"+os.Getenv("PATH"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	pids := waitPIDs(t, root, "pid", "route")
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	waitStopped(t, pids...)
}

// waitPIDs waits until the files in root have a PID each, as a fake next writes them, and
// returns the PIDs. The test kills the processes at the end.
func waitPIDs(t *testing.T, root string, names ...string) []int {
	t.Helper()
	var pids []int
	for until := time.Now().Add(20 * time.Second); len(pids) < len(names); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatalf("processes %v did not start", names)
		}
		pids = pids[:0]
		for _, name := range names {
			var pid int
			if b, err := os.ReadFile(filepath.Join(root, name)); err == nil && strings.HasSuffix(string(b), "\n") {
				if _, err := fmt.Sscan(string(b), &pid); err == nil {
					pids = append(pids, pid)
				}
			}
		}
	}
	t.Cleanup(func() {
		for _, pid := range pids {
			syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return pids
}

// waitStopped fails the test if a process is still running after a few seconds.
func waitStopped(t *testing.T, pids ...int) {
	t.Helper()
	for _, pid := range pids {
		for until := time.Now().Add(15 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(until) {
				t.Fatalf("process %d is still running", pid)
			}
		}
	}
}

// When the process that started morph dev dies without stopping it, as on a SIGKILL of go tool,
// morph dev gets another parent and stops next dev as on SIGTERM.
func TestDevStopsWhenParentDies(t *testing.T) {
	root := app(t)
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\nsleep 60 &\necho $! > route\necho $$ > pid\nwait\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	parent := exec.Command("sh", "-c", `"$0" dev & echo $! > morph; wait`, os.Args[0])
	parent.Dir = root
	parent.Env = append(os.Environ(), "MORPH_TEST_MAIN=1", "PATH="+bin+":"+os.Getenv("PATH"))
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		parent.Process.Kill()
		parent.Wait()
	})
	pids := waitPIDs(t, root, "morph", "pid", "route")
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	parent.Wait()
	waitStopped(t, pids...)
}

// The npm launcher runs go tool, which runs morph dev. When the launcher dies, go tool stays
// alive, so morph dev also stops when the pipe in MORPH_LAUNCHER_FD reaches EOF.
func TestDevStopsWhenLauncherDies(t *testing.T) {
	// npm collects the launcher at once. A parent that does not collect it leaves a zombie, which
	// has closed its files.
	for _, reaped := range []bool{true, false} {
		t.Run(fmt.Sprintf("reaped=%v", reaped), func(t *testing.T) {
			root := app(t)
			bin := t.TempDir()
			// next records whether it got the variable: next dev and the processes it starts must not.
			write(t, bin, "next", "#!/bin/sh\necho \"${"+launcherEnv+"-unset}\" > env\nsleep 60 &\necho $! > route\necho $$ > pid\nwait\n")
			if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
				t.Fatal(err)
			}
			// Only the launcher holds the write end of the pipe.
			pipe, held, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer pipe.Close()
			launcher := exec.Command("sleep", "60")
			launcher.ExtraFiles = []*os.File{held}
			err = launcher.Start()
			held.Close()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				launcher.Process.Kill()
				launcher.Wait()
			})
			cmd := exec.Command(os.Args[0], "dev")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1", "PATH="+bin+":"+os.Getenv("PATH"), launcherEnv+"=3")
			cmd.ExtraFiles = []*os.File{pipe}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			pipe.Close()
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			t.Cleanup(func() {
				cmd.Process.Kill()
				<-exited
			})
			pids := waitPIDs(t, root, "pid", "route")
			if got := read(t, root, "env"); got != "unset\n" {
				t.Fatalf("next dev got %s=%s", launcherEnv, got)
			}
			launcher.Process.Kill()
			if reaped {
				launcher.Wait()
			}
			select {
			case err := <-exited:
				exited <- err
				if err != nil {
					t.Fatalf("morph dev: %v", err)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("morph dev is still running")
			}
			waitStopped(t, pids...)
			if !reaped && !zombie(launcher.Process.Pid) {
				t.Fatal("the launcher is not a zombie")
			}
		})
	}
}

// zombie reports whether ps shows the process as a zombie: a process that ended, but that its
// parent has not collected yet.
func zombie(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

// The launcher can die while go tool still builds the CLI. morph dev and morph watch then start
// with a pipe at EOF, and they stop at once: next dev does not start.
func TestStopsWhenLauncherDiedBeforeStart(t *testing.T) {
	root := app(t)
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\necho started > next-started\nexec sleep 60\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"dev", "watch"} {
		pipe, held, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		held.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, os.Args[0], command)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1", "PATH="+bin+":"+os.Getenv("PATH"), launcherEnv+"=3")
		cmd.ExtraFiles = []*os.File{pipe}
		out, err := cmd.CombinedOutput()
		cancel()
		pipe.Close()
		if err != nil || exists(root, "next-started") {
			t.Fatalf("%s: %v, next started %v: %s", command, err, exists(root, "next-started"), out)
		}
	}
}

// takeLauncher takes only a pipe or a socket, and it always removes the variable.
func TestTakeLauncher(t *testing.T) {
	t.Cleanup(func() { launcherGone = nil })
	file, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, value := range []string{"", "x", "1", "-3", "100000", strconv.Itoa(int(file.Fd()))} {
		t.Setenv(launcherEnv, value)
		takeLauncher()
		if _, ok := os.LookupEnv(launcherEnv); ok || launcherGone != nil {
			t.Fatalf("%q: variable kept %v, launcher taken %v", value, ok, launcherGone != nil)
		}
	}
	// takeLauncher owns the read end, so the pipe has no *os.File here that could close it twice.
	var fds [2]int
	if err := syscall.Pipe(fds[:]); err != nil {
		t.Fatal(err)
	}
	t.Setenv(launcherEnv, strconv.Itoa(fds[0]))
	takeLauncher()
	if _, ok := os.LookupEnv(launcherEnv); ok || launcherGone == nil {
		t.Fatalf("variable kept %v, launcher taken %v", ok, launcherGone != nil)
	}
	if orphaned(os.Getppid()) {
		t.Fatal("orphaned while the launcher runs")
	}
	syscall.Close(fds[1])
	select {
	case <-launcherGone:
	case <-time.After(5 * time.Second):
		t.Fatal("the pipe did not reach EOF")
	}
	if !orphaned(os.Getppid()) {
		t.Fatal("not orphaned after the launcher died")
	}
}

// The helper of morph dev prints no error when next ends by the signals that stop morph dev.
func TestStopSignal(t *testing.T) {
	for signal, want := range map[string]bool{"TERM": true, "INT": true, "HUP": true, "KILL": false} {
		err := exec.Command("sh", "-c", "kill -"+signal+" $$").Run()
		if err == nil || stopSignal(err) != want {
			t.Errorf("%s: %v, stop signal %v", signal, err, !want)
		}
	}
	if err := exec.Command("sh", "-c", "exit 1").Run(); stopSignal(err) {
		t.Error("exit 1 is not a stop signal")
	}
}

// A folder or file that disappears while the snapshot walks, as in a folder deletion, is not an
// error: the next snapshot sees the deletion.
func TestSnapshotIgnoresDeletions(t *testing.T) {
	root := app(t)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			dir := filepath.Join(root, "src/app/api/gone", fmt.Sprint(i%3))
			os.MkdirAll(filepath.Join(dir, "a/b"), 0755)
			os.WriteFile(filepath.Join(dir, "a/b/list.go"), []byte("package route\n"), 0644)
			os.RemoveAll(dir)
		}
	}()
	defer func() {
		close(stop)
		<-done
	}()
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		if _, err := snapshot(root, nil); err != nil {
			t.Fatal(err)
		}
	}
}

// morph dev finds next in node_modules/.bin of the app or of a parent folder without npm run,
// which puts that folder in PATH.
func TestNextPath(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "apps/web")
	executable := func(dir string) {
		write(t, dir, "node_modules/.bin/next", "#!/bin/sh\n")
		if err := os.Chmod(filepath.Join(dir, "node_modules/.bin/next"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	executable(root)
	if err := os.MkdirAll(app, 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(app)
	if got := nextPath(); got != filepath.Join(root, "node_modules/.bin/next") {
		t.Fatal(got)
	}
	// A next that is not executable, as after a broken install, does not hide a working one.
	write(t, app, "node_modules/.bin/next", "#!/bin/sh\n")
	if got := nextPath(); got != filepath.Join(root, "node_modules/.bin/next") {
		t.Fatal(got)
	}
	executable(app)
	if got := nextPath(); got != filepath.Join(app, "node_modules/.bin/next") {
		t.Fatal(got)
	}
	t.Chdir(t.TempDir())
	if got := nextPath(); got != "next" {
		t.Fatal(got)
	}
}

// A terminal sends Ctrl-C to the whole process group, and go tool and the npm launcher forward
// their copy too, so morph watch and morph dev get the signal several times, also while they exit.
// No copy may kill the process: go tool would print "signal: interrupt" and exit with 1.
func TestStopsCleanlyOnRepeatedSignals(t *testing.T) {
	bin := t.TempDir()
	write(t, bin, "next", "#!/bin/sh\nexec sleep 60\n")
	if err := os.Chmod(filepath.Join(bin, "next"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"watch", "dev"} {
		for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
			t.Run(command+"/"+sig.String(), func(t *testing.T) {
				root := app(t)
				invoke(t, root, "add", "GET", "/books/[id]")
				if err := os.RemoveAll(filepath.Join(root, "src/morph")); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(os.Args[0], command)
				cmd.Dir = root
				cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1", "PATH="+bin+":"+os.Getenv("PATH"))
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- cmd.Wait() }()
				t.Cleanup(func() {
					cmd.Process.Kill()
					<-done
				})
				// The first run of the watcher writes the client again.
				for until := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
					if _, err := os.Stat(filepath.Join(root, "src/morph/operations.ts")); err == nil {
						break
					}
					if time.Now().After(until) {
						t.Fatal("the watcher did not start")
					}
				}
				var err error
			signals:
				for {
					select {
					case err = <-done:
						done <- err
						break signals
					default:
						cmd.Process.Signal(sig)
					}
				}
				if err != nil {
					t.Fatalf("morph %s ended with %v", command, err)
				}
			})
		}
	}
}

// TestSnapshotHashCache checks that a snapshot reads a file again only when its stat changed or
// when it was racy, and that it sees a change of the same size in the same modification time.
func TestSnapshotHashCache(t *testing.T) {
	root := rootApp(t)
	path := filepath.Join(root, "lib", "info.go")
	write(t, root, "lib/info.go", "package lib // A\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	first, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	read := hashes.last[path].readAt
	second, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first, second) || !hashes.last[path].readAt.Equal(read) {
		t.Fatal("an old file without changes was read again")
	}

	write(t, root, "lib/info.go", "package lib // B\n")
	changed, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sameSources(second, changed) {
		t.Fatal("a change of the same size was not seen")
	}
	// The file changed just now, so it is racy: a change in the same modification time is seen.
	modTime := hashes.last[path].modTime
	write(t, root, "lib/info.go", "package lib // C\n")
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	racy, err := snapshot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sameSources(changed, racy) {
		t.Fatal("a change in the same modification time of a racy file was not seen")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := snapshot(root, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := hashes.last[path]; ok {
		t.Fatal("the cache keeps a deleted file")
	}
}

// BenchmarkSnapshot measures one idle tick of the watcher: a snapshot of an app in which nothing
// changed since the last one. The files are an hour old, as in a long dev session.
func BenchmarkSnapshot(b *testing.B) {
	for _, files := range []int{100, 2000} {
		b.Run(strconv.Itoa(files)+"files", func(b *testing.B) {
			root := b.TempDir()
			old := time.Now().Add(-time.Hour)
			body := "package x\n\n" + strings.Repeat("// Lorem ipsum dolor sit amet, consectetur adipiscing elit.\n", 100)
			for i := range files {
				path := filepath.Join(root, "app", "api", fmt.Sprintf("r%d", i/10), fmt.Sprintf("f%d.go", i))
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					b.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0644); err != nil {
					b.Fatal(err)
				}
				if err := os.Chtimes(path, old, old); err != nil {
					b.Fatal(err)
				}
			}
			if _, err := snapshot(root, nil); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for b.Loop() {
				if _, err := snapshot(root, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestMorphRequirement(t *testing.T) {
	root := t.TempDir()
	if got := morphRequirement(root); got != "" {
		t.Fatalf("without go.mod: %q", got)
	}
	write(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n\ntool github.com/morphtools/morph/cmd/morph\n\nrequire github.com/morphtools/morph v0.1.12 // indirect\n")
	if got := morphRequirement(root); got != "v0.1.12" {
		t.Fatalf("release: %q", got)
	}
	write(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n\nrequire github.com/morphtools/morph v0.1.12\n\nreplace github.com/morphtools/morph => ../morph\n")
	if got := morphRequirement(root); got != "the local copy ../morph" {
		t.Fatalf("replacement: %q", got)
	}
	write(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n\nrequire github.com/morphtools/morph v0.1.12\n\nreplace github.com/morphtools/morph => example.com/fork v0.2.0\n")
	if got := morphRequirement(root); got != "the local copy example.com/fork v0.2.0" {
		t.Fatalf("module replacement: %q", got)
	}
	// Go applies a replacement of one version only to that version, and it prefers it to a
	// replacement without a version.
	versioned := "module example.com/app\n\ngo 1.27\n\nrequire github.com/morphtools/morph %s\n\nreplace github.com/morphtools/morph v0.1.12 => ../a\n\nreplace github.com/morphtools/morph v0.1.13 => ../b\n%s"
	for _, c := range []struct{ version, extra, want string }{
		{"v0.1.12", "", "the local copy ../a"},
		{"v0.1.13", "", "the local copy ../b"},
		{"v0.1.14", "", "v0.1.14"},
		{"v0.1.14", "\nreplace github.com/morphtools/morph => ../c\n", "the local copy ../c"},
		{"v0.1.13", "\nreplace github.com/morphtools/morph => ../c\n", "the local copy ../b"},
	} {
		write(t, root, "go.mod", fmt.Sprintf(versioned, c.version, c.extra))
		if got := morphRequirement(root); got != c.want {
			t.Fatalf("%s %q: %q, want %q", c.version, c.extra, got, c.want)
		}
	}
	write(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n\nrequire (\n")
	if got := morphRequirement(root); got != "" {
		t.Fatalf("broken go.mod: %q", got)
	}
}

// After morph upgrade or go get -tool, the watcher runs the old release. It stops instead of
// writing the generated files of that release over the files of the new one. Another change of
// go.mod keeps it running.
func TestWatchStopsWhenMorphChanges(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	var stderr strings.Builder
	cmd := exec.Command(os.Args[0], "watch")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1")
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		<-done
	})
	for until := time.Now().Add(20 * time.Second); !exists(root, "morph/operations.ts"); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("watch did not generate")
		}
	}
	mod := read(t, root, "go.mod")
	write(t, root, "go.mod", mod+"\n// A comment keeps the same Morph.\n")
	select {
	case err := <-done:
		done <- err
		t.Fatalf("watch stopped after a change that keeps Morph: %v\n%s", err, stderr.String())
	case <-time.After(2 * time.Second):
	}
	sdk, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27\n\nrequire github.com/morphtools/morph v0.1.13\n")
	select {
	case err := <-done:
		done <- err
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Fatalf("exit: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("watch did not stop after go.mod changed Morph")
	}
	want := "go.mod changed Morph from the local copy " + sdk + " to v0.1.13. morph watch stopped, because it still runs the old release and would generate the files with it. Start it again, for example with npx --no morph watch."
	if !strings.Contains(stderr.String(), want) {
		t.Fatalf("stderr:\n%s", stderr.String())
	}
}
