# Morph

Morph generates native Next.js HTTP handlers and typed TypeScript functions from Go operations. Morph is on 0.x: minor releases can break the API. Read the [release notes](https://github.com/morphtools/morph/releases) before you update.

> [!IMPORTANT]
> Morph requires **Next.js 16.5.0 or later**. It uses the experimental Go routes of Next.js (`experimental.goRoutes`), and 16.5.0 is the first release that has them. In an app with an older Next.js, `morph init` stops before it changes anything and tells you why.

[`apps/docs`](apps/docs) is the source of the documentation at [morphtools.dev](https://morphtools.dev). Run `pnpm dev:docs` to work on it.

## Experimental Go routes under load

With 100 concurrent clients, the Morph Go route served **2.30× as many requests per second** as the TypeScript route across ten paired rounds. Plain Go performed similarly to Morph. Each handler read, validated and transformed 64 PostgreSQL rows per request.

![Throughput for Morph Go, plain Go and TypeScript with the same two application CPUs](benchmarks/load/v2.svg)

Each run used one Next.js instance on the same two Linux CPUs with prepared queries and a 16-connection pool. The comparison includes each runtime and database driver. Results vary by workload. In [simulated I/O tests](benchmarks/io.md), throughput was similar.

[Results and uncertainty](benchmarks/load/v2.md) · [Method and limits](benchmarks/load/README.md) · [Earlier tests at 100 to 1,000 clients](benchmarks/load/results.md)

## Run the example

Use Go 1.27, Node 26 and pnpm 12.18.0 on macOS or Linux. Use the same operating system and architecture for the Next build and server. Install Go dependencies before building. Next uses Turbopack with CGO disabled.

```sh
pnpm install --frozen-lockfile
cd apps/web
go mod download
pnpm morph routes --json
pnpm morph check
pnpm dev
```

The app declares the CLI as a Go tool. The local Go module replacement points at the SDK in this repository. `pnpm morph` runs `go tool morph` through the `morph` command of `@morphtools/core`, so the version always comes from `go.mod`. Run commands from the app root. No global installation is needed.

For a separate application, see the [external project test](docs/external.md). For a production build on Linux, see the [self-hosting guide](docs/deployment.md).

## Go editor support

Open the repository root in Grok Build or VS Code with the Go extension. The checked-in workspace settings point `GOPACKAGESDRIVER` at `.vscode/morph-packages`. This launcher runs `go tool morph packages` from the web app. No global installation of Morph or Go workspace file is required.

To set up another Next.js app, run `npx @morphtools/core@latest init` from its root. The app must use Next.js 16.5.0 or later with Turbopack. Remove `--webpack` from the dev and build scripts. The command creates `go.mod` if needed, declares the Morph Go tool, installs `@morphtools/core` at the same version, enables `experimental.goRoutes`, changes the `dev` and `build` scripts, creates `morph.config.json`, configures the editor and makes ESLint, Oxlint, Oxfmt and Prettier skip the generated client folder. Routes live in `app/api` and the client in `morph` when the app has a root `app` or `pages` directory. Otherwise they live in `src/app/api` and `src/morph`. `import { api } from "@/morph"` works in both layouts with the default `@/*` alias. When setup succeeds, `init` generates the handlers and client for existing Go routes. It repeats this check on each run. If it lists manual steps, it skips generation. Manual steps and generation errors both give exit code 1. Use `--dry-run` to see the changes first and `--workspace ../..` to select the directory opened in the editor explicitly. Commit the executable launcher and the workspace settings together. Existing JSONC comments and unrelated settings are preserved. An existing custom driver is left untouched. If the editor still reports old diagnostics, run **Go: Restart Language Server**.

The driver maps dynamic segments and route groups to virtual Go package paths, then returns the original source paths to gopls. Unsaved Go buffers participate in package discovery. The driver supports one selected app and the workspace root module on macOS and Linux. It does not change standalone `go list` or `go test` behavior. Use the Next build to compile the entire app.

## Add a route

```sh
pnpm morph add GET '/articles/[id]' --dry-run
pnpm morph add GET '/articles/[id]'
pnpm morph add PATCH '/articles/[id]' --name rename --body title:string
```

Edit the new Go functions under `src/app/api/articles/[id]` (or `app/api/articles/[id]` in an app with a root `app` directory). Each stub returns HTTP 501 until you implement it. Keep the directive above the function. Put shared types in a package that has a valid Go import path. Use `--context` to scaffold a Morph context and `--query 'limit?:int32'` for an optional query field.

```ts
import { api, type InputOf } from "@/morph";

type Rename = InputOf<typeof api.articles.rename>;
const article = await api.articles.byId({ id: "p1" });
```

The CLI embeds `PathParams` in dynamic route inputs. Morph generates one shared `params.go` from the directory names. For `[id]`, read `in.ID` in Go and pass `{ id: "p1" }` in TypeScript. If you rename the directory to `[hello]`, update any uses of `in.ID` to `in.Hello` and pass `{ hello: "p1" }`. The callback name stays the same. To migrate a handwritten input, replace its explicit string path fields with a single embedded `PathParams` and run generation. Keep explicit fields for custom path types.

Next.js serves a URL with the first route that matches it: at the first segment where two route paths differ, a static folder comes first, then `[id]`, then `[...slug]`, then `[[...slug]]`, whatever the HTTP method. Morph finds these competing routes in the app folder, including `route.ts`, `page.tsx` and handwritten `route.go` files. The client rejects a call that Next.js sends to another route with an `invalid_path` input error, such as `{ id: "search" }` next to a `search` folder. A catch-all next to a `[name]` route in the same folder needs two or more items.

Use the browser API for same-origin requests. In server code, import `createServerApi` from `@/morph/server` and supply a trusted origin. Select credentials for each request explicitly. Enforce access control in Go for every caller. Morph rejects POST, PUT, PATCH and DELETE requests from browser pages on other origins with 403. GET operations must not change state.

Use `@/morph/tanstack` or `@/morph/swr` with the application's own provider. Select adapters explicitly in `morph.config.json`. Core has no React dependency.

## Validate application data

Pass `api.articles.rename.inputSchema` or `api.articles.rename.outputSchema` to any library that accepts [Standard Schema v1](https://standardschema.dev/schema). You can also call `safeParse(value)` on either schema. Operations without input have only an output schema. See the [validation example](docs/type-system.md#client-validation).

## Rename an operation

Use one annotated function per file. Rename `articles/[id]/byId.go` to `articles/[id]/getArticle.go`. The watcher or `pnpm morph generate` updates the Go function, conventional `ByIdInput` and `ByIdResult` types and their references in active Go files in that package. Shared models keep their names. The method and URL stay the same.

Update TypeScript callers to `api.articles.getArticle({ id: "p1" })`. The operation name is part of the cache key. Use `pnpm morph check --json` to preview affected files without writing. Review the Go diff after generation. If an old name is in a file that Morph does not rewrite (a file for another platform, an external `_test` package, or a package that imports the route folder), generation stops with MORPH109. Change that file yourself, then run generation again.

## Update bindings

- Run `pnpm morph generate` after changing a contract. Use `pnpm morph watch` when working without Next.
- Use `pnpm morph routes --json` to find a function and its source. Use `pnpm morph check --json` for diagnostics without writes.
- Commit the generated `route.go` and `params.go` files and the client modules in `morph` or `src/morph`. Keep formatters away from these files. If a checksum fails, save any manual work outside the generated file, remove the modified file and regenerate.
- Run `go test ./...` at the repository root for the SDK and CLI. Run `pnpm typecheck` and `pnpm build` for the workspace. A Next build also compiles the dynamic route directories, which `go build ./...` in an app does not accept.

Read [the operation specification](docs/spec.md) and [the type rules](docs/type-system.md). `int`, `int64`, `uint` and `uint64` fields in JSON, paths and queries default to TypeScript `number`. They must stay within ±(2^53-1), and unsigned values must be nonnegative. For larger IDs, use a Go `string` or add `,string` to the JSON tag. For TypeScript `bigint`, use `morph:"bigint"` together with `,string` in JSON or alone in paths and queries. A `time.Time` field defaults to a string. Use `morph:"date"` for a TypeScript `Date`.

### App configuration

`pnpm morph init` creates `morph.config.json` next to the app's `go.mod` if it is missing. In an existing file, it keeps `basePath` and can set `trailingSlash` to match Next. Commit this file. If the file is absent, Morph uses an empty base path. Morph 0.1.0 and 0.1.1 used the name `morph.json`, which Next resolved before the `morph` client folder for `@/morph` in apps without `src/`. `init` renames an old `morph.json` and keeps its content. When both files exist, it asks you to merge them. The other commands fail with `MORPH501` while only `morph.json` exists.

If Next uses a base path, `init` copies a literal `basePath` into a new `morph.config.json`. If an existing value differs, `init` asks you to correct it and `morph check` warns. Both commands also warn when they cannot read the value or find it only in `morph.config.json`. Check shared configs and plugins too. Use the same prefix without a trailing slash in both files. After a manual change, run `pnpm morph generate`. When `init` sets `basePath` or `trailingSlash` and setup succeeds, it updates the client for existing Go routes in the same run. Supply only the origin to the server factory.

```json
{
  "basePath": "/docs",
  "adapters": ["tanstack"]
}
```

Only the adapters listed in `morph.config.json` are generated. An empty or omitted list enables only the core client, even if both packages are installed. For existing projects, list the adapters you want to keep before regenerating.

- Use `["tanstack"]` with `@morphtools/tanstack` and `@tanstack/react-query`.
- Use `["swr"]` with `@morphtools/swr` and `swr`.
- Use `["tanstack", "swr"]` while migrating between libraries.

Run `pnpm morph generate` after changing the list. Morph removes obsolete generated bindings and leaves dependencies and application imports unchanged. Update imports before disabling an adapter.

The SDK limits request bodies to 1 MiB. The [Next acceptance fixture](apps/web/tests/README.md) is disabled by default. Its test sessions are for local use only.

See [verification results and limitations](docs/verification.md) for the tested environment and acceptance checks.
