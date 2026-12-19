---
"@morphtools/core": minor
---

A list is never `null` now. A Go route sends a `nil` slice as `[]`, also inside other slices and structs, so the TypeScript type of `[]T` is `Array<T>` and not `Array<T> | null`. You can return `nil` for an empty list, and the client does not need `?? []`. For all other values, the route writes the same JSON as `encoding/json`.

A JSON field can use `omitzero` in place of `omitempty`. With `omitzero`, a response leaves out a `nil` slice and sends an empty slice as `[]`, so the client can still tell a missing list from an empty one. If the slice type has an `IsZero() bool` method, Go calls it instead. In an input, the two options are the same.
