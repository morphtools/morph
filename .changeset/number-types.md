---
"@morphtools/core": patch
---

Morph now supports `int`, `uint`, `float32`, 64-bit integers without the JSON `string` option, and slices and arrays of 64-bit integers. The rule is "exact, or a run-time error":

- `int` and `uint` are the same as `int64` and `uint64`.
- A 64-bit integer without `,string` is a TypeScript `number`. The client and the Go route accept only safe integers, from -(2^53 - 1) to 2^53 - 1. A larger value is a decode error on the client and status 400 on the Go route, never a wrong number.
- With `,string`, a 64-bit integer is still a `string`, or a `bigint` with `morph:"bigint"`. Use `,string` for IDs that can grow past 2^53, such as database IDs.
- `float32` is a `number` that must fit in a float32.

`json.Number` and `uintptr` are still not supported. Run `npx morph generate` after you upgrade: the runtime reads an `int64` field without the new `text` flag as a JSON number.
