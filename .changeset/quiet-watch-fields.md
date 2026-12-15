---
"@morphtools/core": patch
---

Fix the watcher, `morph dev`, agent files and some diagnostics.

- The watcher now sees Go packages in folders such as `dist`, and the packages that the routes import in folders that it skips, such as `vendor/example.com/pkg` or a module in `.shared` that `go.mod` replaces. Before, a change in such a package left the TypeScript stale, and `morph check` then failed with MORPH301. The watcher still skips the other files in `node_modules`, `vendor` and dot folders outside the route trees, such as a Go module cache in the app or a copy of the app in `.claude/worktrees`.
- When `morph dev` is killed without cleanup, for example with SIGKILL, `next dev` and the Go route processes stop too and no longer keep the port.
- The watcher prints only the warnings that the run before did not have, not every warning after every change. In the watcher, errors no longer ask you to run `morph generate`, because saving is enough. When the first run of `morph dev` fails, `dev` stops, so its errors still ask you to fix them and run the command again.
- When `morph dev` stops, it no longer prints `signal: terminated` if `next dev` ends before Morph sees the signal.
- Generated Go fields for path segments use Go initialisms: `[postId]` becomes `PostID` and `[userId]` becomes `UserID`, like `[id]` already became `ID`. The fields that `morph add` writes follow the same rule. Change `in.PostId` to `in.PostID` in your routes. The TypeScript names do not change.
- `morph init` keeps the existing text of `AGENTS.md` and `CLAUDE.md` byte for byte, including blank lines at the end. A `CLAUDE.md` line such as `See @AGENTS.md` or `Read the rules (@AGENTS.md).` now counts as an import.
- MORPH105 gives one diagnostic, with a hint about Next.js segment names, when sibling folders such as `[id]` and `[slug]` conflict. MORPH203 for an embedded struct in an output and MORPH201 for `morph:"date"` or `morph:"bigint"` on a field of the wrong type now explain the right fix.
- A shared Go package with a compile error, such as one in `internal/posts`, shows each of its errors once, at its own line. Every route folder that imports it gets one line that points at the first error. Before, the error showed again in the first route folder, and the other route folders got a wrong `cyclic or invalid import` error.
- `morph add --body 'key?:type'` now explains that `?` works only for `--query` fields, and that an optional body field is a pointer with `omitempty` in the Go file.
