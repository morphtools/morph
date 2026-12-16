---
"@morphtools/core": patch
---

- The bundled docs and the `.md` pages of the docs site use the same Markdown, and a package install block lists the pnpm, Yarn and Bun commands too.
- The installation example lists the files in the order that `init` reports them. The docs explain config migration, the manual `go mod tidy` hint, Claude imports, URL warnings and failed installs.
- The upgrade guide is its own section of Installation, with exact versions, commands for each package manager and a final check.
- The docs fix the `morph dev` output, the stream of warnings, `morph version` with `npx --no`, the `packages` command, enum checks, slice results, `APP_ORIGIN` ports, hidden base paths, the `MORPH312` fix and the root layout paths of the examples.
