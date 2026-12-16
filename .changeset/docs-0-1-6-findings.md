---
"@morphtools/core": patch
---

Docs: the adapter pages say that pnpm `minimumReleaseAge` can install an older release, not only the placeholder `0.0.0`, and that `check`, `generate`, `dev` and `watch` then stop with MORPH502 until `init` matches the versions. The upgrade steps, the AI agents page and the AGENTS.md section say to run `next typegen` before `tsc` when there is no `.next` folder. The upgrade section names TS2345 for a generated client that is older than the installed core package. The quick start, Writing routes and Limits say that Go variables are not shared between route folders in `next dev`, and to use a file, SQLite or an external store for shared data.
