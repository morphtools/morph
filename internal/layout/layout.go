// Package layout decides where a Next.js app keeps its Go routes and the generated client.
package layout

import (
	"io/fs"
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
}

// Detect follows Next.js: a root app or pages folder wins over src/app and src/pages. With the
// default tsconfig alias of create-next-app, "@/morph" then resolves in both layouts.
//
// A symbolic link in place of the root app folder counts as that folder, also without a target,
// so the layout does not change when the link breaks: the commands then refuse the link, see
// output.CheckLinks, and do not generate into src/app in place of app.
func Detect(root string) Layout {
	rootLayout := Layout{App: "app", API: "app/api", Client: "morph", Unserved: "src/app/api"}
	if info, err := os.Lstat(filepath.Join(root, "app")); err == nil && (info.IsDir() || info.Mode()&fs.ModeSymlink != 0) {
		return rootLayout
	}
	if info, err := os.Stat(filepath.Join(root, "pages")); err == nil && info.IsDir() {
		return rootLayout
	}
	return Layout{App: "src/app", API: "src/app/api", Client: "src/morph"}
}

// Private reports whether a folder of the app folder with this name is private, such as _lib:
// Next.js serves no page or route in it or in its subfolders. Next.js serves the pages and routes
// in every other folder, also in dot folders such as .well-known and in vendor and node_modules.
// The scan and the watcher look for the Next.js routes of the app with this rule.
func Private(name string) bool {
	return len(name) > 0 && name[0] == '_'
}

// RouteFile reports whether the entry d at path counts as a page or route file, such as route.ts,
// when its name is one: a regular file, or a symbolic link to a regular file. Next.js 16 serves a
// link to a regular file in next dev and next start. It leaves a link without a target out of
// next build, while next dev answers its URLs with 404, so Morph does not count such a link and
// rejects no call because of it. The scan and the watcher count the page and route files with
// this rule. Neither follows a link to a folder: next build serves the routes in it, but next dev
// stops answering, so Morph does not count them either.
func RouteFile(path string, d fs.DirEntry) bool {
	if d.Type().IsRegular() {
		return true
	}
	if d.Type()&fs.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
