---
"@morphtools/core": patch
---

`morph init` now checks the Next.js version first. Morph needs Next.js 16.5.0 or later, the first release with experimental Go routes (`experimental.goRoutes`). With an older installed `next`, or a `package.json` range whose lowest version is older when `next` is not installed, `init` stops with exit code 1 before it changes anything and reports the version that it found. With `--json`, the reason is in `error`.
