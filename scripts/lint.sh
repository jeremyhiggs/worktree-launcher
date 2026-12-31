#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
for tool in go node luac lua-language-server biome shellcheck actionlint golangci-lint taplo markdownlint-cli2 yq zizmor mise jscpd vale bash; do
  command -v "$tool" >/dev/null 2>&1 || {
    echo "Missing $tool. Run mise install first." >&2
    exit 1
  }
done
"$root/scripts/format.sh" --check
go mod tidy -diff
go vet ./...
golangci-lint run --enable staticcheck,unused
biome lint .
for file in apps/herdr/mod/*.js apps/*/tests/*.mjs scripts/*.mjs scripts/fixtures/*.js skills/rex-block-capture/scripts/*.mjs; do
  node --check "$file"
done
for file in apps/rex/rex/*.lua apps/rex/rex/worktree_launcher/*.lua apps/rex/tests/*/*.test.lua; do
  luac -p "$file"
done
lua_temp=$(mktemp -d)
trap 'rm -rf "$lua_temp"' EXIT
lua-language-server --check=apps/rex --logpath="$lua_temp/log" --metapath="$lua_temp/meta"
shellcheck scripts/*.sh
actionlint
bash scripts/lint-workflows.sh
zizmor --offline --min-severity low .github/workflows
taplo lint mise.toml mise.capture.toml .stylua.toml
markdownlint-cli2
mise run lint:smells
mise run lint:prose
