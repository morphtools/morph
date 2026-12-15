---
"@morphtools/core": patch
---

`morph init` now copies `basePath` from `next.config` into a new `morph.json` when it is a plain string. When it is an expression, `init` writes an empty `basePath` and adds a step to `manual`. When it is a string that Next.js accepts but Morph does not, such as `/v1.0` or `/~team`, `init` does not copy it and adds a step to `manual` that says Morph supports only segments with letters, digits, `_` and `-`. An existing `morph.json` never changes: if its `basePath` differs from a plain string in `next.config`, `init` adds a step to `manual`.
