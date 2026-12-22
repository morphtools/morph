# OpenAPI export

Status: approved in conversation on 2026-12-22.

## Intent

Morph already builds one internal model of each Go route and emits TypeScript from it. Emit an OpenAPI 3.1 document from the same model, so that API reference UIs and non-TypeScript tools can read the API. Go stays the only editable source.

**Goals**

- `morph openapi` writes the document on demand.
- An opt-in config key keeps it current whenever routes are added, changed or deleted, for people and for agents (`--json`).
- Go comments become descriptions of endpoints, parameters, body fields and result fields.

**Non-goals:** generating Go from OpenAPI, a `remove` command, generating a Next.js route that serves the document, bundling a UI, security schemes, per-route error codes, `Validate` rules, new annotations.

**Anti-goals:** a second editable schema, overwriting a file that the user wrote, a document that claims something the server does not do.

## Approaches considered

| Approach | Trade-off |
| --- | --- |
| Command only, printing to stdout | Smallest, but the file goes stale unless the user remembers to run it |
| Config only, file kept in sync | Always current, but there is no way to export once without opting in |
| **Command plus opt-in config path (chosen)** | Needs an ownership rule for JSON, which has no comments, but covers both uses with one renderer |

A Morph-generated route was rejected. A file in `public` needs no route, and a handwritten `route.ts` never changes when the API changes and can hold authentication.

## Behavior

### Config

`"openapi"` in `morph.config.json` is a file path relative to the app root. Its presence is the opt-in.

```json
{ "openapi": "public/openapi.json" }
```

The path uses forward slashes, stays inside the app root and ends in `.json`. In the `src` layout it cannot be in a root `app` or `pages` folder: the document would create that folder, and Next.js would stop serving `src/app`. Morph creates missing folders and refuses a path through a symbolic link. The two documented uses are `public/openapi.json`, which Next.js serves directly, and `src/app/openapi.json/document.json` next to a handwritten `route.ts` that imports it. Morph does not distinguish them.

### Commands

| Command | Key set | Key absent |
| --- | --- | --- |
| `openapi [--json]` | Writes only the document, to the configured path | Writes only the document, to `openapi.json` in the app root |
| `generate`, `add`, `init`, `adapter add`, `adapter remove`, `dev`, `watch` | Also keep the document current | Never touch it |
| `add --dry-run`, `init --dry-run`, adapter `--dry-run` | List the document if it would change, write nothing | Never mention it |
| `check` | A stale or missing document is `MORPH301` | Ignores it |

A written document is in `changes` of the JSON report. There is no `remove` command: deleting a Go file updates the document through the watcher, or through the next `generate`.

The watcher also watches the content of the document, as generated output and not as a source. If the user deletes it while `dev` runs, Morph writes it again, as it does for the client files. If the user edits it, `MORPH303` comes at once, and the watcher generates again when the user moves, deletes or restores the file. The first version did not watch the document: after a fix by hand, the watcher still compared the next `MORPH303` with the old one and printed nothing.

### Ownership

- The document ends with `"x-morph": { "sha256": "<hex>" }`. The hash covers the canonical JSON (RFC 8785) of the document without `x-morph`, so whitespace and key order do not count.
- An existing file without a valid `x-morph` hash is not replaced. The command reports the diagnostic `MORPH303` before it writes anything, with the path in `source`. `MORPH500` has no location and tells the user only to correct the issue, but here the fix can also be another path in the config, so the problem has a code of its own. The message is `Morph did not write this file, or it was edited after Morph wrote it.` The fix is `Move or delete the file, or set another path in "openapi" in morph.config.json. Then run morph generate.`, with `morph openapi` for that command. After `add`, `init` and `adapter`, it ends with `Then run the same command again.`, because `morph generate` does not finish their work: it creates no route and does not do the other steps of `init` or `adapter`. In a running watcher, it ends with `The watcher then generates again.`
- Other problems keep their codes: a wrong `openapi` value and a refused link are `MORPH500`, a stale document is `MORPH301`, and a name conflict is `MORPH312`. An operation that OpenAPI cannot describe is a warning, because the route itself is valid.
- A file whose canonical content is already current is not rewritten, so a formatter does not make it stale.
- Morph never deletes the document. After the key is removed or its path changes, the old file stays, and the user deletes it. The docs warn about this, because an old file in `public` stays public.
- With no routes, the document is valid and has an empty `paths` object.

## Document

- `openapi` is `3.1.0`. `info.title` and `info.version` come from `name` and `version` in `package.json`, with the fallbacks `API` and `0.0.0`.
- `servers` has one entry: `basePath`, or `/` without one. Paths do not repeat the base path. They keep the slash of `trailingSlash: true`.
- `[id]` becomes `{id}`. OpenAPI has no standard form for catch-all segments, so operations with `[...x]` or `[[...x]]` are left out, each with a warning.
- `operationId` is the Morph name, such as `posts.byId`. `tags` holds the name without its last part, such as `posts`, and is absent for a name without a namespace.
- `summary` is the first sentence of the function comment and `description` is the full comment. Both are absent without a comment.
- Path and query fields become `parameters`. JSON fields become a required `application/json` request body.
- The success status is 200. Operations that take `*morph.Context` have 200 and 201, because `ctx.Status` allows only these.
- `default` refers to one shared response with the schema `MorphError`: `{ error: { code, message, field? } }`. `MorphError` is already a reserved model name, so it cannot collide.

### Schemas

Schemas describe the JSON on the wire. Conversion tags (`date`, `bigint`, `base64`) change only the TypeScript type, so they do not appear.

| Contract type | Schema |
| --- | --- |
| `string`, `bool` | `string`, `boolean` |
| `time` | `string`, `format: date-time` |
| `bytes` | `string`, `contentEncoding: base64` |
| `json` | No constraints |
| `int8` to `int32`, `uint8` to `uint32` | `integer` with the `minimum` and `maximum` of the Go type. `uint32` also has `format: int64` |
| `int64`, `uint64` | `integer`, `format: int64`, from -9007199254740991 (0 when unsigned) to 9007199254740991 |
| `int64`, `uint64` as decimal text (`Text`) | `string` with pattern `^(0\|-?[1-9][0-9]*)$`, or `^(0\|[1-9][0-9]*)$` when unsigned |
| `float32`, `float64` | `number`, `format: float` or `double` |
| Enum | `string` with `enum` |
| Slice | `array` with `items` |
| Fixed array of N | `array` with `items` and `minItems` and `maxItems` of N |
| Map | `object` with `additionalProperties` set to the element. `propertyNames` holds the enum, or the integer pattern, of the key |
| Struct | `object` with `properties`, and `required` for each field that is not optional |
| Nullable | `type: [T, "null"]`, or `anyOf` with `{ "type": "null" }` around a `$ref` |

Named models go into `components/schemas` under their TypeScript names, only when something refers to them. The exception is a name with a character outside `A-Z a-z 0-9 . - _`, because OpenAPI does not allow it in a component name: each such character becomes `-` and its code point as six uppercase hex digits, so `Café` is `Caf-0000E9` in the document and stays `Café` in TypeScript. A Go identifier cannot contain `-` and the width is fixed, so two types never share a component. An operation input with only JSON fields is referenced. An input that also has path or query fields has an inline body schema with only its JSON fields. A struct that an input can reach has `additionalProperties: false`, because the server rejects unknown fields.

## Descriptions

- A field description is the comment above the field, or the comment at the end of its line. A model description is the comment above the type. `morph:` directives are not part of the text.
- `PathParams` is generated, so its fields have no descriptions. To describe `[id]`, declare it: `` ID string `path:"id"` ``.
- `routes --json` also shows these comments as `doc`. The TypeScript output does not change.
- The docs warn that comments become public text when the document is public.

## Left to the builder

Internal helper names and the exact wording of the docs, within the documentation style of the project.
