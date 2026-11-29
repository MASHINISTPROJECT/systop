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

latest=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null |
	sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)
if [ -z "$latest" ]; then
	echo "error: cannot read the latest release from GitHub" >&2
	exit 1
fi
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
