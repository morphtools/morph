#!/usr/bin/env bash
# Packs @morphtools/core, @morphtools/swr and @morphtools/tanstack the way the release does and
# type-checks a separate project that installs the tarballs with npm, which also checks the peer ranges.
# The project runs the packages' type tests against the published declarations with moduleResolution
# Bundler and Node16. SWR_VERSION and TANSTACK_VERSION select other peer versions, such as the oldest
# ones that the peer ranges allow.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd -P)
dir=$(mktemp -d "${TMPDIR:-/tmp}/morph-packages.XXXXXXXX")
trap 'rm -rf "$dir"' EXIT
trap 'exit 1' INT TERM HUP

# Versions that the workspace tests with. $1 is the workspace directory that installs package $2.
installed() { node -p "require('$root/$1/node_modules/$2/package.json').version"; }
swr=${SWR_VERSION:-$(installed packages/swr swr)}
tanstack=${TANSTACK_VERSION:-$(installed packages/tanstack @tanstack/react-query)}

(cd "$root" && pnpm turbo run build --filter='./packages/*' --output-logs=errors-only)
for name in core swr tanstack; do
	(cd "$root/packages/$name" && pnpm pack --out "$dir/$name.tgz" >/dev/null)
done

cd "$dir"
echo "Testing in $PWD with swr@$swr and @tanstack/react-query@$tanstack"
echo '{ "name": "package-check", "private": true, "type": "module" }' > package.json
npm install --no-audit --no-fund --save-exact ./core.tgz ./swr.tgz ./tanstack.tgz \
	"swr@$swr" "@tanstack/react-query@$tanstack" \
	"react@$(installed packages/swr react)" "@types/react@$(installed packages/swr @types/react)" \
	"@standard-schema/spec@$(installed packages/core @standard-schema/spec)" "typescript@$(installed . typescript)"

# Coding agents read the bundled docs, which the AGENTS.md section of morph init points at.
test -f node_modules/@morphtools/core/dist/docs/README.md || { echo "@morphtools/core has no dist/docs" >&2; exit 1; }

mkdir src
cp "$root/packages/core/test/types.ts" src/core.ts
for name in swr tanstack; do
	sed "s|\"../src/index.ts\"|\"@morphtools/$name\"|" "$root/packages/$name/test/inference.ts" > "src/$name.ts"
done
for resolution in Bundler Node16; do
	module=$([[ $resolution == Bundler ]] && echo ESNext || echo Node16)
	cat > "tsconfig.$resolution.json" <<JSON
{
  "compilerOptions": {
    "target": "ES2024",
    "lib": ["ES2024", "DOM"],
    "module": "$module",
    "moduleResolution": "$resolution",
    "types": [],
    "strict": true,
    "skipLibCheck": true,
    "noEmit": true
  },
  "include": ["src"]
}
JSON
	echo "Type-checking with moduleResolution $resolution"
	node_modules/.bin/tsc -p "tsconfig.$resolution.json"
done
echo "Package check passed"
