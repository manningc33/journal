#!/bin/sh
# Prints the tag for the next release: the latest vX.Y.Z tag with the patch,
# minor or major part increased. Prerelease tags are ignored.
set -eu

bump=${1:?usage: next-version.sh patch|minor|major}

latest=$(git tag --list 'v*' --sort=-version:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true)
if [ -n "$latest" ] && [ "$(git rev-list --count "$latest..HEAD")" -eq 0 ]; then
	echo "no commits since $latest, nothing to release" >&2
	exit 1
fi

IFS=. read -r major minor patch <<EOF
$(echo "${latest:-v0.0.0}" | cut -c2-)
EOF
case "$bump" in
major) major=$((major + 1)) minor=0 patch=0 ;;
minor) minor=$((minor + 1)) patch=0 ;;
patch) patch=$((patch + 1)) ;;
*)
	echo "unknown bump \"$bump\": use patch, minor or major" >&2
	exit 1
	;;
esac

next="v$major.$minor.$patch"
if git rev-parse -q --verify "refs/tags/$next" >/dev/null; then
	echo "tag $next already exists" >&2
	exit 1
fi
echo "$next"
