---
"@morphtools/core": patch
---

Follow the Next.js app layout. An app with a root `app` or `pages` folder, such as the default of create-next-app, now gets its Go routes from `app/api` and its client in `morph`, so `import { api } from "@/morph"` works without a `src` folder. `morph generate` removes the client that 0.1.0 wrote to `src/morph` in these apps, but only the files that Morph owns, and `morph init` adds `morph/**` to the linter and formatter ignores and `/morph` to `.prettierignore`. The leading slash keeps Prettier checking folders such as `app/morph`. `morph check` now fails with `MORPH110` for routes in `src/app/api` that Next.js does not serve, and warns about a `Middleware` in a folder without routes. The watcher regenerates routes in folders named `dist`, `vendor` or starting with a dot, and prints a line when the errors are fixed. A shared struct shows each field error once, and `morph.WriteError` logs the errors that it sends as 500.
