---
"@morphtools/core": patch
---

Routes can use more Go types. In inputs and results you can write maps such as `map[string]int` or `map[Status]int`, `[]byte` (a `Uint8Array`, or a base64 `string` with `morph:"base64"`), `json.RawMessage` (the new `JsonValue` type), generic structs such as `Page[Post]`, recursive structs such as a comment with replies, and embedded structs, whose fields go into the outer object.

A type with text methods, such as `uuid.UUID` or `netip.Addr`, is a `string` in JSON, path and query fields and in map keys. A type with its own JSON methods, such as `decimal.Decimal`, is a `string` with the field tag `morph:"string"`.

A route can also return a pointer such as `*Post`. The TypeScript type is then `Post | null`.
