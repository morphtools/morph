---
"@morphtools/core": patch
---

Add the `morph` command to `@morphtools/core`. It runs `go tool morph` with the same arguments, so the CLI version still comes from the app's `go.mod`. Write `morph dev` and `morph check && next build` in `package.json` scripts, and run `npx morph add` or `pnpm morph add` in a terminal. It explains when Go is missing or when `go.mod` does not declare the Morph tool. On Windows, it explains that Morph supports macOS and Linux instead of failing with a Go compile error.
