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
go tool morph check --json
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

## Boundaries

The CLI uses Unix file locks and process groups. The watcher polls the app module. Changes in a replacement module outside the app require explicit regeneration. The scanner rejects generic wire models. The SDK limits request bodies to 1 MiB. Generated files are checked together and replaced atomically per file. After a filesystem failure, fix the error and regenerate before deploying.

The fixture uses test cookies and in-memory state. Production applications must provide authentication, authorization, cross-site request protection and persistence. Managed deployments, other operating systems, unused-operation elimination and automatic cache persistence have not been verified. The browser test covers TanStack hydration. SWR has runtime and type tests.
