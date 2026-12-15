// Package agents writes the Morph section of the instruction files that coding agents read, such as
// AGENTS.md. Morph is newer than the training data of most models, so the section tells an agent
// where the docs of the installed version are and which rules to follow.
//
// The section sits between two marker lines. Morph changes only the text between them, so the rest
// of the file stays as the user wrote it. Next.js keeps its own section in the same file the same way.
package agents

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/output"
)

const (
	Begin = "<!-- BEGIN:morph-agent-rules -->"
	End   = "<!-- END:morph-agent-rules -->"
	// DocsDir is where the docs of the installed version are, relative to the app.
	DocsDir = "node_modules/@morphtools/core/dist/docs"
	// Import is the line that makes Claude Code read AGENTS.md from CLAUDE.md.
	Import = "@AGENTS.md"
)

// Pages lists the bundled docs pages in the order of the docs sidebar, with what each one covers.
// A test keeps it in step with the docs site. The benchmarks page is left out on purpose.
var Pages = []struct{ Name, Topic string }{
	{"introduction", "what Morph is"},
	{"installation", "what morph init changes, the folder layout, upgrades"},
	{"quick-start", "a first GET and PATCH route called from React"},
	{"how-it-works", "which files you write and which files Morph writes"},
	{"writing-routes", "route functions, path, query and body fields, status codes, headers, shared types"},
	{"calling-routes", "the api client in client components, Server Components and Server Actions"},
	{"tanstack-query", "the TanStack Query adapter"},
	{"swr", "the SWR adapter"},
	{"validation-and-errors", "Validate, morph.Fail, morph.Invalid and errors in React"},
	{"standard-schema", "inputSchema and outputSchema for forms and tests"},
	{"middleware", "code that runs before the routes of a folder"},
	{"authentication", "check the caller in middleware and in routes"},
	{"types", "how Go types become TypeScript types, and what is not supported"},
	{"deployment", "build and run in production"},
	{"cli", "every command, option, JSON field and exit code"},
	{"diagnostics", "every MORPH error code and its fix"},
	{"ai-agents", "how an agent finds, creates and checks routes"},
	{"limits", "what Morph does not support yet"},
}

// Block returns the Morph section for an app with layout l, markers included, with "\n" line
// endings and no final line break.
func Block(l layout.Layout) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line(Begin)
	line("")
	line("## Morph: Go API routes")
	line("")
	line("This app writes its API routes in Go with Morph. Morph is new, so your training data does not know it. Before you write or change a Go route, or the TypeScript that calls one, read the matching page of the Morph docs for the installed version in `%s/`, resolved from the folder of this file. In a monorepo the package can be in a `node_modules` folder higher up. If the docs are not there, install the dependencies of the app or read https://morphtools.dev/llms.txt.", DocsDir)
	line("")
	for _, page := range Pages {
		line("- `%s.md`: %s", page.Name, page.Topic)
	}
	line("")
	routes := fmt.Sprintf("The API routes in `%s` are Go functions. Morph generates the Next.js route files and the typed TypeScript client in `%s`.", l.API, l.Client)
	if l.Unserved != "" {
		routes += fmt.Sprintf(" Never put Go routes in `%s`: Next.js does not serve them.", l.Unserved)
	}
	line(routes)
	line("")
	for _, rule := range []string{
		"List all routes: `npx --no morph routes --json`. Each entry has the TypeScript name, the Go file and the line.",
		"Create a route: `npx --no morph add METHOD '/path/[id]' --name NAME --body key:type --query 'key?:type' --json`. Then edit the Go file that it creates.",
		"After each change to a Go route, run `npx --no morph generate --json`. If `diagnostics` is not empty, apply `fix` and run it again. Then run `npx --no -- tsc --noEmit`.",
		fmt.Sprintf("Never edit `route.go`, `params.go` or the files in `%s`. Never format that folder. If a command reports \"unowned or modified file\", delete that file and run `npx --no morph generate`.", l.Client),
		"One route function per file. The file name is the function name. Rename a route by renaming its file.",
		"Do not use `int`, `map`, `any` or pointers as return values. Use `int32`, structs and slices. An `int64` field needs `json:\"name,string\"`.",
		"Return errors with `morph.Fail(status, \"CODE\", \"message\")`. Return field errors with `morph.Invalid(\"field\", \"message\")`.",
		"Check the user in Go, in `Middleware` or in the route. Every route is a public URL.",
		"A `GET` route must not change data. Morph rejects `POST`, `PUT`, `PATCH` and `DELETE` from other origins with 403 `CROSS_ORIGIN_REQUEST`. To allow an origin, return `morph.TrustOrigins(next, \"https://app.example.com\")` from `Middleware`.",
		"`func Middleware(next http.Handler) http.Handler` in a route folder runs before every route in that folder only, not in subfolders. For an auth check, add a `middleware.go` to each folder that needs it. To stop a request, call `morph.WriteError(w, morph.Fail(...))` and do not call `next`.",
		"To check form or other client data, use `api.NAME.inputSchema` or `api.NAME.outputSchema`. They are Standard Schemas with `safeParse`. Do not write a Zod copy of a Go type. The schemas do not run the Go `Validate` method, so also handle the 422 error.",
		"Put structs and code that more than one route folder uses in `internal/`. Do not define the same struct in two folders.",
		"Do not share data between route folders in Go variables, such as a cache. In `next dev` each route folder runs in its own Go process. Use a database.",
		"In client components import `api` from `@/morph`, or from `@/morph/tanstack` or `@/morph/swr` with those adapters. In server code use `createServerApi` from `@/morph/server`.",
		"`go test ./...`, `go build ./...` and `go mod tidy` fail in the app, because Go does not accept folder names such as `[id]`. Use `go test ./internal/...` and `go get`.",
	} {
		line("- %s", rule)
	}
	line("")
	line("`morph init` writes this section and `morph dev` keeps it up to date. Do not edit it, because the next update replaces it. Write your own instructions outside the BEGIN and END lines.")
	line("")
	b.WriteString(End)
	return b.String()
}

// Apply returns src with block in place of its Morph section, or with block added at the end when
// src has no section. It keeps CRLF line endings. It returns false when the markers are broken: a
// marker is missing, repeated or out of order. Then it does not guess which text is Morph's.
func Apply(src []byte, block string) ([]byte, bool) {
	if bytes.Contains(src, []byte("\r\n")) {
		block = strings.ReplaceAll(block, "\n", "\r\n")
	}
	begins, ends := bytes.Count(src, []byte(Begin)), bytes.Count(src, []byte(End))
	if begins == 0 && ends == 0 {
		out := bytes.Clone(src)
		if len(bytes.TrimSpace(out)) > 0 {
			out = append(bytes.TrimRight(out, "\r\n"), []byte(newline(src)+newline(src))...)
		} else {
			out = nil
		}
		return append(append(out, block...), newline(src)...), true
	}
	begin, end := bytes.Index(src, []byte(Begin)), bytes.Index(src, []byte(End))
	if begins != 1 || ends != 1 || end < begin {
		return src, false
	}
	out := append(bytes.Clone(src[:begin]), block...)
	return append(out, src[end+len(End):]...), true
}

// HasBlock reports whether src has exactly one complete Morph section.
func HasBlock(src []byte) bool {
	begin, end := bytes.Index(src, []byte(Begin)), bytes.Index(src, []byte(End))
	return bytes.Count(src, []byte(Begin)) == 1 && bytes.Count(src, []byte(End)) == 1 && begin < end
}

// AddImport returns src with a line that imports AGENTS.md, unless src already has one.
func AddImport(src []byte) []byte {
	for _, line := range strings.Split(string(src), "\n") {
		if l := strings.TrimSpace(line); l == Import || l == "@./AGENTS.md" {
			return src
		}
	}
	if len(bytes.TrimSpace(src)) == 0 {
		return []byte(Import + newline(src))
	}
	return append(bytes.TrimRight(bytes.Clone(src), "\r\n"), []byte(newline(src)+newline(src)+Import+newline(src))...)
}

func newline(src []byte) string {
	if bytes.Contains(src, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// ErrLink reports an instruction file that is a symbolic link to a file outside its own folder, or
// to something that is not a regular file. Morph does not change such a file, because the change
// would reach a file that it was not asked to change.
var ErrLink = errors.New("symbolic link")

// Target returns the file that Morph changes for the instruction file root/name. That is the file
// itself, or the file that it links to when the link stays in the same folder, as with an AGENTS.md
// that links to CLAUDE.md. A missing file returns its own path and fs.ErrNotExist.
func Target(root, name string) (string, error) {
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil {
		return path, err
	}
	if info.Mode().IsRegular() {
		return path, nil
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return path, ErrLink
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path, ErrLink
	}
	dir, err := filepath.EvalSymlinks(root)
	if err != nil || filepath.Dir(target) != dir {
		return path, ErrLink
	}
	if info, err := os.Stat(target); err != nil || !info.Mode().IsRegular() {
		return path, ErrLink
	}
	return filepath.Join(root, filepath.Base(target)), nil
}

// Names are the instruction files that can hold the Morph section.
var Names = []string{"AGENTS.md", "CLAUDE.md"}

// Refresh brings an existing Morph section in the instruction files of root up to date. It never
// adds a section, so a user who removed it keeps it removed. It returns the files that it changed,
// relative to root.
func Refresh(root string, l layout.Layout) ([]string, error) {
	var changed []string
	var seen []os.FileInfo
	block := Block(l)
	for _, name := range Names {
		path, err := Target(root, name)
		if err != nil {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || slices.ContainsFunc(seen, func(other os.FileInfo) bool { return os.SameFile(other, info) }) {
			continue
		}
		seen = append(seen, info)
		src, err := os.ReadFile(path)
		if err != nil {
			return changed, err
		}
		if !HasBlock(src) {
			continue
		}
		updated, _ := Apply(src, block)
		if bytes.Equal(src, updated) {
			continue
		}
		if err := output.Replace(path, updated, info.Mode().Perm()); err != nil {
			return changed, err
		}
		changed = append(changed, filepath.Base(path))
	}
	return changed, nil
}
