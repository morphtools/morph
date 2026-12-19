---
"@morphtools/core": patch
---

`morph dev` and `morph watch` now stop with a message when `go.mod` starts to require another Morph release, as after `morph upgrade` or `go get -tool`. Before, they kept the old release running and wrote its generated files over the files of the new release, so `morph check` failed with `MORPH301` until the next `morph generate`.
