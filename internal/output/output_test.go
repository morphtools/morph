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

// In the root layout the client is in morph. Morph never touches files in src/morph, also
// files with its header.
func TestOtherClientFolder(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"app/page.tsx", "src/morph/index.ts"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, wrap([]byte("export {}\n")), 0644); err != nil {
			t.Fatal(err)
		}
	}
	changes, err := Plan(root, map[string][]byte{"morph/index.ts": []byte("export {}\n")})
	if err != nil || len(changes) != 1 || changes[0].Path != "morph/index.ts" {
		t.Fatal(changes, err)
	}
}

// Removing the generated files of the last route of a folder removes the folders that it leaves
// empty, up to the API folder, but no folder with another file.
func TestRemoveEmptyRouteFolder(t *testing.T) {
	for _, tc := range []struct {
		api, keep string // keep is a file that the user added, relative to the API folder.
		stays     string // The deepest folder that stays.
	}{
		{"app/api", "", "app/api"},
		{"src/app/api", "", "src/app/api"},
		{"app/api", "posts/[id]/.keep", "app/api/posts/[id]"},
		{"app/api", "posts/README.md", "app/api/posts"},
	} {
		root := t.TempDir()
		dir := tc.api + "/posts/[id]"
		files := map[string][]byte{dir + "/params.go": []byte("package route\n"), dir + "/route.go": []byte("package route\n")}
		changes, err := Plan(root, files)
		if err != nil {
			t.Fatal(err)
		}
		if err := Apply(root, changes); err != nil {
			t.Fatal(err)
		}
		if tc.keep != "" {
			if err := os.WriteFile(filepath.Join(root, tc.api, tc.keep), nil, 0644); err != nil {
				t.Fatal(err)
			}
		}
		changes, err = Plan(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := Apply(root, changes); err != nil {
			t.Fatal(err)
		}
		for p := dir; p != "."; p = filepath.Dir(p) {
			_, err := os.Stat(filepath.Join(root, p))
			if kept := len(p) <= len(tc.stays); kept != (err == nil) {
				t.Errorf("%v: %s: %v", tc, p, err)
			}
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
	// Morph never writes or removes a linked file with another name, such as a shared layout or a
	// README. A link to a file in the client folder that is not a .ts file is not output either.
	link("../../../shared.js", "app/api/docs/layout.tsx")
	link("../../../shared.js", "app/api/docs/README.md")
	link("missing.md", "app/api/docs/NOTES.md")
	link("../shared.js", "morph/README.md")
	if c, err := Plan(root, files); err != nil || len(c) != 0 {
		t.Fatal(c, err)
	}
	if err := os.Mkdir(filepath.Join(root, "real"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]LinkError{
		"app/api/other/route.go": {
			"app/api/other/route.go is a symbolic link. Morph reads the Go files in app/api and generates route.go and params.go there, and it does not read or write Go files through a link",
			"Replace the link with a regular copy of its target.",
		},
		"app/api/other/params.go": {
			"app/api/other/params.go is a symbolic link. Morph reads the Go files in app/api and generates route.go and params.go there, and it does not read or write Go files through a link",
			"Replace the link with a regular copy of its target.",
		},
		"app/api/probe/probe.go": {
			"app/api/probe/probe.go is a symbolic link. Morph reads the Go files in app/api and generates route.go and params.go there, and it does not read or write Go files through a link",
			"Replace the link with a regular copy of its target.",
		},
		"app/api/probe/types.go": {
			"app/api/probe/types.go is a symbolic link. Morph reads the Go files in app/api and generates route.go and params.go there, and it does not read or write Go files through a link",
			"Replace the link with a regular copy of its target.",
		},
		// A link without a target has no target to copy.
		"app/api/probe/probe_test.go": {
			"app/api/probe/probe_test.go is a symbolic link. Morph reads the Go files in app/api and generates route.go and params.go there, and it does not read or write Go files through a link",
			"Remove the link, which has no target, or replace it with a regular file.",
		},
		"morph/route.ts": {
			"morph/route.ts is a symbolic link. Morph generates the .ts files in morph and does not write through a link",
			"Remove the link. Keep your own files outside morph.",
		},
		"app/api/items/alias": {
			"app/api/items/alias is a symbolic link to a folder. Morph does not follow links in app/api, so it cannot see the Go routes and the generated files in that folder",
			"Replace the link with a regular folder, or move the link out of app/api.",
		},
		// The target type comes before the name: a folder named like a page or route file hides
		// the routes in it too.
		"app/api/page.foo": {
			"app/api/page.foo is a symbolic link to a folder. Morph does not follow links in app/api, so it cannot see the Go routes and the generated files in that folder",
			"Replace the link with a regular folder, or move the link out of app/api.",
		},
		"app/api/route.ts": {
			"app/api/route.ts is a symbolic link to a folder. Morph does not follow links in app/api, so it cannot see the Go routes and the generated files in that folder",
			"Replace the link with a regular folder, or move the link out of app/api.",
		},
		"morph/tanstack": {
			"morph/tanstack is a symbolic link to a folder. Morph does not follow links in morph, so it cannot see the generated files in that folder",
			"Replace the link with a regular folder, or move the link out of morph.",
		},
	} {
		target := "../../../shared.js"
		if strings.HasSuffix(name, "_test.go") {
			target = "missing.go" // A link without a target is refused too.
		} else if !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".ts") || strings.HasPrefix(name, "app/api/route.") {
			target = filepath.Join(root, "real")
		} else if strings.HasPrefix(name, "morph/") {
			target = "../shared.js"
		}
		link(target, name)
		_, err := Plan(root, files)
		if e, ok := err.(*LinkError); !ok || *e != want || err.Error() != want.Problem+"." {
			t.Fatal(name, err)
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	// Morph does not write generated files through a linked parent folder.
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "real/api"), 0755); err != nil {
		t.Fatal(err)
	}
	link("real", "app")
	_, err = Plan(root, files)
	want := LinkError{"app is a symbolic link, and Morph does not read or write the Go routes in app/api through a link", "Replace the link with the folder that it points to."}
	if e, ok := err.(*LinkError); !ok || *e != want {
		t.Fatal(err)
	}
	// Also without operations or generated files, and without app/api.
	if err := os.Remove(filepath.Join(root, "real/api")); err != nil {
		t.Fatal(err)
	}
	if e, ok := CheckLinks(root).(*LinkError); !ok || *e != want {
		t.Fatal(e)
	}
	if _, err := Plan(root, nil); err == nil {
		t.Fatal("linked app accepted")
	}
}

// The message of a link in place of an API or client folder names what Morph reads or writes there.
func TestLinkedBaseFolders(t *testing.T) {
	for name, problem := range map[string]string{
		"src/app/api": "src/app/api is a symbolic link, and Morph does not read or write the Go routes in src/app/api through a link",
		"src/morph":   "src/morph is a symbolic link, and Morph does not read or write the generated client in src/morph through a link",
		"src":         "src is a symbolic link, and Morph does not read or write the Go routes in src/app/api or the generated client in src/morph through a link",
	} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "real"), 0755); err != nil {
			t.Fatal(err)
		}
		if name != "src" {
			if err := os.MkdirAll(filepath.Join(root, "src/app"), 0755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.MkdirAll(filepath.Join(root, "real/app"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, name)); err != nil {
			t.Skip(err)
		}
		_, err := Plan(root, nil)
		if e, ok := err.(*LinkError); !ok || e.Problem != problem || e.Fix != "Replace the link with the folder that it points to." {
			t.Fatal(name, err)
		}
	}
}

// In the root layout, a link in place of a parent folder of src/app/api is refused also when
// src/app/api does not exist: the link can hide it, with or without a target.
func TestLinkedUnservedParents(t *testing.T) {
	for _, tc := range []struct{ link, target, folder string }{
		{"src/app", "missing", ""},
		{"src", "missing", ""},
		{"src", "real", "real"},
		{"src/app", "../real", "real"},
		{"src", "real", "real/app"},
	} {
		root := t.TempDir()
		for _, dir := range []string{"app/api", "src", tc.folder} {
			if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
				t.Fatal(err)
			}
		}
		if tc.link == "src" {
			if err := os.Remove(filepath.Join(root, "src")); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(tc.target, filepath.Join(root, tc.link)); err != nil {
			t.Skip(err)
		}
		problem := tc.link + " is a symbolic link, and Morph does not read or write the Go routes in src/app/api through a link"
		fix := "Replace the link with the folder that it points to."
		if tc.target == "missing" {
			fix = "Remove the link, which has no target, or replace it with a regular folder."
		}
		if e, ok := CheckLinks(root).(*LinkError); !ok || e.Problem != problem || e.Fix != fix {
			t.Errorf("%s -> %s: %v", tc.link, tc.folder, e)
		}
		if _, err := Plan(root, nil); err == nil {
			t.Errorf("%s -> %s: Plan accepted the link", tc.link, tc.folder)
		}
	}
	// Without the link, a root app without src passes.
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "app/api"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := CheckLinks(root); err != nil {
		t.Fatal(err)
	}
}
