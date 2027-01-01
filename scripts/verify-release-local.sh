#!/bin/sh
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)
cd "$root"

if [ "$#" -eq 1 ] && [ "$1" = "--private-tmp" ]; then
  git_dir=$(git rev-parse --path-format=absolute --git-common-dir)
  umask 027
  export NO_COLOR=1
  exec bwrap --die-with-parent --bind / / --tmpfs /tmp --bind "$root" "$root" --bind "$git_dir" "$git_dir" \
    --dev-bind /dev /dev --proc /proc --setenv TMPDIR /tmp "$root/scripts/verify-release-local.sh"
fi
if [ "$#" -ne 0 ]; then
  echo "Usage: scripts/verify-release-local.sh [--private-tmp]" >&2
  exit 2
fi

export MISE_TASK_RUN_AUTO_INSTALL=false
mise run validate
mise run package
mise run test:package
mise run smoke:rex
