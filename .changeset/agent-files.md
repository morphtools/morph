---
"@morphtools/core": patch
---

`morph init` now writes a Morph section for coding agents to `AGENTS.md`, between the lines `<!-- BEGIN:morph-agent-rules -->` and `<!-- END:morph-agent-rules -->`. It tells agents to read the docs of the installed version, which `@morphtools/core` now ships as Markdown in `dist/docs`, and gives the rules for Go routes. `init` creates `AGENTS.md` or adds the section at its end, and never changes text outside the markers. It adds `@AGENTS.md` to an existing `CLAUDE.md`, and creates a `CLAUDE.md` with that line only when Claude Code is in use. `morph dev` updates an existing section to the installed version. `--no-agent-files` skips this step.
