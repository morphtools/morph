---
"@morphtools/core": patch
---

`morph init` now sets up a whole Next.js app. Run `npx @morphtools/core@latest init` in an app without Morph: it creates `go.mod` if needed, declares the Morph Go tool and installs `@morphtools/core` at the same version, enables `experimental.goRoutes`, changes the `dev` and `build` scripts, creates `morph.json`, configures VS Code and makes ESLint, Oxlint, Oxfmt and Prettier skip `src/morph`. It never asks questions and changes only what is missing, so a second run changes nothing. When it cannot change a file safely, it lists the step to do by hand and exits with code 1. Use `--dry-run` to see the changes first and `--json` for a machine-readable report.
