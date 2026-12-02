#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
for tool in go node luac biome shellcheck actionlint; do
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
luac -p apps/rex/worktree_launcher.lua
shellcheck scripts/*.sh
actionlint
