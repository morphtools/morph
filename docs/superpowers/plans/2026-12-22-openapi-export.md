# OpenAPI Export Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Write an OpenAPI 3.1 document from Go routes with `morph openapi`, and keep it current when `morph.config.json` has an `openapi` path.

**Architecture:** The scanner adds Go comments to the existing contract model. A new renderer in `internal/generate` turns the model into JSON, and a new function in `internal/output` applies the ownership rule for JSON. `runRoutes` in `cmd/morph/main.go`, which every generating command already uses, connects them.

**Tech Stack:** Go 1.27 standard library only (`encoding/json/jsontext`, `go/ast`, `go/doc`), Node test runner for the launcher, Fumadocs MDX for the docs.

**Spec:** `docs/superpowers/specs/2026-12-22-openapi-export-design.md`

## Global Constraints

- No new Go or npm dependencies.
- The TypeScript, `route.go` and `params.go` output stays byte-identical.
- Output is deterministic: no timestamps, no absolute paths.
- The document ends in one newline and uses two-space indentation.
- Never use em dashes in code, comments, docs or commit messages.
- Docs show npm, pnpm and Bun only, never Yarn. No migration notes.
- Work on the branch `feat/openapi-export`. Commits are signed, follow Conventional Commits and have no attribution trailer. Check each one with `git verify-commit HEAD`.
- During a task, run only the named tests. `cmd/morph` takes about 40 seconds and `internal/scan` about 15, so run whole packages in parallel, as in Task 6.

## Review Focus

- A handwritten `openapi.json` already exists: the command fails and leaves every file unchanged (Task 3, Task 4).
- A formatter reformats the document: `check` passes and `generate` does not rewrite it (Task 3).
- A recursive or nullable model: the renderer ends, and `null` is allowed next to the `$ref` (Task 2).
- The app sets `basePath` and `trailingSlash`: the base path is only in `servers`, not twice (Task 2, Task 4).
- The last route is deleted: the document stays valid with empty `paths`, and the TypeScript client is removed as before (Task 4).

---

### Task 1: Comments in the contract model

**Files:**
- Modify: `internal/contract/model.go` (`Type`, `Field`)
- Modify: `internal/scan/scan.go` (`scanState`), `internal/scan/load.go` (`check`), `internal/scan/model.go` (`name`, `fields`)
- Test: `internal/scan/scan_test.go`

**Interfaces:**
- Produces: `contract.Type.Doc string` and `contract.Field.Doc string`, both `json:"doc,omitempty"`.

- [ ] **Step 1: Write `TestModelDocs`**

Use `fixture`, `write` and `valid`. Put this in `app/api/posts/[id]/byId.go`, with `§` for backquotes, and `Page` in an imported package `models`:

```go
// ByIdInput selects a post.
type ByIdInput struct {
	// ID of the post.
	ID string §path:"id"§
	Lang *string §query:"lang"§ // Language of the response.
	Plain *string §query:"plain"§
}

// models.Page, in models/page.go:
// Page is one page of results.
type Page[T any] struct {
	// Items on this page.
	Items []T §json:"items"§
}

// Returns one post.
//
// morph:GET
func byId(r *http.Request, in ByIdInput) (models.Page[string], error)
```

Assert: `Input.Doc == "ByIdInput selects a post."`, field docs are `"ID of the post."`, `"Language of the response."` and `""`, `Output.Doc == "Page is one page of results."`, `Output.Fields[0].Doc == "Items on this page."`. Add a second case: a type with `// State of a post.` followed by `// morph:enum` has `Doc == "State of a post."`. Add a third: a field from an embedded generated `PathParams` has an empty `Doc`.

- [ ] **Step 2: Run it.** `go test ./internal/scan -run '^TestModelDocs$'`. Expected: build failure, `Doc` undefined.

- [ ] **Step 3: Implement**

Add `docs map[token.Pos]string` to `scanState` and initialize it where `enums` is initialized. In `loader.check`, after the type check, record comments by the position of the declared name. That position equals `types.Object.Pos()`, also for fields of generic instances. Use `ast.Inspect` so nested struct types count too. For a `TypeSpec`, use its own `Doc`, or the `Doc` of a `GenDecl` without parentheses. For an `ast.Field`, use `Doc`, or `Comment` when `Doc` has no text. Pass each group through `directives` and store its text. Set `m.Doc` in `walk.name` and `Doc` in `walk.fields`.

- [ ] **Step 4: Run** `go test ./internal/scan ./internal/generate ./internal/contract ./internal/scaffold`. Expected: PASS, with no change to an existing expectation.

- [ ] **Step 5: Commit** `feat(scan): read the comments of types and fields`

---

### Task 2: OpenAPI renderer

**Files:**
- Create: `internal/generate/openapi.go`
- Test: `internal/generate/openapi_test.go`

**Interfaces:**
- Consumes: `Type.Doc` and `Field.Doc` from Task 1; `collectModels(ops) (models, []contract.Diagnostic)`, where `models[identity].name` is the public name and `.input` tells whether an input reaches the model.
- Produces:

```go
type APIInfo struct{ Title, Version, BasePath string }

// OpenAPI returns the document without its ownership field, and a warning for each operation that
// OpenAPI cannot describe. The paths of ops include info.BasePath.
func OpenAPI(ops []contract.Operation, info APIInfo) (doc []byte, warnings []string, diagnostics []contract.Diagnostic)
```

- [ ] **Step 1: Write the failing tests.** Decode the result into `map[string]any` and compare parts of it with decoded JSON literals.

`TestOpenAPIOperation`: a PATCH at `/blog/api/posts/[id]/` named `posts.rename`, with `Context: true`, doc `"Renames a post.\n\nOnly the owner can."`, input fields `id` (path, doc `"ID of the post."`), `notify` (optional query bool) and `title` (JSON string), and the output `Post`. `APIInfo{"shop", "1.2.0", "/blog"}`. Expect `openapi` `"3.1.0"`, `info` `{"title":"shop","version":"1.2.0"}`, `servers` `[{"url":"/blog"}]`, and exactly this at `paths["/api/posts/{id}/"].patch`:

```json
{
  "operationId": "posts.rename",
  "tags": ["posts"],
  "summary": "Renames a post.",
  "description": "Renames a post.\n\nOnly the owner can.",
  "parameters": [
    { "name": "id", "in": "path", "required": true, "description": "ID of the post.", "schema": { "type": "string" } },
    { "name": "notify", "in": "query", "schema": { "type": "boolean" } }
  ],
  "requestBody": {
    "required": true,
    "content": { "application/json": { "schema": {
      "type": "object",
      "properties": { "title": { "type": "string" } },
      "required": ["title"],
      "additionalProperties": false
    } } }
  },
  "responses": {
    "200": { "description": "OK", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Post" } } } },
    "201": { "description": "Created", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Post" } } } },
    "default": { "$ref": "#/components/responses/MorphError" }
  }
}
```

Also expect that a GET at the same path is a second key of the same path item, that an operation without `Context` has no `201`, and that one without a comment or a namespace has no `summary`, `description` or `tags`.

`TestOpenAPISchemas`: a table with one JSON field per row of the spec table "Schemas". Take the expected schema from that table, with the patterns and limits exactly as written there. Include a nullable scalar (`{"type":["string","null"]}`), a nullable model (`{"anyOf":[{"$ref":"#/components/schemas/Post"},{"type":"null"}]}`), a map with an enum key and one with an `int64` key, and a field doc next to a `$ref`.

`TestOpenAPIModels`: a recursive `Comment` (`replies` is a slice of a `Ref`) as input and output gives one component, referenced from the body and the response, with `additionalProperties: false`. A model that only an output reaches has no `additionalProperties`. The input of `TestOpenAPIOperation` is not a component. A type doc is the `description` of its component. Two `User` models from packages `a/models` and `b/models` give `AModelsUser` and `BModelsUser`.

`TestOpenAPICatchAll`: `/api/docs/[...slug]` and `/api/guides/[[...slug]]` are not in `paths`, and the warnings are, for each one in name order:

```text
GET /api/docs/[...slug] (docs.bySlug) is not in the OpenAPI document, because OpenAPI has no standard form for catch-all segments.
```

`TestOpenAPIEmpty`: `OpenAPI(nil, APIInfo{})` gives title `API`, version `0.0.0`, server `/`, `paths` equal to `{}`, and `components` with only `MorphError` in `schemas` and `responses`.

`TestOpenAPIDeterministic`: `fixture()` and its reversed copy give equal bytes. The text contains no `\u003c` for a doc with `<b>`, and it ends in `}\n`.

- [ ] **Step 2: Run** `go test ./internal/generate -run '^TestOpenAPI'`. Expected: build failure, `OpenAPI` undefined.

- [ ] **Step 3: Implement `OpenAPI`**

Use small structs for the document, the operation, the parameter and the schema, so that the key order is the one in the test above and `openapi`, `info`, `servers`, `paths`, `components` at the top. Encode with `SetEscapeHTML(false)` and a two-space indent. Clone and sort `ops` by name. Call `collectModels` with all operations, also the catch-all ones, so names match the TypeScript names. Add a component when a reference first needs it, and register its name before rendering its fields, so recursion ends. Take the summary from `new(doc.Package).Synopsis`. Property order inside `properties` is alphabetical, from the Go map encoding, while `required` follows the declaration.

- [ ] **Step 4: Run** `go test ./internal/generate`. Expected: PASS.

- [ ] **Step 5: Commit** `feat(generate): render an OpenAPI document from the contract`

---

### Task 3: Ownership of the JSON document

**Files:**
- Modify: `internal/output/output.go`
- Test: `internal/output/output_test.go`

**Interfaces:**
- Produces:

```go
// PlanDocument returns the change that brings the JSON document name up to date, or nil when its
// content is current. body is an object without x-morph. A file that Morph did not write, or that
// was edited, gives ErrForeignDocument.
func PlanDocument(root, name string, body []byte) (*Change, error)

var ErrForeignDocument = errors.New("Morph did not write this file, or it was edited after Morph wrote it.")
```

- [ ] **Step 1: Write `TestDocumentOwnership`** with these subtests, each on a new `t.TempDir()`:
  - `new`: a missing `public/openapi.json` gives a change. After `Apply`, the file exists, its last key is `x-morph` with a 64-digit hex `sha256`, and a second `PlanDocument` gives nil.
  - `formatted`: compact the written file with `json.Compact`, and convert another copy to CRLF. Both give nil.
  - `stale`: a different body gives a change, also after the old file was compacted.
  - `edited`: change a value in the file. `errors.Is(err, ErrForeignDocument)` is true.
  - `foreign`: `{"openapi":"3.1.0"}`, `[]`, an empty file and `not json` each give the same error, and the file bytes do not change.
  - `link`: `public` is a symbolic link to another folder. The error is a `*LinkError`.

- [ ] **Step 2: Run** `go test ./internal/output -run '^TestDocumentOwnership$'`. Expected: build failure, `PlanDocument` undefined.

- [ ] **Step 3: Implement `PlanDocument`**

Move the symbolic link loop of `Plan` into `func refuseLink(root, name string) error` and call it from both. The hash is the hex SHA-256 of `jsontext.Value.Canonicalize` over the object without `x-morph`. Append `x-morph` as the last member of `body` and keep the rest of its bytes. `Plan` and `wrap` keep their behavior.

- [ ] **Step 4: Run** `go test ./internal/output`. Expected: PASS.

- [ ] **Step 5: Commit** `feat(output): protect generated JSON documents`

---

### Task 4: Config key, command and automatic updates

**Files:**
- Modify: `cmd/morph/config.go` (`appConfig`, `readConfig`), `cmd/morph/setup.go` (`packageJSON`), `cmd/morph/main.go` (`commands`, `usage`, `main`, `execute`, `runRoutes`)
- Modify: `packages/core/bin/morph.mjs:52` and `:324` (add `"openapi"` to both command lists)
- Create: `cmd/morph/openapi_test.go`
- Test: `packages/core/test/bin.test.mjs`

**Interfaces:**
- Consumes: `generate.OpenAPI`, `generate.APIInfo`, `output.PlanDocument`.
- Produces: `appConfig.OpenAPI string` (empty when off), `packageJSON.Version string`, `const defaultDocument = "openapi.json"`.

- [ ] **Step 1: Write the failing Go tests** with `app`, `write`, `read`, `invoke` and `exists`:
  - `TestOpenAPICommand`: without the key, `add GET /posts` and `generate` do not create `openapi.json`. `openapi` creates it, and its `Changes` is exactly `["openapi.json"]`. A second run has no changes. Then `generate` neither changes nor removes it, and `check` passes after a new route makes it old. With `package.json` `{"name":"shop","version":"1.2.0"}`, `info` has these values. After `src/morph` is deleted, `openapi` does not create it again.
  - `TestOpenAPIConfig`: with `{"openapi":"public/openapi.json"}`, `add GET '/posts/[id]' --dry-run` lists the document and does not write it. The real `add` lists and writes it. After a comment on the function changes, `check` gives `MORPH301` with `Source` `public/openapi.json`, and `generate` fixes it. After the last Go route file is deleted, `generate` leaves `"paths": {}` and removes `src/morph/operations.ts`. After the key is removed, `generate` leaves the document in place. `openapi` with the key writes to the configured path and not to the root.
  - `TestOpenAPIRouteFolder`: with `src/app/openapi.json/document.json` and a handwritten `route.ts` next to it, `generate` and `check` pass, and `route.ts` does not change. Repeat with the folder `src/app/api/openapi.json`.
  - `TestOpenAPIURLs`: `basePath` `/blog` and `trailingSlash` `true` give server `/blog` and path `/api/posts/{id}/`.
  - `TestOpenAPIForeignFile`: a handwritten `public/openapi.json` makes `add`, `generate`, `check` and `openapi` report exactly one diagnostic `MORPH303`, with `Source` `public/openapi.json` and the message and fix of the spec. The Go file, the client and the document are as before.
  - `TestOpenAPIConfigErrors`: `true`, `null`, `""`, `"/tmp/a.json"`, `"../a.json"`, `"a/../b.json"`, `"public\\a.json"`, `"public/openapi.yaml"` and `".json"` each give `morph.config.json: openapi must be the path of a .json file in the app, such as public/openapi.json`.
  - `TestOpenAPIWatchRun`: `execute(root, []string{"generate"}, state)` with the key puts the document in `state.outputs`. A changed source since `state.before` writes nothing, as in `TestWatchRunRestoresGeneratedFile`.
  - `TestOpenAPIInit`: `init` on an app with the key and one route writes the document, and `init --dry-run` only lists it. Use the setup helpers of `init_generate_test.go`.

- [ ] **Step 2: Write the failing launcher test** in `bin.test.mjs`: next to the existing cases for `generate --json`, expect the same JSON error report for `openapi --json`.

- [ ] **Step 3: Run both.** `go test ./cmd/morph -run '^TestOpenAPI'` and `node --test packages/core/test/bin.test.mjs`, in parallel. Expected: FAIL.

- [ ] **Step 4: Implement**

Validate the key with `fs.ValidPath`, no backslash, and a base name that is longer than `.json` and ends in it. Add the command after `routes`:

```go
{"openapi", "[--json]", "Write the OpenAPI document of the Go routes: to \"openapi\" in morph.config.json, or to openapi.json"},
```

Add `openapi` to the `--json` sentence of `usage` and to the argument check of `generate`, `routes` and `check` in `main`. In `runRoutes`, after the `routes` branch, the target is `cfg.OpenAPI`, or `defaultDocument` for the `openapi` command without the key. The `openapi` command skips `generate.Render`, `output.Plan` and `edits`. When there is a target, call `generate.OpenAPI`, append its warnings to `r.Warnings`, and append the change of `output.PlanDocument` to `changes` before the snapshot comparison, so `check`, dry runs, reports and `Apply` need no other branch. Add the target to `r.outputs`. Turn `output.ErrForeignDocument` into the `MORPH303` diagnostic of the spec and return without a write. In `execute`, the fix of an error of the `openapi` command says `run morph openapi` in place of `run morph generate`.

- [ ] **Step 5: Run both again**, and `go vet ./...`. Expected: PASS.

- [ ] **Step 6: Commit** `feat(cli): add morph openapi and the openapi config key`

---

### Task 5: Documentation, diagnostics, llms files and agent instructions

**Files:**
- Create: `apps/docs/content/docs/openapi.mdx`, `.changeset/openapi-export.md`
- Modify: `apps/docs/content/docs/meta.json` (after `standard-schema`), `cli.mdx`, `writing-routes.mdx`, `diagnostics.mdx`, `how-it-works.mdx`, `limits.mdx`, `ai-agents.mdx`, `README.md`, `packages/core/README.md` if it lists features, `docs/spec.md`, `internal/agents/agents.go` (`Pages` and the rules)
- Test: `internal/agents/agents_test.go`, `packages/core/test/docs.test.mjs`

`/llms.txt`, `/llms-full.txt` and the docs bundled in `@morphtools/core` are built from `meta.json` and the front matter, so the new page reaches them through its entry, its `title` and its `description`. `TestPages` fails until `Pages` in `agents.go` has it too.

- [ ] **Step 1: Write `openapi.mdx`** in the style of `standard-schema.mdx`: short sentences, plain words, a working example first. A reader who has never used OpenAPI must understand what they get and which of the two setups to choose. Cover, in this order:
  1. What the document is, who reads it, and that your own app keeps using `api`.
  2. Write it once: `npx morph openapi`, and a shortened real output for the `posts/[id]` route of the quick start.
  3. Keep it current: the config key, then a table that says for each command whether it updates the document (`dev`, `watch`, `add`, `generate`, `init`, `adapter`), and that `check` reports an old one.
  4. Serve it: `public/openapi.json` with no code, or `src/app/openapi.json/document.json` with the two-line `route.ts` (`import document from "./document.json"` and `export const GET = () => Response.json(document)`). A table compares them. Use only one at one URL. An unauthenticated request can read `public`.
  5. Show it in a UI: `app/scalar/route.ts` with `ApiReference({ url: "/openapi.json" })` from `@scalar/nextjs-api-reference`, as an example that Morph does not install.
  6. Descriptions: comments on functions, fields and types, with the explicit `path:"id"` field in place of `PathParams`, and which OpenAPI field each comment becomes. Warn that comments become public text.
  7. How Go types appear, as a short table of wire formats that links to `types`.
  8. What the document leaves out: authentication, route error codes, `Validate` rules and catch-all routes, each with what a caller sees in the document.
  9. Problems: `MORPH301`, `MORPH303`, the catch-all warning, and that the old file stays after the path changes or the key is removed.
- [ ] **Step 2: Update the other docs.** `cli.mdx`: an `## openapi` section after `routes`, an `openapi` row in the `morph.config.json` table, `openapi` in each list of commands with `--json`, and `doc` in the `routes --json` text. `diagnostics.mdx`: a `MORPH303` row and `openapi` in the `MORPH301` and `MORPH500` rows. `writing-routes.mdx`: a short "Descriptions" section. `how-it-works.mdx`: the document in the list of files that Morph writes. `limits.mdx`: catch-all routes and authentication are not in the document. `docs/spec.md`: the command under "Commands", and the OpenAPI row under "Alternatives to test" says that it is implemented and links to the design. `README.md`: one feature line and one table link.
- [ ] **Step 3: Update the agent instructions.** Add `{"openapi", "the OpenAPI document, how to keep it current and serve it, descriptions from Go comments"}` to `Pages`, after `standard-schema`. Add this rule after the rule about generated files, copy it to `ai-agents.mdx`, and describe the agent workflow there (`changes`, `warnings`, `MORPH303`):

```text
If `morph.config.json` has `openapi`, Morph also writes that OpenAPI document. Never edit it. Describe routes and fields with Go comments above them, and write no private notes there.
```

- [ ] **Step 4: Write the changeset**, `"@morphtools/core": patch`, with the command, the config key and the comments in one short paragraph.
- [ ] **Step 5: Run** `go test ./internal/agents`, `pnpm --filter @morphtools/core test`, `pnpm fmt:check` and the docs typecheck in parallel. Run `node packages/core/scripts/docs.mjs apps/docs/content/docs <scratch folder>` and check that `openapi.md` and its `README.md` entry are there. Check each internal link and anchor of the changed pages.
- [ ] **Step 6: Commit** `docs: describe the OpenAPI export` and `docs(agents): add the OpenAPI page and rule`.

---

### Task 6: Verification with a real app

**Files:** none, unless a check finds a defect. Then fix it with a test in the owning file.

- [ ] **Step 1: Validate a real document.** In `apps/web`, set the key to `public/openapi.json` for this step only. Run `pnpm morph openapi`, then `npx --yes @redocly/cli@latest lint --extends=spec <file>`, with `REDOCLY_TELEMETRY=off`. Expected: no spec errors. Compare the document with the responses of real routes: one GET, one PATCH, one 4xx error.
- [ ] **Step 2: Check the watcher and both ways to serve it.** With `pnpm dev`, `/openapi.json` answers 200 from `public`. After a comment changes in a Go route, the served description changes. After a route file is added and deleted, its path appears and disappears. Repeat the first check with the route folder. Restore all files, stop the server and check that no process is left.
- [ ] **Step 3: Run the full checks**, in parallel in one call, and record the exit code of each part. The two `cmd/morph` parts are complementary, so no test is skipped:

```bash
go vet ./...
go test $(go list ./... | grep -v /cmd/morph)
go test ./cmd/morph -run '^Test[A-M]'
go test ./cmd/morph -skip '^Test[A-M]'
pnpm --filter @morphtools/core test
pnpm fmt:check
```

Then run `pnpm lint`, `pnpm typecheck` and the docs build. `git diff --stat main -- apps/web apps/bench` must be empty.
