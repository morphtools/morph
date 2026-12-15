# @morphtools/core

Typed client runtime and wire codecs for [Morph](https://morphtools.dev). Write a Go function, get a Next.js API route and a typed TypeScript client.

```sh
npm install @morphtools/core
```

The Morph CLI generates the client that imports this package. Add it to the app's `go.mod` as a Go tool, and keep it on the same version as this package:

```sh
go get -tool github.com/morphtools/morph/cmd/morph@latest
```

This package also installs the `morph` command. It runs `go tool morph`, so the CLI version always comes from `go.mod`:

```sh
npx morph add GET '/posts/[id]'
```

In `package.json` scripts, write `morph dev` and `morph check && next build`.

Read the [documentation](https://morphtools.dev/docs) to get started.

## License

MIT
