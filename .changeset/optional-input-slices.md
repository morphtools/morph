---
"@morphtools/core": patch
---

Optional lists in request bodies and query strings.

- `[]T` with `omitempty` is now an optional JSON field, such as `` Tags []string `json:"tags,omitempty"` ``. TypeScript gets `tags?: Array<string> | undefined` in an input and `tags?: Array<string>` in an output. A missing key gives a `nil` slice, `[]` gives an empty slice that is not `nil`, and `null` is an error. So a `PATCH` route can tell "do not change" from "remove all the items". Before, `omitempty` on a slice gave MORPH201 and a plain `[]T` was required.
- A `[]T` query field of scalars, such as `` Tags []string `query:"tag"` ``, is now an optional list. The client sends one `tag=` key for each item, in order, and Go reads all of them. A missing key or an empty list gives `nil`. Before, a slice in a query gave MORPH201.
- The MORPH201 fixes for `*[]T` and for `omitempty` on a value now name the slice form. A query list of times, structs, pointers or other lists gives MORPH201 with the supported item types.
