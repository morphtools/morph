---
"@morphtools/core": patch
---

Add `morph upgrade [VERSION]`. It installs the latest Morph npm packages (or `VERSION`) with the package manager of the app, updates the Go tool in `go.mod` to the version that the package manager installed, and runs `morph init` with the new release, which updates `AGENTS.md`, the setup and the generated files. The package manager chooses the version first, so the npm packages and the Go tool always match.
