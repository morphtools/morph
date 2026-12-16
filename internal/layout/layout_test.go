package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetect(t *testing.T) {
	for _, c := range []struct {
		dirs   []string
		client string
	}{
		{nil, "src/morph"},
		{[]string{"src/app"}, "src/morph"},
		{[]string{"src/pages"}, "src/morph"},
		{[]string{"app"}, "morph"},
		{[]string{"pages"}, "morph"},
		// Next.js ignores src/app when a root app or pages folder exists.
		{[]string{"app", "src/app"}, "morph"},
		{[]string{"pages", "src/app"}, "morph"},
	} {
		root := t.TempDir()
		for _, dir := range c.dirs {
			if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
				t.Fatal(err)
			}
		}
		l := Detect(root)
		if l.Client != c.client || l.API != l.App+"/api" {
			t.Errorf("%v: got %+v", c.dirs, l)
		}
		if (l.Client == "morph") != (l.Unserved == "src/app/api") {
			t.Errorf("%v: got %+v", c.dirs, l)
		}
	}
	// A file named app is not the app router.
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "app"), nil, 0644)
	if l := Detect(root); l.Client != "src/morph" {
		t.Errorf("file app: got %+v", l)
	}
	// A link in place of app keeps the root layout, also without a target, so that the commands
	// refuse it and do not use src/app.
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src/app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(root, "app")); err != nil {
		t.Skip(err)
	}
	if l := Detect(root); l.Client != "morph" {
		t.Errorf("dangling app link: got %+v", l)
	}
}

func TestRouteFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("route.ts")
	write("target.ts")
	link("target.ts", "linked")
	link("missing.ts", "dangling")
	link("linked", "chained")
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0755); err != nil {
		t.Fatal(err)
	}
	link("folder", "folderlink")
	want := map[string]bool{"route.ts": true, "target.ts": true, "linked": true, "dangling": false, "chained": true, "folder": false, "folderlink": false}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if got := RouteFile(filepath.Join(dir, e.Name()), e); got != want[e.Name()] {
			t.Errorf("%s: got %v", e.Name(), got)
		}
	}
}
