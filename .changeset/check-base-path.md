---
"@morphtools/core": patch
---

`morph check` now warns when `next.config` sets `basePath` to a string that differs from `basePath` in `morph.json`. The generated client calls then fail with 404. Like the `trailingSlash` warning, it does not change the exit code.
