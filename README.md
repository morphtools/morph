# Morph

Morph generates native Next.js HTTP handlers and typed TypeScript functions from Go operations. This repository contains a local prototype. The public API can change.

## Run the example

Use Go 1.27, Node 26 and pnpm 12.18.0 on macOS or Linux. Use the same operating system and architecture for the Next build and server. Install Go dependencies before building. Next uses Turbopack with CGO disabled.

```sh
pnpm install --frozen-lockfile
cd apps/web
go mod download
go tool morph routes --json
go tool morph check
pnpm dev
```

The app declares the CLI as a Go tool. The local Go module replacement points at the SDK in this repository. Run commands from the app root. No global installation is needed.

## Add a route

```sh
go tool morph add GET '/articles/[id]' --dry-run
go tool morph add GET '/articles/[id]'
go tool morph add PATCH '/articles/[id]' --name rename --body title:string
```

Edit the new Go functions under `src/app/api/articles/[id]`. Each stub returns HTTP 501 until you implement it. Keep the directive above the function. Put shared types in a package that has a valid Go import path. Use `--context` to scaffold a Morph context and `--query 'limit?:int32'` for an optional query field.

```ts
import { api, type InputOf } from "@/morph";

type Rename = InputOf<typeof api.articles.rename>;
const article = await api.articles.byId({ id: "p1" });
```

The CLI embeds `PathParams` in dynamic route inputs. Morph generates one shared `params.go` from the directory names. For `[id]`, read `in.ID` in Go and pass `{ id: "p1" }` in TypeScript. If you rename the directory to `[hello]`, update any uses of `in.ID` to `in.Hello` and pass `{ hello: "p1" }`. The callback name stays the same. To migrate a handwritten input, replace its explicit string path fields with a single embedded `PathParams` and run generation. Keep explicit fields for custom path types.

Use the browser API for same-origin requests. In server code, import `createServerApi` from `@/morph/server` and supply a trusted origin. Select credentials for each request explicitly. Enforce access control in Go for every caller.

Use `@/morph/tanstack` or `@/morph/swr` with the application's own provider. The CLI enables each adapter when the app declares the matching `@morphtools/tanstack` or `@morphtools/swr` dependency. Core has no React dependency.

## Rename an operation

Use one annotated function per file. Rename `articles/[id]/byId.go` to `articles/[id]/getArticle.go`. The watcher or `go tool morph generate` updates the Go function, conventional `ByIdInput` and `ByIdResult` types and their references in active Go files in that package. Shared models keep their names. The method and URL stay the same.

Update TypeScript callers to `api.articles.getArticle({ id: "p1" })`. The operation name is part of the cache key. Use `go tool morph check --json` to preview affected files without writing. Review the Go diff after generation.

## Update bindings

- Run `go tool morph generate` after changing a contract. Use `go tool morph watch` when working without Next.
- Use `go tool morph routes --json` to find a function and its source. Use `go tool morph check --json` for diagnostics without writes.
- Commit the generated `route.go` and `params.go` files and `src/morph` modules. Keep formatters away from these files. If a checksum fails, save any manual work outside the generated file, remove the modified file and regenerate.
- Run `go test ./...` at the repository root for the SDK and CLI. Run `pnpm typecheck` and `pnpm build` for the workspace. A Next build also compiles dynamic route directories that Go package patterns can skip.

Read [the operation specification](docs/spec.md) and [the type rules](docs/type-system.md). Go int64 and uint64 JSON fields need the string option. Their TypeScript representation and that of time.Time default to strings. Use the field tags `morph:"bigint"` and `morph:"date"` only when the application can handle those values across serialization boundaries.

If Next uses a base path, set the same value in the app's package.json under `morph.basePath` and regenerate. Use a prefix such as `/docs`, without a trailing slash. Supply only the origin to the server factory.

The SDK limits request bodies to 1 MiB. The [Next acceptance fixture](apps/web/tests/README.md) is disabled by default. Its test sessions are for local use only.

See [verification results and limitations](docs/verification.md) for the tested environment and acceptance checks.
