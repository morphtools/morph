# @morphtools/core

## 0.1.0

### Minor Changes

- [#4](https://github.com/morphtools/morph/pull/4) [`3baf670`](https://github.com/morphtools/morph/commit/3baf670d07d8b6777fa342071eed485d6cc05103) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - First public release of Morph: the typed client runtime, the SWR adapter and the TanStack Query adapter. The packages ship compiled ESM with type declarations and work in a Next.js app without extra configuration. The adapters declare `@morphtools/core` as a peer dependency, so an app has one copy of it. `@morphtools/swr` needs `swr` 2.3 or later, and `@morphtools/tanstack` needs `@tanstack/react-query` 5.62 or later.

### Patch Changes

- [#12](https://github.com/morphtools/morph/pull/12) [`bf53fe0`](https://github.com/morphtools/morph/commit/bf53fe0ec3fc8d8bb954925267bed5ab72a4f220) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph init` now checks the Next.js version first. Morph needs Next.js 16.5.0 or later, the first release with experimental Go routes (`experimental.goRoutes`). With an older installed `next`, or a `package.json` range whose lowest version is older when `next` is not installed, `init` stops with exit code 1 before it changes anything and reports the version that it found. With `--json`, the reason is in `error`.

- [#5](https://github.com/morphtools/morph/pull/5) [`7b29ba8`](https://github.com/morphtools/morph/commit/7b29ba881231d1ef309801f6d24ca9c48c6d903c) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Add the `morph` command to `@morphtools/core`. It runs `go tool morph` with the same arguments, so the CLI version still comes from the app's `go.mod`. Write `morph dev` and `morph check && next build` in `package.json` scripts, and run `npx morph add` or `pnpm morph add` in a terminal. It explains when Go is missing or when `go.mod` does not declare the Morph tool. On Windows, it explains that Morph supports macOS and Linux instead of failing with a Go compile error.

- [#8](https://github.com/morphtools/morph/pull/8) [`1891efb`](https://github.com/morphtools/morph/commit/1891efb21416e21ad3196ea8e9c0b44d1e9f987e) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `morph init` now sets up a whole Next.js app. Run `npx @morphtools/core@latest init` in an app without Morph: it creates `go.mod` if needed, declares the Morph Go tool and installs `@morphtools/core` at the same version, enables `experimental.goRoutes`, changes the `dev` and `build` scripts, creates `morph.json`, configures VS Code and makes ESLint, Oxlint, Oxfmt and Prettier skip `src/morph`. It never asks questions and changes only what is missing, so a second run changes nothing. When it cannot change a file safely, it lists the step to do by hand and exits with code 1. Use `--dry-run` to see the changes first and `--json` for a machine-readable report.
