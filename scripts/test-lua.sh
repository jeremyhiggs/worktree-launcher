#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
command -v lua >/dev/null 2>&1 || {
  echo "Missing lua. Run mise install first." >&2
  exit 1
}
set -- apps/rex/tests/*/*.test.lua
[ -f "$1" ] || {
  echo "No Rex Lua tests found in apps/rex/tests/<component>/." >&2
  exit 1
}
for file in "$@"; do
  lua "$file"
done
