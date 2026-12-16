package output

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/morphtools/morph/internal/contract"
)

func TestOwnership(t *testing.T) {
	root := t.TempDir()
	const route = "src/app/api/(blog)/posts/[id]/route.go"
	files := map[string][]byte{route: []byte("package route\n"), "src/morph/index.ts": []byte("export {}\n")}
	changes, err := Plan(root, files)
	if err != nil || len(changes) != 2 {
		t.Fatal(changes, err)
	}
	if err := Apply(root, changes); err != nil {
		t.Fatal(err)
	}
	if c, err := Plan(root, files); err != nil || len(c) != 0 {
		t.Fatal(c, err)
	}
	delete(files, route)
	if c, err := Plan(root, files); err != nil || len(c) != 1 || c[0].Data != nil {
		t.Fatal(c, err)
	}
	if err := os.WriteFile(filepath.Join(root, route), []byte(Marker+"\n// edited\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Plan(root, files); err == nil {
		t.Fatal("pruning edited file")
	}
	if err := os.WriteFile(filepath.Join(root, route), []byte("package route\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if c, err := Plan(root, files); err != nil || len(c) != 0 {
		t.Fatal(c, err)
	}
	files[route] = []byte("package route\n")
	if _, err := Plan(root, files); err == nil {
		t.Fatal("overwriting handwritten route")
	}
}

func TestEditSourcesRejectsConcurrentChanges(t *testing.T) {
	root := t.TempDir()
	edits := []contract.SourceEdit{
		{Path: "one.go", Before: []byte("original"), After: []byte("changed")},
		{Path: "two.go", Before: []byte("original"), After: []byte("changed")},
	}
	for _, e := range edits {
		if err := os.WriteFile(filepath.Join(root, e.Path), e.Before, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "two.go"), []byte("user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := EditSources(root, edits); err == nil {
		t.Fatal("overwriting user changes")
	}
	if got, err := os.ReadFile(filepath.Join(root, "one.go")); err != nil || string(got) != "original" {
		t.Fatal(string(got), err)
	}
}

func TestCRLFCopyIsUnchanged(t *testing.T) {
	root := t.TempDir()
	const route = "app/api/route.go"
	files := map[string][]byte{route: []byte("package route\n\nvar x = 1\n")}
	path := filepath.Join(root, route)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	crlf := bytes.ReplaceAll(wrap(files[route]), []byte("\n"), []byte("\r\n"))
	if err := os.WriteFile(path, crlf, 0644); err != nil {
		t.Fatal(err)
	}
	if c, err := Plan(root, files); err != nil || len(c) != 0 {
		t.Fatal(c, err)
	}
	// A real edit is still detected.
	if err := os.WriteFile(path, bytes.Replace(crlf, []byte("= 1"), []byte("= 2"), 1), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Plan(root, files); err == nil {
		t.Fatal("accepted a modified CRLF copy")
	}
}

// An app in the root layout that Morph 0.1.0 set up has its client in src/morph.
func TestLegacyClient(t *testing.T) {
	put := func(root, name string, data []byte) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(root, name string) bool {
		_, err := os.Stat(filepath.Join(root, name))
		return err == nil
	}
	files := map[string][]byte{"morph/index.ts": []byte("export {}\n")}
	for _, mine := range []bool{false, true} {
		root := t.TempDir()
		put(root, "app/page.tsx", nil)
		put(root, "src/morph/index.ts", wrap([]byte("export {}\n")))
		put(root, "src/morph/tanstack/server.ts", wrap([]byte("export {}\n")))
		if mine {
			put(root, "src/morph/mine.ts", []byte("export {}\n"))
			put(root, "src/morph/edited.ts", []byte(Marker+"\n// edited\n"))
		}
		changes, err := Plan(root, files)
		if err != nil || len(changes) != 3 {
			t.Fatal(changes, err)
		}
		if err := Apply(root, changes); err != nil {
			t.Fatal(err)
		}
		if !exists(root, "morph/index.ts") || exists(root, "src/morph/index.ts") || exists(root, "src/morph/tanstack") {
			t.Fatal("the client did not move to morph")
		}
		// Morph keeps the files that it does not own, and the folders that hold them.
		if exists(root, "src") != mine || mine && (!exists(root, "src/morph/mine.ts") || !exists(root, "src/morph/edited.ts")) {
			t.Fatalf("mine=%v: wrong src folder", mine)
		}
		if c, err := Plan(root, files); err != nil || len(c) != 0 {
			t.Fatal(c, err)
		}
	}
}

func TestRemoveEmptyRouteFolder(t *testing.T) {
	for _, keep := range []bool{false, true} {
		root := t.TempDir()
		const dir = "app/api/posts/[id]"
		files := map[string][]byte{dir + "/params.go": []byte("package route\n"), dir + "/route.go": []byte("package route\n")}
		changes, err := Plan(root, files)
		if err != nil {
			t.Fatal(err)
		}
		if err := Apply(root, changes); err != nil {
			t.Fatal(err)
		}
		changes, err = Plan(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, dir)
		if keep {
			if err := os.WriteFile(filepath.Join(path, ".keep"), nil, 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := Apply(root, changes); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(path)
		if keep && (err != nil || len(entries) != 1 || entries[0].Name() != ".keep") || !keep && !os.IsNotExist(err) {
			t.Fatalf("keep=%v: %v %v", keep, entries, err)
		}
		if _, err := os.Stat(filepath.Dir(path)); err != nil {
			t.Fatal(err)
		}
	}
}

// A link to a page or route file that Morph does not manage, with or without a target, does not stop
// generation. A link where Morph writes, or in the client folder, still does.
func TestLinkedRouteFiles(t *testing.T) {
	root := t.TempDir()
	link := func(target, name string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Skip(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "shared.js"), []byte("export const GET = () => null;\n"), 0644); err != nil {
		t.Fatal(err)
	}
	link("../../../shared.js", "app/api/search/route.js")
	link("missing.js", "app/api/dangling/route.js")
	link("../../../shared.js", "app/api/docs/page.jsx")
	const route = "app/api/posts/route.go"
	files := map[string][]byte{route: []byte("package route\n"), "morph/index.ts": []byte("export {}\n")}
	changes, err := Plan(root, files)
	if err != nil || len(changes) != 2 {
		t.Fatal(changes, err)
	}
	if err := Apply(root, changes); err != nil {
		t.Fatal(err)
	}
	if c, err := Plan(root, files); err != nil || len(c) != 0 {
		t.Fatal(c, err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "shared.js")); err != nil || string(b) != "export const GET = () => null;\n" {
		t.Fatal(string(b), err)
	}
	for _, name := range []string{"app/api/other/route.go", "app/api/other/params.go", "morph/route.ts"} {
		link("../../../shared.js", name)
		if _, err := Plan(root, files); err == nil || !strings.Contains(err.Error(), "refusing symlink") {
			t.Fatal(name, err)
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}
