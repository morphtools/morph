---
"@morphtools/core": patch
---

`morph dev` now stops `next dev` and the Go processes of your routes after a `SIGKILL` of npm, of the `morph` launcher or of `go tool morph`, not only of the Morph process. The launcher stops the CLI when its own parent dies, and passes its PID to the CLI in `MORPH_LAUNCHER_PID`, so the CLI stops when the launcher or its own parent dies. `morph watch` stops the same way.

`morph watch` now stops with exit code 1 when its first run fails, for example with `MORPH501`, as `morph dev` does and the docs say. Both commands end with a sentence that says why they stopped, instead of `generation failed before next dev`.

The watcher prints an unchanged set of errors once, not again after each save that keeps them, and still prints `Errors fixed. Bindings are up to date.` when they go away. It no longer prints an error when a folder or file disappears while it reads it.

`morph dev` finds `next` in `node_modules/.bin` of the app or of a parent folder, so `go tool morph dev` and `./node_modules/.bin/morph dev` work without `next` on `PATH`.

With `--json`, the launcher now prints the JSON report with the error also when the app does not declare the Morph Go tool.
