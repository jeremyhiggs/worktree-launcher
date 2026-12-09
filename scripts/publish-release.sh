#!/usr/bin/env bash
set -euo pipefail

artifacts=${1:?Supply the directory of verified platform artifacts}
[[ $# == 1 || ($# == 2 && $2 == --verify-only) ]]
staging=$(mktemp -d)
trap 'rm -rf "$staging"' EXIT
assets=()
for target in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64; do
  archive="worktree-launcher-$target.tar.gz"
  dir="$artifacts/worktree-launcher-package-$target"
  # Each native runner must have verified exactly its own archive.
  [[ $(wc -l <"$dir/SHA256SUMS") -eq 1 ]]
  [[ $(awk '{print $2}' "$dir/SHA256SUMS") == "$archive" ]]
  (cd "$dir" && sha256sum -c SHA256SUMS)
  cp "$dir/$archive" "$staging/"
  assets+=("$archive")
done
(cd "$staging" && sha256sum "${assets[@]}" >SHA256SUMS)
assets+=(SHA256SUMS)
if [[ ${2:-} == --verify-only ]]; then
  (cd "$staging" && sha256sum -c SHA256SUMS)
  echo 'Verified all four release archives and combined SHA256SUMS.'
  exit 0
fi
: "${RELEASE_TAG:?}" "${RELEASE_NOTES:?}" "${GITHUB_SHA:?}" "${GITHUB_REPOSITORY:?}"
[[ "$RELEASE_TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
expected=$(printf '%s\n' "${assets[@]}" | sort)

tag_ref="refs/tags/$RELEASE_TAG"
refs=$(git ls-remote --tags origin "$tag_ref" "${tag_ref}^{}")
tag_commit=$(awk '$2 ~ /\^\{\}$/ { peeled = $1 } $2 !~ /\^\{\}$/ { tag = $1 } END { print peeled ? peeled : tag }' <<<"$refs")
if [[ -z "$tag_commit" ]]; then
  git push origin "$GITHUB_SHA:$tag_ref"
elif [[ "$tag_commit" != "$GITHUB_SHA" ]]; then
  echo "Tag $RELEASE_TAG points to $tag_commit, expected $GITHUB_SHA" >&2
  exit 1
fi

gh_release() {
  local action=$1
  shift
  gh release "$action" "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" "$@"
}

if state=$(gh_release view --json isDraft,isImmutable \
  --jq 'if .isDraft then "draft" elif .isImmutable then "immutable" else "published" end'); then
  if [[ "$state" == immutable ]]; then
    [[ $(gh_release view --json assets --jq '.assets[].name' | sort) == "$expected" ]]
    echo "Release $RELEASE_TAG is already immutable with all expected assets."
    exit 0
  fi
  [[ "$state" == draft ]]
else
  gh_release create --verify-tag --draft \
    --title "$RELEASE_TAG" --notes-file - <<<"$RELEASE_NOTES"
fi
[[ $(gh_release view --json isDraft --jq .isDraft) == true ]]
# Reject unknown assets rather than modifying or publishing an unexpected draft.
existing=$(gh_release view --json assets --jq '.assets[].name')
while IFS= read -r asset; do
  [[ -z "$asset" ]] || grep -Fxq -- "$asset" <<<"$expected"
done <<<"$existing"
for i in "${!assets[@]}"; do assets[i]="$staging/${assets[i]}"; done
gh_release upload --clobber "${assets[@]}"
[[ $(gh_release view --json assets --jq '.assets[].name' | sort) == "$expected" ]]
gh_release edit --draft=false
[[ $(gh_release view --json isDraft,isImmutable --jq '.isImmutable and (.isDraft | not)') == true ]]
