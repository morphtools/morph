---
"@morphtools/core": patch
---

Launcher and message fixes from the tests of 0.1.6.

- Outside an app, the `morph` command now suggests `npx @morphtools/core@latest init`, or `pnpm dlx`, `yarn dlx` or `bunx` with the same package for the package manager that runs it. Before, it suggested `npx morph init`, which can download an unrelated npm package named `morph` when `@morphtools/core` is not installed.
- When `go.mod` declares the Morph tool but a `go.work` file in a parent folder does not list the app module, every command now names the `go.work` file and suggests `go work use .` or `GOWORK=off`. Before, it said that the tool is not declared and suggested `init`, which then said that Morph is already set up.
- When `@morphtools/core` is newer than the Morph release in `go.mod`, `add`, `generate`, `routes`, `check`, `watch` and `dev` now stop with `MORPH502` before they start the Go tool, with the same message and fix as the Go CLI. Before, an older Go tool could start `next dev` without a version check.
- The `MORPH500` fix for a symbolic link without a target now says to remove the link or replace it with a regular file or folder. Before, it said to copy the target of the link.
