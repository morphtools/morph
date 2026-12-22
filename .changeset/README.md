# Changesets

Morph uses [Changesets](https://changesets.dev) to version and publish its npm packages. Read [docs/releasing.md](../docs/releasing.md) for the full release process.

Add a changeset to every pull request that changes what users get, in TypeScript or in Go:

```sh
pnpm changeset
```

- All `@morphtools/*` packages and the Go module share one version. Bumping any package bumps all of them.
- A Go-only change has no npm package of its own. Select `@morphtools/core` so the next release carries it.
- Morph is on 0.x. Use `minor` for features and breaking changes, and `patch` for everything else. Never use `major`: CI rejects any plan that leaves 0.x.
- Use `pnpm changeset --empty` for a pull request that needs no release, such as docs or CI changes.
