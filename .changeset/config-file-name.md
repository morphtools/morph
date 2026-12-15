---
"@morphtools/core": patch
---

Rename the Morph config file from `morph.json` to `morph.config.json`. In an app without a `src` folder, the generated client folder `morph` sits next to the config file, and Next.js resolved `import { api } from "@/morph"` to `morph.json` instead of the client, so `api` was undefined at runtime. Every command now reads `morph.config.json`, and `morph dev` and `morph watch` watch it.

To migrate, run `npx morph init`: it renames `morph.json` to `morph.config.json` and keeps its content. If both files exist, `init` changes neither and adds a step to `manual`: move the options to `morph.config.json` and delete `morph.json`. The other commands never read `morph.json`. With only `morph.json`, they stop with the new error `MORPH501`, which asks to run `npx morph init`. Next to `morph.config.json`, `morph.json` gives a warning, or `MORPH501` in an app without a `src` folder, where it still breaks `@/morph`.
