package output

import (
	"os"
	"path/filepath"
	"testing"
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
