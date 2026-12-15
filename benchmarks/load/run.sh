#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
case ${1:-} in
	""|--check) ;;
	*) echo "Usage: $0 [--check]" >&2; exit 2 ;;
esac
cpu=$(sysctl -n machdep.cpu.brand_string 2>/dev/null || awk -F ': ' '/model name/{print $2;exit}' /proc/cpuinfo)
revision=$(git rev-parse HEAD)
container=
tmp=$(mktemp -d)
cleanup() {
	if [[ -n "$container" ]]; then docker rm -fv "$container" >/dev/null; fi
	rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP
echo "Testing committed snapshot $revision. Local edits are excluded."
git show "$revision:benchmarks/load/Dockerfile" | docker build -t morph-load:local -
container=$(docker create -i --init --shm-size=512m -e BENCH_CPU="$cpu" -e BENCH_REVISION="$revision" -e BENCH_DIRTY=false morph-load:local \
	'mkdir project && cd project && tar xf - && pnpm install --frozen-lockfile && uv run benchmarks/load/run.py "$@"' bash "$@")
source_path="$container:/work/project/benchmarks/load/v2.json"
if ! git archive "$revision" | docker start -ai "$container"; then
	if docker cp "$source_path" "$tmp/failed.json" 2>/dev/null; then
		failed=$(mktemp /tmp/morph-failed.XXXXXXXX)
		mv "$tmp/failed.json" "$failed"
		echo "Partial measurements saved to $failed" >&2
	fi
	exit 1
fi
if [[ ${1:-} != --check ]]; then
	docker cp "$source_path" "$tmp/v2.json"
	pnpm exec oxfmt "$tmp/v2.json"
	mv "$tmp/v2.json" benchmarks/load/v2.json
	node benchmarks/load/v2.mjs
fi
