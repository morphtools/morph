// Package layout decides where a Next.js app keeps its Go routes and the generated client.
package layout

import (
	"os"
	"path/filepath"
)

// Layout holds app-relative slash paths.
type Layout struct {
	App    string // app or src/app
	API    string // app/api or src/app/api, the folder that Next.js serves
	Client string // morph or src/morph, the generated TypeScript client
	// Unserved is src/app/api in the root layout: Next.js serves no route there. It is empty in
	// the src layout, because the src layout has no root app folder.
	Unserved string
	// Legacy is src/morph in the root layout: Morph 0.1.0 wrote the client there for every app.
	Legacy string
}

// Detect follows Next.js: a root app or pages folder wins over src/app and src/pages. With the
// default tsconfig alias of create-next-app, "@/morph" then resolves in both layouts.
func Detect(root string) Layout {
	for _, dir := range []string{"app", "pages"} {
		if info, err := os.Stat(filepath.Join(root, dir)); err == nil && info.IsDir() {
			return Layout{App: "app", API: "app/api", Client: "morph", Unserved: "src/app/api", Legacy: "src/morph"}
		}
	}
	return Layout{App: "src/app", API: "src/app/api", Client: "src/morph"}
}
