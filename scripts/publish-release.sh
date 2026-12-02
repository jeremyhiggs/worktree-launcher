#!/usr/bin/env bash
set -euo pipefail

: "${RELEASE_TAG:?}" "${RELEASE_NOTES:?}" "${GITHUB_SHA:?}" "${GITHUB_REPOSITORY:?}"

tag_ref="refs/tags/$RELEASE_TAG"
refs=$(git ls-remote --tags origin "$tag_ref" "${tag_ref}^{}")
tag_commit=$(awk '$2 ~ /\^\{\}$/ { peeled = $1 } $2 !~ /\^\{\}$/ { tag = $1 } END { print peeled ? peeled : tag }' <<<"$refs")
if [[ -z "$tag_commit" ]]; then
  git push origin "$GITHUB_SHA:$tag_ref"
elif [[ "$tag_commit" != "$GITHUB_SHA" ]]; then
  echo "Tag $RELEASE_TAG points to $tag_commit, expected $GITHUB_SHA" >&2
  exit 1
fi

if state=$(gh release view "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --json isDraft,assets \
  --jq 'if (.assets | length) > 0 then "has-assets" elif .isDraft then "draft" else "published" end'); then
  case "$state" in
  published)
    echo "Release $RELEASE_TAG is already published."
    ;;
  draft)
    gh release edit "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --draft=false \
      --title "$RELEASE_TAG" --notes-file - <<<"$RELEASE_NOTES"
    ;;
  has-assets)
    echo "Release $RELEASE_TAG has uploaded assets. Expected a source-only release." >&2
    exit 1
    ;;
  *)
    echo "Could not determine the state of release $RELEASE_TAG." >&2
    exit 1
    ;;
  esac
else
  gh release create "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --verify-tag \
    --title "$RELEASE_TAG" --notes-file - <<<"$RELEASE_NOTES"
fi
