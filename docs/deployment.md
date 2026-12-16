# Self-host Morph on Linux

Use the same operating system and CPU architecture for the build and the server. Next compiles Go routes into native executables for the operating system and architecture of the build host, with CGO disabled. A macOS build cannot run on Linux. Start with a single Linux host and a separate directory for each release.

The [release verification workflow](../.github/workflows/verify.yml) targets Ubuntu 24.04 on x86-64. Check the run for the commit you plan to deploy. A cross-build alone does not test the Linux runtime. This procedure covers self-hosted Next.js with experimental Go routes. Managed platforms need separate verification of native Go execution.

## Build a release

Use Go 1.27, Node 26 and the pnpm version in the root package manifest. Morph needs Go 1.27. Next alone needs Go 1.24. Keep the repository layout intact. The web module uses a local Go replacement and imports workspace packages. From a clean checkout at the repository root, run these commands as the application user.

```sh
unset MORPH_FIXTURE MORPH_ORIGIN
pnpm install --frozen-lockfile
cd apps/web
go mod download
pnpm morph check --json
pnpm build
```

Keep the app's single Go module and use dependencies that compile with CGO disabled. Next uses Turbopack for this build. If the binding check fails, regenerate and review the changes in the source checkout before you build a new release.

The production build serves every Go route from one binary, while `next dev` runs one Go process per route folder. Package-level state such as caches is therefore shared across route folders in production but not in development. Keep shared state in a database or another service.

Keep the complete release directory, including workspace dependencies, symlinks and the web app's hidden `.next` directory. Preserve executable permissions. `.next/dev` holds the `next dev` output, often hundreds of MB, and `next start` does not read it, so it can be left out. `.next/cache` is the build cache and can be left out too. The application user must be able to run the Go binaries and write to the Next runtime cache.

## Start and check the server

From `apps/web`, run the following command under a process supervisor. Keep both fixture variables out of the service environment and all environment files.

```sh
pnpm start --hostname 127.0.0.1 --port 3000
```

On the same host, check the example Go route before you direct traffic to this release.

```sh
curl --fail --show-error http://127.0.0.1:3000/api/hello
```

Expect HTTP 200 and `{"message":"Hello from Go!"}`. For an application that replaces this route, check a read-only Go endpoint. If the check fails, inspect the service logs and verify the target architecture and executable permissions. Keep the previous release available for rollback.

Use a reverse proxy on the same host for public HTTPS traffic. For server-side API calls, configure a trusted origin and forward only the credentials each request needs. Implement authentication, authorization and persistent storage before exposing application data. Morph rejects cross-origin writes. Keep GET operations free of state changes.

## Verify the production build in isolation

The workflow starts a dedicated loopback server after the build. It checks the Go route, runs the HTTP tests and the Chromium test in sequence, then records loopback latency. The latency sample has no pass threshold. The server stops when the step exits.

For a local test, follow the [fixture instructions](../apps/web/tests/README.md) in a separate checkout. The fixture accepts test cookies and stores data in memory. Never enable it on a public server. See the [verification record](verification.md) for test coverage and limitations.
