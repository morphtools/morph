<p align="center">
  <a href="https://morphtools.dev">
    <img src="assets/readme/header.svg" alt="Morph: Next.js Route Handlers in Go, typed end to end" width="100%">
  </a>
</p>

<p align="center">
  <a href="https://www.npmjs.com/package/@morphtools/core"><img src="https://img.shields.io/npm/v/@morphtools/core?style=flat-square&label=npm&color=0a0a0a&labelColor=404040" alt="npm version"></a>
  <a href="https://pkg.go.dev/github.com/morphtools/morph"><img src="https://img.shields.io/badge/go-reference-0a0a0a?style=flat-square&labelColor=404040" alt="Go reference"></a>
  <a href="https://nextjs.org"><img src="https://img.shields.io/badge/next.js-16.5%2B-0a0a0a?style=flat-square&labelColor=404040" alt="Next.js 16.5 or later"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/morphtools/morph?style=flat-square&color=0a0a0a&labelColor=404040" alt="MIT license"></a>
</p>

<p align="center">
  <a href="https://morphtools.dev/docs"><b>Documentation</b></a>
  &nbsp;·&nbsp;
  <a href="https://morphtools.dev/docs/quick-start"><b>Quick start</b></a>
  &nbsp;·&nbsp;
  <a href="benchmarks/load/v2.md"><b>Benchmarks</b></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/morphtools/morph/releases"><b>Releases</b></a>
  &nbsp;·&nbsp;
  <a href="#sponsors"><b>Sponsor</b></a>
</p>

<br>

Morph turns a Go function into a Next.js API route and a typed TypeScript function. You save the file, Morph writes the code in between.

> [!IMPORTANT]
> Morph needs **Next.js 16.5.0 or later** with Turbopack and the App Router. It uses the experimental Go routes of Next.js (`experimental.goRoutes`). Morph is on 0.x, so minor releases can break the API. Read the [release notes](https://github.com/morphtools/morph/releases) before you update.

## How it works

### Add a route with your agent or the CLI

Ask your coding agent for the route. `init` writes the Morph rules to `AGENTS.md`, so the agent knows the commands:

```text
Add a Morph route GET /api/posts/[id] that returns the post with that ID.
```

Or run the CLI yourself:

```sh
npx --no morph add GET '/posts/[id]'
```

Both ways create `src/app/api/posts/[id]/byId.go` with an input struct and a function, and write the route handler and the client at the same time. The function returns status 501 until it has real code.

### Or write the file yourself

You do not have to use `add`. Create a Go file in the `app/api` folder, write a function and put a `// morph:METHOD` comment above it, such as `// morph:GET`. Morph finds it and works the same way:

```go
// src/app/api/posts/[id]/byId.go
package route

import (
  "net/http"

  "github.com/morphtools/morph"
)

type Post struct {
  ID    string `json:"id"`
  Title string `json:"title"`
}

type ByIdInput struct {
  PathParams // [id] from the URL, as in.ID
}

var posts = map[string]Post{"p1": {ID: "p1", Title: "First"}}

// morph:GET
func byId(r *http.Request, in ByIdInput) (Post, error) {
  post, ok := posts[in.ID]
  if !ok {
    return Post{}, morph.Fail(http.StatusNotFound, "NOT_FOUND", "Post not found")
  }
  return post, nil
}
```

With `npm run dev`, Morph updates the route handler and the client each time you save a Go file.

### Call the route

Call the route from TypeScript like a local function:

```ts
import { api } from "@/morph";

const post = await api.posts.byId({ id: "p1" });
// post has the type Post: { id: string; title: string }
```

## Quick start

Run these commands from the root of a Next.js app:

```sh
npx @morphtools/core@latest init
npx --no morph add GET '/posts/[id]'
npm run dev
```

`init` declares the Morph Go tool, installs `@morphtools/core`, enables `experimental.goRoutes` and sets up your editor. Use `--dry-run` to see the changes first. The [installation guide](https://morphtools.dev/docs/installation) has the details.

## Performance

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/load/compare-dark.svg">
  <img src="benchmarks/load/compare-light.svg" alt="Median requests per second: the Morph Go route served 2.30 times as many requests as the TypeScript route">
</picture>

With 100 concurrent clients, the Morph Go route served **2.30× as many requests per second** as the TypeScript route across ten paired rounds. Each handler read, validated and transformed 64 PostgreSQL rows per request. Results vary by workload: in [simulated I/O tests](benchmarks/io.md), throughput was similar.

[Full results, with plain Go](benchmarks/load/v2.md) · [Method and limits](benchmarks/load/README.md) · [Tests at 100 to 1,000 clients](benchmarks/load/results.md)

## Features

- **Types from Go structs.** Inputs and results become TypeScript types. Large integers, `bigint` and `Date` have explicit rules. See [Types](https://morphtools.dev/docs/types).
- **Validation.** Each operation has input and output schemas that work with any [Standard Schema](https://morphtools.dev/docs/standard-schema) library.
- **OpenAPI.** `morph openapi` writes an [OpenAPI document](https://morphtools.dev/docs/openapi) from your Go types and comments, for API references and clients in other languages. One config key keeps it up to date.
- **Data fetching.** Optional adapters for [TanStack Query](https://morphtools.dev/docs/tanstack-query) and [SWR](https://morphtools.dev/docs/swr). The core client has no React dependency.
- **Safe defaults.** Morph rejects cross-origin POST, PUT, PATCH and DELETE requests from browser pages and limits request bodies to 1 MiB.
- **A CLI for the full loop.** `add`, `generate`, `watch`, `check`, `routes` and `openapi`, with numbered [diagnostics](https://morphtools.dev/docs/diagnostics) and JSON output for tools and AI agents.
- **Editor support.** A Go packages driver lets gopls understand dynamic route folders such as `[id]`.

## Sponsors

Morph is free and MIT licensed. Sponsors keep it maintained. [Become a sponsor](https://github.com/sponsors/TheEdoRan) to claim a spot here, on [morphtools.dev](https://morphtools.dev) and in the sidebar of the docs.

<!-- sponsors:start -->
<p align="center">
  <a href="https://github.com/sponsors/TheEdoRan"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/labels/sponsor-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/labels/sponsor-light.svg" alt="Sponsors" title="Sponsors"></picture></a><br>
  <a href="https://neon.com"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/companies/neon-open-source-treasury.morph-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/companies/neon-open-source-treasury.morph-light.svg" alt="Neon" title="Neon"></picture></a>
</p>
<p align="center">
  <a href="https://github.com/sponsors/TheEdoRan"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/labels/supporter-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/labels/supporter-light.svg" alt="Supporters" title="Supporters"></picture></a><br>
  <a href="https://github.com/sponsors/TheEdoRan"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/morph/supporter-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/morph/supporter-light.svg" alt="Supporters" title="Supporters"></picture></a>
</p>
<p align="center">
  <a href="https://github.com/sponsors/TheEdoRan"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/labels/past-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/labels/past-light.svg" alt="Past sponsors" title="Past sponsors"></picture></a><br>
  <a href="https://vercel.com/"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/companies/vercel-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/companies/vercel-light.svg" alt="Vercel" title="Vercel"></picture></a><br>
  <a href="https://github.com/sponsors/TheEdoRan"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/morph/past-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/morph/past-light.svg" alt="Past sponsors" title="Past sponsors"></picture></a>
</p>
<p align="center">
  <a href="https://github.com/sponsors/TheEdoRan"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/button-dark.svg"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/button-light.svg" alt="Become a sponsor" title="Become a sponsor"></picture></a>
</p>
<!-- sponsors:end -->

## Documentation

| Get started | Guides | Reference |
| --- | --- | --- |
| [Introduction](https://morphtools.dev/docs/introduction) | [Writing routes](https://morphtools.dev/docs/writing-routes) | [CLI](https://morphtools.dev/docs/cli) |
| [Installation](https://morphtools.dev/docs/installation) | [Calling routes](https://morphtools.dev/docs/calling-routes) | [Diagnostics](https://morphtools.dev/docs/diagnostics) |
| [Quick start](https://morphtools.dev/docs/quick-start) | [Validation and errors](https://morphtools.dev/docs/validation-and-errors) | [Types](https://morphtools.dev/docs/types) |
| [How it works](https://morphtools.dev/docs/how-it-works) | [Middleware](https://morphtools.dev/docs/middleware) | [Limits](https://morphtools.dev/docs/limits) |
| [AI agents](https://morphtools.dev/docs/ai-agents) | [Authentication](https://morphtools.dev/docs/authentication) | [Deployment](https://morphtools.dev/docs/deployment) |
| | [OpenAPI](https://morphtools.dev/docs/openapi) | |

## Repository

| Path | Contents |
| --- | --- |
| [`/`](.) | Go SDK, module `github.com/morphtools/morph` |
| [`cmd/morph`](cmd/morph) | The `morph` CLI |
| [`packages/core`](packages/core) | `@morphtools/core`: client runtime and the `morph` command |
| [`packages/tanstack`](packages/tanstack) · [`packages/swr`](packages/swr) | Data fetching adapters |
| [`apps/web`](apps/web) | Example app and acceptance fixture |
| [`apps/docs`](apps/docs) | Source of [morphtools.dev](https://morphtools.dev) |
| [`benchmarks`](benchmarks) | Load and I/O benchmarks |
| [`docs`](docs) | [Operation spec](docs/spec.md), [type rules](docs/type-system.md), [verification](docs/verification.md), [releasing](docs/releasing.md) |

## Development

Use Go 1.27, Node 26 and pnpm 12.18.0 on macOS or Linux. Run the example app:

```sh
pnpm install --frozen-lockfile
cd apps/web
go mod download
pnpm morph check
pnpm dev
```

The example declares the CLI as a Go tool, and a local module replacement points it at the SDK in this repository. `pnpm morph` runs `go tool morph`, so no global installation is needed.

| Task | Command |
| --- | --- |
| Test the SDK and CLI | `go test ./...` at the repository root |
| Check the workspace | `pnpm typecheck` and `pnpm build` |
| Work on the docs site | `pnpm dev:docs` |

Open the repository root in VS Code with the Go extension. The checked-in workspace settings point `GOPACKAGESDRIVER` at `.vscode/morph-packages`, so gopls understands the route folders of the example app. If old diagnostics stay, run **Go: Restart Language Server**.

To test Morph in a separate app, see the [external project test](docs/external.md). For a production build on Linux, see the [self-hosting guide](docs/deployment.md).

## License

[MIT](LICENSE)
