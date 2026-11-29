#!/bin/sh
# systop updater: installs the newest release unless it is already there.
#
#   curl -fsSL https://raw.githubusercontent.com/MASHINISTPROJECT/systop/main/update.sh | sh
#
# Environment:
#   PREFIX=~/.local  prefix to install into (default /usr/local)
#   BIN=systop       file name (default systop)
#   FORCE=1          reinstall even when the version is already current
set -eu

REPO="MASHINISTPROJECT/systop"
ASSET="systop"
BIN="${BIN:-systop}"
PREFIX="${PREFIX:-/usr/local}"
DEST="$PREFIX/bin/$BIN"

command -v curl >/dev/null 2>&1 || { echo "error: curl is required" >&2; exit 1; }

# resolve_tag prints the newest tag: the published "latest" release, then the
# first entry of the releases list (catches prereleases), then the highest git
# tag. Empty output means the API is unavailable.
resolve_tag() {
	tag=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null |
		sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)
	if [ -z "$tag" ]; then
		tag=$(curl -fsSL "https://api.github.com/repos/$REPO/releases?per_page=1" 2>/dev/null |
			sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)
	fi
	if [ -z "$tag" ] && command -v git >/dev/null 2>&1; then
		echo "note: github api is not reachable, falling back to git tags" >&2
		tag=$(git ls-remote --tags --refs "https://github.com/$REPO.git" 2>/dev/null |
			sed 's|.*refs/tags/||' | sed 's/^v//' | sort -V | tail -n1)
	fi
	printf '%s' "$tag"
}

latest=$(resolve_tag)
[ -n "$latest" ] || { echo "error: cannot read the latest tag from GitHub" >&2; exit 1; }
latest_num=${latest#v}

current=""
if [ -x "$DEST" ]; then
	current=$("$DEST" -v 2>/dev/null | awk '{print $NF}' || true)
fi
[ "${FORCE:-0}" = "1" ] && current=""

if [ -n "$current" ] && [ "$current" = "$latest_num" ]; then
	echo "$BIN is up to date ($current) — nothing to do"
	exit 0
fi

echo "installed: ${current:-none}, latest: $latest_num"
tmp=$(mktemp -d 2>/dev/null || mktemp -d -t systop)
trap 'rm -rf "$tmp"' EXIT INT TERM
curl -fsSL "https://raw.githubusercontent.com/$REPO/main/install.sh" -o "$tmp/install.sh"
VERSION="$latest" PREFIX="$PREFIX" BIN="$BIN" sh "$tmp/install.sh"
