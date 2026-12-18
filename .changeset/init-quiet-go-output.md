---
"@morphtools/core": patch
---

`init` now prints the output of the Go commands only when they fail, as it already does for the package manager. Before, lines such as `go: creating new go.mod` went to standard error, so a tool that read standard output and standard error together got text before the JSON object of `init --json`.

`init` also sets the `go` line of a new `go.mod` to `go 1.27`, the release that Morph needs. Before, `go mod init` wrote the patch release of the local Go, such as `go 1.27.5`, and a teammate with an older patch release needed another Go toolchain.

In `next.config`, `init` now adds `experimental: { goRoutes: true }` after a comment at the top of the object, such as the `/* config options here */` of `create-next-app`, not before it.

Docs:

- Behavior to know and the `dev` command say that a route file that you create yourself can answer 404 for one or two seconds in `next dev`, not about a second.
- They also say that after you delete the last Go file of a folder, the first request can answer with status 500 and `PageNotFoundError`, and that a Go compile error also stops the other routes in the same folder, because they are one Go package.
- Installation explains the quiet Go output and the `go 1.27` line.
