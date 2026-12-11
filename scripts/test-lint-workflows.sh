#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat >"$tmp/valid.yml" <<'YAML'
jobs:
  example:
    steps: &steps
      - run: mise run validate
      - run: &commands |
          echo 1

          echo 2
          echo 3
          echo 4
          echo 5
      - run: *commands
      - uses: actions/checkout@v6
  alternate:
    steps: *steps
YAML
cat >"$tmp/invalid.yaml" <<'YAML'
jobs:
  example:
    steps: &steps
      - run: &long_commands |
          echo 1
          echo 2
          echo 3
          echo 4
          echo 5
          echo 6
      - run: *long_commands
  alternate:
    steps: *steps
YAML
bash "$root/scripts/lint-workflows.sh" "$tmp/valid.yml"
if bash "$root/scripts/lint-workflows.sh" "$tmp/valid.yml" "$tmp/invalid.yaml" >"$tmp/output" 2>&1; then
  echo 'Expected excessive inline script to fail' >&2
  exit 1
fi
[[ $(grep -c 'invalid.yaml:.*run step exceeds five lines' "$tmp/output") -eq 4 ]]
echo 'Workflow lint tests passed'
