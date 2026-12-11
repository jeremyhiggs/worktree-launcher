#!/usr/bin/env bash
set -euo pipefail

targets=(darwin-amd64 darwin-arm64 linux-amd64 linux-arm64)
archives=()
for target in "${targets[@]}"; do archives+=("worktree-launcher-$target.tar.gz"); done
assets=("${archives[@]}" SHA256SUMS)
expected=$(printf '%s\n' "${assets[@]}" | sort)

fail() {
  echo "$*" >&2
  exit 1
}

verify_artifacts() {
  local artifacts=$1 output=$2 target archive dir
  # Keep the original archives and per-platform checksums.
  mkdir -p "$output"
  : >"$output/SHA256SUMS"
  for target in "${targets[@]}"; do
    archive="worktree-launcher-$target.tar.gz"
    dir="$artifacts/worktree-launcher-package-$target"
    [[ -f "$dir/SHA256SUMS" && $(wc -l <"$dir/SHA256SUMS") -eq 1 ]] || fail "Invalid manifest for $target"
    [[ $(awk '{print $2}' "$dir/SHA256SUMS") == "$archive" ]] || fail "Unexpected asset for $target"
    [[ -s "$dir/$archive" && -f "$dir/$archive" ]] || fail "Missing or empty archive for $target"
    cp "$dir/$archive" "$output/$archive"
    cat "$dir/SHA256SUMS" >>"$output/SHA256SUMS"
  done
  local checksums
  if command -v sha256sum >/dev/null 2>&1; then
    checksums=$(cd "$output" && sha256sum "${archives[@]}")
  else
    checksums=$(cd "$output" && shasum -a 256 "${archives[@]}")
  fi
  printf '%s\n' "$checksums" | cmp -s "$output/SHA256SUMS" - || fail 'Release checksum manifest does not match the expected archives'
  echo 'Verified all four release archives and combined SHA256SUMS.'
}

release_context() {
  : "${GITHUB_REPOSITORY:?}" "${GITHUB_SHA:?}" "${RELEASE_TAG:?}"
  [[ "$RELEASE_TAG" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail 'Invalid release tag'
}

verify_tag() {
  local actual
  actual=$(gh api "repos/$GITHUB_REPOSITORY/commits/tags/$RELEASE_TAG" --jq .sha)
  [[ "$actual" == "$GITHUB_SHA" ]] || fail "Tag $RELEASE_TAG points to $actual, expected $GITHUB_SHA"
}

verify_release() {
  verify_tag
  local immutable actual_assets
  immutable=$(gh release view "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --json isDraft,isImmutable --jq '.isImmutable and (.isDraft | not)')
  [[ "$immutable" == true ]] || fail 'Expected an immutable published release'
  actual_assets=$(gh release view "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --json assets --jq '.assets[].name' | sort)
  [[ "$actual_assets" == "$expected" ]] || fail 'Unexpected released asset set'
  gh release verify "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY"
}

prepare() {
  : "${GITHUB_EVENT_NAME:?}" "${GITHUB_REF:?}" "${GITHUB_OUTPUT:?}"
  [[ "$GITHUB_EVENT_NAME" == push && "$GITHUB_REF" == refs/heads/main ]] || fail 'Release preparation requires a push to main'
  release_context
  verify_artifacts "$1" "$2"

  local state existing asset
  # List releases to find drafts. The tag endpoint can omit them.
  state=$(gh api --paginate "repos/$GITHUB_REPOSITORY/releases" \
    --jq ".[] | select(.tag_name == \"$RELEASE_TAG\") | if .draft then \"draft\" elif .immutable then \"immutable\" else \"published\" end")
  if [[ "$state" == immutable ]]; then
    verify_release
    echo "Release $RELEASE_TAG is already immutable with all expected assets."
    return
  elif [[ "$state" == draft ]]; then
    existing=$(gh api --paginate "repos/$GITHUB_REPOSITORY/releases" \
      --jq ".[] | select(.tag_name == \"$RELEASE_TAG\" and .draft) | .assets[].name")
    while IFS= read -r asset; do
      [[ -z "$asset" ]] || grep -Fxq -- "$asset" <<<"$expected" || fail "Unexpected draft asset: $asset"
    done <<<"$existing"
  elif [[ -n "$state" ]]; then
    fail 'Refusing to modify an existing published or ambiguous release'
  fi
  local commit
  commit=$(git rev-parse --verify --end-of-options "$GITHUB_SHA^{commit}")
  [[ "$commit" == "$GITHUB_SHA" ]] || fail 'Release commit does not match GITHUB_SHA'
  # Reuse a matching tag, including an annotated tag.
  local tag_status
  if git -c credential.helper= -c 'credential.helper=!gh auth git-credential' \
    ls-remote --exit-code --tags origin "refs/tags/$RELEASE_TAG" >/dev/null; then
    verify_tag
  else
    tag_status=$?
    [[ "$tag_status" == 2 ]] || fail 'Could not check the remote tag'
    git -c credential.helper= -c 'credential.helper=!gh auth git-credential' \
      push --no-follow-tags origin "$GITHUB_SHA:refs/tags/$RELEASE_TAG"
    verify_tag
  fi

  echo 'publish=true' >>"$GITHUB_OUTPUT"
}

case "${1:-}" in
artifacts) verify_artifacts "${2:-dist/artifacts}" "${3:-dist/release}" ;;
prepare) prepare "${2:-dist/artifacts}" "${3:-dist/release}" ;;
verify)
  release_context
  verify_release
  if [[ "${VERIFY_RELEASE_ASSETS:-}" == true ]]; then
    for asset in "${assets[@]}"; do
      gh release verify-asset "$RELEASE_TAG" "${2:-dist/release}/$asset" --repo "$GITHUB_REPOSITORY"
    done
  fi
  ;;
*) fail 'Usage: publish-release.sh artifacts|prepare|verify [artifacts-directory] [output-directory]' ;;
esac
