#!/bin/sh
# Builds the release assets into dist/: a static binary per platform (named as scripts/install.sh and
# scripts/install.ps1 expect), checksums.txt and release-notes.md (the version's CHANGELOG section).
# Usage: scripts/build-release.sh [TAG]; a given TAG must equal v<manifest version>.
set -eu

cd "$(dirname "$0")/.."

version=$(awk -F'"' '/^\[/ { exit } /^version *=/ { print $2; exit }' herdr-plugin.toml)

if [ -z "$version" ]; then
	echo "build-release: no version in herdr-plugin.toml" >&2
	exit 1
fi

if [ "$#" -gt 0 ] && [ "$1" != "v$version" ]; then
	echo "build-release: tag $1 does not match the manifest version v$version" >&2
	exit 1
fi

rm -rf dist
mkdir dist

for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
	goos=${target%/*}
	goarch=${target#*/}
	asset="herdr-forge-$goos-$goarch"

	if [ "$goos" = windows ]; then
		asset="$asset.exe"
	fi

	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "-s -w -X main.version=$version" \
		-o "dist/$asset" ./cmd/herdr-forge
done

if command -v sha256sum >/dev/null 2>&1; then
	(cd dist && sha256sum herdr-forge-*) >dist/checksums.txt
else
	(cd dist && shasum -a 256 herdr-forge-*) >dist/checksums.txt
fi

awk -v heading="## [$version]" '
	index($0, heading) == 1 { found = 1; next }
	found && /^## \[/ { exit }
	found { print }
' CHANGELOG.md >dist/release-notes.md

if ! grep -q '[^[:space:]]' dist/release-notes.md; then
	echo "build-release: CHANGELOG.md has no notes under $(printf '## [%s]' "$version")" >&2
	exit 1
fi

echo "build-release: v$version assets in dist/"
