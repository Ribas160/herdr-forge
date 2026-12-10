#!/bin/sh
# herdr runs this as the plugin's [[build]] step on macOS and Linux: it downloads the release binary named by the
# manifest version, verifies its SHA-256 and installs it as bin/herdr-forge. Without a release it builds with Go.
set -eu

repo="Ribas160/herdr-forge"
target="bin/herdr-forge"

cd "$(dirname "$0")/.."

say() {
	printf 'herdr-forge: %s\n' "$*" >&2
}

plugin_version() {
	awk -F'"' '/^\[/ { exit } /^version *=/ { print $2; exit }' herdr-plugin.toml
}

asset_name() {
	case "$(uname -s)" in
		Darwin) os=darwin ;;
		Linux) os=linux ;;
		*) return 1 ;;
	esac

	case "$(uname -m)" in
		x86_64 | amd64) arch=amd64 ;;
		arm64 | aarch64) arch=arm64 ;;
		*) return 1 ;;
	esac

	echo "herdr-forge-$os-$arch"
}

fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		say "neither curl nor wget is installed"
		return 1
	fi
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d ' ' -f 1
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | cut -d ' ' -f 1
	else
		return 1
	fi
}

install_release() {
	version=$(plugin_version)
	[ -n "$version" ] || { say "no version in herdr-plugin.toml"; return 1; }
	asset=$(asset_name) || { say "no release binary for $(uname -s) $(uname -m)"; return 1; }
	base="https://github.com/$repo/releases/download/v$version"

	fetch "$base/checksums.txt" "$tmp/checksums.txt" || { say "no release v$version to download"; return 1; }
	fetch "$base/$asset" "$tmp/$asset" || { say "could not download $asset from release v$version"; return 1; }

	want=$(awk -v name="$asset" '$2 == name || $2 == "*" name { print $1; exit }' "$tmp/checksums.txt")
	got=$(sha256 "$tmp/$asset") || { say "neither sha256sum nor shasum is installed"; return 1; }

	if [ -z "$want" ]; then
		say "checksums.txt of release v$version has no entry for $asset; refusing to install it"
		exit 1
	fi

	if [ "$want" != "$got" ]; then
		say "checksum mismatch for $asset from release v$version; refusing to install it"
		exit 1
	fi

	if ! { mkdir -p bin && cp "$tmp/$asset" "$target.tmp" && chmod 755 "$target.tmp" && mv -f "$target.tmp" "$target"; }; then
		say "could not write $target"
		exit 1
	fi

	say "installed $asset from release v$version"
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if install_release; then
	exit 0
fi

if command -v go >/dev/null 2>&1; then
	say "building from source with $(go version)"
	go build -o "$target" ./cmd/herdr-forge
	exit 0
fi

say "cannot install: no release binary could be installed and Go is not on PATH."
say "Install curl (or wget) and sha256sum (or shasum), or Go 1.27+ from https://go.dev/dl, then install the plugin again."
exit 1
