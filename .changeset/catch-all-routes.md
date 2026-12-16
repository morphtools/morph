---
"@morphtools/core": patch
---

Morph now supports catch-all `[...slug]` and optional catch-all `[[...slug]]` route folders. The `PathParams` field is a `[]string`. In TypeScript, `[...slug]` gives `slug: Array<string>` with at least one item, and `[[...slug]]` gives `slug?: Array<string>`. An empty list is the same as no segments. The client encodes each item and joins the items with `/`, so a `/` in an item stays in that item. The generated `route.go` passes the `ParamValues` helper of Next.js to the new `morph.PathValues` option. `morph add` accepts both forms, and `GET` gets the default name `bySlug`. `go test` does not work in a catch-all route folder, because only Next.js gives `ParamValues`. Keep the logic of the route in `internal/`.

New diagnostics: a catch-all that is not the last segment (MORPH104), a path field that does not match its segment (MORPH102), a catch-all field that is not `[]string` (MORPH201), a declaration of `ParamValues` (MORPH103), and the folder layouts that Next.js rejects (MORPH105).
