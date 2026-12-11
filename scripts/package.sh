#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
output="$root/dist/packages"
while [ "$#" -gt 0 ]; do
  case "$1" in
  --output)
    [ "$#" -ge 2 ] && [ -n "$2" ] || {
      echo '--output requires a directory' >&2
      exit 1
    }
    output=$2
    shift 2
    ;;
  --help)
    echo 'Usage: scripts/package.sh [--output DIRECTORY]'
    exit 0
    ;;
  *)
    echo "Unknown packaging argument: $1" >&2
    exit 1
    ;;
  esac
done
case "$output" in /*) ;; *) output="$PWD/$output" ;; esac
case "$(uname -s)" in
Darwin) platform=darwin ;;
Linux) platform=linux ;;
*)
  echo 'Unsupported package operating system' >&2
  exit 1
  ;;
esac
case "$(uname -m)" in
arm64 | aarch64) arch=arm64 ;;
x86_64) arch=amd64 ;;
*)
  echo 'Unsupported package architecture' >&2
  exit 1
  ;;
esac
name="worktree-launcher-$platform-$arch"
mkdir -p "$output"
staging=$(mktemp -d "${TMPDIR:-/tmp}/worktree-launcher-package.XXXXXX")
trap 'rm -rf "$staging"' EXIT HUP INT TERM
mkdir -p "$staging/$name/libexec"
cd "$root"
GOOS="$platform" GOARCH="$arch" ./scripts/build-cli.sh --output "$staging/$name/worktree-launcher"
GOOS="$platform" GOARCH="$arch" node apps/rex/build.mjs --output "$staging/$name/libexec"
if [ "$platform" = darwin ]; then
  codesign --force --sign - "$staging/$name/worktree-launcher"
  codesign --force --sign - "$staging/$name/libexec/Worktree Launcher.app"
fi
cp "$root/docs/packages.md" "$staging/$name/README.md"
cp "$root/LICENSE" "$staging/$name/"
archive="$name.tar.gz"
tar -czf "$output/$archive" -C "$staging" "$name"
cd "$output"
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum "$archive" >SHA256SUMS
else
  shasum -a 256 "$archive" >SHA256SUMS
fi
printf 'Package and SHA256SUMS: %s\n' "$output"
