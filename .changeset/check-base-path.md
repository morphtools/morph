---
"@morphtools/core": patch
---

`morph check` now warns when `next.config` sets `basePath` to a string that differs from `basePath` in `morph.json`. The generated client calls then fail with 404. When `basePath` in `next.config` has characters that Morph does not support, such as `/v1.0`, the warning says so instead. Like the `trailingSlash` warning, it does not change the exit code.
