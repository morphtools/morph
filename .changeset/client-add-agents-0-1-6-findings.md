---
"@morphtools/core": patch
---

Fixes for the client, `morph add` and agent files from the tests of 0.1.6.

- A stale client now suggests `morph generate` when a response value is outside the range of an `int8` to `int32`, `uint8` to `uint32`, `float32` or `float64` field, or of a 64-bit integer with `,string`. Go cannot send such a value, so the Go type changed, as from `int32` to `int64`. A negative value in a `uint64` field, as after a change from `uint64` to `int64`, also gets the hint. Only an integer outside the safe range, beyond 2^53-1, in a 64-bit field without `,string` still says that the value is outside the range of its type.
- `morph add` for a route at the URL of an existing optional catch-all, as `morph add GET /guides` next to `/api/guides/[[...slug]]`, now names the new route `GET /api/guides` as the route at that URL.
- A repeat of `morph add` with other flags, for example without the original `--body` fields, now says that the operation exists with other input fields, types or `--context`, and asks to repeat the matching flags or to edit the file. Before, it reported a conflict of the route with itself.
- In `CLAUDE.md`, a line with less indent right after an open code fence or HTML block in a list item now counts as part of the item, as Claude Code reads it, so an `@AGENTS.md` import on that line does not count and `init` appends its own import. Before, `init` reported no changes, and Claude Code did not load the rules. A blank line in the item, a new block such as a heading or a list item, or a line after the opening fence still ends the item.
- A `CLAUDE.md` link to a file in another folder is also accepted when that file imports the `AGENTS.md` of the app by its absolute path, which Claude Code reads.
