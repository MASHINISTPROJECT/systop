#!/bin/sh
# systop uninstaller: removes the binary installed by install.sh.
#
#   curl -fsSL https://raw.githubusercontent.com/MASHINISTPROJECT/systop/main/uninstall.sh | sh
#
# Environment:
#   PREFIX=~/.local  prefix the binary was installed into (default /usr/local)
#   BIN=systop       file name to remove (default systop)
set -eu

BIN="${BIN:-systop}"
PREFIX="${PREFIX:-/usr/local}"
DEST="$PREFIX/bin/$BIN"

if [ ! -e "$DEST" ]; then
	echo "not installed: $DEST"
	if other=$(command -v "$BIN" 2>/dev/null); then
		echo "note: another copy is in PATH: $other"
		echo "      remove it with: PREFIX=$(dirname "$(dirname "$other")") sh uninstall.sh"
	fi
	exit 0
fi

if [ "$(id -u)" -eq 0 ]; then
	rm -f "$DEST"
elif command -v sudo >/dev/null 2>&1; then
	sudo rm -f "$DEST"
else
	echo "error: need root or sudo to remove $DEST" >&2
	exit 1
fi

echo "removed: $DEST"
