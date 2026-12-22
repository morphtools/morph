---
"@morphtools/core": patch
---

After an error in `morph add` that stops it before it creates the Go file, the fix now says to run the same command again. Before, it said to run `morph generate`, which does not create the route.
