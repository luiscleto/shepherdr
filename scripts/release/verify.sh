#!/usr/bin/env bash
# Stops unless a release may be made here: the tag, the checkout and origin/master are one commit,
# nothing is changed, and blood/CHANGELOG.md has a section for the version.
#
#     scripts/release/verify.sh TAG COMMIT
set -euo pipefail
tag=$1 sha=$2
cd "$(dirname "$0")/../.."
if [[ ! "$sha" =~ ^[0-9a-f]{40}$ ]]; then
  echo "commit_sha must be a full lowercase commit SHA" >&2
  exit 1
fi
if [[ ! "$tag" =~ ^bloodhound-v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "the tag must be like bloodhound-v1.2.3" >&2
  exit 1
fi
if ! grep -qF "## [${tag#bloodhound-v}]" blood/CHANGELOG.md; then
  echo "blood/CHANGELOG.md has nothing about $tag" >&2
  exit 1
fi
if ! git show-ref --verify --quiet "refs/tags/$tag"; then
  echo "tag $tag does not exist" >&2
  exit 1
fi
is() { # what commit
  if [[ "$2" != "$sha" ]]; then
    echo "$1 is $2, not $sha" >&2
    exit 1
  fi
}
is "the checkout" "$(git rev-parse HEAD)"
is "tag $tag" "$(git rev-parse "refs/tags/$tag^{commit}")"
is "origin/master" "$(git rev-parse "refs/remotes/origin/master^{commit}")"
if [[ -n "$(git status --porcelain --untracked-files=all)" ]]; then
  echo "the checkout has changes" >&2
  exit 1
fi
# An announcement that can't be shown is better known now than after all the builds.
scripts/release/notes.sh "$tag" owner/name >/dev/null
