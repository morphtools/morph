# @morphtools/tanstack

[TanStack Query](https://tanstack.com/query) adapter for [Morph](https://morphtools.dev). Morph writes typed query and mutation options for each Go route.

Run this command in the root of an app with Morph:

```sh
npx --no morph adapter add tanstack
```

It installs this package at the version of the Morph Go tool, installs `@tanstack/react-query` if the app does not have it, adds `"tanstack"` to `adapters` in `morph.config.json` and generates the adapter files. `npx --no morph adapter remove tanstack` undoes it.

Read the [TanStack Query guide](https://morphtools.dev/docs/tanstack-query) for details.

## License

MIT
