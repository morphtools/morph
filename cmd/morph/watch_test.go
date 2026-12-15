package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSnapshotSkips(t *testing.T) {
	root := rootApp(t)
	before, err := snapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	for path, seen := range map[string]bool{
		"app/api/dist/list.go":     true,
		"app/api/vendor/list.go":   true,
		"app/api/.hidden/list.go":  true,
		"dist/main.go":             false,
		"lib/vendor/main.go":       false,
		"node_modules/pkg/main.go": false,
		".next/server/main.go":     false,
		"lib/.cache/main.go":       false,
	} {
		write(t, root, path, "package x\n")
		after, err := snapshot(root)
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
}

func TestWatchReportsRecovery(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	logs := t.TempDir()
	stdout, err := os.Create(filepath.Join(logs, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	cmd := exec.Command(os.Args[0], "watch")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "MORPH_TEST_MAIN=1")
	cmd.Stdout = stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	})
	waitFor := func(path, text string) {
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
	waitFor("morph/operations.ts", "list")
	write(t, root, "app/api/posts/list.go", strings.Replace(listPosts, "bool", "int", 1))
	time.Sleep(2 * time.Second)
	write(t, root, "app/api/posts/list.go", listPosts)
	waitFor("stdout", "Errors fixed. Bindings are up to date.")
	if b, _ := os.ReadFile(filepath.Join(logs, "stdout")); strings.Count(string(b), "Errors fixed") != 1 {
		t.Fatal(string(b))
	}
}
