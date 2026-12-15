---
"@morphtools/core": minor
"@morphtools/swr": minor
"@morphtools/tanstack": minor
---

First public release of Morph: the typed client runtime, the SWR adapter and the TanStack Query adapter. The packages ship compiled ESM with type declarations and work in a Next.js app without extra configuration. The adapters declare `@morphtools/core` as a peer dependency, so an app has one copy of it. `@morphtools/swr` needs `swr` 2.3 or later, and `@morphtools/tanstack` needs `@tanstack/react-query` 5.62 or later.
