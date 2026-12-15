---
"@morphtools/core": patch
---

`morph check` now also warns when `morph.config.json` sets `basePath` but `next.config` does not, and when `basePath` in `next.config` is not a plain string, which Morph cannot compare. `morph init` reports the second case as a warning on every run, in the new `warnings` field of its JSON report, instead of a step in `manual` on the first run only. When `morph.config.json` sets `basePath` and `next.config` does not, `init` adds a step to `manual`, as for a different `basePath`.
