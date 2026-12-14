#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
case ${1:-} in
	""|--check) ;;
	*) echo "Usage: $0 [--check]" >&2; exit 2 ;;
esac
cpu=$(sysctl -n machdep.cpu.brand_string 2>/dev/null || awk -F ': ' '/model name/{print $2;exit}' /proc/cpuinfo)
container=
tmp=$(mktemp -d)
cleanup() {
	if [[ -n "$container" ]]; then docker rm -fv "$container" >/dev/null; fi
	rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP
docker build -t morph-load:local - < benchmarks/load/Dockerfile
container=$(docker create -i --init --shm-size=512m -e BENCH_CPU="$cpu" morph-load:local \
	'mkdir project && cd project && tar xf - && pnpm install --frozen-lockfile && uv run benchmarks/load/run.py "$@"' bash "$@")
git ls-files -co --exclude-standard -z -- go.mod '*.go' apps/web/package.json apps/bench packages package.json pnpm-lock.yaml pnpm-workspace.yaml tsconfig.base.json benchmarks/load/run.py .oxfmtrc.json .oxlintrc.base.json | \
	COPYFILE_DISABLE=1 tar -cf - --null -T - | docker start -ai "$container"
if [[ ${1:-} != --check ]]; then
	docker cp "$container:/work/project/benchmarks/load/results.json" "$tmp/results.json"
	mv "$tmp/results.json" benchmarks/load/results.json
	node benchmarks/load/report.mjs
fi
