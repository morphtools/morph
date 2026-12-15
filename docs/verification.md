# Morph v0 verification

Tested locally on 2026-12-14 on macOS arm64 with Go 1.27.5, Node 26.13.0, pnpm 12.18.0, Next.js 16.5.1, TypeScript 7.0.2, TanStack Query 5.108.7, SWR 2.5.1 and Playwright 1.66.0.

## Reproduce the checks

From the repository root, run the following commands.

```sh
pnpm install --frozen-lockfile
go vet ./...
go test -race -shuffle=on ./...
CGO_ENABLED=0 go test ./...
pnpm --filter './packages/*' test
pnpm fmt:check
pnpm lint
pnpm typecheck
pnpm build
cd apps/web
pnpm morph check --json
pnpm exec tsc --noEmit --exactOptionalPropertyTypes
pnpm exec playwright install chromium --only-shell
```

Follow the [Next fixture instructions](../apps/web/tests/README.md) to run the HTTP and browser suites against a dedicated server. For development, substitute `pnpm dev --hostname 127.0.0.1 --port 3100` for the start command. Keep fixture mode local. Stop the server after each run.

## Results

- All Go suites passed with the race detector and separately with CGO disabled. Compilation through Next also covered the grouped dynamic route and its imported model.
- All 13 package runtime tests passed. Type checks passed with both optional property settings. The Go JSON fixture preserved a large ID, nanoseconds and nil versus empty slices.
- Formatting, lint and the production build passed. No local Next server was running during the build. Repeat generation produced no changes.
- Seven HTTP tests and one Chromium test passed in both development and self-hosted production. The tests cover the original hello route, encoded IDs, proxy rewrites, validation order, authorization, error handling, cookies, request isolation and cancellation. The browser observed one server read on hydration, a Server Action update and rejection of an incompatible response.
- In a clean archive, a frozen install and initial check passed. Adding routes while Next ran returned 501 from stubs. Both inputless signatures worked. Renaming a dynamic route exposed the new URL and deleting its final operation returned 404. Changing the imported Post wire key from title to heading produced TS2339 at the affected call sites. Restoring it restored the generated contract.
- On the final local production run, 30 warm loopback reads had a median elapsed time of 0.468 ms. Median Go handler time was 0.003 ms. The median per-request difference was 0.466 ms. The difference includes client work, HTTP, Next routing, middleware and response transfer. It is specific to this machine and in-memory fixture.

## Linux container

On 2026-12-14, a Debian Bookworm ARM64 container ran Go 1.27.5, Node 26.15.0 and pnpm 12.18.0. A frozen install, `go test ./...`, both production builds and all seven HTTP tests against the web app passed. The browser test ran separately on macOS. The [release verification workflow](../.github/workflows/verify.yml) targets Ubuntu x86-64. See the [deployment guide](deployment.md) and [external project test](external.md).

## Native macOS load test

A separate native macOS ARM64 trial of the indexed lookup at 1,000 clients failed. Next returned HTTP 500 and logged `EADDRNOTAVAIL` when connecting to the Go worker. More than 15,000 loopback connections to that worker were in `TIME_WAIT`. The host ephemeral port range contained 16,384 ports. Earlier connection bursts also produced TCP resets. The [published PostgreSQL figures](../benchmarks/load/results.md) come from the complete Linux run with its default loopback port reuse settings. The Mac network configuration was left unchanged. Check this limit on the target host before deploying at high concurrency.

## Boundaries

The CLI uses Unix file locks and process groups. The watcher polls the app module. Changes in a replacement module outside the app require explicit regeneration. The scanner rejects generic wire models. The SDK limits request bodies to 1 MiB. Generated files are checked together and replaced atomically per file. After a filesystem failure, fix the error and regenerate before deploying.

The fixture uses test cookies and in-memory state. Production applications must provide authentication, authorization and persistence. The HTTP test checks that cross-origin writes fail with 403 and same-origin writes pass, also through Chromium. Managed deployments, operating systems beyond macOS and Linux, unused-operation elimination and automatic cache persistence have not been verified. The browser test covers TanStack hydration. SWR has runtime and type tests.

## Editor integration

With gopls 0.25.0 on PATH, run `go test -count=1 -v ./internal/editor` at the repository root. The integration test checks definition lookup, valid input and a real missing field using a temporary app. It skips the gopls portion when that binary is unavailable.

On macOS arm64, a separate Grok Build profile with the Go extension 0.58.0 resolved PathParams, offered ID completion and reported no diagnostics for the three product route files. A separate live language server session followed a directory rename from [id] to [hello], updated completion and reported an invalid field in an unsaved buffer. The editor tests used temporary copies. Other editor clients and operating systems have not been tested.
