# External Next.js smoke test

Run this command from the repository root on macOS or Linux with Bash, curl, Go 1.27, Node 26, npm and pnpm 12.18.0. pnpm needs registry access for packages missing from its cache.

```sh
./scripts/external-smoke.sh
```

The script creates a separate project under `/tmp` with its own Go module and JavaScript dependencies. It disables Go workspace discovery, copies the local SDK and CLI into `./sdk`, and installs a tarball of `@morphtools/core` built with tsdown and packed with `pnpm pack`, the same way the release workflow packs it. It pins direct dependency versions. pnpm resolves transitive dependencies on each run.

The script installs the packed `@morphtools/core` and runs `npx morph init`, `add GET '/articles/[id]'`, `generate` and `check` through its `morph` command. The project starts with the `create-next-app` `next.config.ts` and `next dev` and `next build` scripts, so `init` must enable `experimental.goRoutes` and change the scripts. A second `init` must report that Morph is already set up. The build runs through the `build` script, `morph check && next build`. It also implements a second route at `/products/[id]`. A client component calls `api.products.byId({ id: "p1" })` and reads the typed result so both TypeScript and the Next production bundler process the generated client. After `tsc --noEmit` and the build, the script starts Next on a free loopback port and requests `GET /api/articles/p1`. The unmodified stub must return HTTP 501 with `error.code` equal to `NOT_IMPLEMENTED`. The implemented product endpoint must return HTTP 200 and `{"id":"p1"}`. The script stops the server and removes the project on exit.

## External project configuration

The first production build exposed two constraints in Next 16.5.1.

- Turbopack rejects a Go module replacement outside the project root. A direct replacement to the original checkout passed the CLI checks but failed to compile the route. The test uses `replace github.com/morphtools/morph => ./sdk` instead.
- Inside the monorepo, packages export their TypeScript source. `pnpm pack` replaces `exports` with the `publishConfig.exports` that tsdown writes, so the tarball exports compiled ESM and declarations from `dist`. The external project therefore needs no `transpilePackages` and no `allowImportingTsExtensions`:

```js
export default {
  experimental: { goRoutes: true },
};
```

The full test passed on macOS arm64 with Go 1.27.5, Node 26.13.0, pnpm 12.18.0, Next 16.5.1 and TypeScript 7.0.2. This verifies local packaging and a self-hosted production request. It does not test registry publication or browser interaction.
