---
"@morphtools/core": patch
---

- `morph init` aligns the installed Morph packages with the Go tool and keeps development dependencies in `devDependencies`. It skips listed packages whose installed version it cannot read, as with Yarn Plug'n'Play. `morph check` reports version differences with `MORPH502` and suggests how to update the Go tool when a package is newer.
- `morph init` validates `morph.json` before renaming it and preserves its content. It lists successful commands and the files that changed, including files left by a failed install. It omits the `go mod tidy` suggestion. Only `init` warns when a plugin or shared config might set a hidden base path. It recognizes function and async arrow configs.
- `add` and `generate` show the same `basePath` and `trailingSlash` warnings as `check`. The watcher prints each warning once.
- `morph add` shows the configured URL, keeps config warnings and distinguishes unsupported catch-all segments from conflicting parameter names.
- The CLI keeps related Go errors together, gives the correct migration instructions for `MORPH501` and shows readable markers in JSON reports.
