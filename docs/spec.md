# Morph | Go routes for Next.js

RFC 001 · Design and reference of Morph 0.1

## Goal

Write an operation once in Go. Call it as a typed async function in TypeScript. Let React developers use their existing data library, cache and provider. An editor or agent should be able to trace every call to its Go implementation without starting Next.js.

The first proof is a read and an update of the same post. Success means changing a Go field breaks the right TypeScript call sites, and a server read can seed a browser query without a second request on mount.

## Start at the call site

These examples describe generated modules under the app's existing `@/morph` alias. Each example is independent. Names and package paths are proposals.

```ts
import { api } from "@/morph";

const post = await api.posts.byId({ id: "p1" });
const saved = await api.posts.rename({ id: post.id, title: "First draft" });
```

Calling an operation sends a request. Building options or a key is pure. An operation with no input is called as `api.hello()`. No URL, generic arguments, schema import or hand-written fetcher at the call site.

### TanStack Query

```tsx
"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/morph/tanstack";

export function PostTitle({ id }: { id: string }) {
  const cache = useQueryClient();
  const post = useQuery(api.posts.byId.queryOptions({ id }, { staleTime: 30_000 }));
  const rename = useMutation(api.posts.rename.mutationOptions({
    onSuccess(saved) {
      cache.setQueryData(api.posts.byId.queryKey({ id: saved.id }), saved);
    },
  }));

  if (post.error) return <p>{post.error.message}</p>;
  if (!post.data) return null;
  return (
    <button disabled={rename.isPending}
      onClick={() => rename.mutate({ id, title: "First draft" })}>
      {post.data.title}
    </button>
  );
}
```

The adapter decorates the callable operations. Reads expose `queryOptions(input, options?)`, `queryKey(input)` and `queryFilter()`, a query filter that matches the queries of every input of the operation. Writes expose `mutationOptions(options?)`. Variables enter at `mutate` or `mutateAsync`. Preserve inference for selected data, callbacks and typed keys. Morph owns the key and fetch function, including cancellation via the query signal. Forward other supported options. No automatic retries of writes by Morph.

### SWR

```tsx
"use client";

import useSWR from "swr";
import useSWRMutation from "swr/mutation";
import { api } from "@/morph/swr";

export function usePost(id: string) {
  const post = useSWR(...api.posts.byId.swr({ id }));
  const rename = useSWRMutation(...api.posts.rename.swrMutation());
  async function save(title: string) {
    const saved = await rename.trigger({ id, title });
    await post.mutate(saved, { revalidate: false });
  }
  return { post, save, rename };
}
```

Return typed tuples of key and fetcher. The mutation fetcher maps SWR's `{ arg }` to the input. Reads also expose `swrFilter()`, a key filter for the global `mutate` that matches the keys of every input of the operation. Reserve a separate write key. Keep the third hook argument free for SWR options. Cache replacement above works because both operations return the complete same resource. For partial results, revalidate the read. Lists and other affected resources remain explicit.

### Server reads and writes

```ts
// src/lib/server-api.ts, application-owned
import "server-only";
import { createServerApi } from "@/morph/server";

export function serverApi() {
  const origin = process.env.MORPH_ORIGIN;
  if (!origin) throw new Error("Missing MORPH_ORIGIN");
  return createServerApi({ origin });
}
```

```tsx
// A request-time Server Component
import { connection } from "next/server";
import { serverApi } from "@/lib/server-api";

export default async function Page() {
  await connection();
  const post = await serverApi().posts.byId({ id: "p1" });
  return <h1>{post.title}</h1>;
}
```

```ts
// A TypeScript Server Action
"use server";

import { serverApi } from "@/lib/server-api";

export async function renamePost(id: string, title: string) {
  return serverApi().posts.rename({ id, title });
}
```

These minimal examples use public data. Production writes require authorization in Go for every caller, including direct HTTP requests. Treat action arguments as untrusted. Never mutate while rendering. Go does not implement a React Server Action.

- Browser calls use the app origin. Server calls use an explicit trusted HTTP(S) origin, never an incoming Host header. Apply the same configured base path once. Default to `cache: "no-store"` on the server.
- Bind any credentials to one request with `createServerApi({ origin, headers })`. Forward only explicitly selected credentials to that fixed origin. Reject redirects. No implicit cookie relay in either direction. A server fetch does not update browser cookies.
- Support an optional second call argument `{ signal }`. A server call still incurs HTTP. No local route calls during static generation. No internal Next.js sockets, executable imports or public origin guesses.
- For hydration, expose the same factory from `@/morph/tanstack/server`. Create a QueryClient per request, populate it with the server operation's query options, dehydrate successful public data and render a HydrationBoundary. Use the same key and positive stale time on the client. With SWR, pass serializable data as `fallbackData` and set `revalidateOnMount: false` when appropriate. Never pass functions across the React boundary.
- After an action, update or invalidate the browser cache explicitly using the returned result. Next.js revalidation is a separate choice. Never share a server cache across users.

## Create an endpoint

Run from the Next app root. The first two create the read and write used above. The third illustrates an optional query field.

```sh
morph add GET '/posts/[id]'
morph add PATCH '/posts/[id]' --name rename --body title:string
morph add GET /posts --query 'limit?:int32'
```

The path is relative to the app's API root. Quote dynamic paths to protect brackets from shell expansion. The CLI infers every path field, including parent IDs. A new endpoint needs only a method and a path. No interactive input is required.

- Accept GET, POST, PUT, PATCH and DELETE case-insensitively. Default names are `list` for collection GET, `byId` for GET ending in `[id]` (similarly `bySlug` for `[slug]`, `[...slug]` and `[[...slug]]`), then `create`, `replace`, `update` and `remove` for the four writes. A root GET defaults to `index`. If a dynamic GET would repeat the last namespace, use `get`. For example, `/posts/by-permalink/[...permalink]` gives `api.posts.byPermalink.get`. Use `--name` for domain verbs or collisions.
- Scaffold `*http.Request` by default. Pass `--context` to scaffold `*morph.Context` instead. Changing the first parameter later is sufficient. The flag is never persisted as configuration.
- Repeat `--query key:type` and `--body key:type` for scalar fields. A query suffix `?` before the colon means optional. Use the supported scalar Go types below, including `int`, `uint` and `float32`. A 64-bit body field is scaffolded without the JSON string option, so it is a safe-integer JSON number. Add `,string` by hand for identifiers that can exceed 2^53-1. Catch-all paths `[...name]` and `[[...name]]` scaffold a `[]string` path field. For nested bodies and shared types, edit Go directly. Keep the CLI a starting point, with no second schema language to maintain.
- Validate the complete plan before writing. Reject unsupported paths, traversal, escapes through symlinks, invalid identifiers, conflicting field names, GET bodies, duplicate method/path pairs, name collisions and a route whose every URL Next sends to a competitor (`MORPH401`, naming that competitor). Show the existing source and a suggested correction. In a JSON report, put the advice for a wrong argument in `fix`.
- `--dry-run` lists the resulting URL, callable name and file changes without writing. `--json` returns the plan or result with structured diagnostics and no prompts. An identical repeat reports the existing operation without changing files. The scan of every command warns when Next sends every URL of an operation to a competitor. A conflicting repeat fails. Never overwrite an existing file with a scaffold.
- On success, create one editable Go file, run generation and print the source path and a typed call example that reaches the new route: a path value is `example`, or `example2` when a competitor has the static segment `example` at that place, an integer path value is the first number from `1` that no competitor has as a static segment at that place, and a catch-all gets the fewest items that reach the route. Warn when a new static route takes a name that a catch-all in the API folder serves now, and not for a catch-all page outside it. The command works with the dev server stopped. Serialize generation with an active watcher. If generation fails after creation, retain the editable source and report how to recover.

### File ownership

```text
src/app/api/posts/[id]/
  byId.go       created once, editable
  rename.go     created once, editable
  params.go     generated from dynamic path segments
  route.go      generated from both operations
src/morph/      generated TypeScript bindings (morph/ when the app uses a root app/)
```

Dynamic routes share a generated `PathParams` struct. Each scaffold embeds it by value in its input. The scanner derives this type from the directory in memory, even when the previous generated file is missing or stale. If any struct in the directory embeds `PathParams`, both the type check and the writer include `params.go`. Field names follow Go initialisms: `[id]` becomes `ID`, `[postId]` becomes `PostID` and `[userId]` becomes `UserID`. A catch-all `[...slug]` or optional catch-all `[[...slug]]` becomes `Slug []string`. The TypeScript keys keep the segment names. Go promotes the fields and the client receives a flat input. Renaming a segment changes the corresponding selector and wire key. Update application references to the old selector yourself. Explicit path fields remain supported for other representations such as int64, an enum or `uuid.UUID`. `PathParams` can also come through another embedded struct of the input.

Each scaffold includes the package, imports, a result type, a typed function and an input type when needed. Use operation-specific type names to avoid collisions. The initial result is an empty struct. The stub returns a typed zero value and a 501 `NOT_IMPLEMENTED` error until the developer supplies the implementation. Never report a successful write from a stub.

The CLI is optional. Creating or editing the same annotated Go functions by hand gives identical output. Use one annotated operation per active Go file. The filename stem determines the callback and public operation name. Use a valid non-reserved Go identifier. The CLI uses `name.operation.go` to avoid Go platform or test suffixes and the reserved `params.go` path. Helpers can share the operation file or live in separate files.

Derive TypeScript names for conventional, operation-local input and result models from the complete public operation name. For example, `admin.users.byId` exports `AdminUsersByIdInput` and `AdminUsersByIdResult` even when no other route uses `byId`. Preserve imported, custom and shared models. Report both source paths if distinct operations yield the same exported name after PascalCase conversion. Reject the generation before writing files.

When the stem and function differ, generation plans a typed rename. For example, renaming `byId.go` to `getProduct.go` changes the callback to `getProduct` and conventional local types to `GetProductInput` and `GetProductResult`. Keep imported, custom and shared contract types unchanged. Update resolved references in active sibling Go files and same-package tests. Preserve comments, strings and unrelated identifiers. Rename an embedded field of a renamed type with its selectors and composite literal keys. Reject conflicts before writing. Type-check the current Go package before planning edits and check the proposed contract before applying them. Tokenize every Go file in the directory, regardless of build constraints, and every Go file in the module that imports an importable route directory. If an old name appears in a file the rename cannot rewrite, such as an inactive file, an external test package or an importer, refuse with MORPH109 and name the file. Update TypeScript callers manually. The method and URL stay unchanged. The new operation name changes the cache key.

## Go authoring

### Smallest operation

For a read without input, omit the input parameter. This is the complete editable source for a new hello route. The client calls `await api.hello()` at the API root. The CLI uses this signature when there are no path, query or body fields.

```go
package route

import "net/http"

type Greeting struct {
	Message string `json:"message"`
}

// morph:GET
func hello(r *http.Request) (Greeting, error) {
	return Greeting{Message: "Hello from Go!"}, nil
}
```

This example maps to `GET /api` with `--name hello`. The app's existing handwritten `/api/hello` stays untouched. For a read without input, pass request options as `api.hello(undefined, { signal })` and query options as `api.hello.queryOptions({ staleTime: 30_000 })`.

### Optional Morph context

Choose the first parameter independently for each operation. Both `*http.Request` and `*morph.Context` work with or without a typed input. Switching between them leaves the TypeScript signature, operation identity, cache keys and wire contract unchanged. Resolve the actual Go type, including import aliases. Diagnose any other first parameter at its declaration.

For example, `morph add POST '/posts/[id]/bookmarks' --context` creates an editable operation for `api.posts.bookmarks.create({ id })`. The application supplies `Bookmark` and `createBookmark`, which authenticates the session, checks access and creates the record.

```go
package route

import (
	"net/http"

	"github.com/morphtools/morph"
)

type CreateInput struct {
	PathParams
}

// morph:POST
func create(ctx *morph.Context, in CreateInput) (Bookmark, error) {
	session, err := ctx.Cookie("session")
	if err != nil {
		return Bookmark{}, morph.Fail(401, "UNAUTHENTICATED", "Sign in required")
	}

	bookmark, err := createBookmark(ctx, session.Value, in.ID)
	if err != nil {
		return Bookmark{}, err
	}
	ctx.Status(http.StatusCreated)
	ctx.SetHeader("Cache-Control", "no-store")
	return bookmark, nil
}
```

**Request data.** Create one context per invocation from the request passed by middleware. Implement Go's `context.Context` by delegating to `r.Context()` so cancellation, deadlines and middleware values propagate to application calls. Never reuse the context across requests.

| API | Meaning |
| --- | --- |
| `ctx.Request` | Underlying `*http.Request`, including method, destination URL and query. The decoder may already have consumed the body. |
| `ctx.Header(name)` | Read a request header. Use `ctx.Request.Header.Values(name)` for repeated values. |
| `ctx.Cookie(name)` | Return `(*http.Cookie, error)` using the request's cookie lookup. |
| `ctx.Request.PathValue("id")` | Decoded route parameter. Prefer `in.ID` in operations so the parameter remains part of the typed contract. |
| `ctx.SetHeader(name, value)` | Stage a response header. Morph owns content type, framing and cookie serialization. |
| `ctx.SetCookie(cookie)` | Stage one `*http.Cookie` per call. Preserve multiple Set-Cookie headers. |
| `ctx.Status(code)` | Stage a JSON success status. Start with 200 or 201, default 200. |

**Next.js boundary.** Follow the [request semantics of route.go](https://nextjs.org/docs/app/api-reference/file-conventions/route-go#parameters). In development and self-hosted deployments the request reflects the destination after routing, rewrites and proxy processing. Headers and cookies come from the request delivered to Go. The original browser URL, React state, JavaScript cache functions and Server Action context are unavailable through this API. A server-side HTTP call has its own request and still requires explicit credential forwarding. A staged cookie reaches the direct HTTP caller only.

**Response ownership.** Apply staged changes only after the operation returns successfully and its JSON encodes. On failure discard them and use the standard error encoder. An unsupported status, reserved header or invalid cookie is a developer error. It produces a sanitized 500, and the handler logs the cause. Keep raw response writes outside this API to prevent double responses. Middleware that ends a request early remains responsible for its own response.

### A protected write

Editable `rename.go` after implementing the operation. The application supplies `Post`, `requireUser` and `updateTitle`. The SDK import path is illustrative.

```go
package route

import (
	"net/http"
	"strings"

	"github.com/morphtools/morph"
)

type RenameInput struct {
	PathParams
	Title string `json:"title"`
}

func (in RenameInput) Validate() error {
	if strings.TrimSpace(in.Title) == "" {
		return morph.Invalid("title", "Enter a title")
	}
	return nil
}

// rename changes the title of a post.
// morph:PATCH
func rename(r *http.Request, in RenameInput) (Post, error) {
	user, err := requireUser(r)
	if err != nil {
		return Post{}, err
	}
	return updateTitle(r.Context(), user.ID, in.ID, in.Title)
}
```

Use a standard request so application helpers can access headers, cookies and cancellation. The caller supplies the post ID. The trusted session supplies the actor ID. The application must enforce permission to edit this specific post in `updateTitle`. Authentication alone cannot establish that permission.

### Validation and errors visible to React

Use `api.posts.rename.inputSchema.safeParse(value)` for local checks before submitting a form. See [client validation](type-system.md#client-validation) for its result and limits.

Morph checks the wire structure first. Only after successful decoding does it call the optional `Validate() error` method once on the top-level input. Accept a value receiver. Reject a pointer-only or incorrectly typed `Validate` at generation time to avoid silently skipping it. The runtime also panics at handler construction for a pointer-only `Validate`. A `Validate` that Go promotes from one embedded struct runs. Reject an input that embeds two types with `Validate`, also at different depths, and has none of its own, because Go runs at most one of them. Reject an input where a field named `Validate` hides the method of an embedded struct at any depth. Keep this method deterministic and free of database or session access. Check resource state and permissions inside the operation.

- A missing title or a numeric title is a 400 `INVALID_INPUT`. A whitespace-only title is a 422 `VALIDATION_FAILED`. Required booleans accept `false`. A missing optional query field stays nil.
- `morph.Invalid(field, message)` uses the public wire name. The first release returns one field per validation failure. Limit it to top-level input fields. Unknown keys are developer errors. Report them in diagnostics for literal calls when possible and sanitize them at runtime.
- The response includes only the approved public message and field. Never copy rejected values, raw Go errors or stack traces to the client.

```json
{
  "error": {
    "code": "VALIDATION_FAILED",
    "field": "title",
    "message": "Enter a title"
  }
}
```

Every generated operation exposes the same guard in core, TanStack and SWR. It accepts `unknown`, verifies the local operation identity attached by the transport, the status, the error payload and the field name. No server-supplied operation identity is trusted.

```ts
const rename = useMutation(api.posts.rename.mutationOptions({
  onError(error) {
    if (api.posts.rename.isValidationError(error)) {
      // error.field is "id" | "title"
      setFieldError(error.field, error.message);
      return;
    }
    showError("Could not save this post");
  },
}));
```

Here `setFieldError` and `showError` belong to the application. The same guard works in a direct call's catch block and on an SWR mutation error. A Server Action that needs to display field errors must catch them on the server and return an explicit serializable result such as `{ ok: false, field, message }`. Do not depend on custom error objects crossing the React boundary.

### Shared middleware

Start with ordinary Go helpers for one operation. For a policy shared by all methods at one URL, reserve a single optional package function named `Middleware` in an editable sibling file. A mismatched signature fails generation. Example for a directory where both reads and writes require a session:

```go
package route

import "net/http"

func Middleware(next http.Handler) http.Handler {
	return withRequestID(withSession(next))
}
```

The application supplies the two wrappers. The outer wrapper runs first. `withSession` verifies credentials before decoding the body, returns early on failure and passes the request with its verified identity to the next handler. In this variant `requireUser` reads that identity from request context. No implicit parent-directory inheritance or global registration. A public GET and private PATCH in the same directory should keep the check in PATCH or use a wrapper that explicitly distinguishes methods.

Middleware owns any response it writes on early exit. Provide `morph.WriteError(w, err)` to use the same error encoder. For example, a missing session can return `morph.Fail(401, "UNAUTHENTICATED", "Sign in required")`. When delegating, call the next handler once and preserve its response. The application owns its cookie policy. Morph rejects cross-origin writes (see the request checks below). `morph.TrustOrigins(next, origins...)` in middleware trusts other browser origins, and `"*"` turns the check off.

### Generated HTTP entrypoint

The sibling `byId.go` declares a `// morph:GET` function named `byId` with an ID input and the same result. With shared middleware present, Morph generates the following `route.go`.

```go
// Code generated by Morph. DO NOT EDIT.
package route

import (
	"net/http"

	"github.com/morphtools/morph"
)

var morphGET = Middleware(morph.Handler(byId))
var morphPATCH = Middleware(morph.Handler(rename))

func GET(w http.ResponseWriter, r *http.Request) {
	morphGET.ServeHTTP(w, r)
}

func PATCH(w http.ResponseWriter, r *http.Request) {
	morphPATCH.ServeHTTP(w, r)
}
```

Without middleware, emit `morph.Handler(rename)` directly as the handler initializer. Build each chain once. Never capture request-specific state during initialization. Reject collisions with generated names. SDK signatures:

```go
func Handler[I, O any](fn func(*http.Request, I) (O, error), opts ...Option) http.Handler
func Handler0[O any](fn func(*http.Request) (O, error), opts ...Option) http.Handler
func ContextHandler[I, O any](fn func(*Context, I) (O, error), opts ...Option) http.Handler
func ContextHandler0[O any](fn func(*Context) (O, error), opts ...Option) http.Handler
```

The only option is `PathValues(ParamValues)`, which the generated `route.go` passes for catch-all routes.

The generator chooses the factory by first parameter type and arity. The operation has no dependency on either factory. The request order is middleware, the cross-origin check, structural decoding, optional validation, operation, then response encoding. A failure skips all later application steps. A check inside the operation therefore runs after validation. Use middleware if unauthenticated callers must never receive validation details.

Emit `// morph:METHOD` on its own line in the doc comment of a top-level function. Read the raw comment lines, trim whitespace after `//` and at the end, and match the full line against `morph:METHOD`. Accept `//morph:PATCH` and `// morph:PATCH` identically. Require exactly one directive per operation. Exclude directives from generated JSDoc. Report invalid signatures and unknown methods at their declaration. Ignore unannotated helpers. Leave existing handwritten routes such as the repository's hello endpoint unmanaged. If an annotated operation would require replacing a handwritten `route.go`, stop with a conflict. Do not mix ownership within one route directory in v0.

### Derivation rules

- Support only the App Router. Do not scan the `pages` folder, also not `pages/api`: its routes are not operations and not competitors, so the client can accept a URL that a `pages` route serves, `morph add` examples can reach one, and the MORPH105 layout checks ignore them. Next alone reports a slug-name conflict with a `pages` route. The docs advise users not to put `pages` routes under the paths of Morph routes. The `pages` folder only decides the layout, see the next rule.
- Scan `app/api` or `src/app/api` with the precedence Next uses: a root `app` or `pages` directory wins over `src/app`. Go route files under `src/app/api` in such an app are an error, because Next does not serve them. Remove route groups, the `api` prefix and dynamic segments from the TypeScript namespace. Keep all URL segments except groups. Convert static kebab-case segments to lower camel case. Append the operation filename stem. Thus `posts/[id]` plus `byId` yields `api.posts.byId`. Moving a dynamic segment need not rename callers.
- The HTTP method comes from the Go directive. GET means read. POST, PUT, PATCH and DELETE mean write. Explicitly reject other bound methods in v0. One binding per method per URL. Reject duplicate names, namespace conflicts and unsafe property names with both source locations where applicable. Next answers HEAD through GET and OPTIONS with 204 and an `Allow` header when the route does not define them. Other unbound methods get 405 from Next. A route that needs another method uses a different URL, because a generated `route.go` cannot share its directory with another route file. Reject the layouts that Next rejects. `next build` stops on two directories that resolve to the same URL pattern through route groups or slots, a route at the URL of an optional catch-all, and a page or route file with an active page extension next to a generated `route.go`. `next dev` and `next start` also stop on different parameter names for the same kind of dynamic segment at one position, and on both `[...name]` and `[[...name]]` at one position, even when `next build` passes because the URL patterns differ, as for `[id]/edit` and `[slug]/view`. Apply these rules between operations and between an operation and the routes that Morph does not manage. Read the Next config file that Next reads: the first of `next.config.js`, `next.config.mjs`, `next.config.ts` and `next.config.mts` in the app folder, else in the nearest parent folder that has one. Next does not support `.cjs` or `.cts`. Warn when the folder has other config files that Next ignores, and when the file cannot be read. Read `pageExtensions` (default `tsx`, `ts`, `jsx` and `js`), `basePath` and `trailingSlash` only when the text proves them: a literal in a plain object literal exported by `export default` or `module.exports =`, directly or through a top-level `const` used nowhere else, with no spread, computed key, getter, `__proto__`, wrapper call, exported function, `Object.assign`, `Object.defineProperty` or property assignment. The reader accepts only a small, plain subset and treats anything else as unknown, with whole-file guards in place of more parsing: no template substitution, no top-level statement other than imports, `const`, `type` and `interface` declarations, the export, `"use strict"` and empty statements (so no `if`, `return`, loop, block, function or class declaration, `let`, `var` or bare call, which can skip the export in a CommonJS file or change the object; independently of the statement split, no statement keyword such as `if`, `return`, `function`, `let`, `await` or `throw` and no `++` or `--` outside brackets, except as a property name such as `.default`, and no `return` outside a function), no `/` right after a `}` or a `!`, or right after `of`, `await` or `yield` that is not a property name (a division or a regex), no non-ASCII character outside string, template and regex literals and comments, no U+2028 or U+2029 outside string and template literals, no backslash outside literals, no `<!--` or `-->`. The export must start a top-level statement that always runs (start of file, after `;` or a top-level `}`, or after a line break that ends a complete statement, never after `if (...)`, `else`, `?`, `:`, `&&` and the like), and after the object only `;`, the end of the file or a line break before a new statement may follow, with an optional `as` or `satisfies` type that is a plain name or `import("next").NextConfig`. Next 16 still applies `exportTrailingSlash` when `trailingSlash` is not set, so read it then. A linked config file counts by the content of its target. Use the Next defaults only when the whole object is known. When `next.config.mts` is selected, Next reads it only with Node.js TypeScript support and a parent config otherwise, so use a value only when both files give it. An unknown value is never copied into generated output and never rejects calls or blocks a command. Warn, check calls only against Morph routes and handwritten `route.go` files, and report a `page.*` or `route.*` file next to an operation as a warning, not as an error. Warn about unknown page extensions only when a page or route file can take URLs of an operation.
- A catch-all must be the last URL segment.
- Next serves a URL with the first route that matches it. It tries a route with only static segments first. For the other routes, at the first segment where two route paths differ, it tries a static segment, then `[name]`, then `[...name]`, then `[[...name]]`, and static segments in the order of their text. The HTTP method does not take part: a GET to a static route with only POST gets 405 from Next. The competitors of an operation are the routes that Next tries before it and that match some of its URLs: Morph operations, page and route files with an active page extension, and handwritten `route.go` files, anywhere in the app folder. Leave out route groups and `@slot` folders, read an intercepting folder such as `(.)photo` as a literal segment, skip only `_private` folders, so dot folders such as `.well-known`, `vendor` and `node_modules` count, and read `%5F` (upper-case F only) in a folder name as `_`. A dynamic intercepting folder such as `(.)[id]` matches one URL segment that starts with its marker and has more after it. Markers are tried in the order `(..)(..)`, `(.)`, `(..)`, `(...)`. It sorts like a static segment, but a route with only static segments is tried first. When such a route comes first only by its intercepting segment, the issue path is `[]`. Next compares a static segment with the encoded URL segment, so a folder name with a space, a non-ASCII letter or `+` never matches a client URL. Metadata files such as `sitemap.ts` are not modeled. Operations in intercepting folders are rejected with MORPH104. For example, next to `docs/[...slug]`, `search` takes `["search"]` and `deep/[q]` takes `["deep", "go"]`. Next to `docs/[id]`, `search` takes `{ id: "search" }`.
- A `[name]` route at the same level as a catch-all, with the same parent, takes every one-item list. Only then the generated field is `"slug": [string, string, ...string[]]` or `"slug"?: [] | [string, string, ...string[]] | undefined`. The named type of an input model has the path fields of the Go type, required and `Array<string>` for a catch-all, so other routes do not change it. Each operation whose path fields differ from it, because of its route, gets an inline type. An operation-local input model has only one operation and has the path fields of its route. The client rejects a call whose URL matches a competitor before sending a request. The error has kind `input` and issue code `invalid_path`, at the field of the first segment where the competitor differs, with the message `Next.js sends this URL to the route /api/guides/[topic]`. The input schema has the same check.
- Use distinct ASCII identifiers for dynamic parameters. Go keywords work because the generated field starts with an upper-case letter. Reserve the members of `Object.prototype`, `prototype` and `then` for both parameters and wire names. Report a reserved name with `MORPH104` in a dynamic folder, `MORPH203` in a tag or `MORPH401` in `morph add`.
- One flat input object uses the tag names. Every exported input field has exactly one source, `path`, `query` or `json`. The fields of an untagged embedded struct belong to the same object. Require one path field per dynamic segment. For `[param]`, default to string and allow an enum, a type with `UnmarshalText`, or int, int64, uint or uint64 with the same safe-integer rule as JSON numbers. A catch-all `[...param]` requires `[]string` with at least one item. An optional catch-all `[[...param]]` is an optional `[]string`. An empty list is the same as an absent one and leaves out the segment. Encode each segment, and each catch-all item, once with `encodeURIComponent` and join items with `/`, so an encoded slash stays inside its item. With `trailingSlash`, add a final slash unless the last sent segment matches `^[^/]+\.\w+$`, such as `v1.0`: Next redirects that URL to the one without the slash. A segment such as `.env` keeps the slash. Reject empty, dot and dot-dot segments and items, and report the item index in the issue path. Next redirects (308) or normalizes `.`, `..`, `//` and `%2E%2E` before Go runs, so the Go 400 for such items is a backstop for callers that bypass Next. The Go runtime reads catch-all items with `morph.PathValues(ParamValues)`, which the generated `route.go` passes only for catch-all routes. Next generates `ParamValues` in each route package, so the scanner and the editor driver type-check against a stub, and a user declaration of `ParamValues` is an error. Query fields use URL encoding. A `[]T` query field of scalars or text types is an optional list sent as one repeated key per item, in order. A GET cannot declare a body. Only JSON fields go into the request body. Duplicate wire names across locations are an error.
- Example: `rename({ id: "p1", title: "First draft" })` sends `PATCH /api/posts/p1` with `{"title":"First draft"}`. A successful response is the plain post object. No RPC envelope or separate router.
- Follow the [Go to TypeScript contract](type-system.md) for scalars, named types, nested, embedded, generic and recursive models, maps, bytes, raw JSON, text types, enums, dates, nullability and optional fields. Integers are exact or fail at run time. Floats round to the nearest value of their Go type, and a nonzero float32 input that would round to infinity or zero fails. A 64-bit integer in a JSON number, a path or a query is a TypeScript number limited to the safe integer range. With the JSON string option it is a string. `morph:"bigint"` gives a bigint with the full range, in JSON together with the string option. `encoding/json.Number` is rejected in every location. Timestamps stay strings. Use [per-field conversions](type-system.md#per-field-conversions) for `morph:"bigint"`, `morph:"date"` and `morph:"base64"`, which keep the same HTTP format, and for `morph:"string"`. The first prototype can start with the post pair. Every unsupported shape must produce a source diagnostic.
- Check request structure in Go independently of TypeScript, including unknown fields, missing fields, wrong types, duplicate scalar query values, trailing JSON, 64-bit numbers outside the safe integer range in JSON, path and query, integer fields written with a fraction, an exponent or `-0`, float32 values that overflow or underflow to zero, text that `UnmarshalText` rejects, base64 that is not canonical, and map keys that do not fit or that repeat a Go key. A NaN or infinite float in a result cannot be encoded: send a sanitized 500 and log the cause. Limit request bytes. Reject POST, PUT, PATCH and DELETE from a browser on another origin with 403 `CROSS_ORIGIN_REQUEST` before reading the body, with `net/http.CrossOriginProtection`: it reads `Sec-Fetch-Site`, falls back to comparing `Origin` with `Host`, and lets requests without both headers through. GET operations must not change state. Require `Content-Type: application/json` (optionally `charset=utf-8`) for a non-empty body and reject others with 415 `UNSUPPORTED_MEDIA_TYPE`. Recover operation panics, log them with a stack and send 500. Check successful JSON against generated decoders before exposing typed data. Reject invalid payloads even on HTTP 200. No silent casts. Accept JSON 200 and 201 responses with the same typed result. Defer empty responses, streams and files.

### Transport errors and cache semantics

A declared application failure such as `morph.Fail(404, "POST_NOT_FOUND", "Post not found")` produces `{"error":{"code":"POST_NOT_FOUND","message":"Post not found"}}`. Unknown Go errors become a sanitized 500. Invalid requests return 400, cross-origin writes 403, oversized bodies 413. The client distinguishes HTTP, transport and decoding failures. Preserve abort semantics. A non-JSON proxy error retains its HTTP status. Expose `isMorphError(error)` for unknown exceptions and SWR errors. Application codes remain strings in v0. No promise of exhaustive checked exceptions.

Derive read keys from the same normalized request used by the transport, for example `["morph", "read", "posts.byId", "/api/posts/p1"]`. Include the base path and sorted encoded query, omit undefined values, exclude the origin, headers and credentials. Use the same key values across server and browser. Every read key of an operation starts with `readKeyPrefix()`, for example `["morph", "read", "posts.byId"]`, so the adapters can match all inputs of one operation without the internal key shape. TanStack and SWR keep separate caches. Use a separate cache per request and reset or partition browser caches on identity, tenant or locale changes. Write keys identify the operation, never its body.

## Generation and development

Next.js 16.5.2 is the reference installation. Its [Go convention](https://nextjs.org/docs/app/api-reference/file-conventions/route-go) requires Turbopack (`next build --webpack` fails, and `init` warns when a `dev` or `build` script passes `--webpack`), `experimental.goRoutes` and top-level HTTP functions in `route.go`. The current app already opts in. Next owns compilation, routing and process lifecycle. Application Go code defines the contract. Morph generates the HTTP entrypoints and TypeScript bindings.

1. Locate the Go module, also inside a `go.work` workspace, and scan active Go source files even in directories without a route.go yet. Exclude Morph-generated entrypoints from type analysis so deleted or renamed callbacks cannot block regeneration. Parse package files with Go syntax and type information, respecting file selection and local imports. Collect dependencies including shared DTOs. Do not execute user packages or depend on a running HTTP endpoint.
2. Build one internal model of operations, fields, documentation, paths and source locations. Use it for TypeScript, diagnostics and the CLI. Keep this model private until its format stabilizes.
3. Emit one native `route.go` per managed directory and ordinary static TypeScript modules under `morph/`, or `src/morph/` when routes live in `src/app/api`, with a generated header, JSDoc copied from Go, and source references. Share codecs and transport. Write each named model's runtime descriptor once and reference it from operations. Leave Go names and package identities out of the client bundle. Keep React and both optional adapters out of the core. Keep server configuration out of browser imports. Verify bundle elimination of unused operations before claiming it.
4. Commit generated files by default for immediate editor support. Generate deterministically with relative paths, stable ordering and no timestamps. Write changed files atomically, prune only owned files. Remove a generated entrypoint when its last operation disappears. Verify the generated marker and content checksum before replacement or removal. Report manual edits as conflicts. A logic-only edit should produce zero TypeScript writes. The runtime rejects a missing or incompatible descriptor format version. It tells the user to run `morph check` with the package manager of the app, match the package and tool versions and run `morph generate`.
5. On invalid input preserve the last valid output, flag it as stale in the terminal and fail checks. Recover after the next valid edit. Never publish a partial contract as valid.

### Commands

- `morph add METHOD PATH` scaffolds an operation and generates both outputs.
- `morph generate` synchronizes Go identifiers with filenames and generates bindings without Next.js. It stops before writing if installed Morph package versions differ from the Go tool (`MORPH502`). It prints written paths first, then `Removed` before each deleted path. The JSON fields are `changes` and `removed`.
- `morph init` sets up or upgrades an app and, when the app has Go routes, generates the bindings with the installed version as its last step. Manual steps do not skip generation. If changed URL settings leave an existing client stale, warn the user to regenerate. Manual steps and generation errors both give exit code 1. The JSON report lists route errors and a refused link (MORPH500) in `diagnostics`. `--dry-run` lists planned writes and deletions without changing files.
- `morph upgrade [VERSION]` installs `@morphtools/core` and the listed adapters at `latest` or `VERSION` with the package manager of the app, reads the core version that the package manager installed, aligns the adapters to it, runs `go get -tool` with that version, and then runs `go tool morph init` so the new release writes the setup and the bindings. The package manager chooses first, so a refused release (such as pnpm `minimumReleaseAge`) never leaves Go ahead of npm. A `latest` older than `go.mod` restores the packages of `go.mod`. A failed `go get` stops with the exact manual commands. A listed package missing from `node_modules` stops the command before any change. In a Go workspace whose selected Morph release differs from the new `go.mod` release, it stops before `init` and names `go.work`. `to` is empty on any error before `init`. A failed `init` keeps `to`, because `go.mod` has the new release, and its nested report carries the error. `--dry-run` lists the commands without running them or `init`. `--json` prints one report with `from`, `to`, `changes`, `warnings`, `error` and the nested `init` report.
- `morph watch` checks installed package versions like `generate` (`MORPH502`), runs an initial generation and then watches independently of Next.js.
- `morph dev` checks installed package versions (`MORPH502`) and generates first, then supervises a watcher and `next dev`. Forward arguments and signals. Close both on exit, also when the supervisor itself receives SIGKILL. Watch additions, removals, renames, imported Go types and module metadata, the paths of page and route files in the app folder outside `_private` folders, also in dot, `vendor` and `node_modules` folders, and the content of the Next config that Next reads, also through a symbolic link, also one in a parent folder and the parent config that Next reads in place of `next.config.mts` without TypeScript support. The scan and the watcher count a page or route file that is a regular file or a symbolic link to a regular file: Next 16.5.2 serves such a link in dev and production, leaves a dangling link out of `next build` while `next dev` answers its URLs with 404, and serves the routes in a linked folder only in `next build` while `next dev` stops answering. Count neither a dangling link nor a linked folder, so no call is rejected because of them. Morph never follows or writes through a symbolic link in the API folder (`app/api` or `src/app/api`) or the client folder. Every command checks the links before it uses the scan, so it never plans the removal of generated files because of a link. It refuses with MORPH500 a link to a folder whatever its name, every linked `.go` file in the API folder, a linked `.ts` file in the client folder, and a link in place of the app, API or client folder or one of their parent folders, also a link without a target (a dangling root `app` link keeps the root layout) and also when the app has no operations, and the message names the link and the fix. `init` reports it as a MORPH500 diagnostic too. It skips links to other files, such as `layout.tsx`, `README.md` or `route.ts`, which it never writes. Stop when the npm launcher dies, also when it stays a zombie: the launcher passes a pipe in `MORPH_LAUNCHER_FD`, and EOF on it stops the watcher. Ignore generated output. Coalesce bursts and discard superseded runs. Stop with exit code 1 when go.mod starts to require another Morph release or local copy, as after `morph upgrade`: the running release would write its output over the output of the new one.
- `morph check` compares a fresh in-memory result with disk without writing. Run before type checking and production build. Include planned deletions in `changes`. Return nonzero on stale output, invalid contracts or mismatched installed Morph package versions.
- `morph routes --json` returns the current inventory directly from source without starting a server. `morph check --json` provides the same diagnostics as text with stable codes, source ranges and suggested fixes.
- `morph openapi` writes an OpenAPI 3.1 document from the same model as the bindings, to `openapi` in `morph.config.json` or to `openapi.json` in the app root, and writes nothing else. With the config key, every command that writes bindings also keeps the document current, and `morph check` reports a stale one (`MORPH301`). The document records a checksum of its canonical JSON in `x-morph`. Never replace a file without a valid checksum (`MORPH303`), and never delete the document. Go comments become descriptions. Warn about each catch-all operation, which OpenAPI cannot describe. See the [design](superpowers/specs/2026-12-22-openapi-export-design.md).

The app scripts are `morph dev` and `morph check && next build`. The monorepo's existing root commands remain unchanged. No second terminal or app provider required.

Example agent workflow: locate `posts.rename`, edit the Go source, run generation, inspect the diff and typecheck. The inventory includes enough information for an agent to discover the call without reading framework code.

```json
{
  "version": 1,
  "operations": [{
    "source": "src/app/api/posts/[id]/rename.go",
    "line": 15,
    "column": 6,
    "name": "posts.rename",
    "method": "PATCH",
    "path": "/api/posts/[id]",
    "symbol": "rename",
    "package": "route",
    "input": {
      "kind": "struct",
      "name": "RenameInput",
      "identity": "example.com/app/src/app/api/posts/_morph_5b69645d.RenameInput",
      "fields": [
        { "name": "id", "source": "path", "type": { "kind": "string" } },
        { "name": "title", "source": "json", "type": { "kind": "string" } }
      ]
    },
    "output": {
      "kind": "struct",
      "name": "Post",
      "identity": "example.com/app/src/app/api/posts/_morph_5b69645d.Post",
      "fields": [
        { "name": "id", "source": "json", "type": { "kind": "string" } },
        { "name": "title", "source": "json", "type": { "kind": "string" } }
      ]
    }
  }],
  "diagnostics": []
}
```

For an operation with competing routes, both `routes --json` and the generated operation spec include `competitors`: the full URL path patterns, with the base path and the trailing slash of the config (none after a last segment that matches `^[^/]+\.\w+$`, as Next serves it), in the order in which Next tries them. They include the routes and pages that the scanner finds outside Morph in the app folder. For example, the operation for `docs/[...slug]` can include this.

```json
{
  "path": "/api/docs/[...slug]",
  "competitors": ["/api/docs/search", "/api/docs/deep/[q]", "/api/docs/[id]"]
}
```

Example diagnostic:

```text
src/app/api/posts/[id]/rename.go:6:5 MORPH102 Missing path field "id" for rename.
Embed PathParams in the input or add a field with path:"id".
```

## Alternatives to test

| Approach | Benefit | Cost or blocking question |
| --- | --- | --- |
| Generate `route.go` from annotated Go operations, standalone watcher | No handwritten HTTP bridge, works with the CLI or editor | Protect existing files and generate before Next scans |
| Scaffold native HTTP functions once | Keep entrypoints editable | Users must maintain the bridge after changes |
| Add separate contracts to arbitrary HTTP handlers | Migrate existing code gradually | The declared shape can drift from actual responses |
| Import a sentinel module through a Turbopack loader | Explore graph-driven invalidation | Lazy imports, file discovery and standalone TypeScript tooling still need solutions |
| Emit OpenAPI from the same internal model | Support other languages and external tooling | Implemented as `morph openapi`, see the [design](superpowers/specs/2026-12-22-openapi-export-design.md). It preserves Go wire semantics, and the document is generated output, not a second editable schema |

**Recommendation.** Start with the first row and a standalone watcher. The [Turbopack loader API](https://nextjs.org/docs/app/api-reference/config/next-config-js/turbopack) documents no `emitFile` support. A loader experiment can check [directory tracking](https://github.com/vercel/next.js/pull/101972) on the installed version. It must handle a new, unimported route and preserve editor support before it can replace the watcher. [TanStack Router's CLI](https://tanstack.com/router/latest/docs/framework/react/installation/with-router-cli) provides a precedent for independent generation and watching.

## First prototype and acceptance gates

0. **Prove scaffolding.** Run the first two add commands on a clean fixture. Expect two editable files, one shared parameter file, one HTTP entrypoint and two callable bindings. Verify the initial 501, then implement the functions. Repeat the commands and confirm no application edits are lost. Test dry runs, unmanaged routes, concurrent watcher updates and deleting the last operation.
1. **Prove extraction first.** Use a route group, `[id]`, a sibling helper and an imported DTO. Next uses virtual directories for paths that are invalid Go imports. Try parsing the active files as one package with a synthetic valid identity and module-aware import resolution. Compare with Next compilation. Do not rely on `go test ./...` finding every route. Next-injected helpers such as `ParamValues` are not on disk: type-check against a stub with the same signature. Stop and revise extraction before expanding the API if types diverge.
2. **Prove the wire contract.** Keep the existing unmanaged hello route working. Add the post pair. Verify encoded paths, catch-all items with an encoded slash, an empty optional catch-all, repeated query rejection, missing versus zero values, nullability, invalid JSON, sanitized failures, cancellation and authorization through real Next requests. Test an old browser binding against an incompatible response.
   - Exercise middleware with a missing session and malformed JSON together. Expect 401 before decoding. With a valid session, expect 400 for malformed input and 422 for a blank title. Verify the write never runs in these cases. Test a signed-in user without permission, then a permitted user. Run concurrent requests with different identities.
   - Run gofmt on both directive spellings and verify unchanged discovery and JSDoc. Test a no-input function, both middleware variants, an invalid validator signature, and a user-defined handler name collision. Check that plain Go helpers remain callable without Next.js.
   - Compile all four signatures. Change only the first parameter and verify identical TypeScript output. Test a rewritten path, a proxy-added header, an incoming session cookie, middleware values and cancellation. Verify 201 JSON, two distinct outbound cookies and no staged response changes after a failed operation or encoding error.
3. **Prove inference.** Pin versions in the fixture. Compile positive and negative TypeScript cases for direct calls, missing IDs, wrong titles, read/write mixups, TanStack select and cache updates, SWR data and trigger variables. Check for accidental `any`. Narrow a field error to `"id" | "title"` and reject unrelated operations and unknown fields. Verify the zero-input call and options overloads. SWR error typing needs a guard unless the fixture proves stronger inference.
4. **Prove server behavior.** Test request isolation with two users, no credentials sent by default, dynamic reads, Server Action writes and hydration with exactly one HTTP read. Verify a production build makes no calls to a local Next server. Measure the extra HTTP latency separately from handler time.
5. **Prove development behavior.** Add, rename and delete a route without restarting. Change a shared Go type and confirm a TypeScript error at the affected call. Fix a broken contract and confirm recovery. Check clean checkout, repeat generation, stale detection, process cleanup and optional dependency isolation.
6. **Prove deployment.** Start with self-hosted `next build` and `next start`. Match build and runtime OS and architecture. Preload Go dependencies, disable CGO and use a single app module. The app declares Go 1.27. Managed deployment requires a verified adapter with Go runtime support. Record the tested versions before publishing compatibility claims.

## Decisions for the next discussion

- Is the server HTTP cost acceptable for the first release? Benchmark before designing any alternative transport. A second Go service changes deployment, routing and authorization.

## Design references

The [Next.js native languages announcement](https://nextjs.org/blog/native-languages-in-nextjs) describes the experiment. The [backend guide](https://nextjs.org/docs/app/guides/backend-for-frontend) explains the server HTTP and prerender constraints.

The options design follows [tRPC's TanStack integration](https://trpc.io/docs/client/tanstack-react-query/usage). Check [TanStack inference](https://tanstack.com/query/latest/docs/framework/react/typescript) and [server rendering](https://tanstack.com/query/latest/docs/framework/react/guides/advanced-ssr) against the pinned fixture. The SWR adapter targets [mutation fetchers](https://swr.vercel.app/docs/mutation), [TypeScript inference](https://swr.vercel.app/docs/typescript) and [Next.js integration](https://swr.vercel.app/docs/with-nextjs).
