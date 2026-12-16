---
"@morphtools/core": patch
---

Clearer messages and two `morph add` fixes.

- A symbolic link in `app/api` to a file that Morph never writes, such as `layout.tsx` or `README.md`, no longer stops `generate` and `check`. A link to a folder, whatever its name, every linked `.go` file in `app/api`, a linked `.ts` file in the client folder and a linked `app`, route or client folder, also a link without a target, still stop every command, including `init`, now with `MORPH500`, the path, the reason and a fix, and before Morph removes any generated file. A root `app` link without a target no longer makes `add` switch to `src/app`. In an app with a root `app` folder, a link in place of `src` or `src/app` stops every command also when `src/app/api` does not exist behind it.
- `morph add` gives a path parameter of a new route the integer type that an existing operation uses for the same folder, such as `int64` for `[id]`, so the client has one type for one URL. A repeat of the command for an existing operation keeps the types of that operation, also after another operation changes to another integer type or to `morph:"bigint"`. The example call uses an integer that reaches the new route. `add` also warns when a new static route takes a name that a catch-all route in the API folder gets now.
- The client suggests `morph generate` for a `decode` error only when the generated client can be stale, also for a fraction or malformed decimal text in an integer field, and no longer writes `npx --no`. The float32 issue gives its range, and the hint for a large 64-bit integer now fits path and query fields, slice items and bare results.
- With `--json`, a launcher error has the `source`, `line` and `column` fields of a Go diagnostic.
- More specific fixes for `query:"x,string"`, reserved operation filenames and the folders under a catch-all. A renamed catch-all folder gives its `PathParams` hint once. The text output of `check` no longer starts with an unlabeled file line.
