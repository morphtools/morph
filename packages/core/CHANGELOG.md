# @morphtools/core

## 0.2.0

### Minor Changes

- [#64](https://github.com/morphtools/morph/pull/64) [`6aa075a`](https://github.com/morphtools/morph/commit/6aa075af0f8201994a255bbd6bc66609326402f5) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Add `morph openapi`, which writes an OpenAPI 3.1 document of your Go routes for API references and tools in other languages. Set `openapi` in `morph.config.json`, for example to `"public/openapi.json"`, and Morph keeps the document up to date with the other generated files. `morph check` then reports an old document. Go comments above route functions, types and fields become the descriptions in the document. Morph never replaces a file at that path that it did not write or that was edited, and reports `MORPH303` instead.

### Patch Changes

- [#64](https://github.com/morphtools/morph/pull/64) [`088a5d0`](https://github.com/morphtools/morph/commit/088a5d0ac9afd2175926914daff063d5e200f0d2) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - After an error in `morph add` that stops it before it creates the Go file, the fix now says to run the same command again. Before, it said to run `morph generate`, which does not create the route.

## 0.1.16

### Patch Changes

- [#61](https://github.com/morphtools/morph/pull/61) [`90ff6ff`](https://github.com/morphtools/morph/commit/90ff6ff0be949cbab9d515e33f4695f2c6c76e67) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Routes can use more Go types. In inputs and results you can write maps such as `map[string]int` or `map[Status]int`, `[]byte` (a `Uint8Array`, or a base64 `string` with `morph:"base64"`), `json.RawMessage` (the new `JsonValue` type), generic structs such as `Page[Post]`, recursive structs such as a comment with replies, and embedded structs, whose fields go into the outer object.
  
  A type with text methods, such as `uuid.UUID` or `netip.Addr`, is a `string` in JSON, path and query fields and in map keys. A type with its own JSON methods, such as `decimal.Decimal`, is a `string` with the field tag `morph:"string"`.
  
  A route can also return a pointer such as `*Post`. The TypeScript type is then `Post | null`.

## 0.1.15

### Patch Changes

- [#56](https://github.com/morphtools/morph/pull/56) [`73bdae1`](https://github.com/morphtools/morph/commit/73bdae1a19c8a4687cedf9e3ef615b4ee6ad21b0) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - The bundled docs show the pnpm and Bun form of each `morph` command in a code block, such as `pnpm exec morph upgrade`, next to the npm one.

## 0.1.14

### Patch Changes

- [#54](https://github.com/morphtools/morph/pull/54) [`a6053f5`](https://github.com/morphtools/morph/commit/a6053f59d1ce0150a945ceced3c1c28c1e6887ae) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph dev` and `morph watch` now stop with a message when `go.mod` starts to require another Morph release, as after `morph upgrade` or `go get -tool`. Before, they kept the old release running and wrote its generated files over the files of the new release, so `morph check` failed with `MORPH301` until the next `morph generate`.

## 0.1.13

### Patch Changes

- [#51](https://github.com/morphtools/morph/pull/51) [`7ab4fda`](https://github.com/morphtools/morph/commit/7ab4fda87859f0e360bae2088fc9f128bb0c7ee6) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Add `morph upgrade [VERSION]`. It installs the latest Morph npm packages (or `VERSION`) with the package manager of the app, updates the Go tool in `go.mod` to the version that the package manager installed, and runs `morph init` with the new release, which updates `AGENTS.md`, the setup and the generated files. The package manager chooses the version first, so the npm packages and the Go tool always match.

## 0.1.12

### Patch Changes

- [#46](https://github.com/morphtools/morph/pull/46) [`b69a656`](https://github.com/morphtools/morph/commit/b69a6564041632eea7c06225c8120311bb0c770d) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Add `morph adapter` to list, enable and disable the TanStack Query and SWR adapters. `morph adapter add tanstack` installs `@morphtools/tanstack` at the version of the Go tool and `@tanstack/react-query` when the app cannot resolve it, adds the adapter to `morph.config.json` and generates its files. `morph adapter remove` undoes it. The Morph section of `AGENTS.md` tells coding agents to use it.

- [#49](https://github.com/morphtools/morph/pull/49) [`576abf8`](https://github.com/morphtools/morph/commit/576abf801abf2b0995db25acf47a2362dc46c663) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - A list is never `null` now. A Go route sends a `nil` slice as `[]`, also inside other slices and structs, so the TypeScript type of `[]T` is `Array<T>` and not `Array<T> | null`. You can return `nil` for an empty list, and the client does not need `?? []`. For all other values, the route writes the same JSON as `encoding/json`.
  
  A JSON field can use `omitzero` in place of `omitempty`. With `omitzero`, a response leaves out a `nil` slice and sends an empty slice as `[]`, so the client can still tell a missing list from an empty one. If the slice type has an `IsZero() bool` method, Go calls it instead. In an input, the two options are the same.

- [#49](https://github.com/morphtools/morph/pull/49) [`bb9ddf8`](https://github.com/morphtools/morph/commit/bb9ddf8073ab0e216365deb8b1ba474f9552a41a) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `GET` operations have new methods to refresh the cache of every input of a route after a write, without the internal shape of the read key.
  
  - `@morphtools/tanstack`: `queryFilter()` gives a query filter for `invalidateQueries`, `refetchQueries`, `removeQueries`, `setQueriesData` and the other filter methods, for example `client.invalidateQueries(api.posts.list.queryFilter())`.
  - `@morphtools/swr`: `swrFilter()` gives a key filter for the `mutate` function of `useSWRConfig`, for example `mutate(api.posts.list.swrFilter())`.
  - `@morphtools/core`: `readKeyPrefix()` gives the first three items of every read key of the operation, for example `["morph", "read", "posts.list"]`.

- [#48](https://github.com/morphtools/morph/pull/48) [`8ee40aa`](https://github.com/morphtools/morph/commit/8ee40aa6dae320779aa7cf9adaa53c97766de8ef) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - The Morph section that `init` writes to `AGENTS.md` is about a third shorter, so coding agents load less text in every session. It keeps the commands and the rules that prevent silent or build-time failures. The details about catch-all folders, route order, large integers, other origins and Standard Schema moved to the docs pages that the section lists, and the page index now names these topics.

## 0.1.11

### Patch Changes

- [#43](https://github.com/morphtools/morph/pull/43) [`755676a`](https://github.com/morphtools/morph/commit/755676a46dcb7427d425b9607e534d8b6e40fe99) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `npx @morphtools/core init --json` now prints the output of `go install` only when it fails. Without `--json`, the output still shows while `go install` runs. Before, the first run on a machine printed `go: downloading github.com/morphtools/morph` on standard error, so a tool that read both streams of `init --json` got text before the JSON object.
  
  When `add` refuses a route that conflicts with an existing route, its diagnostic now points to the function of the existing route, not to line 1 of its file.
  
  `morph check` now fails with `MORPH500` when `basePath` or `trailingSlash` in `next.config` and in `morph.config.json` are surely different. Before, it only warned, so `morph check && next build` shipped a client whose calls all failed. `add`, `generate`, `dev` and `watch` still only warn.
  
  A `MORPH105` conflict between two TypeScript names of the client now says that it is about the client name or namespace, such as `The client namespace posts.details of posts.details.details conflicts with details at ...`, because the URLs of the two routes can differ. The `MORPH401` texts of `add` are clearer too: a conflict with the same method and URL names the existing operation, and a name conflict names the client name of the new route.
  
  With a `basePath`, the messages of `add`, `generate`, `check` and `dev` show route URLs with the base path, as Next.js serves them. `morph add --help` explains `METHOD`, `PATH`, the options and the field types. A decode error for a large integer names the JSON field in its Go tag hint, such as `json:"count,string"`.
  
  The Morph section that `init` writes to AGENTS.md now uses the package manager of the lockfile, such as `pnpm exec morph routes --json` in a pnpm app. Before, it always used `npx`.
  
  Docs:
  
  - After you delete the last Go file of a folder, the terminal can show other errors than `PageNotFoundError`, and the warning `Could not map nextjs.org/go` of Next.js.
  - After you delete a route file or change the signature of a route function, the other routes in the folder can answer 500 for a short time. After a rename, Next.js can rarely print a Turbopack `FATAL` error and keep running.
  - While a route has a Go compile error, Next.js can show its error page for a page in dev too.
  - In production, route folders share in-memory data only through one variable in a package that they all import, such as a package in `internal/`. The Morph section of AGENTS.md says this too.
  - The `%ZZ` status 500 in production also happens with Next.js 16.5.3.
  - Installation shows the init command for scripts and coding agents, with `-y` and `--json`.
  - The install commands of `@morphtools/swr` and `@morphtools/tanstack` use `--save-exact`, and the pnpm, Yarn and Bun variants of the docs use the exact flag of each package manager.
  - After you delete the client folder in dev, Next.js can print `Module not found: Can't resolve '@/morph'` until Morph writes it again.
  - In dev, a new or renamed `Middleware` takes effect one or two seconds after the save. Production is not affected.
  - A header such as `Location` needs the base path, because Morph does not add it. A route file should not have the name of its folder.
  - A test that imports the client needs a runner such as Vitest, which reads TypeScript and the `@/` alias.
  - llms.txt says that `init` adds `@AGENTS.md` to CLAUDE.md, and that VS Code users run "Go: Restart Language Server" once.
  - A rename also renames the result type whose name comes from the old function name, such as `ByIdResult`.
  - `add` accepts a lower-case method, and `npx --no morph --help` prints the help of npm: use `npx --no morph help`.

## 0.1.10

### Patch Changes

- [#39](https://github.com/morphtools/morph/pull/39) [`94ee15a`](https://github.com/morphtools/morph/commit/94ee15a7a620fd7a9a448aba3446adf3049c8df7) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `init` now prints the output of the Go commands only when they fail, as it already does for the package manager. Before, lines such as `go: creating new go.mod` went to standard error, so a tool that read standard output and standard error together got text before the JSON object of `init --json`.
  
  `init` also sets the `go` line of a new `go.mod` to `go 1.27`, the release that Morph needs. Before, `go mod init` wrote the patch release of the local Go, such as `go 1.27.5`, and a teammate with an older patch release needed another Go toolchain.
  
  In `next.config`, `init` now adds `experimental: { goRoutes: true }` after a comment at the top of the object, such as the `/* config options here */` of `create-next-app`, not before it.
  
  Docs:
  
  - Behavior to know and the `dev` command say that a route file that you create yourself can answer 404 for one or two seconds in `next dev`, not about a second.
  - They also say that after you delete the last Go file of a folder, the first request can answer with status 500 and `PageNotFoundError`, and that a Go compile error also stops the other routes in the same folder, because they are one Go package.
  - Installation explains the quiet Go output and the `go 1.27` line.

## 0.1.9

### Patch Changes

- [#37](https://github.com/morphtools/morph/pull/37) [`dca02de`](https://github.com/morphtools/morph/commit/dca02dec623e3f68b3e4d291735f9b4998d9b379) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `init` saves the exact version of each Morph package in `package.json`, such as `"@morphtools/core": "0.1.8"`, not `^0.1.8`. Before, an install without the lockfile or an update of the dependencies could install a newer npm package than the Go tool in `go.mod`, and the commands stopped with MORPH502. `init` now also prints the output of the package manager only when it fails. On success, its warnings were about the other dependencies of the app, such as the ESLint peer ranges of a new `create-next-app` project, and looked like a Morph error.
  
  Docs and the AGENTS.md section:
  
  - The AGENTS.md section says to put a Server Component that calls a route inside `<Suspense>`, because with Cache Components `next build` fails without it. Calling routes explains this under the Server Component example.
  - llms.txt says that the setup is complete after `morph check`, and that the agent adds routes only when the user asks.
  - Behavior to know and the `dev` command say that a route file that you create yourself can answer 404 for about a second in `next dev`, and that a route with a Go compile error answers with the HTML error page of Next.js and status 500. All error responses says how the client reports it.
  - The CLI page says which paths its commands print in an app without a `src` folder.

## 0.1.8

### Patch Changes

- [#32](https://github.com/morphtools/morph/pull/32) [`0270ab2`](https://github.com/morphtools/morph/commit/0270ab25f74d437ea0c6943d2456cf401f4789c5) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph dev` and `morph watch` use less CPU while nothing changes. The watcher now reads and hashes a source file again only when its size, modification time, mode or inode changed, or when the file changed in the last 2 seconds. Before, it read and hashed every Go file on each check, every 300 ms. In a test with 2,000 Go files, one idle check took about 7 ms instead of about 40 ms. A tool that writes a file in place and then sets its old modification time back, with the same size, is not seen, as in the build cache of the go command.

## 0.1.7

### Patch Changes

- [#29](https://github.com/morphtools/morph/pull/29) [`d5f323f`](https://github.com/morphtools/morph/commit/d5f323f8c803ede85533d6d5151a75b5c6451f7d) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Fixes for the client, `morph add` and agent files from the tests of 0.1.6.
  
  - A stale client now suggests `morph generate` when a response value is outside the range of an `int8` to `int32`, `uint8` to `uint32`, `float32` or `float64` field, or of a 64-bit integer with `,string`. Go cannot send such a value, so the Go type changed, as from `int32` to `int64`. A negative value in a `uint64` field, as after a change from `uint64` to `int64`, also gets the hint. Only an integer outside the safe range, beyond 2^53-1, in a 64-bit field without `,string` still says that the value is outside the range of its type.
  - `morph add` for a route at the URL of an existing optional catch-all, as `morph add GET /guides` next to `/api/guides/[[...slug]]`, now names the new route `GET /api/guides` as the route at that URL.
  - A repeat of `morph add` with other flags, for example without the original `--body` fields, now says that the operation exists with other input fields, types or `--context`, and asks to repeat the matching flags or to edit the file. Before, it reported a conflict of the route with itself.
  - In `CLAUDE.md`, a line with less indent right after an open code fence or HTML block in a list item now counts as part of the item, as Claude Code reads it, so an `@AGENTS.md` import on that line does not count and `init` appends its own import. Before, `init` reported no changes, and Claude Code did not load the rules. A blank line in the item, a new block such as a heading or a list item, or a line after the opening fence still ends the item.
  - A `CLAUDE.md` link to a file in another folder is also accepted when that file imports the `AGENTS.md` of the app by its absolute path, which Claude Code reads.

- [#29](https://github.com/morphtools/morph/pull/29) [`56756ec`](https://github.com/morphtools/morph/commit/56756ec0d4d537fe4c6902bf404c8140a21f01bc) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Docs: the adapter pages say that pnpm `minimumReleaseAge` can install an older release, not only the placeholder `0.0.0`, and that `check`, `generate`, `dev` and `watch` then stop with MORPH502 until `init` matches the versions. The upgrade steps, the AI agents page and the AGENTS.md section say to run `next typegen` before `tsc` when there is no `.next` folder. The upgrade section names TS2345 for a generated client that is older than the installed core package. The quick start, Writing routes and Limits say that Go variables are not shared between route folders in `next dev`, and to use a file, SQLite or an external store for shared data.

- [#29](https://github.com/morphtools/morph/pull/29) [`02b5b9c`](https://github.com/morphtools/morph/commit/02b5b9c6a26e21dca05830f64b4a1bd47cb4e89a) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Launcher and message fixes from the tests of 0.1.6.
  
  - Outside an app, the `morph` command now suggests `npx @morphtools/core@latest init`, or `pnpm dlx`, `yarn dlx` or `bunx` with the same package for the package manager that runs it. Before, it suggested `npx morph init`, which can download an unrelated npm package named `morph` when `@morphtools/core` is not installed.
  - When `go.mod` declares the Morph tool but a `go.work` file in a parent folder does not list the app module, every command now names the `go.work` file and suggests `go work use .` or `GOWORK=off`. Before, it said that the tool is not declared and suggested `init`, which then said that Morph is already set up.
  - When `@morphtools/core` is newer than the Morph release in `go.mod`, `add`, `generate`, `routes`, `check`, `watch` and `dev` now stop with `MORPH502` before they start the Go tool, with the same message and fix as the Go CLI. Before, an older Go tool could start `next dev` without a version check.
  - The `MORPH500` fix for a symbolic link without a target now says to remove the link or replace it with a regular file or folder. Before, it said to copy the target of the link.

- [#29](https://github.com/morphtools/morph/pull/29) [`c3dddb4`](https://github.com/morphtools/morph/commit/c3dddb4fc51d5ee93731d36798af986ba4878502) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Optional lists in request bodies and query strings.
  
  - `[]T` with `omitempty` is now an optional JSON field, such as `` Tags []string `json:"tags,omitempty"` ``. TypeScript gets `tags?: Array<string> | undefined` in an input and `tags?: Array<string>` in an output. A missing key gives a `nil` slice, `[]` gives an empty slice that is not `nil`, and `null` is an error. So a `PATCH` route can tell "do not change" from "remove all the items". Before, `omitempty` on a slice gave MORPH201 and a plain `[]T` was required.
  - A `[]T` query field of scalars, such as `` Tags []string `query:"tag"` ``, is now an optional list. The client sends one `tag=` key for each item, in order, and Go reads all of them. A missing key or an empty list gives `nil`. Before, a slice in a query gave MORPH201.
  - The MORPH201 fixes for `*[]T` and for `omitempty` on a value now name the slice form. A query list of times, structs, pointers or other lists gives MORPH201 with the supported item types.

- [#29](https://github.com/morphtools/morph/pull/29) [`181b2e9`](https://github.com/morphtools/morph/commit/181b2e943bef2c01ec277084aad39129c63cfbd5) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Fixes for `morph init`, the editor setup and the next.config reader from the tests of 0.1.6.
  
  - In a monorepo with a second Morph app, `init` now does every step, exits with code 0 and warns about the editor when the editor folder already has the driver of another app. The warning names that app and says what to do: run `init --workspace .` in the new app and open its folder as its own workspace folder. Before, `init` stopped with `existing .../.vscode/morph-packages differs` and skipped the ESLint ignore, `AGENTS.md` and `CLAUDE.md`. `--dry-run` gives the same warning. A driver that an older release wrote for the same app is now replaced.
  - `init` now checks for refused symbolic links before it changes any file. Before, in a `src` app with a root `app` link without a target, it wrote the ESLint ignore and the `AGENTS.md` section of the root layout before it stopped with MORPH500, and the wrong `morph/**` ignore stayed.
  - A `goRoutes` key in the type of a parameter, as in `export default (c: { goRoutes: boolean }) => ({})`, and in a destructured parameter after the first one no longer counts as a property, so `init` gives the step by hand. Before, it only warned, and `next build` failed. A label on the line after a ternary without a semicolon no longer counts either.
  - The step by hand for `goRoutes` now names the first thing in next.config that Morph cannot read or follow, with its line, such as `the slash after ! on line 3 can be a division or start a regular expression` or `the plugin call on line 5 has more than one argument`. Before, it gave no reason for a file that Morph cannot read, and a long list of possible reasons for the others. The warning for a file that names `goRoutes` gives the reason too, and the text of the readable settings now names the rule for a `/` after `}`, `!`, `of`, `await` or `yield`.
  - When `init` changes nothing and warns that it cannot tell whether next.config sets `experimental: { goRoutes: true }`, as for `{ experimental: { goRoutes: true }, ...shared }`, it no longer prints `Morph is already set up`. It says that it cannot tell whether Next.js receives the setting.
  - When `init` or `generate` removes the generated files of the last route in a folder, it now also removes the parent folders that become empty, such as `app/api/hello` for `app/api/hello/[id]`, up to the API folder. Before, the empty parent stayed.

## 0.1.6

### Patch Changes

- [#27](https://github.com/morphtools/morph/pull/27) [`49e132e`](https://github.com/morphtools/morph/commit/49e132e28d3467476bc2e0ad01ba8897cb752903) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Docs: Morph supports only the App Router and does not see routes in `pages`. An unowned or modified generated file is moved aside, not deleted. Symbolic links in the route folder give MORPH500. The guides fix the unreachable route example and the competitor order, and describe regular expressions and line separators in the next.config subset. New notes cover catch-all tuples for run-time lists, routes next to a catch-all for user data, `server-only` outside Next.js, a linked next.config in `next dev`, the type check after an upgrade and the pnpm placeholder for adapters. The AGENTS.md section advises keeping other routes away from a catch-all for user data.

- [#27](https://github.com/morphtools/morph/pull/27) [`69772db`](https://github.com/morphtools/morph/commit/69772dbd8e6dc4e12c3122c9b05ef5e9dc193817) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Fixes for `morph init`, `morph dev` and agent files from the tests of 0.1.5.
  
  next.config:
  
  - `init` now reads `experimental.goRoutes` only in the object that the config file exports, and adds it only there. Before, another object in the file, such as `const sample = { experimental: { goRoutes: true } }`, counted as enabled, and `init` could add the setting to an object that Next.js never reads.
  - A spread after the setting, a condition around `module.exports` or a second export now gives the step by hand. Before, `export default { ...shared }` got a setting that the spread overrode, and `if (x) module.exports = ...; else ...` got it in one branch only.
  - A config passed to a plugin as a const now gets the setting when the const is the only argument of the plugin call, as in `withX(config)`, `withA(withB(config))` or `withX(options)(config)`, and not only for `nextConfig`. Any other call gives the step by hand, which now says why and what to write: a config written inside the plugin call, as in `withBundleAnalyzer({ ... })`, more than one argument, as in `withSentryConfig(config, options)` or `Object.assign({}, base, { ... })`, or a const passed to a plugin factory, as in `withPlugin(options)({ ... })`. Before, `init` could add the setting to the plugin options.
  - An exported function, a template literal with a substitution or a call of `eval` anywhere in the file now gives the step by hand. Before, `init` could add the setting to a const that the function does not return, or that a substitution such as `${delete config.experimental}` changes.
  - `goRoutes` in a string, a template literal, a regular expression or a comment no longer hides the step by hand. Only `goRoutes` as a property key or a property access in code, as in `goRoutes: true`, `{ goRoutes }` or `config.experimental.goRoutes`, turns the step into a warning, and not in a file with a division, which Morph does not tell from a regular expression for sure.
  - Next to the export, a config can now have only imports and `const`, `type` and `interface` declarations as top-level statements. Any other statement, such as `if`, a `function` declaration, `let` or a call, gives the step by hand and makes the settings unknown. Before, `init` changed the export of a CommonJS config that a `return` inside `if` can skip. A statement keyword such as `if`, `return` or `function` and `++` or `--` outside brackets, and a `return` outside a function, count wherever they are, so a line break after a property such as `require("x").default` cannot hide them.
  - `goRoutes` in a regular expression or an array no longer hides the step by hand, also after an import without a semicolon, `if (...)`, `break` or a function declaration. A `/` right after a `}` makes the file unreadable, because Morph does not tell a division from a regular expression there.
  - A trailing comma after the only argument of a plugin call, as in `withPlugin(nextConfig,)`, no longer gives the step by hand.
  - `init` warns when the app folder, or the folder of the config file that Next.js reads, has `next.config.cjs` or `next.config.cts`, which Next.js does not read.
  - With `next.config.mts` and a config file in a parent folder, `init` now also asks to add `goRoutes` to the parent file by hand when that file does not set it. Next.js reads the parent file when Node.js runs without TypeScript support, as on Node.js 20. Before, `init` changed only `next.config.mts` and reported success, and `next build` failed.
  - A `/` right after `of`, `await` or `yield` that is not a property name now makes the file unreadable, as after a `}`. These words can be the names of variables, so the `/` can be a division, and Morph read it as the start of a regular expression that could hide an early `return`.
  - A name in the braces of an import or an export, as in `import { goRoutes } from "./flags.mjs"`, a block label, braces that can be a block and a TypeScript type no longer count as a `goRoutes` property, so they no longer turn the step by hand into a warning.
  - `import type` with the braces on the next line is now read like the other multi-line imports.
  - When `next.config.mts` and a parent config set different `basePath` values, `init`, `generate` and `check` now give one warning, which names the real reason: Next.js reads `next.config.mts` only when Node.js supports TypeScript. When Morph cannot read the value in the parent config, the warning says so and does not say that the files differ.
  
  CLI:
  
  - `init` now generates the bindings also when it leaves a step by hand, so `morph check` passes.
  - `init` removes the generated files of the last deleted route, as `morph generate` does. Before, it said "already set up" and `morph check` failed with MORPH301.
  - `morph dev` and `morph watch` now create a generated file again when it is removed while a run writes the generated files. Before, the watcher could take in the removal as its own output and not create the file again until a source changed.
  - `morph dev` and `morph watch` now stop with MORPH502 at start when the npm package and the Go tool have different versions, as `morph generate` does.
  
  Agent files:
  
  - A `CLAUDE.md` link to a file outside the app is accepted only when that file has the Morph section or imports the `AGENTS.md` of the app by its relative path. Claude Code reads a bare `@AGENTS.md` there from the other folder.
  - A code fence or raw HTML block on a later line of a list item now belongs to the item, also in a list in a quote, and a fence in a quote or list item ends with it. A tab in the indent counts as four columns. Before, these cases could hide the import or give a false "unclosed" step.
  - An HTML block such as `<div>` or `</pre>` now holds its lines until a blank line or the end of its quote or list item, also lines such as `> quote` or `- item`. Before, an import in such a line counted.
  - The step for a `CLAUDE.md` link to a file in a subfolder of the app no longer says that the file is outside the app.
  - `init --dry-run` now accepts a link to `agents.md` on a volume that ignores letter case, as the real run does.
  - A `/` right after a `!`, as in the TypeScript `n! / 2`, makes the file unreadable. `goRoutes` in a type with generics or optional properties, or in a destructured parameter, does not count as a key, and an object after `??=`, `||=` or `&&=` counts again.

- [#27](https://github.com/morphtools/morph/pull/27) [`2236207`](https://github.com/morphtools/morph/commit/22362079c6fe94b651ade5bb6726766cf965b283) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Clearer messages and two `morph add` fixes.
  
  - A symbolic link in `app/api` to a file that Morph never writes, such as `layout.tsx` or `README.md`, no longer stops `generate` and `check`. A link to a folder, whatever its name, every linked `.go` file in `app/api`, a linked `.ts` file in the client folder and a linked `app`, route or client folder, also a link without a target, still stop every command, including `init`, now with `MORPH500`, the path, the reason and a fix, and before Morph removes any generated file. A root `app` link without a target no longer makes `add` switch to `src/app`. In an app with a root `app` folder, a link in place of `src` or `src/app` stops every command also when `src/app/api` does not exist behind it.
  - `morph add` gives a path parameter of a new route the integer type that an existing operation uses for the same folder, such as `int64` for `[id]`, so the client has one type for one URL. A repeat of the command for an existing operation keeps the types of that operation, also after another operation changes to another integer type or to `morph:"bigint"`. The example call uses an integer that reaches the new route. `add` also warns when a new static route takes a name that a catch-all route in the API folder gets now.
  - The client suggests `morph generate` for a `decode` error only when the generated client can be stale, also for a fraction or malformed decimal text in an integer field, and no longer writes `npx --no`. The float32 issue gives its range, and the hint for a large 64-bit integer now fits path and query fields, slice items and bare results.
  - With `--json`, a launcher error has the `source`, `line` and `column` fields of a Go diagnostic.
  - More specific fixes for `query:"x,string"`, reserved operation filenames and the folders under a catch-all. A renamed catch-all folder gives its `PathParams` hint once. The text output of `check` no longer starts with an unlabeled file line.

## 0.1.5

### Patch Changes

- [#25](https://github.com/morphtools/morph/pull/25) [`fb0ae9b`](https://github.com/morphtools/morph/commit/fb0ae9b1903d611c4f74a89228c88781b50a2950) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Fixes from the tests of 0.1.4.
  
  Routes that Next.js prefers:
  
  - Each operation now knows the routes that Next.js tries before it: Morph operations, `route.ts`, `page.tsx` and handwritten `route.go` files, also in route groups and `@slot` folders. The client rejects a call when Next.js sends its URL to one of them, with an `invalid_path` issue such as "Next.js sends this URL to the route /api/guides/[topic]".
  - A catch-all next to a `[name]` route in the same folder now has the type `[string, string, ...string[]]`, because Next.js sends a URL with one item to `[name]`. An optional catch-all also accepts an empty list.
  - Routes in dot folders such as `.well-known`, in `vendor` and in `node_modules` also count. Only `_` folders are private.
  - Morph reads `pageExtensions` from the exported `next.config` object when the file states it plainly. A file such as `page.mdx` counts only when its extension is active. Morph reads `next.config` only in a plain subset of JavaScript: an exported object literal with no spread, plugin call, condition, template substitution or later change, and ASCII code outside strings and comments. For any other file, Morph does not reject calls because of JS or TS page and route files, and it warns when such a file could take URLs of an operation. Handwritten `route.go` files still count. `exportTrailingSlash` counts when `trailingSlash` is not set.
  - A linked `page.*` or `route.*` file counts only when its target is a regular file. Morph does not follow linked folders.
  - Morph finds the Next.js config file in the same order as Next.js: `next.config.js`, `.mjs`, `.ts`, then `.mts`, also in parent folders. It warns about config files that Next.js ignores, and about a choice that depends on the TypeScript support of Node.js.
  - MORPH105 also reports a Morph route that has the URL shape of a route that Morph does not manage, and `morph add` refuses such a path.
  - Intercepting folders such as `(.)[id]` match as Next.js matches them.
  - With `trailingSlash: true`, the client leaves out the final slash after a last segment that looks like a file name, such as `v1.0`, as Next.js does.
  - `morph watch` and `morph dev` now run again when a `page.*` or `route.*` file is added, moved or deleted, and when `next.config.*` changes.
  - `morph add` prints an example call that reaches the new route, and refuses a route that no URL reaches (MORPH401).
  - The names of the members of `Object.prototype`, `prototype` and `then` are reserved for path parameters and wire names (MORPH104, MORPH203, MORPH401).
  
  Numbers:
  
  - `int`, `int64`, `uint` and `uint64` path and query fields are now TypeScript numbers with the safe-integer rule, as in JSON. Use `morph:"bigint"` for the full 64-bit range, or a Go `string`.
  - `json.Number` in a path or query field is a scan error. A `float32` value that underflows to zero is rejected. Issue messages give the allowed range.
  - The generated client has a contract version. A generated client with a different contract version fails with a clear error when it loads.
  
  CLI:
  
  - `morph init` generates the client for the existing routes, and exits 1 when a route has a generation error. A manual step for agent files no longer stops the generation.
  - `morph init` copies `basePath` and `trailingSlash` from `next.config` only when it can prove the values, and warns in other cases. When the config is fully known and sets no `basePath`, but `morph.config.json` sets one, `init` asks you to remove it and exits 1.
  - `morph init` adds `goRoutes: true` only in real code of `next.config`, never in a string or a comment. When it cannot read a file that names `goRoutes`, it warns and does not change it. When it cannot read a file without `goRoutes`, it asks you to add the setting by hand.
  - Links to JS and TS page and route files that Morph does not manage no longer stop `generate` with MORPH500. A linked `route.go` still gives MORPH500.
  - `morph generate` reports a version difference between `@morphtools/core` and the Go tool (MORPH502) before it writes files, and lists removed files.
  - `kill -9` of the package manager or of the launcher, also when it stays as a zombie, now stops `next dev` and `morph watch`. The launcher gives the CLI a pipe in `MORPH_LAUNCHER_FD` for this, so use the same Morph version in `package.json` and `go.mod`. To find a package manager above a shell, the launcher needs `ps`.
  - Ctrl-C on `morph watch` and `morph dev` now always exits cleanly. Before, a late copy of the signal could end the command with exit 1.
  - Every command warns about an operation that no URL reaches, because a route that Next.js prefers takes all its URLs.
  - The editor driver works when its cache folder is read-only.
  - Clearer messages for MORPH002, MORPH104, MORPH105, MORPH203, MORPH401 and MORPH502.
  - Morph no longer has migration support for apps from 0.1.0 and 0.1.1: no `morph.json` rename (MORPH501 is gone), no move of the client out of `src/morph`, and no warning about the copied 0.1.0 agent section.
  - Agent file fixes for `CLAUDE.md` links and raw HTML in lists and quotes.

## 0.1.4

### Patch Changes

- [#23](https://github.com/morphtools/morph/pull/23) [`dce8c7a`](https://github.com/morphtools/morph/commit/dce8c7a25c923f18deb01bec0cd66a24b9edd922) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Morph now supports catch-all `[...slug]` and optional catch-all `[[...slug]]` route folders. The `PathParams` field is a `[]string`. In TypeScript, `[...slug]` gives `slug: Array<string>` with at least one item, and `[[...slug]]` gives `slug?: Array<string>`. An empty list is the same as no segments. The client encodes each item and joins the items with `/`, so a `/` in an item stays in that item. The generated `route.go` passes the `ParamValues` helper of Next.js to the new `morph.PathValues` option. `morph add` accepts both forms, and `GET` gets the default name `bySlug`. `go test` does not work in a catch-all route folder, because only Next.js gives `ParamValues`. Keep the logic of the route in `internal/`.
  
  New diagnostics: a catch-all that is not the last segment (MORPH104), a path field that does not match its segment (MORPH102), a catch-all field that is not `[]string` (MORPH201), a declaration of `ParamValues` (MORPH103), and the folder layouts that Next.js rejects (MORPH105).

- [#23](https://github.com/morphtools/morph/pull/23) [`dce8c7a`](https://github.com/morphtools/morph/commit/dce8c7a25c923f18deb01bec0cd66a24b9edd922) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Morph now supports `int`, `uint`, `float32`, 64-bit integers without the JSON `string` option, and slices and arrays of 64-bit integers. The rule is "exact, or a run-time error":
  
  - `int` and `uint` are the same as `int64` and `uint64`.
  - A 64-bit integer without `,string` is a TypeScript `number`. The client and the Go route accept only safe integers, from -(2^53 - 1) to 2^53 - 1. A larger value is a decode error on the client and status 400 on the Go route, never a wrong number.
  - With `,string`, a 64-bit integer is still a `string`, or a `bigint` with `morph:"bigint"`. Use `,string` for IDs that can grow past 2^53, such as database IDs.
  - `float32` is a `number` that must fit in a float32.
  
  `json.Number` and `uintptr` are still not supported. Run `npx morph generate` after you upgrade: the runtime reads an `int64` field without the new `text` flag as a JSON number.

## 0.1.3

### Patch Changes

- [#21](https://github.com/morphtools/morph/pull/21) [`3024dd1`](https://github.com/morphtools/morph/commit/3024dd10b07a1fd59bce16f61cf603c6200b106e) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Preserve whitespace and UTF-8 byte order marks in agent files. Detect active Claude Code imports outside HTML blocks, comments and code, including fenced examples in lists and blockquotes, skip unsafe links and report broken markers with line numbers. Import a complete Morph section even when `AGENTS.md` is read-only or has a hard link. Warn about instructions copied from Morph 0.1.0.

- [#21](https://github.com/morphtools/morph/pull/21) [`b27d546`](https://github.com/morphtools/morph/commit/b27d546f12907d7185f2f7faba09ebfb26ee9bac) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - - The bundled docs and the `.md` pages of the docs site use the same Markdown, and a package install block lists the pnpm, Yarn and Bun commands too.
  - The installation example lists the files in the order that `init` reports them. The docs explain config migration, the manual `go mod tidy` hint, Claude imports, URL warnings and failed installs.
  - The upgrade guide is its own section of Installation, with dependency installation, local commands, regeneration for every upgrade that needs it, and recovery steps for `MORPH502`. It explains when a local Go replacement disables version checks.
  - The docs fix the `morph dev` output, the stream of warnings, `morph version` with `npx --no`, the `packages` command, enum checks, slice results, `APP_ORIGIN` ports, hidden base paths, the `MORPH312` fix and the root layout paths of the examples.

- [#21](https://github.com/morphtools/morph/pull/21) [`f1ccb23`](https://github.com/morphtools/morph/commit/f1ccb231062a77231c1511174edb2acd0dbb9747) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - - `morph init` aligns the installed Morph packages with the Go tool and keeps development dependencies in `devDependencies`. It skips listed packages whose installed version it cannot read, as with Yarn Plug'n'Play. `morph check` reports version differences with `MORPH502` and suggests how to update the Go tool when a package is newer.
  - `morph init` validates `morph.json` before renaming it and preserves its content. It lists successful commands and the files that changed, including files left by a failed install. It omits the `go mod tidy` suggestion. Only `init` warns when a plugin or shared config might set a hidden base path. It recognizes function and async arrow configs.
  - `add` and `generate` show the same `basePath` and `trailingSlash` warnings as `check`. The watcher prints each warning once.
  - `morph add` shows the HTTP method and configured URL and distinguishes unsupported catch-all segments from conflicting parameter names.
  - The CLI keeps related Go errors together, gives the correct migration instructions for `MORPH501` and shows readable markers in JSON reports.

- [#21](https://github.com/morphtools/morph/pull/21) [`91285a2`](https://github.com/morphtools/morph/commit/91285a2774a4b724aff375bdc278a919b56f5408) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph dev` now stops `next dev` and the Go processes of your routes after a `SIGKILL` of npm, of a shell between npm and the `morph` launcher, of the launcher or of `go tool morph`, not only of the Morph process. For `dev` and `watch`, the launcher stops the CLI when its parent dies, or a process above it while only shells are between them, as in a `package.json` script `morph dev && echo done`. It passes its PID to the CLI in `MORPH_LAUNCHER_PID`, so the CLI stops when the launcher or its own parent dies, also when the launcher dies before `go tool morph` starts the CLI. The CLI removes the variable, so `next dev` and the processes that it starts do not get it. `morph watch` stops the same way. Other commands, such as `check` and `init`, finish when the parent of the launcher dies.
  
  `morph watch` now stops with exit code 1 when its first run fails, for example with `MORPH501`, as `morph dev` does and the docs say. Both commands end with a sentence that says why they stopped, instead of `generation failed before next dev`.
  
  The watcher prints an unchanged set of errors once, not again after each save that keeps them, and still prints `Errors fixed. Bindings are up to date.` when they go away. It no longer prints an error when a folder or file disappears while it reads it.
  
  `morph dev` finds an executable `next` in `node_modules/.bin` of the app or of a parent folder, so `go tool morph dev` and `./node_modules/.bin/morph dev` work without `next` on `PATH`.
  
  With `--json`, the launcher now prints the JSON report with the error also when the app does not declare the Morph Go tool.

## 0.1.2

### Patch Changes

- [#18](https://github.com/morphtools/morph/pull/18) [`f363781`](https://github.com/morphtools/morph/commit/f36378161b7922dfe68cfd6ae74cf4d37c5d5ed4) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph check` now also warns when `morph.config.json` sets `basePath` but `next.config` does not, and when `basePath` in `next.config` is not a plain string, which Morph cannot compare. `morph init` reports the second case as a warning on every run, in the new `warnings` field of its JSON report, instead of a step in `manual` on the first run only. When `morph.config.json` sets `basePath` and Morph finds no `basePath` in `next.config`, `init` and `check` show a warning on every run. `next.config` can get `basePath` from a shared config that it spreads or from a plugin, where Morph cannot see it, so `init` does not fail for this setup. The launcher now adds `"warnings": []` to the JSON report of `init` when it cannot start the Go CLI, as the Go report does. When `init` sets `basePath` or `trailingSlash` in `morph.config.json` and the app already has a generated client, it adds a warning that asks to run `npx morph generate`, because `morph check` fails with MORPH301 until then.

- [#18](https://github.com/morphtools/morph/pull/18) [`e451ac2`](https://github.com/morphtools/morph/commit/e451ac2208e6aebc60816c5f7bbdc94a4db2953e) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Rename the Morph config file from `morph.json` to `morph.config.json`. In an app without a `src` folder, the generated client folder `morph` sits next to the config file, and Next.js resolved `import { api } from "@/morph"` to `morph.json` instead of the client, so `api` was undefined at runtime. Every command now reads `morph.config.json`, and `morph dev` and `morph watch` watch it.
  
  To migrate, run `npx morph init`: it renames `morph.json` to `morph.config.json` and keeps its content. If both files exist, `init` changes neither and adds a step to `manual`: move the options to `morph.config.json` and delete `morph.json`. The other commands never read `morph.json`. With only `morph.json`, they stop with the new error `MORPH501`, which asks to run `npx morph init`. Next to `morph.config.json`, `morph.json` gives a warning, or `MORPH501` in an app without a `src` folder, where it still breaks `@/morph`.

- [#18](https://github.com/morphtools/morph/pull/18) [`c4996f3`](https://github.com/morphtools/morph/commit/c4996f39f54444a1e5d1d625dc3b8f5f5a8bdc6b) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - The hint to run `npx morph init` after Morph moved the generated client from `src/morph` to `morph` now shows only when a linter or formatter ignore file still lacks the new folder.

- [#18](https://github.com/morphtools/morph/pull/18) [`0f93f45`](https://github.com/morphtools/morph/commit/0f93f45e37d91abb7055bb5e1cca77b835ea1f46) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - When only steps by hand are left, `morph init` no longer says that Morph is already set up. It says that it cannot finish the setup by itself, then lists the steps, and exits with code 1 as before.

- [#18](https://github.com/morphtools/morph/pull/18) [`e909abf`](https://github.com/morphtools/morph/commit/e909abfcc73e4bfdcc67d3e41df10ac210efdced) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Fix the watcher, `morph dev`, agent files and some diagnostics.
  
  - The watcher now sees Go packages in folders such as `dist`, and the packages that the routes import in folders that it skips, such as `vendor/example.com/pkg` or a module in `.shared` that `go.mod` replaces. Before, a change in such a package left the TypeScript stale, and `morph check` then failed with MORPH301. The watcher still skips the other files in `node_modules`, `vendor` and dot folders outside the route trees, such as a Go module cache in the app or a copy of the app in `.claude/worktrees`.
  - When `morph dev` is killed without cleanup, for example with SIGKILL, `next dev` and the Go route processes stop too and no longer keep the port.
  - The watcher prints only the warnings that the run before did not have, not every warning after every change. In the watcher, errors no longer ask you to run `morph generate`, because saving is enough. When the first run of `morph dev` fails, `dev` stops, so its errors still ask you to fix them and run the command again.
  - When `morph dev` stops, it no longer prints `signal: terminated` if `next dev` ends before Morph sees the signal.
  - Generated Go fields for path segments use Go initialisms: `[postId]` becomes `PostID` and `[userId]` becomes `UserID`, like `[id]` already became `ID`. The fields that `morph add` writes follow the same rule. Change `in.PostId` to `in.PostID` in your routes. The TypeScript names do not change.
  - `morph init` keeps the existing text of `AGENTS.md` and `CLAUDE.md` byte for byte, including blank lines at the end. A `CLAUDE.md` line such as `See @AGENTS.md` now counts as an import.
  - MORPH105 gives one diagnostic, with a hint about Next.js segment names, when sibling folders such as `[id]` and `[slug]` conflict. MORPH203 for an embedded struct in an output and MORPH201 for `morph:"date"` or `morph:"bigint"` on a field of the wrong type now explain the right fix.
  - A shared Go package with a compile error, such as one in `internal/posts`, shows each of its errors once, at its own line. Every route folder that imports it gets one line that points at the first error. Before, the error showed again in the first route folder, and the other route folders got a wrong `cyclic or invalid import` error.
  - `morph add --body 'key?:type'` now explains that `?` works only for `--query` fields, and that an optional body field is a pointer with `omitempty` in the Go file.

## 0.1.1

### Patch Changes

- [#16](https://github.com/morphtools/morph/pull/16) [`d8e4121`](https://github.com/morphtools/morph/commit/d8e41213b0f55f4947ed4a66b2aa5cefdce5522d) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph init` now writes a Morph section for coding agents to `AGENTS.md`, between the lines `<!-- BEGIN:morph-agent-rules -->` and `<!-- END:morph-agent-rules -->`. It tells agents to read the docs of the installed version, which `@morphtools/core` now ships as Markdown in `dist/docs`, and gives the rules for Go routes. `init` creates `AGENTS.md` or adds the section at its end, and never changes text outside the markers. It adds `@AGENTS.md` to an existing `CLAUDE.md`, and creates a `CLAUDE.md` with that line only when Claude Code is in use. `morph dev` updates an existing section to the installed version. `--no-agent-files` skips this step once, and `"agentFiles": false` in `morph.json` turns it off for `init` and `morph dev`. `init` does not change an agent file that is not UTF-8 text, is read-only, is a hard link or a symbolic link to another folder, or has broken markers: it adds a step to `manual` instead.

- [#14](https://github.com/morphtools/morph/pull/14) [`0922525`](https://github.com/morphtools/morph/commit/09225257bdbd350481ed91b88fb8ff0954242751) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph check` now warns when `next.config` sets `basePath` to a string that differs from `basePath` in `morph.json`. The generated client calls then fail with 404. When `basePath` in `next.config` has characters that Morph does not support, such as `/v1.0`, the warning says so instead. Like the `trailingSlash` warning, it does not change the exit code.

- [#14](https://github.com/morphtools/morph/pull/14) [`edce5dc`](https://github.com/morphtools/morph/commit/edce5dc5e46b551148694d00e2e469acefbe4cbf) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph init` now copies `basePath` from `next.config` into a new `morph.json` when it is a plain string. When it is an expression, `init` writes an empty `basePath` and adds a step to `manual`. When it is a string that Next.js accepts but Morph does not, such as `/v1.0` or `/~team`, `init` does not copy it and adds a step to `manual` that says Morph supports only segments with letters, digits, `_` and `-`. An existing `morph.json` never changes: if its `basePath` differs from a plain string in `next.config`, `init` adds a step to `manual`.

- [#14](https://github.com/morphtools/morph/pull/14) [`faeee22`](https://github.com/morphtools/morph/commit/faeee227cbb69f2f497c89e222638414b8968c00) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph init` no longer skips the Next.js version check. When `next` is not installed and `package.json` has a range that `init` cannot read, such as `*`, `latest`, `catalog:`, a git spec or a URL, `init` stops with exit code 1 before it changes anything and asks you to install the dependencies first. The package manager now runs before `init` creates or changes `go.mod`, so a failing install leaves no Go files behind. The error for a prerelease of 16.5.0 says that prereleases are older than 16.5.0, the error in a subfolder of the app names the app folder, and with `--json` the error is only in the JSON report.

- [#14](https://github.com/morphtools/morph/pull/14) [`f1abbf1`](https://github.com/morphtools/morph/commit/f1abbf110cf54b1cee29b70d616907a0ea584eb4) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - The `morph` launcher now prints a JSON report on standard output when Go is missing and the command has `--json`, in the format of that command, next to the message on standard error. The exit code stays 1. `npx morph init` in an app without the Morph tool now builds the release with `go install` into a temporary folder instead of `go run`, so a failing `init` no longer prints an extra `exit status 1` line and keeps its exit code, for example 2 for a wrong option. When `go install` fails, for example offline or for a missing tag, `--json` prints the same report with the error of Go. A signal during `go install` stops it, removes the temporary folder and ends the launcher with the same signal.

- [#14](https://github.com/morphtools/morph/pull/14) [`0583820`](https://github.com/morphtools/morph/commit/05838203f2cd5229a5d06f1b3e66e8c9ded9c76b) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Follow the Next.js app layout. An app with a root `app` or `pages` folder, such as the default of create-next-app, now gets its Go routes from `app/api` and its client in `morph`, so `import { api } from "@/morph"` works without a `src` folder. `morph generate` removes the client that 0.1.0 wrote to `src/morph` in these apps, but only the files that Morph owns, and then tells you to run `npx morph init`. `morph init` adds `morph/**` to the linter and formatter ignores and `/morph` to `.prettierignore`. The leading slash keeps Prettier checking folders such as `app/morph`. `morph check` now fails with `MORPH110` for routes in `src/app/api` that Next.js does not serve, and warns about a `Middleware` in a folder without routes. The watcher regenerates routes in folders named `dist`, `vendor` or starting with a dot, and prints a line when the errors are fixed. A shared struct shows each field error once, and `morph.WriteError` logs the errors that it sends as 500.

## 0.1.0

### Minor Changes

- [#4](https://github.com/morphtools/morph/pull/4) [`3baf670`](https://github.com/morphtools/morph/commit/3baf670d07d8b6777fa342071eed485d6cc05103) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - First public release of Morph: the typed client runtime, the SWR adapter and the TanStack Query adapter. The packages ship compiled ESM with type declarations and work in a Next.js app without extra configuration. The adapters declare `@morphtools/core` as a peer dependency, so an app has one copy of it. `@morphtools/swr` needs `swr` 2.3 or later, and `@morphtools/tanstack` needs `@tanstack/react-query` 5.62 or later.

### Patch Changes

- [#12](https://github.com/morphtools/morph/pull/12) [`bf53fe0`](https://github.com/morphtools/morph/commit/bf53fe0ec3fc8d8bb954925267bed5ab72a4f220) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph init` now checks the Next.js version first. Morph needs Next.js 16.5.0 or later, the first release with experimental Go routes (`experimental.goRoutes`). With an older installed `next`, or a `package.json` range whose lowest version is older when `next` is not installed, `init` stops with exit code 1 before it changes anything and reports the version that it found. With `--json`, the reason is in `error`.

- [#5](https://github.com/morphtools/morph/pull/5) [`7b29ba8`](https://github.com/morphtools/morph/commit/7b29ba881231d1ef309801f6d24ca9c48c6d903c) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Add the `morph` command to `@morphtools/core`. It runs `go tool morph` with the same arguments, so the CLI version still comes from the app's `go.mod`. Write `morph dev` and `morph check && next build` in `package.json` scripts, and run `npx morph add` or `pnpm morph add` in a terminal. It explains when Go is missing or when `go.mod` does not declare the Morph tool. On Windows, it explains that Morph supports macOS and Linux instead of failing with a Go compile error.

- [#8](https://github.com/morphtools/morph/pull/8) [`1891efb`](https://github.com/morphtools/morph/commit/1891efb21416e21ad3196ea8e9c0b44d1e9f987e) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph init` now sets up a whole Next.js app. Run `npx @morphtools/core@latest init` in an app without Morph: it creates `go.mod` if needed, declares the Morph Go tool and installs `@morphtools/core` at the same version, enables `experimental.goRoutes`, changes the `dev` and `build` scripts, creates `morph.json`, configures VS Code and makes ESLint, Oxlint, Oxfmt and Prettier skip `src/morph`. It never asks questions and changes only what is missing, so a second run changes nothing. When it cannot change a file safely, it lists the step to do by hand and exits with code 1. Use `--dry-run` to see the changes first and `--json` for a machine-readable report.
