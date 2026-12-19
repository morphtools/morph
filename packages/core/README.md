# @morphtools/core

Typed client runtime and wire codecs for [Morph](https://morphtools.dev). Write a Go function, get a Next.js API route and a typed TypeScript client.

Morph requires Next.js 16.5.0 or later, the first release with experimental Go routes (`experimental.goRoutes`). Go routes need Turbopack, so do not pass `--webpack` to `next dev` or `next build`. Set up Morph in a Next.js app with one command, from the folder that contains `package.json`:

```sh
npx @morphtools/core@latest init
```

It adds the Morph CLI to the app's `go.mod` as a Go tool, installs this package at the same version, enables `experimental.goRoutes` and changes the `dev` and `build` scripts. If the app uses an older Next.js, `init` stops before it changes anything. Keep the Go tool and this package on the same version: `npx --no morph init` aligns this package to the Go tool, and `npx --no morph check` reports `MORPH502` when they differ.

This package also installs the `morph` command. It runs `go tool morph`, so the CLI version always comes from `go.mod`:

```sh
npx --no morph add GET '/posts/[id]'
```

Read the [documentation](https://morphtools.dev/docs) to get started.

## Sponsors

Morph is free and MIT licensed. Sponsors keep it maintained. [Become a sponsor](https://github.com/sponsors/TheEdoRan) to claim a spot.

<a href="https://github.com/sponsors/TheEdoRan"><img src="https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/morph-light.svg" alt="Morph sponsors" width="800"></a>

## License

MIT
