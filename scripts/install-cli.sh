#!/bin/sh
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
prefix="$HOME/.local"
binary=
while [ "$#" -gt 0 ]; do
  case "$1" in
  --prefix)
    [ "$#" -ge 2 ] || {
      echo '--prefix requires a directory' >&2
      exit 1
    }
    prefix=$2
    shift 2
    ;;
  --binary)
    [ "$#" -ge 2 ] || {
      echo '--binary requires a file' >&2
      exit 1
    }
    binary=$2
    shift 2
    ;;
  --help)
    echo 'Usage: scripts/install-cli.sh [--prefix DIRECTORY] [--binary FILE]'
    exit 0
    ;;
  *)
    echo "Unknown installation argument: $1" >&2
    exit 1
    ;;
  esac
done
[ -n "$prefix" ] || {
  echo '--prefix requires a nonempty directory' >&2
  exit 1
}
destination="$prefix/bin/worktree-launcher"
legacy="$prefix/bin/herdr-worktree-launcher"
if [ -d "$destination" ]; then
  echo "Refusing to replace a directory: $destination" >&2
  exit 1
fi
if [ -e "$destination" ] || [ -L "$destination" ]; then
  version=$("$destination" --version 2>/dev/null) || version=
  case "$version" in
  'worktree-launcher '* | 'herdr-worktree-launcher '*) ;;
  *)
    echo "Refusing to replace an unrelated command: $destination" >&2
    exit 1
    ;;
  esac
fi
if [ -z "$binary" ]; then
  if [ -f "$root/worktree-launcher" ] && [ -x "$root/worktree-launcher" ]; then
    binary="$root/worktree-launcher"
  else
    "$root/scripts/build-cli.sh"
    binary="$root/dist/worktree-launcher"
  fi
fi
[ -f "$binary" ] && [ -x "$binary" ] || {
  echo "Not an executable file: $binary" >&2
  exit 1
}
mkdir -p "$prefix/bin"
temporary=$(mktemp "$destination.XXXXXX")
trap 'rm -f "$temporary"' EXIT HUP INT TERM
cp "$binary" "$temporary"
chmod 755 "$temporary"
mv -f "$temporary" "$destination"
if [ ! -e "$legacy" ] && [ ! -L "$legacy" ]; then
  ln -s worktree-launcher "$legacy"
elif [ ! -d "$legacy" ]; then
  legacy_version=$("$legacy" --version 2>/dev/null) || legacy_version=
  case "$legacy_version" in
  'herdr-worktree-launcher '* | 'worktree-launcher '*) ln -sfn worktree-launcher "$legacy" ;;
  *) echo "Preserved an unrelated command at $legacy." ;;
  esac
fi
echo "Installed $destination"
echo "Ensure $prefix/bin is on PATH. Run worktree-launcher --help"
