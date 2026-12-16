---
"@morphtools/core": patch
---

Clearer messages and two `morph add` fixes.

- A symbolic link in `app/api` to a file that Morph never writes, such as `layout.tsx` or `README.md`, no longer stops `generate` and `check`. A link to a folder, a linked `route.go` or `params.go`, and a linked `.ts` file in the client folder still stop them, now with the path, the reason and a fix.
- `morph add` gives a path parameter the integer type that an existing operation uses for the same folder, such as `int64` for `[id]`, so the client has one type for one URL. It also warns when a new static route takes a name from a catch-all route.
- The client suggests `morph generate` for a `decode` error only when the generated client can be stale, and no longer writes `npx --no`. The float32 issue gives its range, and the hint for a large 64-bit integer now fits path and query fields, slice items and bare results.
- With `--json`, a launcher error has the `source`, `line` and `column` fields of a Go diagnostic.
- More specific fixes for `query:"x,string"`, reserved operation filenames and a folder under a catch-all. A renamed catch-all folder gives its `PathParams` hint once. The text output of `check` no longer starts with an unlabeled file line.
