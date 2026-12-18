# @morphtools/swr

[SWR](https://swr.vercel.app) adapter for [Morph](https://morphtools.dev). Morph writes the SWR key and fetch function for each Go route, so you pass them directly to `useSWR` and `useSWRMutation`.

```sh
npm install --save-exact @morphtools/swr swr
```

Then add `"swr"` to `adapters` in `morph.config.json`. Keep every `@morphtools` package on the same version as the Morph Go tool.

Read the [SWR guide](https://morphtools.dev/docs/swr) for details.

## License

MIT
