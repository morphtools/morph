---
"@morphtools/core": patch
---

Fixes from the tests of 0.1.4.

Routes that Next.js prefers:

- Each operation now knows the routes that Next.js tries before it: Morph operations, `route.ts`, `page.tsx` and handwritten `route.go` files, also in route groups and `@slot` folders. The client rejects a call when Next.js sends its URL to one of them, with an `invalid_path` issue such as "Next.js sends this URL to the route /api/guides/[topic]". Before, the call reached the wrong route.
- A catch-all next to a `[name]` route in the same folder now has the type `[string, string, ...string[]]`, because Next.js sends a URL with one item to `[name]`. An optional catch-all also accepts an empty list. After the upgrade, a call with one item or with a plain `string[]` variable does not compile. Pass two or more items, or give the variable the tuple type.
- Routes in dot folders such as `.well-known`, in `vendor` and in `node_modules` also count. Only `_` folders are private.
- Morph reads `pageExtensions` from the exported `next.config` object when the file states it plainly. A file such as `page.mdx` counts only when its extension is active. Morph reads `next.config` only in a plain subset of JavaScript: an exported object literal with no spread, plugin call, condition, template substitution or later change, and ASCII code outside strings and comments. For any other file, Morph does not reject calls because of JS or TS page and route files, and it warns when such a file could take URLs of an operation. Handwritten `route.go` files still count. `exportTrailingSlash` counts when `trailingSlash` is not set.
- A linked `page.*` or `route.*` file counts only when its target is a regular file. Morph does not follow linked folders.
- Morph finds the Next.js config file in the same order as Next.js: `next.config.js`, `.mjs`, `.ts`, then `.mts`, also in parent folders. It warns about config files that Next.js ignores, and about a choice that depends on the TypeScript support of Node.js.
- MORPH105 also reports a Morph route that has the URL shape of a route that Morph does not manage, and `morph add` refuses such a path.
- Intercepting folders such as `(.)[id]` match as Next.js matches them.
- With `trailingSlash: true`, the client leaves out the final slash after a last segment that looks like a file name, such as `v1.0`, as Next.js does.
- `morph watch` and `morph dev` now run again when a `page.*` or `route.*` file is added, moved or deleted, and when `next.config.*` changes.
- `morph add` prints an example call that reaches the new route, and refuses a route that no URL reaches (MORPH401).
- The names of the members of `Object.prototype`, `prototype` and `then` are reserved for path parameters and wire names (MORPH104, MORPH203, MORPH401).

Numbers:

- `int`, `int64`, `uint` and `uint64` path and query fields are now TypeScript numbers with the safe-integer rule, as in JSON. Use `morph:"bigint"` for the full 64-bit range, or a Go `string`.
- `json.Number` in a path or query field is a scan error. A `float32` value that underflows to zero is rejected. Issue messages give the allowed range.
- The generated client has a contract version. From this release, the runtime checks it: a generated client with a different contract version fails with a clear error when it loads. The 0.1.4 runtime does not check it, so upgrade `@morphtools/core` and the Go tool together. Run `morph generate` after you upgrade.

CLI:

- `morph init` generates the client for the existing routes, and exits 1 when a route has a generation error. A manual step for agent files no longer stops the generation.
- `morph init` copies `basePath` and `trailingSlash` from `next.config` only when it can prove the values, and warns in other cases. When the config is fully known and sets no `basePath`, but `morph.config.json` sets one, `init` asks you to remove it and exits 1.
- `morph init` adds `goRoutes: true` only in real code of `next.config`, never in a string or a comment. When it cannot read a file that names `goRoutes`, it warns and does not change it. When it cannot read a file without `goRoutes`, it asks you to add the setting by hand.
- Links to JS and TS page and route files that Morph does not manage no longer stop `generate` with MORPH500. A linked `route.go` still gives MORPH500.
- `morph generate` reports a version difference between `@morphtools/core` and the Go tool (MORPH502) before it writes files, and lists removed files.
- `kill -9` of the package manager or of the launcher, also when it stays as a zombie, now stops `next dev` and `morph watch`. The launcher gives the CLI a pipe in `MORPH_LAUNCHER_FD` for this, so use the same Morph version in `package.json` and `go.mod`. To find a package manager above a shell, the launcher needs `ps`.
- Ctrl-C on `morph watch` and `morph dev` now always exits cleanly. Before, a late copy of the signal could end the command with exit 1.
- Every command warns about an operation that no URL reaches, because a route that Next.js prefers takes all its URLs.
- The editor driver works when its cache folder is read-only.
- Clearer messages for MORPH002, MORPH104, MORPH105, MORPH203, MORPH401, MORPH501 and MORPH502.
- Agent file fixes for `CLAUDE.md` links and raw HTML in lists and quotes.
