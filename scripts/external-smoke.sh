#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd -P)
app=$(mktemp -d /tmp/morph-external.XXXXXXXX)
server=
cleanup() {
	if [[ -n "$server" ]]; then
		kill "$server" 2>/dev/null || true
		wait "$server" || true
		if ps -p "$server" >/dev/null; then
			echo "Next server still running" >&2
			exit 1
		fi
	fi
	rm -rf "$app"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP

cd "$app"
echo "Testing in $PWD"
export GOWORK=off NEXT_TELEMETRY_DISABLED=1
npm pack "$root/packages/core" --silent
mv morphtools-core-*.tgz core.tgz
cat > package.json <<'JSON'
{
  "name": "external-smoke",
  "private": true,
  "type": "module",
  "dependencies": {
    "@morphtools/core": "file:core.tgz",
    "next": "16.5.1",
    "react": "19.3.1",
    "react-dom": "19.3.1",
    "server-only": "0.0.1"
  },
  "devDependencies": {
    "@types/node": "26.6.12",
    "@types/react": "19.3.3",
    "@types/react-dom": "19.3.0",
    "typescript": "7.0.2"
  }
}
JSON
echo 'export default { experimental: { goRoutes: true }, transpilePackages: ["@morphtools/core"] };' > next.config.mjs
cat > tsconfig.json <<'JSON'
{
  "compilerOptions": {
    "target": "ES2024",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "jsx": "react-jsx",
    "strict": true,
    "skipLibCheck": true,
    "allowImportingTsExtensions": true,
    "noEmit": true
  },
  "exclude": ["node_modules"]
}
JSON
mkdir -p src/app
mkdir sdk
cp -R "$root"/{go.mod,*.go,cmd,internal} sdk/
go mod init example.com/external-smoke
sdk=github.com/morphtools/morph
go mod edit -require="$sdk@v0.0.0" -replace="$sdk=./sdk" -tool="$sdk/cmd/morph"
go tool morph init --workspace .
go tool morph add GET '/articles/[id]'
go tool morph add GET '/products/[id]'
cat > 'src/app/api/products/[id]/byId.go' <<'GO'
package route

import "net/http"

type ByIdInput struct { PathParams }
type ByIdResult struct { ID string `json:"id"` }

// morph:GET
func byId(_ *http.Request, in ByIdInput) (ByIdResult, error) {
	return ByIdResult{ID: in.ID}, nil
}
GO
go tool morph generate
go tool morph check

cat > src/app/layout.tsx <<'TS'
import type { ReactNode } from "react";

export default function Layout({ children }: { children: ReactNode }) {
  return <html lang="en"><body>{children}</body></html>;
}
TS
cat > src/app/page.tsx <<'TS'
"use client";
import { api } from "../morph";

export default function Page() {
  return <button onClick={() => api.products.byId({ id: "p1" }).then(product => product.id).catch(console.error)}>Read</button>;
}
TS
pnpm install --prefer-offline
pnpm exec tsc --noEmit
pnpm exec next build

node node_modules/next/dist/bin/next start --hostname 127.0.0.1 --port 0 > server.log 2>&1 &
server=$!
echo "Next PID $server"
for ((i = 0; i < 100; i++)); do
	kill -0 "$server" 2>/dev/null || break
	origin=$(grep -Eo 'http://127\.0\.0\.1:[0-9]+' server.log | head -1 || true)
	if [[ -n "$origin" ]] && status=$(curl -s --max-time 5 -o response.json -w '%{http_code}' "$origin/api/articles/p1"); then
		echo "HTTP $status $(cat response.json)"
		[[ "$status" == 501 ]]
		node -e 'require("node:assert/strict").equal(require("./response.json").error.code, "NOT_IMPLEMENTED")'
		curl -fsS --max-time 5 "$origin/api/products/p1" > product.json
		node -e 'require("node:assert/strict").deepEqual(require("./product.json"), {id: "p1"})'
		echo "External smoke test passed"
		exit 0
	fi
	sleep 0.1
done
cat server.log >&2
exit 1
