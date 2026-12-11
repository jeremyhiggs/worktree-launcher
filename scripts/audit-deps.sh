#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
for tool in go govulncheck; do
  command -v "$tool" >/dev/null 2>&1 || {
    echo "Missing $tool. Run mise install first." >&2
    exit 1
  }
done
govulncheck ./...
if [ "$(uname -s)" = Linux ]; then
  CGO_ENABLED=1 govulncheck -tags rex_gui ./apps/rex/panel
fi
