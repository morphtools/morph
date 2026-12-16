---
"@morphtools/core": patch
---

Preserve whitespace and UTF-8 byte order marks in agent files. Detect active Claude Code imports outside HTML blocks, comments and code, including fenced examples in lists and blockquotes, skip unsafe links and report broken markers with line numbers. Import a complete Morph section even when `AGENTS.md` is read-only or has a hard link. Warn about instructions copied from Morph 0.1.0.
