---
"@morphtools/core": patch
"@morphtools/swr": patch
"@morphtools/tanstack": patch
---

Add `morph adapter` to list, enable and disable the TanStack Query and SWR adapters. `morph adapter add tanstack` installs `@morphtools/tanstack` at the version of the Go tool and `@tanstack/react-query` when the app cannot resolve it, adds the adapter to `morph.config.json` and generates its files. `morph adapter remove` undoes it. The Morph section of `AGENTS.md` tells coding agents to use it.
