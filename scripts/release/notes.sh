#!/usr/bin/env bash
# Prints the text of a release.
#
#     scripts/release/notes.sh TAG REPOSITORY
#
# That is the announcement in blood/release/<version>.md with a link to the changelog below it, or
# without one the version's section of blood/CHANGELOG.md. An announcement names pictures that lie
# beside it, such as ![Home](home.png). They get an address with the tag, so an old release keeps its own.
set -euo pipefail
tag=$1 repository=$2
version=${tag#bloodhound-v}
cd "$(dirname "$0")/../../blood"
if [[ ! -e "release/$version.md" ]]; then
	awk -v heading="## [$version]" '
		index($0, heading) == 1 { release = 1; next }
		/^## \[/ && release { exit }
		release { print }
	' CHANGELOG.md
	exit
fi
# What follows `](`, `src="` or `href="`, unless it is a whole address or a place in the text.
nearby=$(grep -oE '(\]\(|(src|href)=")[^)" ]+' "release/$version.md" | sed -E 's/^(\]\(|[a-z]+=")//' | grep -vE '^(https://|#)' | sort -u || true)
while read -r name; do
	[[ -n "$name" ]] || continue
	if [[ ! "$name" =~ ^[A-Za-z0-9_-][A-Za-z0-9._-]*\.(png|jpg|gif|webp)$ || ! -f "release/$name" ]]; then
		echo "blood/release/$version.md: $name is neither a picture beside it nor a whole https address" >&2
		exit 1
	fi
done <<<"$nearby"
sed -E "s#(\]\(|(src|href)=\")([A-Za-z0-9_-][A-Za-z0-9._-]*\.(png|jpg|gif|webp))([)\" ])#\1https://raw.githubusercontent.com/$repository/$tag/blood/release/\3\5#g" "release/$version.md"
printf '\n[Everything that changed](https://github.com/%s/blob/%s/blood/CHANGELOG.md)\n' "$repository" "$tag"
