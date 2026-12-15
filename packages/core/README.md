# @morphtools/core

Typed client runtime and wire codecs for [Morph](https://morphtools.dev). Write a Go function, get a Next.js API route and a typed TypeScript client.

Set up Morph in a Next.js app with one command, from the folder that contains `package.json`:

```sh
npx @morphtools/core@latest init
```

It adds the Morph CLI to the app's `go.mod` as a Go tool, installs this package at the same version, enables `experimental.goRoutes` and changes the `dev` and `build` scripts. Keep the Go tool and this package on the same version.

This package also installs the `morph` command. It runs `go tool morph`, so the CLI version always comes from `go.mod`:

```sh
npx morph add GET '/posts/[id]'
```

Read the [documentation](https://morphtools.dev/docs) to get started.

## License

MIT
