package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/morphtools/morph/internal/output"
)

// rootApp is an app without a src folder, like the default of create-next-app.
func rootApp(t *testing.T) string {
	t.Helper()
	root := app(t)
	if err := os.RemoveAll(filepath.Join(root, "src")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "app/page.tsx", "export default function Page() { return null; }\n")
	return root
}

const listPosts = "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){return true,nil}\n"

func exists(root, path string) bool {
	_, err := os.Stat(filepath.Join(root, path))
	return err == nil
}

func TestRootLayout(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	r := invoke(t, root, "generate")
	if !slices.Contains(r.Changes, "morph/index.ts") || !exists(root, "morph/operations.ts") || exists(root, "src") {
		t.Fatalf("changes %q", r.Changes)
	}
	r = invoke(t, root, "add", "GET", "/x")
	if r.Add.Source != "app/api/x/list.go" || !exists(root, "app/api/x/route.go") || exists(root, "src") {
		t.Fatalf("add %+v", r.Add)
	}
	if !strings.Contains(read(t, root, "morph/operations.ts"), `"path":"/api/x"`) {
		t.Fatal("the client misses the new operation")
	}
	invoke(t, root, "check")
}

// A link to a route file that Morph does not manage, with or without a target, does not stop
// generate or check.
func TestLinkedRouteFile(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, "shared/route.js", "export const GET = () => Response.json(1);\n")
	for name, target := range map[string]string{"app/api/search/route.js": "../../../shared/route.js", "app/api/dangling/route.js": "missing.js"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skip(err)
		}
	}
	if r := invoke(t, root, "generate"); !exists(root, "app/api/posts/route.go") || len(r.Warnings) > 0 {
		t.Fatalf("%q", r.Warnings)
	}
	invoke(t, root, "check")
}

// add reports the warnings of the app with the new route, not of the app before it.
func TestAddWarnings(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/admin/middleware.go", "package route\nimport \"net/http\"\nfunc Middleware(next http.Handler) http.Handler { return next }\n")
	if r := invoke(t, root, "generate"); len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "Middleware runs for no route") {
		t.Fatalf("%q", r.Warnings)
	}
	if r := invoke(t, root, "add", "GET", "/admin"); len(r.Warnings) > 0 {
		t.Fatalf("%q", r.Warnings)
	}
}

// morph add rejects a page or route file in the folder of the new operation only when Next.js
// serves it, with the page extensions of next.config, and warns when Morph cannot read them.
func TestAddNextRouteInFolder(t *testing.T) {
	root := rootApp(t)
	write(t, root, "app/api/posts/route.js", "export {}\n")
	var r report
	if err := run(root, []string{"add", "GET", "/posts"}, nil, &r); err != nil || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "MORPH401" || !strings.Contains(r.Diagnostics[0].Message, "a Next.js route that Morph does not manage") || exists(root, "app/api/posts/list.go") {
		t.Fatal(err, r.Diagnostics)
	}
	// Next.js does not serve route.js with these page extensions.
	write(t, root, "next.config.mjs", "export default { pageExtensions: [\"tsx\", \"jsx\"] };\n")
	if r := invoke(t, root, "add", "GET", "/posts", "--dry-run"); len(r.Warnings) != 0 {
		t.Fatalf("%q", r.Warnings)
	}
	// Next.js can serve it with page extensions that Morph cannot read.
	write(t, root, "next.config.mjs", "export default withPlugin({ pageExtensions: [\"tsx\", \"jsx\"] });\n")
	r = invoke(t, root, "add", "GET", "/posts")
	if len(r.Warnings) != 2 || !strings.Contains(r.Warnings[0], "route.js in the same directory conflicts with the generated route.go if Next.js serves it.") || !strings.HasPrefix(r.Warnings[1], "Morph cannot read pageExtensions in next.config.mjs") || !exists(root, "app/api/posts/list.go") {
		t.Fatalf("%q", r.Warnings)
	}
}

func ownedFile(body string) string {
	return fmt.Sprintf("%s\n// SHA256: %x\n%s", output.Marker, sha256.Sum256([]byte(body)), body)
}

// Morph 0.1.0 wrote the client to src/morph in every app.
func TestRootLayoutMigration(t *testing.T) {
	t.Setenv("npm_config_user_agent", "")
	root := rootApp(t)
	write(t, root, "app/api/posts/list.go", listPosts)
	write(t, root, "src/morph/index.ts", ownedFile("export {};\n"))
	write(t, root, "src/morph/tanstack/server.ts", ownedFile("export {};\n"))
	write(t, root, "eslint.config.mjs", "export default [globalIgnores([\"src/morph/**\"])];\n")
	var r report
	if err := run(root, []string{"check"}, nil, &r); err != nil || !slices.Contains(r.Changes, "src/morph/tanstack/server.ts") {
		t.Fatal("check does not see the old client", err, r.Changes)
	}
	r = invoke(t, root, "generate")
	if exists(root, "src") || !exists(root, "morph/index.ts") {
		t.Fatal("generate kept the old client")
	}
	const hint = "Morph moved the generated client from src/morph to morph. Run npx --no morph init to update the linter and formatter ignores."
	if !slices.Equal(r.Warnings, []string{hint}) {
		t.Fatalf("%q", r.Warnings)
	}
	if r := invoke(t, root, "generate"); len(r.Warnings) > 0 {
		t.Fatalf("a run without a move: %q", r.Warnings)
	}
	// Files that Morph does not own stay.
	write(t, root, "src/morph/mine.ts", "export {};\n")
	write(t, root, "src/morph/index.ts", ownedFile("export {};\n"))
	invoke(t, root, "generate")
	if !exists(root, "src/morph/mine.ts") || exists(root, "src/morph/index.ts") {
		t.Fatal("generate removed a file that Morph does not own")
	}
	// No hint when the ignores already have the new folder.
	write(t, root, "eslint.config.mjs", "export default [globalIgnores([\"morph/**\"])];\n")
	write(t, root, "src/morph/index.ts", ownedFile("export {};\n"))
	if r := invoke(t, root, "generate"); exists(root, "src/morph/index.ts") || len(r.Warnings) > 0 {
		t.Fatalf("ignores up to date: %q", r.Warnings)
	}
}

func TestRootLayoutIgnores(t *testing.T) {
	root := rootApp(t)
	write(t, root, "eslint.config.mjs", "export default [globalIgnores([\"src/morph/**\"])];\n")
	write(t, root, ".prettierignore", "src/morph\n")
	var r setupReport
	change := func(name string, apply func() error) error { r.Changes = append(r.Changes, name); return apply() }
	if err := ignores(root, packageJSON{}, &r, change); err != nil || len(r.Manual) > 0 {
		t.Fatal(err, r.Manual)
	}
	if !strings.Contains(read(t, root, "eslint.config.mjs"), `"morph/**"`) || read(t, root, ".prettierignore") != "src/morph\n/morph\n" {
		t.Fatal(read(t, root, "eslint.config.mjs"), read(t, root, ".prettierignore"))
	}
}
