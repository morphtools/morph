package output

import (
	"bytes"
	"os"
	"path/filepath"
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
