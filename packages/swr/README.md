# @morphtools/swr

[SWR](https://swr.vercel.app) adapter for [Morph](https://morphtools.dev). Morph writes the SWR key and fetch function for each Go route, so you pass them directly to `useSWR` and `useSWRMutation`.

Run this command in the root of an app with Morph:

```sh
npx --no morph adapter add swr
```

It installs this package at the version of the Morph Go tool, installs `swr` if the app does not have it, adds `"swr"` to `adapters` in `morph.config.json` and generates the adapter files. `npx --no morph adapter remove swr` undoes it.

Read the [SWR guide](https://morphtools.dev/docs/swr) for details.

## License

MIT
