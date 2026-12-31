#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
case "${1:-}" in
--check) check=true ;;
'') check=false ;;
*)
  echo 'Usage: scripts/format.sh [--check]' >&2
  exit 1
  ;;
esac
[ "$#" -le 1 ] || {
  echo 'Usage: scripts/format.sh [--check]' >&2
  exit 1
}
for tool in gofmt biome shfmt stylua taplo prettier; do
  command -v "$tool" >/dev/null 2>&1 || {
    echo "Missing $tool. Run mise install first." >&2
    exit 1
  }
done
# The embedded CLI help keeps its terminal layout. Do not format it with Prettier.
if [ "$check" = true ]; then
  biome format .
  taplo format --check mise.toml mise.capture.toml .stylua.toml
  prettier --check AGENTS.md README.md CHANGELOG.md RECIPE.md docs 'skills/**/*.md' apps/cli/skill.md apps/herdr/mod/README.md .github/workflows .golangci.yml .markdownlint-cli2.yaml .vale/styles/config/views/SourceComments.yml
  shfmt -d -i 2 scripts/*.sh
  stylua --check apps/rex
  unformatted=$(gofmt -l version.go apps packages)
  if [ -n "$unformatted" ]; then
    printf 'Run scripts/format.sh on:\n%s\n' "$unformatted" >&2
    exit 1
  fi
else
  biome format --write .
  taplo format mise.toml mise.capture.toml .stylua.toml
  prettier --write AGENTS.md README.md CHANGELOG.md RECIPE.md docs 'skills/**/*.md' apps/cli/skill.md apps/herdr/mod/README.md .github/workflows .golangci.yml .markdownlint-cli2.yaml .vale/styles/config/views/SourceComments.yml
  shfmt -w -i 2 scripts/*.sh
  stylua apps/rex
  gofmt -w version.go apps packages
fi
