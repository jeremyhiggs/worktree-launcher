#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
for tool in go node luac lua-language-server biome shellcheck actionlint; do
  command -v "$tool" >/dev/null 2>&1 || {
    echo "Missing $tool. Run mise install first." >&2
    exit 1
  }
done
"$root/scripts/format.sh" --check
go mod tidy -diff
go vet ./...
biome lint .
for file in apps/herdr/mod/*.js apps/rex/*.mjs apps/rex/macos/*.mjs apps/*/tests/*.mjs scripts/*.mjs scripts/fixtures/*.js; do
  node --check "$file"
done
for file in apps/rex/*.lua apps/rex/tests/*.lua; do
  luac -p "$file"
done
lua_temp=$(mktemp -d)
trap 'rm -rf "$lua_temp"' EXIT
lua-language-server --check=apps/rex --logpath="$lua_temp/log" --metapath="$lua_temp/meta"
shellcheck scripts/*.sh
actionlint
