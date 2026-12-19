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

Infer the application payload alone. Exclude the request, context, signal, adapter options and error return. A no-input operation has input `void`. Direct calls return `Promise<Output>`. Adapter decoration preserves the operation's input and output types. Resolve aliases by Go type identity and reuse named models within a generated module. Qualify conflicting names with as many package path segments as needed, so `a/models.User` and `b/models.User` become `AModelsUser` and `BModelsUser`. If the paths still give one name, report a diagnostic at the Go type declaration. Do not silently introduce `any`.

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
| Tagged struct | Object | Apply the same rules recursively to exported JSON fields |
| `[]T` | `Array<T>`, never null | The server encodes a nil slice as `[]` at any depth, so the client rejects null. The Go decoder still reads null as nil. Apply element rules recursively |
| `[]T` with `omitempty` | Optional `Array<T>` | Missing key gives nil, `[]` an empty non-nil slice, null is rejected. Go omits nil and empty slices in a response |
| `[]T` with `omitzero` | Optional `Array<T>` | Same input rules as `omitempty`. Go omits only a nil slice in a response and sends an empty slice as `[]`, unless the slice type has an `IsZero() bool` method, which then decides |
| `[N]T` | Tuple of N elements | Check exact length before Go decoding. Limit generated tuples to 32 entries in v0 |
| `*T` | `T \| null` | Required key without an omission option. Reject multiple pointer levels |

Support non-pointer structs, supported scalars and collections as results. A top-level result cannot carry a field tag, so a bare 64-bit integer result is a safe-integer `number`. Request inputs are named structs or absent. An ordinary scalar field does not imply a non-empty or positive value. Check those constraints in `Validate`.

**Special cases.** Reject `[]byte` and equivalent byte slices because Go encodes them as base64. A fixed byte array follows the tuple rule. Reject `uintptr`, complex numbers, maps, interfaces, recursive or embedded models and custom JSON or text codecs in v0. The only exception for embedding is the generated, untagged `PathParams` value in a top-level input. Flatten its fields into that input. Recognize the exact standard `time.Time` type before rejecting custom codecs. Never infer date semantics from a field name. Check both pointer and value method sets. Reject a pointer to a slice because two nil states would share one representation. A slice with `omitempty` is the optional list. Reject `encoding/json.Number` in JSON, path and query fields. In JSON, Go writes it as a bare JSON number while its TypeScript type would be a string. In a URL it would carry no numeric check. Use `int64` for safe integers or `string` for text. For fractions, use `float64` in JSON or a query.

**Field names.** Require explicit nonempty JSON names for exported wire fields. Ignore unexported fields and `json:"-"`. Reject duplicate names, unknown tag options and conflicting source tags. Reserve the members of `Object.prototype`, `prototype` and `then` as dynamic parameter names and as names in `path`, `query` and `json` tags. Read keys case-sensitively. Check required keys, nullability, integer ranges and array lengths before decoding into Go values. An integer field accepts only plain integer notation: reject a fraction, an exponent and `-0`, such as `1.0`, `1e3` or `-0`, even though JSON allows them. Decoding into a zero-valued struct alone loses presence information.

## Per-field conversions

Timestamps, and 64-bit integers with the JSON string option, are strings unless the Go field explicitly opts into conversion. The tag selects the application type for both inputs and outputs on browser and server. The HTTP representation stays a string in all cases.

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

Apply conversions only to the declared field, including inside nested models. Tags cannot reach slice or array elements. 64-bit integer elements are safe-integer numbers, so `[]int64` is `Array<number>` and `[2]int64` is a tuple, each item checked. Diagnose the string option or a conversion tag on a slice or array, and suggest struct elements with a tagged field. For a single pointer, preserve nullability and omission independently of conversion. For example, `*time.Time` with `json:"expiresAt,omitempty" morph:"date"` produces `expiresAt?: Date`. Reject unknown, repeated or incompatible conversion tags at generation time. Never infer a conversion from a field name or the contents of a string.

### Integers

- A 64-bit JSON, path or query field without the string option or `morph:"bigint"` is a TypeScript `number`. Check at run time that it is a safe integer, in both directions and in the Go request decoder. In a URL the client writes it as decimal text. A larger value is a decoding error, never a silent wrong value. `JSON.parse` rounds such a value, so the client cannot keep it.
- For values that can exceed 2^53-1, such as database or Snowflake IDs, use Go's `string` option in JSON, or `morph:"bigint"`. For JSON fields require the `string` option with `morph:"bigint"`. Path and query fields take `morph:"bigint"` alone and have no string option. A Go `string` field accepts any text. Use a Go string for opaque IDs with leading zeros.
- For decimal text, validate canonical decimal spelling and the signed or unsigned range in both directions. Default callers supply decimal strings. Opted-in callers supply bigints, encoded with `value.toString(10)`. Decode validated strings with `BigInt(text)` only for opted-in fields. Never pass through `Number`.
- Support `morph:"bigint"` on int, int64, uint and uint64 fields from JSON with the string option, path or query. Keep [TanStack query keys](https://tanstack.com/query/latest/docs/framework/react/guides/query-keys) and SWR keys based on the canonical URL. Changing only the application type leaves the key unchanged.

### Timestamps

- Accept `morph:"date"` only on JSON fields of type `time.Time` or its single pointer. Validate the calendar date, time and explicit offset before conversion. Keep the original text by default.
- For an opted-in response, truncate fractional seconds to milliseconds before parsing. For an opted-in request, require a valid Date and encode it in UTC with [toISOString()](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Date/toISOString). Reject invalid dates and UTC years outside 0000 through 9999.
- Example: `2026-12-14T10:30:00.123456789+01:00` stays unchanged as a string. A Date sent back becomes `2026-12-14T09:30:00.123Z`. Use strings when sub-millisecond precision or the original offset matters.

### Cache and hydration

The default model can round-trip through JSON. For opted-in models, use the operation codec at JSON-only persistence boundaries. Raw bigint values cannot be serialized by ordinary JSON.stringify, and JSON.parse cannot restore Date instances on its own. Do not patch global serializers. Invalidate persisted entries when a conversion tag changes. Defer automatic cache persistence support until tested.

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

Both schemas check application values, including `bigint` and `Date` for fields with conversion tags. They reject unknown fields. The HTTP response decoder separately handles raw JSON, converts tagged fields and ignores additional fields. Custom Go validation, session checks and database constraints run only on the server.

## Presence and PATCH

| Go field tag and type | TypeScript property | Missing | JSON null | Empty string |
| --- | --- | --- | --- | --- |
| `string` with `json:"name"` | `name: string` | Reject | Reject | Keep |
| `*string` with `json:"name"` | `name: string \| null` | Reject | Keep | Keep |
| `*string` with `json:"name,omitempty"` | `name?: string` | Omit | Reject | Keep |
| `[]string` with `json:"tags,omitempty"` | `tags?: Array<string>` | Omit | Reject | Keep `[]` |
| `[]string` with `json:"tags,omitzero"` | `tags?: Array<string>` | Omit | Reject | Keep `[]` |

The last three rows are Morph input rules. A plain Go pointer cannot distinguish an absent key from an explicit null after decoding. For optional PATCH fields use pointers with `omitempty`, so a present `false`, `0` or empty string survives. For an optional PATCH list use `[]T` with `omitempty`: nil means unchanged and an empty non-nil slice means clear. A pointer to a slice would add a second nil state, so it stays rejected. An update that must express all three states (unchanged, clear, replace) needs an explicit operation such as `clearSubtitle` in v0. Defer a general three-state wrapper.

Allow `omitempty` and `omitzero`, but not both, only on supported pointers and slices in v0. Reject them on other values and fixed arrays. Results use the semantics of `encoding/json`, except that a nil slice is `[]` (`encoding/json/v2` with `DefaultOptionsV1` and `FormatNilSliceAsNull(false)`). In a response `omitempty` omits an empty slice as well as a nil one, so an output model that must tell a missing list from an empty one uses `omitzero`. Include the suggested type change in the diagnostic. An optional property set to `undefined` is omitted before encoding and cache-key construction. Input models therefore declare it as `name?: T | undefined`, so callers can pass `undefined` under exactOptionalPropertyTypes. Output-only models keep `name?: T`. A named model is emitted once, so a model reachable from any input uses `name?: T | undefined` in outputs too. Reject undefined for required keys and array elements. Test both settings of [exactOptionalPropertyTypes](https://www.typescriptlang.org/tsconfig/exactOptionalPropertyTypes.html) with strict null checks.

A single path segment is a required string, enum or explicit `int`, `int64`, `uint` or `uint64`. Generated `PathParams` fields for single segments are strings. To accept a numeric ID, replace the embedded struct with an explicit field such as `` ID int64 `path:"id"` ``.

A catch-all field is a non-null `[]string` in the input contract. The TypeScript field is `"slug": Array<string>` for `[...slug]` and `"slug"?: Array<string> | undefined` for `[[...slug]]`. An empty required list gives `invalid_path` at `["slug"]`. An empty or omitted optional list leaves out the segment. An empty string, `.` or `..` in the list gives `invalid_path` at the item index, such as `["slug", 1]`.

The optional [`competitors` field](spec.md#commands) of an operation lists the full URL patterns of the routes that Next tries first, in the contract JSON and the client spec. The client and the input schema reject any call whose URL matches one of them, for every operation and not only for a catch-all, with `invalid_path` at the field of the first segment where that route differs, such as `["slug"]`. A `[name]` route at the same level as the catch-all, with the same parent, takes all one-item lists, so TypeScript uses `[string, string, ...string[]]` for the required list and `[] | [string, string, ...string[]] | undefined` for the optional one. Other competitors keep `Array<string>`. The generator emits one model per named Go type. A model has the path fields of its Go type, required and `Array<string>` for a catch-all, whichever operations use it and in whichever order. An operation whose path fields need another type than the model, because of its route, gets an inline input type and descriptor. An operation-local input model, such as `DocsBySlugInput`, has only one operation, so it has the path fields of that route.

Query fields support strings, enums, booleans, integers of every supported width, float32 and float64, including named equivalents. 64-bit path and query integers follow the JSON number rule: a safe-integer `number`, or a full-range `bigint` with `morph:"bigint"`. A single pointer makes a query field optional. A slice of these scalars, without pointers, is a query list: the client repeats the key once per item, in order, and Go reads every value. A query list is always optional, `name?: Array<T> | undefined`. A missing key gives nil, and an empty list sends no key, so the URL cannot carry an empty list. A pointer to a slice stays rejected. Use canonical base-10 integers, finite decimal numbers and lowercase boolean tokens. Reject repeated scalar keys and null. Empty string is a supplied string. Nested structs, fixed arrays, lists of non-scalars and timestamps belong in JSON in v0.

## Closed string enums

A named string alone stays open. Opt into a closed set with `// morph:enum` on a standalone type declaration. Collect typed constants of that exact type declared in its package across active files, including unexported ones. Ignore untyped constants. Deduplicate literal values and sort them deterministically. Reject empty sets. Document that all collected values are public. Use the same values for input validation, response decoding and TypeScript unions. Reject an unknown response value as a decoding error, including after a server upgrade.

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
3. Check signed and unsigned boundaries, overflow, the safe integer limit, `int` and `uint` as 64-bit types, unknown enum values, invalid timestamps, wrong array lengths, byte slices and unsupported codecs. Check nested error paths such as `Post.Author.Name`.
4. Typecheck valid and invalid calls through core, server, TanStack and SWR. Include type-only extraction and optional fields. Assert there is no fallback to `any`.
5. Exercise safeParse on valid and invalid nested fields, accepting strings by default and rejecting strings for opted-in bigint and Date fields. Verify that success does not bypass server validation.
6. Edit an enum in an imported package. Verify the watcher updates the union and validators together. A comment-only edit must leave the wire contract unchanged.
7. Toggle both conversion tags on Product. Verify identical Go JSON, updated TypeScript and different decoded application types. Test null, omission, an invalid Date, a nonzero offset and nanosecond truncation. Reject tags on incompatible fields.
