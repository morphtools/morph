---
"@morphtools/core": patch
---

`morph check` now also warns when `morph.config.json` sets `basePath` but `next.config` does not, and when `basePath` in `next.config` is not a plain string, which Morph cannot compare. `morph init` reports the second case as a warning on every run, in the new `warnings` field of its JSON report, instead of a step in `manual` on the first run only. When `morph.config.json` sets `basePath` and Morph finds no `basePath` in `next.config`, `init` and `check` show a warning on every run. `next.config` can get `basePath` from a shared config that it spreads or from a plugin, where Morph cannot see it, so `init` does not fail for this setup. When `init` sets `basePath` or `trailingSlash` in `morph.config.json` and the app already has a generated client, it adds a warning that asks to run `npx morph generate`, because `morph check` fails with MORPH301 until then.
