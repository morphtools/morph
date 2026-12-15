---
"@morphtools/core": patch
---

When only steps by hand are left, `morph init` no longer says that Morph is already set up. It says that it cannot finish the setup by itself, then lists the steps, and exits with code 1 as before.
