# Releasing

Morph publishes one version for everything: the Go module `github.com/morphtools/morph` (tag `vX.Y.Z`) and the npm packages `@morphtools/core`, `@morphtools/swr` and `@morphtools/tanstack`. The packages form one Changesets `fixed` group, so they always move together. Releases stay on 0.x until 1.0 is planned: `scripts/check-release-plan.mjs` fails CI and the release workflow when a plan leaves 0.x or splits the versions.

## Day to day

1. Each pull request that changes behavior adds a changeset with `pnpm changeset`. For a Go-only change, select `@morphtools/core`. The `changesets` job in the CI workflow checks it, and the changeset bot comments on the pull request.
2. When changesets reach `main`, the Release workflow opens or updates the **Version Packages** pull request. It bumps the versions and writes each `CHANGELOG.md`.
3. Merging that pull request runs the Release workflow again. It first runs the full verification in `verify.yml`. If that passes, it builds the packages, packs them with `pnpm pack`, and publishes them with npm trusted publishing and provenance. It then creates the `vX.Y.Z` tag on the merge commit, which releases the Go module, and one GitHub release with the notes from `scripts/release-notes.mjs`.

## Checks

- **CI** (`ci.yml`) runs on every pull request and takes a few minutes: `go vet`, `go test`, the package tests, format, lint and types. A pull request that changes only the docs site or text skips the Go and package checks and builds the docs site instead. `main` has no CI run of its own, because its changes come from checked pull requests.
- **Release verification** (`verify.yml`) is the full check: race detector, a CGO-free test run, gopls, all production builds, PostgreSQL parity, the external project test, and HTTP and browser tests against a production server. The Release workflow runs it before it publishes, and a failure stops the release. To catch problems before you merge the Version Packages pull request, run it from the Actions tab (**Release verification > Run workflow** on `main`). You can also run it on any branch that needs it.

GitHub does not run other workflows on pull requests that `GITHUB_TOKEN` creates, so CI does not run on the Version Packages pull request. It only changes versions and changelogs. To run checks there, pass a GitHub App token to the `version` job.

Nothing is published while the repository is private, because npm provenance needs a public repository.

## Package builds

Inside the monorepo, `exports` points at `src/index.ts`, so apps and tests use the source directly. `pnpm build` runs tsdown, which writes ESM and declarations to `dist` and keeps `publishConfig.exports` pointing at them. pnpm applies `publishConfig` when it packs, so published packages export only `dist`. Check a tarball with `pnpm pack` in a package directory.

## One-time setup

Do these steps once, in this order.

### Before the repository is public

1. On npmjs.com, create the `morphtools` organization (free plan) and enable two-factor authentication on your account.
2. Install the [changeset bot](https://github.com/apps/changeset-bot) on `morphtools/morph` only.
3. In the repository settings, under **Actions > General > Workflow permissions**, enable **Allow GitHub Actions to create and approve pull requests**.
4. Under **Settings > Environments**, create an environment named `npm`. The publish job uses it, and the npm trusted publisher is bound to it. After the repository is public, you can add yourself as a required reviewer, so every publish waits for your approval.
5. Reserve the package names with `0.0.0` placeholders. npm can only trust a package that already exists. Use npm 11.15 or later:

   ```sh
   npm login
   for name in core swr tanstack; do
     dir=$(mktemp -d)
     cat > "$dir/package.json" <<JSON
   {
     "name": "@morphtools/$name",
     "version": "0.0.0",
     "description": "Placeholder that reserves the name. Use 0.1.0 or later.",
     "license": "MIT",
     "repository": { "type": "git", "url": "git+https://github.com/morphtools/morph.git", "directory": "packages/$name" }
   }
   JSON
     (cd "$dir" && npm publish --access public)
     rm -rf "$dir"
   done
   ```

### When the repository is public

A new trusted publisher expires if it does not publish within 2 days, so configure it right before the first release.

1. Make the repository public.
2. Trust the Release workflow for each package:

   ```sh
   for name in core swr tanstack; do
     npm trust github "@morphtools/$name" --repo morphtools/morph --file release.yml --env npm --allow-publish --yes
   done
   ```

   Check with `npm trust list @morphtools/core`.
3. Merge the **Version Packages** pull request for `0.1.0`. If it is already merged, run the Release workflow from the Actions tab (`workflow_dispatch`).
4. Check the release:
   - npm shows `0.1.0` with a provenance badge for each package.
   - `go list -m github.com/morphtools/morph@v0.1.0` resolves.
   - The `v0.1.0` GitHub release exists.
5. Deprecate the placeholders:

   ```sh
   for name in core swr tanstack; do
     npm deprecate "@morphtools/$name@0.0.0" "Placeholder. Use 0.1.0 or later."
   done
   ```
6. In the package settings on npmjs.com, set **Publishing access** to require two-factor authentication and disallow tokens. Trusted publishing keeps working.
