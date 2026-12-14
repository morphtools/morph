#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
case ${1:-} in
	""|--io|--check) ;;
	*) echo "Usage: $0 [--io|--check]" >&2; exit 2 ;;
esac
root=$PWD
tmp=$(mktemp -d)
server=
cleanup() {
	if [[ -n "$server" ]]; then
		kill "$server" 2>/dev/null || true
		wait "$server" || true
		if ps -p "$server" >/dev/null; then echo "Next server still running" >&2; exit 1; fi
	fi
	rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP
go build -o "$tmp/load" ./benchmarks
cd apps/bench
if [[ ${1:-} != --check ]]; then pnpm build; fi
export BENCH_NODE BENCH_NEXT BENCH_CPU
BENCH_NODE=$(node -v)
BENCH_NEXT=$(node -p 'require("next/package.json").version')
BENCH_CPU=$(sysctl -n machdep.cpu.brand_string 2>/dev/null || awk -F ': ' '/model name/{print $2;exit}' /proc/cpuinfo)
node node_modules/next/dist/bin/next start --hostname 127.0.0.1 --port 0 > "$tmp/server.log" 2>&1 &
server=$!
echo "Next PID $server"
for ((i=0;i<100;i++)); do
	kill -0 "$server" 2>/dev/null || break
	port=$(sed -nE 's|.*http://127\.0\.0\.1:([0-9]+).*|\1|p' "$tmp/server.log" | head -1)
	if [[ -n "$port" ]] && curl --silent --fail --max-time 5 "http://127.0.0.1:$port/api/typescript/ping" >/dev/null; then
		if [[ ${1:-} == --check ]]; then
			"$tmp/load" -port "$port" -check
		else
			cd "$root"
			if [[ ${1:-} != --io ]]; then
				"$tmp/load" -port "$port" > "$tmp/results.json"
			fi
			"$tmp/load" -port "$port" -io > "$tmp/io.json"
			pnpm exec oxfmt --write "$tmp"/*.json
			mv "$tmp"/*.json benchmarks/
			node benchmarks/chart.mjs
		fi
		exit 0
	fi
	sleep 0.1
done
cat "$tmp/server.log" >&2
exit 1
