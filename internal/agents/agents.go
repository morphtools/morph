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
	"syscall"
	"unicode"
	"unicode/utf8"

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

// commands returns how the package manager runs the local morph, tsc and next binaries of the app.
// Each form fails when the binary is not installed and never downloads a package. Any manager other
// than pnpm, Yarn or Bun, including "", gets npx.
func commands(manager string) (morph, tsc, next string) {
	switch manager {
	case "pnpm":
		return "pnpm exec morph", "pnpm exec tsc", "pnpm exec next"
	case "yarn":
		return "yarn morph", "yarn tsc", "yarn next"
	case "bun":
		return "bun run morph", "bun run tsc", "bun run next"
	default:
		// Without --, npm reads --noEmit as its own option.
		return "npx --no morph", "npx --no -- tsc", "npx --no next"
	}
}

// Block returns the Morph section for an app with layout l, markers included, with "\n" line
// endings and no final line break. The commands in it use the package manager manager: "pnpm",
// "yarn" or "bun", or npx for any other value.
func Block(l layout.Layout, manager string) string {
	morph, tsc, next := commands(manager)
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
		fmt.Sprintf("List all routes: `%s routes --json`. Each entry has the TypeScript name, the Go file and the line.", morph),
		fmt.Sprintf("Create a route: `%s add METHOD '/path/[id]' --name NAME --body key:type --query 'key?:type' --json`. Then edit the Go file that it creates.", morph),
		fmt.Sprintf("To use TanStack Query or SWR, run `%s adapter add tanstack --json` or `%s adapter add swr --json`. It installs the packages at the version of the Go tool, adds the adapter to `morph.config.json` and generates its files. `%s adapter remove NAME --json` undoes it. Do not edit `adapters` in `morph.config.json` or install `@morphtools/tanstack` or `@morphtools/swr` yourself.", morph, morph, morph),
		fmt.Sprintf("After each change to a Go route, run `%s generate --json`. If `diagnostics` is not empty, apply `fix` and run it again. Then run `%s --noEmit`. If there is no `.next` folder, run `%s typegen` before `tsc`.", morph, tsc, next),
		fmt.Sprintf("Never edit `route.go`, `params.go` or the files in `%s`. Never format that folder. If a command reports \"unowned or modified file\", move the file aside, check it for your own code, then run `%s generate`.", l.Client, morph),
		"One route function per file. The file name is the function name. Rename a route by renaming its file.",
		"Do not use `map` or `any` in route types, or a pointer as a return value. Use structs and slices. `int` is fine for counts, sizes and limits, including in path and query fields. `int`, `int64`, `uint` and `uint64` map to TypeScript `number` (safe integers only, otherwise an error). For an ID that can reach 2^53, use `json:\"id,string\"` (TypeScript `string`) or `json:\"id,string\" morph:\"bigint\"` (TypeScript `bigint`) in JSON. For such an ID in a path or query field, use `morph:\"bigint\"` (TypeScript `bigint`) or a Go `string`.",
		"A catch-all folder `[...slug]` or `[[...slug]]` must be the last segment. `PathParams` gets `Slug []string`, and TypeScript passes `slug: [\"a\", \"b\"]`. Do not declare `ParamValues` yourself.",
		"Next.js sends a URL to a static folder first, then to `[id]`, then to a catch-all, whatever the method. So `{ id: \"search\" }` next to a `search` folder, or one catch-all item next to `[id]`, reaches the other route, and the client rejects the call with an `invalid_path` error that names it. Use another value or call that route. If the items of a catch-all are user data, such as file names, put other routes in a different folder, such as `files-search` or `search/files`, not next to the catch-all: each static route there takes a name from the data for good.",
		"Return errors with `morph.Fail(status, \"CODE\", \"message\")`. Return field errors with `morph.Invalid(\"field\", \"message\")`.",
		"Check the user in Go, in `Middleware` or in the route. Every route is a public URL.",
		"A `GET` route must not change data. Morph rejects `POST`, `PUT`, `PATCH` and `DELETE` from other origins with 403 `CROSS_ORIGIN_REQUEST`. To allow an origin, return `morph.TrustOrigins(next, \"https://app.example.com\")` from `Middleware`.",
		"`func Middleware(next http.Handler) http.Handler` in a route folder runs before every route in that folder only, not in subfolders. For an auth check, add a `middleware.go` to each folder that needs it. To stop a request, call `morph.WriteError(w, morph.Fail(...))` and do not call `next`.",
		"To check form or other client data, use `api.NAME.inputSchema` or `api.NAME.outputSchema`. They are Standard Schemas with `safeParse`. Do not write a Zod copy of a Go type. The schemas do not run the Go `Validate` method, so also handle the 422 error.",
		"Put structs and code that more than one route folder uses in `internal/`. Do not define the same struct in two folders.",
		"Keep shared data in a database. In `next dev`, each route folder has its own copy of in-memory Go data. In production (`next start`), the folders share it only through one variable in a package that they all import, such as a package in `internal/`.",
		"In client components import `api` from `@/morph`, or from `@/morph/tanstack` or `@/morph/swr` with those adapters. In server code use `createServerApi` from `@/morph/server`. In a Server Component, put the component that calls a route inside `<Suspense>`: with Cache Components, `next build` fails without it.",
		"`go test ./...`, `go build ./...` and `go mod tidy` fail in the app, because Go does not accept folder names such as `[id]`. `go test` also fails inside a catch-all folder because only Next.js builds provide `ParamValues`. Keep route logic in `internal/`, test it with `go test ./internal/...`, and add dependencies with `go get`.",
	} {
		line("- %s", rule)
	}
	line("")
	line("`morph init` writes this section and `morph dev` keeps it up to date. Do not edit it, because the next update replaces it. Write your own instructions outside the BEGIN and END lines.")
	line("")
	b.WriteString(End)
	return b.String()
}

var (
	// ErrBroken reports markers that are missing, repeated, out of order or not on a line of their
	// own. Then Morph does not guess which text is its own.
	ErrBroken = errors.New("broken Morph section")
	// ErrEncoding reports a file that is not UTF-8 text, such as a UTF-16 file from a Windows editor.
	ErrEncoding = errors.New("not UTF-8 text")
	// ErrLink reports an instruction file that is a symbolic link to a file outside its own folder, or
	// that is not a regular file. Morph does not change such a file, because the change would reach a
	// file that it was not asked to change.
	ErrLink = errors.New("symbolic link")
	// ErrHardLink reports a file with more than one name. Morph replaces a file with a new one, which
	// would split the names.
	ErrHardLink = errors.New("hard link")
	// ErrReadOnly reports a file without write permission.
	ErrReadOnly = errors.New("read-only file")
)

// find returns where the Morph section of src starts and ends, and whether src has one. Each
// marker must appear once, on a line of its own, BEGIN before END. A marker inside a sentence
// makes the section broken.
func find(src []byte) (begin, end int, found bool, err error) {
	text := bytes.TrimPrefix(src, bom)
	offset := len(src) - len(text)
	var line, beginLine int
	for raw := range bytes.Lines(text) {
		line++
		value := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
		switch value {
		case Begin:
			if found {
				return 0, 0, false, fmt.Errorf("%w at line %d: duplicate BEGIN", ErrBroken, line)
			}
			begin, beginLine, found = offset, line, true
		case End:
			if !found {
				if bytes.Contains(src, []byte(Begin)) {
					return 0, 0, false, fmt.Errorf("%w at line %d: END before BEGIN", ErrBroken, line)
				}
				return 0, 0, false, fmt.Errorf("%w at line %d: missing BEGIN", ErrBroken, line)
			}
			if end != 0 {
				return 0, 0, false, fmt.Errorf("%w at line %d: duplicate END", ErrBroken, line)
			}
			end = offset + len(End)
		default:
			if strings.Contains(value, Begin) || strings.Contains(value, End) {
				return 0, 0, false, fmt.Errorf("%w at line %d: each marker must be on its own line", ErrBroken, line)
			}
		}
		offset += len(raw)
	}
	if found && end == 0 {
		return 0, 0, false, fmt.Errorf("%w starting at line %d: missing END", ErrBroken, beginLine)
	}
	return begin, end, found, nil
}

// Apply returns src with block in place of its Morph section, or with block added at the end when
// src has no section. It keeps CRLF line endings and changes no other text.
func Apply(src []byte, block string) ([]byte, error) {
	if !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 {
		return src, ErrEncoding
	}
	if bytes.Contains(src, []byte("\r\n")) {
		block = strings.ReplaceAll(block, "\n", "\r\n")
	}
	begin, end, found, err := find(src)
	if err != nil {
		return src, err
	}
	if found {
		out := append(bytes.Clone(src[:begin]), block...)
		return append(out, src[end:]...), nil
	}
	out := append(bytes.Clone(src), separator(src)...)
	return append(append(out, block...), newline(src)...), nil
}

// separator returns the line breaks that end src with a blank line, so that a new paragraph can
// follow without a change to the text that is already there.
func separator(src []byte) string {
	src = bytes.TrimPrefix(src, bom)
	if len(src) == 0 {
		return ""
	}
	nl := newline(src)
	body, ended := bytes.CutSuffix(src, []byte("\n"))
	if !ended {
		if len(bytes.TrimSpace(src)) == 0 {
			return nl
		}
		return nl + nl
	}
	if last := body[bytes.LastIndexByte(body, '\n')+1:]; len(bytes.TrimSpace(last)) == 0 {
		return ""
	}
	return nl
}

// HasBlock reports whether src has a complete Morph section.
func HasBlock(src []byte) bool {
	_, _, found, err := find(src)
	return found && err == nil
}

var bom = []byte("\xEF\xBB\xBF")

func newline(src []byte) string {
	if bytes.Contains(src, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// UsesClaude reports whether Claude Code works on the app: it runs this command, or the app or
// the editor workspace has Claude Code files.
func UsesClaude(root, workspace string) bool {
	if os.Getenv("CLAUDECODE") == "1" || strings.HasPrefix(os.Getenv("AI_AGENT"), "claude") {
		return true
	}
	for _, dir := range []string{root, workspace} {
		if info, err := os.Stat(filepath.Join(dir, ".claude")); err == nil && info.IsDir() {
			return true
		}
	}
	info, err := os.Stat(filepath.Join(workspace, "CLAUDE.md"))
	return err == nil && info.Mode().IsRegular()
}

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

// LinksTo follows a chain of links to other in the same folder, even when a
// dry run has not created other yet and EvalSymlinks cannot resolve it.
func LinksTo(root, name, other string) bool {
	app, err := os.Stat(root)
	if err != nil {
		return false
	}
	path := filepath.Join(root, name)
	fold := ignoresCase(path)
	for range 255 { // Bound cycles as in filepath.EvalSymlinks.
		target, err := os.Readlink(path)
		if err != nil {
			return false
		}
		if !filepath.IsAbs(target) {
			// Keep ".." components so the filesystem resolves them through links.
			dir, _ := filepath.Split(path)
			target = dir + target
		}
		dir, base := filepath.Split(target)
		// On a volume that ignores letter case, as on macOS by default, agents.md
		// is AGENTS.md once the real run creates it.
		if base == other || fold && strings.EqualFold(base, other) {
			if parent, err := os.Stat(dir); err == nil && os.SameFile(parent, app) {
				return true
			}
		}
		path = target
	}
	return false
}

// ignoresCase reports whether the folder of path, an existing file or link, also finds it by its
// name in other letter case.
func ignoresCase(path string) bool {
	dir, name := filepath.Split(path)
	other := strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}, name)
	if other == name {
		return false
	}
	a, err := os.Lstat(path)
	if err != nil {
		return false
	}
	b, err := os.Lstat(dir + other)
	return err == nil && os.SameFile(a, b)
}

// Writable checks that Morph can replace the existing file at path without a side effect.
func Writable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0200 == 0 {
		return ErrReadOnly
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Nlink > 1 {
		return ErrHardLink
	}
	return nil
}

// Names are the instruction files that can hold the Morph section.
var Names = []string{"AGENTS.md", "CLAUDE.md"}

// Refresh brings an existing Morph section in the instruction files of root up to date. It never
// adds a section, so a user who removed it keeps it removed. It returns the files that it changed,
// relative to root. manager is the package manager, as in Block.
func Refresh(root string, l layout.Layout, manager string) ([]string, error) {
	var changed []string
	var seen []os.FileInfo
	var errs []error
	block := Block(l, manager)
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
			errs = append(errs, err)
			continue
		}
		if !HasBlock(src) {
			continue
		}
		updated, err := Apply(src, block)
		if err == nil && !bytes.Equal(src, updated) {
			err = Writable(path)
			if err == nil {
				err = output.Replace(path, updated, info.Mode().Perm())
			}
			if err == nil {
				changed = append(changed, filepath.Base(path))
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(path), err))
		}
	}
	return changed, errors.Join(errs...)
}
