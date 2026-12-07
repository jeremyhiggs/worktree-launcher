#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
for tool in go node git wt zsh lua; do
  command -v "$tool" >/dev/null 2>&1 || {
    echo "Missing $tool. Install Git and zsh, then run mise install first." >&2
    exit 1
  }
done
for suite in apps/cli/tests apps/herdr/tests scripts; do
  set -- "$suite"/*.test.mjs
  [ -f "$1" ] || {
    echo "No Node tests found in $suite." >&2
    exit 1
  }
done
go test -race -count=1 ./...
node --test apps/*/tests/*.test.mjs scripts/*.test.mjs

for file in apps/rex/tests/*.test.lua; do
  lua "$file"
done
