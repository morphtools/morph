# Morph | Go to TypeScript

The v0 contract of [RFC 001](spec.md). The reference codec is Go's [encoding/json](https://pkg.go.dev/encoding/json#Marshal) with its default semantics. Generated application types describe decoded values. The generated codec owns the conversion to and from JSON. Integers are exact or fail at run time: no integer changes silently. Floats round to the nearest value of their Go type, and a float32 that would round to infinity or to zero fails. Timestamps, and 64-bit integers with the JSON string option, stay JSON-safe strings across HTTP, React hydration and client caches.

## One model, one JSON example

```go
package posts

import "time"

// morph:enum
type Status string

const (
	Draft     Status = "draft"
	Published Status = "published"
)

type Author struct {
	Name string `json:"name"`
}

type Post struct {
	ID        int64     `json:"id,string"`
	Views     int       `json:"views"`
	Status    Status    `json:"status"`
	Author    Author    `json:"author"`
	Subtitle  *string   `json:"subtitle"`
	Summary   *string   `json:"summary,omitempty"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"createdAt"`
}
```

```json
{
  "id": "9007199254740993",
  "views": 42,
  "status": "draft",
  "author": { "name": "Ada" },
  "subtitle": null,
  "tags": [],
  "createdAt": "2026-12-14T09:30:00.123456789Z"
}
```

```ts
export type Status = "draft" | "published";

export type Author = { name: string };

export type Post = {
  id: string;
  views: number;
  status: Status;
  author: Author;
  subtitle: string | null;
  summary?: string;
  tags: string[];
  createdAt: string;
};
```

A nil or empty slice produces `"tags": []`. A nil subtitle is present. A nil summary disappears. The nanoseconds and the last digit of the ID survive without converting either value to a JavaScript number. `views` is a JSON number, which both sides accept only within the safe integer range. Use the string option for identifiers that can exceed 2^53-1, such as database or Snowflake IDs. A plain `int` suits counts and sizes.

## Developer surface

Export types from the generated core entrypoint. Consumers can refer to an operation without knowing how a Go package was named.

```ts
import { api, type InputOf, type OutputOf } from "@/morph";

type Rename = InputOf<typeof api.posts.rename>;
type SavedPost = OutputOf<typeof api.posts.rename>;
```

Infer the application payload alone. Exclude the request, context, signal, adapter options and error return. A no-input operation has input `void`. Direct calls return `Promise<Output>`. Adapter decoration preserves the operation's input and output types. Resolve aliases by Go type identity and reuse named models within a generated module. Qualify conflicting names with as many package path segments as needed, so `a/models.User` and `b/models.User` become `AModelsUser` and `BModelsUser`. If the paths still give one name, report a diagnostic at the Go type declaration. An instance of a generic type is a named model of its own: its name joins the generic name and the names of the type arguments, so `Page[Post]` is `PagePost`, and its identity includes the fully qualified type arguments. Instances that differ only in the packages of their arguments are qualified with those packages too. Do not silently introduce `any`.

## Mapping rules

| Go declaration | TypeScript | Runtime rule |
| --- | --- | --- |
| `string`, `bool` | `string`, `boolean` | No coercion in JSON |
| `int8`, `int16`, `int32`, unsigned equivalents | `number` | Require an integer within the declared range |
| `int`, `int64`, `uint`, `uint64` without the JSON string option or `morph:"bigint"`, in JSON, path or query | `number` | Require a safe integer, \|n\| <= 2^53-1, and n >= 0 when unsigned. The TypeScript codec, the Standard Schemas and the Go request decoder (400) reject other values, and issue messages name the allowed range. `int` and `uint` follow `int64` and `uint64` everywhere |
| `float32` | `number` | Reject nonfinite values and values that round to an infinite float32 or to zero (a nonzero value that underflows), in the client (`input` or `decode`) and in Go (400). Go rounds to the nearest float32. Near the overflow tie the client rejects a few values that Go accepts |
| `float64` | `number` | Reject nonfinite values before serialization. A NaN or infinite result cannot be encoded: the route sends a sanitized 500 and logs the cause. `JSON.stringify` sends `-0` as `0` |
| `int`, `int64`, `uint`, `uint64` with JSON option `string` | `string` by default, `bigint` with `morph:"bigint"` | Canonical decimal, exact signed or unsigned range, no exponent, leading zeros or negative zero |
| `int`, `int64`, `uint`, `uint64` with `morph:"bigint"` in path or query | `bigint` | Full signed or unsigned range, sent as decimal text |
| `time.Time` | `string` by default, `Date` with `morph:"date"` | RFC 3339 with zone, at most nine fractional digits. Only the string preserves the original offset and precision |
| Named scalar such as `type UserID string` | Underlying scalar | Follow the underlying type unless an explicit enum or supported codec applies |
| Type with text methods and no JSON methods, such as `uuid.UUID` or `netip.Addr` | `string` | In JSON, path, query, query list items and map keys. Require a JSON string and call `UnmarshalText`: an error is a 400. The client checks only that the value is a string |
| Type with its own JSON methods | `string`, only with the field tag `morph:"string"` | JSON fields only. Pass a JSON string token to the methods of the type. The client rejects a response value that is not a string |
| Tagged struct | Object | Apply the same rules recursively to exported JSON fields |
| Embedded struct, by value and untagged | Its fields, in the outer object | Flatten recursively, also for an unexported struct type, in inputs and outputs. With a `json` name it is an ordinary field |
| Generic instance such as `Page[Post]` | `PagePost` | Same rules as a non-generic type |
| Recursive struct, slice or map | Named recursive type | See [recursive models](#recursive-models) |
| `[]T` | `Array<T>`, never null | The server encodes a nil slice as `[]` at any depth, so the client rejects null. The Go decoder still reads null as nil. Apply element rules recursively |
| `[]T` with `omitempty` | Optional `Array<T>` | Missing key gives nil, `[]` an empty non-nil slice, null is rejected. Go omits nil and empty slices in a response |
| `[]T` with `omitzero` | Optional `Array<T>` | Same input rules as `omitempty`. Go omits only a nil slice in a response and sends an empty slice as `[]`, unless the slice type has an `IsZero() bool` method, which then decides |
| `map[K]T` | `{ [key: string]: T }`, never null | The server encodes a nil map as `{}` at any depth. The Go decoder still reads null as nil. K has a string kind, an integer kind or text methods. Integer keys are canonical decimal text with the full range of the Go type. `omitempty` and `omitzero` follow the slice rules |
| `map[Enum]T` | `{ [key in Enum]?: T }` | Reject a key outside the enum. Every key is optional |
| `[]byte` | `Uint8Array<ArrayBuffer>`, or `string` with `morph:"base64"`, never null | Standard base64 with padding, canonical only: no line breaks and no nonzero trailing bits. The server encodes nil as `""`. The Go decoder still reads null as nil. `omitempty` and `omitzero` follow the slice rules |
| `json.RawMessage` | `JsonValue` | JSON of any shape, null included. In both directions the client checks that the value is a `JsonValue`, so a response with `1e999`, a lone surrogate or more than 500 levels is a decode error. Go rejects duplicate names: 400 `INVALID_INPUT` in a request, 500 `INTERNAL_ERROR` in a result |
| `[N]T` | Tuple of N elements | Check exact length before Go decoding. Limit generated tuples to 32 entries in v0 |
| `*T` | `T \| null` | Required key without an omission option. As a result, a nil pointer sends `null`. Reject multiple pointer levels |

Support structs, supported scalars and collections as results, and a single pointer to a struct or scalar as a nullable result. A top-level result cannot carry a field tag, so a bare 64-bit integer result is a safe-integer `number`. Request inputs are named structs or absent. An ordinary scalar field does not imply a non-empty or positive value. Check those constraints in `Validate`.

**Special cases.** Reject `any` and other interfaces, `uintptr`, complex numbers, channels and functions. For JSON without a known shape, `json.RawMessage` makes the missing check explicit. Reject a pointer to a slice, a map or `json.RawMessage` because two nil states would share one representation. A slice or map with `omitempty` is the optional collection. Reject `encoding/json.Number` in JSON, path and query fields. In JSON, Go writes it as a bare JSON number while its TypeScript type would be a string. In a URL it would carry no numeric check. Use `int64` for safe integers or `string` for text. For fractions, use `float64` in JSON or a query. A fixed byte array without text methods follows the tuple rule. Reject a slice of a named byte type. Reject a type defined from `json.RawMessage`, such as `type Meta json.RawMessage`: it loses the JSON methods, so Go sends base64. An alias is fine. Never infer date semantics from a field name.

**Codec methods.** Recognize the exact standard `time.Time` and `json.RawMessage` types before looking for methods. JSON methods win over text methods, as in `encoding/json`, and hide the Go kind: `net.IP` is a slice in Go but one string on the wire. Only the methods for the direction in use must exist: an output needs `MarshalText` or `AppendText`, an input `UnmarshalText`. Check pointer and value method sets. `encoding/json` ignores a marshal method with a pointer receiver on a value that is not addressable, such as a field of a returned struct. Reject such a method unless the value is a pointer. This includes slice elements, which are always addressable, so that a type has one rule at every place. Reject a struct that has a codec method only through an embedded field, because Go would encode the whole struct as that one value. In a path or query only `UnmarshalText` matters, also when the type has JSON methods. `morph:"string"` does not fit a type that writes another JSON value, such as `*big.Int`, which writes a number: the scanner cannot see this, and the client reports a decoding error. A `morph:enum` type cannot have codec methods.

**Map keys.** `encoding/json` never calls JSON methods on a key, so reject a key type that has them together with text methods. Reject a string kind with text methods: Go writes such a key without `MarshalText` but reads it with `UnmarshalText`. Reject two JSON names that decode to one Go key, such as one UUID in upper and in lower case. A key can be any string, also a reserved name such as `__proto__`, which the client defines as an ordinary property.

**Embedding.** Walk embedded structs in declaration order, in the scanner and in the Go decoder. The decoder does not use `reflect.VisibleFields`, which hides a field whose Go name an outer field shadows, although `encoding/json` still writes it under its own wire name. Reject two fields with one wire name at any depth, also where Go would let the outer one win. Reject embedded pointers, embedded types without a wire name that are not structs, an unexported embedded type with a `json` name, and embedded types with codec methods. The generated `PathParams` can be embedded only in the fields of an operation input, directly or through another embedded struct. A single promoted `Validate` runs. Reject an input that embeds two types with `Validate` and has none of its own, because Go promotes neither. Reject an input where a field named `Validate` hides the method of an embedded struct at any depth.

**Field names.** Require explicit nonempty JSON names for exported wire fields, except embedded structs. Ignore unexported fields and `json:"-"`. Reject duplicate names, unknown tag options and conflicting source tags. Reserve the members of `Object.prototype`, `prototype` and `then` as dynamic parameter names and as names in `path`, `query` and `json` tags. Read keys case-sensitively. Check required keys, nullability, integer ranges and array lengths before decoding into Go values. An integer field accepts only plain integer notation: reject a fraction, an exponent and `-0`, such as `1.0`, `1e3` or `-0`, even though JSON allows them. Decoding into a zero-valued struct alone loses presence information.

### Recursive models

A named type that can reach itself is recursive. Within one operation input or output, the contract has its full definition at the first occurrence in depth-first declaration order, map keys before map values. Each other occurrence has `"ref": true` with the kind, name and identity, and no fields, key or elements. Nonrecursive types stay expanded at each occurrence. In the generated client, a reference to a descriptor that comes later in the module is a getter, so the order of evaluation does not matter. The codec rejects a cyclic value and a path of more than 500 names and indexes. A recursive operation input can have only JSON fields, because its path and query fields have no place in a nested value.

## Per-field conversions

Timestamps, and 64-bit integers with the JSON string option, are strings unless the Go field explicitly opts into conversion. The tag selects the application type for both inputs and outputs on browser and server. The HTTP representation stays a string in all cases. `morph:"base64"` selects the application type of `[]byte` in the same way. `morph:"string"` is different: it states that the JSON methods of the Go type read and write a JSON string.

```go
package products

import "time"

type Product struct {
	ID        int64     `json:"id,string"`
	Quantity  uint64    `json:"quantity,string" morph:"bigint"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt" morph:"date"`
}
```

```ts
export type Product = {
  id: string;
  quantity: bigint;
  createdAt: string;
  expiresAt: Date;
};
```

Apply conversions only to the declared field, including inside nested models. Tags cannot reach slice or array elements or map values. 64-bit integer elements are safe-integer numbers, so `[]int64` is `Array<number>` and `[2]int64` is a tuple, each item checked. Diagnose the string option or a conversion tag that fits only the elements of a slice, array or map, and suggest struct elements with a tagged field. For a single pointer, preserve nullability and omission independently of conversion. For example, `*time.Time` with `json:"expiresAt,omitempty" morph:"date"` produces `expiresAt?: Date`. Reject unknown, repeated or incompatible conversion tags at generation time. Never infer a conversion from a field name or the contents of a string.

### Integers

- A 64-bit JSON, path or query field without the string option or `morph:"bigint"` is a TypeScript `number`. Check at run time that it is a safe integer, in both directions and in the Go request decoder. In a URL the client writes it as decimal text. A larger value is a decoding error, never a silent wrong value. `JSON.parse` rounds such a value, so the client cannot keep it.
- For values that can exceed 2^53-1, such as database or Snowflake IDs, use Go's `string` option in JSON, or `morph:"bigint"`. For JSON fields require the `string` option with `morph:"bigint"`. Path and query fields take `morph:"bigint"` alone and have no string option. A Go `string` field accepts any text. Use a Go string for opaque IDs with leading zeros.
- For decimal text, validate canonical decimal spelling and the signed or unsigned range in both directions. Default callers supply decimal strings. Opted-in callers supply bigints, encoded with `value.toString(10)`. Decode validated strings with `BigInt(text)` only for opted-in fields. Never pass through `Number`.
- Support `morph:"bigint"` on int, int64, uint and uint64 fields from JSON with the string option, path or query. Keep [TanStack query keys](https://tanstack.com/query/latest/docs/framework/react/guides/query-keys) and SWR keys based on the canonical URL. Changing only the application type leaves the key unchanged.

### Timestamps

- Accept `morph:"date"` only on JSON fields of type `time.Time` or its single pointer. Validate the calendar date, time and explicit offset before conversion. Keep the original text by default.
- For an opted-in response, truncate fractional seconds to milliseconds before parsing. For an opted-in request, require a valid Date and encode it in UTC with [toISOString()](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Date/toISOString). Reject invalid dates and UTC years outside 0000 through 9999.
- Example: `2026-12-14T10:30:00.123456789+01:00` stays unchanged as a string. A Date sent back becomes `2026-12-14T09:30:00.123Z`. Use strings when sub-millisecond precision or the original offset matters.

### Bytes and raw JSON

- Use standard base64 in both directions and for both application types. Accept only what the Go encoder writes. A `Uint8Array` from another realm and a Node.js `Buffer` are byte arrays too.
- The request body limit of 1 MiB counts the base64 text, so a request holds less than 768 KiB of data.
- `Uint8Array<ArrayBuffer>` needs TypeScript 5.7 or later. It keeps the result assignable to APIs that reject a `SharedArrayBuffer`.
- `JsonValue` has no integer rule: `JSON.parse` rounds an integer above 2^53-1 in a response. The Go side keeps the original bytes. A TypeScript `interface` has no implicit index signature, so it does not fit `JsonValue`, while a `type` does.

### Cache and hydration

The default model can round-trip through JSON. For opted-in models, use the operation codec at JSON-only persistence boundaries. Raw bigint values cannot be serialized by ordinary JSON.stringify, and JSON.parse cannot restore Date or Uint8Array instances on its own. `[]byte` is a Uint8Array without a tag, so use `morph:"base64"` for a model that such a cache keeps. Do not patch global serializers. Invalidate persisted entries when a conversion tag changes. Defer automatic cache persistence support until tested.

## Client validation

Each generated operation exposes an `outputSchema`. Operations with input also expose an `inputSchema`. Both implement [Standard Schema v1](https://standardschema.dev/schema) and provide `safeParse(value)`. Pass the schema directly to a compatible library or validate a value locally.

```ts
import { api } from "@/morph";

const schema = api.posts.rename.inputSchema;
const result = schema["~standard"].validate({ id: "p1", title: "New title" });
if (result.issues) {
  console.log(result.issues);
} else {
  await api.posts.rename(result.value);
}
```

Validation is synchronous and makes no network requests. On success, the schema returns the original application value. On failure, each issue includes a message, a code and a path of field names and array indices. The equivalent `safeParse` result is `{ success: true, data }` or `{ success: false, issues }`.

Both schemas check application values, including `bigint` and `Date` for fields with conversion tags and `Uint8Array` for bytes. They reject unknown fields. The HTTP response decoder separately handles raw JSON, converts tagged fields and ignores additional fields. Custom Go validation, session checks and database constraints run only on the server.

## Presence and PATCH

| Go field tag and type | TypeScript property | Missing | JSON null | Empty string |
| --- | --- | --- | --- | --- |
| `string` with `json:"name"` | `name: string` | Reject | Reject | Keep |
| `*string` with `json:"name"` | `name: string \| null` | Reject | Keep | Keep |
| `*string` with `json:"name,omitempty"` | `name?: string` | Omit | Reject | Keep |
| `[]string` with `json:"tags,omitempty"` | `tags?: Array<string>` | Omit | Reject | Keep `[]` |
| `[]string` with `json:"tags,omitzero"` | `tags?: Array<string>` | Omit | Reject | Keep `[]` |
| `json.RawMessage` with `json:"meta"` | `meta: JsonValue` | Reject | Keep as `RawMessage("null")` | Keep `""` |
| `json.RawMessage` with `json:"meta,omitempty"` | `meta?: JsonValue` | Omit | Keep as `RawMessage("null")` | Keep `""` |

A map and `[]byte` have the same rows as a slice. For a required slice, map or `[]byte`, the Go decoder reads null as nil and the client rejects it. A type that becomes a string, also when it is a slice in Go such as `net.IP`, has the rows of `string` and is optional only through a pointer.

The optional rows are Morph input rules. A plain Go pointer cannot distinguish an absent key from an explicit null after decoding. For optional PATCH fields use pointers with `omitempty`, so a present `false`, `0` or empty string survives. For an optional PATCH list use `[]T` with `omitempty`: nil means unchanged and an empty non-nil slice means clear. A pointer to a slice would add a second nil state, so it stays rejected. An update that must express all three states (unchanged, clear, replace) needs an explicit operation such as `clearSubtitle` in v0. Defer a general three-state wrapper.

Allow `omitempty` and `omitzero`, but not both, only on supported pointers, slices and maps in v0. Reject them on other values and fixed arrays. Results use the semantics of `encoding/json`, except that a nil slice is `[]`, a nil map is `{}` and a nil `[]byte` is `""` (`encoding/json/v2` with `DefaultOptionsV1`, `FormatNilSliceAsNull(false)` and `FormatNilMapAsNull(false)`). A nil `json.RawMessage` in a required field is `null`. The encoder rejects duplicate member names (`jsontext.AllowDuplicateNames(false)`), also inside a `json.RawMessage` and from map keys with one text, so the route sends a sanitized 500 and logs the cause. In a response `omitempty` omits an empty slice or map as well as a nil one, so an output model that must tell a missing list from an empty one uses `omitzero`. Include the suggested type change in the diagnostic. An optional property set to `undefined` is omitted before encoding and cache-key construction. Input models therefore declare it as `name?: T | undefined`, so callers can pass `undefined` under exactOptionalPropertyTypes. Output-only models keep `name?: T`. A named model is emitted once, so a model reachable from any input uses `name?: T | undefined` in outputs too. Reject undefined for required keys and array elements. Test both settings of [exactOptionalPropertyTypes](https://www.typescriptlang.org/tsconfig/exactOptionalPropertyTypes.html) with strict null checks.

A single path segment is a required string, enum, text type or explicit `int`, `int64`, `uint` or `uint64`. Generated `PathParams` fields for single segments are strings. To accept a numeric ID, replace the embedded struct with an explicit field such as `` ID int64 `path:"id"` ``.

A catch-all field is a non-null `[]string` in the input contract. The TypeScript field is `"slug": Array<string>` for `[...slug]` and `"slug"?: Array<string> | undefined` for `[[...slug]]`. An empty required list gives `invalid_path` at `["slug"]`. An empty or omitted optional list leaves out the segment. An empty string, `.` or `..` in the list gives `invalid_path` at the item index, such as `["slug", 1]`.

The optional [`competitors` field](spec.md#commands) of an operation lists the full URL patterns of the routes that Next tries first, in the contract JSON and the client spec. The client and the input schema reject any call whose URL matches one of them, for every operation and not only for a catch-all, with `invalid_path` at the field of the first segment where that route differs, such as `["slug"]`. A `[name]` route at the same level as the catch-all, with the same parent, takes all one-item lists, so TypeScript uses `[string, string, ...string[]]` for the required list and `[] | [string, string, ...string[]] | undefined` for the optional one. Other competitors keep `Array<string>`. The generator emits one model per named Go type. A model has the path fields of its Go type, required and `Array<string>` for a catch-all, whichever operations use it and in whichever order. An operation whose path fields need another type than the model, because of its route, gets an inline input type and descriptor. An operation-local input model, such as `DocsBySlugInput`, has only one operation, so it has the path fields of that route.

Query fields support strings, enums, booleans, integers of every supported width, float32 and float64, including named equivalents, and text types. 64-bit path and query integers follow the JSON number rule: a safe-integer `number`, or a full-range `bigint` with `morph:"bigint"`. A single pointer makes a query field optional. A slice of these scalars, without pointers, is a query list: the client repeats the key once per item, in order, and Go reads every value. A query list is always optional, `name?: Array<T> | undefined`. A missing key gives nil, and an empty list sends no key, so the URL cannot carry an empty list. A pointer to a slice stays rejected. Use canonical base-10 integers, finite decimal numbers and lowercase boolean tokens. Reject repeated scalar keys and null. Empty string is a supplied string. Nested structs, fixed arrays, maps, bytes, raw JSON, lists of non-scalars and timestamps belong in JSON in v0.

## Closed string enums

A named string alone stays open. Opt into a closed set with `// morph:enum` on a standalone type declaration. Collect typed constants of that exact type declared in its package across active files, including unexported ones. Ignore untyped constants. Deduplicate literal values and sort them deterministically. Reject empty sets. Document that all collected values are public. Use the same values for input validation, response decoding and TypeScript unions. Reject an unknown response value as a decoding error, including after a server upgrade.

The generated `route.go` passes the values of each enum in the input to the Go decoder with `morph.Enum(path, values...)`. A path has the wire names of the fields with dots between them. Slices and arrays add nothing. A map adds `,key` for its keys and `,value` for its values, because a JSON name cannot contain a comma: `meta,key`, `meta,value.status`, `meta,value,key`. The generator does not go into a reference to a recursive model. The decoder describes each struct type and each named collection once, at its first occurrence, and uses the values at that path for all occurrences, so the generator and the decoder must walk the fields in the same order.

## Errors and compatibility

Generate the field union for validation errors from top-level public input names. Only expose it after the operation's guard checks the actual payload. Keep business codes as strings in v0. A scan of literal `morph.Fail` calls cannot prove which errors may arrive from helpers, middleware or upstream responses. A later explicit error catalog could add typed known codes while preserving an unknown branch.

Each generated operation carries `contractVersion`, the descriptor format version. When the runtime creates the operation, a missing or different format version throws `The generated Morph client is out of date or @morphtools/core and the Go tool have different versions. Run morph check with your package manager, such as npx morph check. Match the versions, then run morph generate.` Releases that share the same format pass this check.

Reject incompatible requests with 400 before the operation runs. Reject unknown request fields. For responses, validate every declared field and ignore additional fields to allow additive deployments. Construct the typed result from declared fields only. Missing required keys, invalid literals, unsafe numeric representations or malformed dates cause a decoding error, never a partial success.

Example generation diagnostic:

```text
posts.go:12:2 MORPH201 Post.ID: morph:"bigint" requires the JSON string option.
Add the string option, such as json:"id,string" morph:"bigint", or remove the tag to send a JSON number.
```

## Acceptance tests

1. Marshal the example in Go and feed the same bytes to the generated decoder. Check the decoded ID equals `"9007199254740993"` and all nine fractional digits survive. Round-trip both integer bounds and reject overflow. For unquoted 64-bit fields, slices and arrays, accept ±(2^53-1) and reject 2^53 in the client codec, the Standard Schemas and the Go decoder. For float32, accept the largest finite value and reject values that round to infinity or underflow to zero. Repeat the safe-integer checks for 64-bit path and query fields, and reject `1.0`, `1e3` and `-0` in integer fields. Verify the key is JSON-safe. Repeat with nil tags, an allocated empty slice and a nonempty slice, and check that both empty forms arrive as `[]`.
2. Exercise every presence row in both directions. Include optional false, zero and empty strings. Verify that invalid input never calls the operation.
3. Check signed and unsigned boundaries, overflow, the safe integer limit, `int` and `uint` as 64-bit types, unknown enum values, invalid timestamps, wrong array lengths, and unsupported codecs. Check base64 without padding, with line breaks and with nonzero trailing bits. Check map keys at the bounds of each integer type, unknown enum keys and two texts for one key. Check nested error paths such as `Post.Author.Name`.
4. Typecheck valid and invalid calls through core, server, TanStack and SWR. Include type-only extraction and optional fields. Assert there is no fallback to `any`.
5. Exercise safeParse on valid and invalid nested fields, accepting strings by default and rejecting strings for opted-in bigint and Date fields. Verify that success does not bypass server validation.
6. Edit an enum in an imported package. Verify the watcher updates the union and validators together. A comment-only edit must leave the wire contract unchanged.
7. Toggle both conversion tags on Product. Verify identical Go JSON, updated TypeScript and different decoded application types. Test null, omission, an invalid Date, a nonzero offset and nanosecond truncation. Reject tags on incompatible fields.
8. Send nil and empty maps, bytes and raw JSON from Go and check `{}`, `""` and `null`. Send every new type from the client to Go and back, with the same Go struct on both sides.
9. Embed structs at several depths, with a Go name that shadows another one, with path and query fields and with a promoted `Validate`. Check each rejected form of embedding for its diagnostic.
10. Generate self-recursive and mutually recursive models, and check that the contract has each definition once per input or output. Import the generated module, typecheck it, and convert values that use each reference. Reject a cyclic value and a value past the depth limit.
