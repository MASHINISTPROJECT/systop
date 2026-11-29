#!/bin/sh
# systop installer: fetches the latest release binary from GitHub.
#
#   curl -fsSL https://raw.githubusercontent.com/MASHINISTPROJECT/systop/main/install.sh | sh
#
# Environment:
#   VERSION=v0.1.0   install that tag instead of the latest release
#   PREFIX=~/.local  install prefix (default /usr/local), binary goes to $PREFIX/bin
#   BIN=systop2      install under a different name
set -eu

REPO="MASHINISTPROJECT/systop"
ASSET="systop"            # file name inside the release
BIN="${BIN:-systop}"      # file name on this machine
PREFIX="${PREFIX:-/usr/local}"
DEST="$PREFIX/bin"
VERSION="${VERSION:-latest}"

os=$(uname -s 2>/dev/null || echo unknown)
arch=$(uname -m 2>/dev/null || echo unknown)

if [ "$os" != "Linux" ]; then
	echo "error: prebuilt binaries are for Linux (this is $os)" >&2
	echo "build from source instead: CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o $BIN ." >&2
	exit 1
fi

case "$arch" in
x86_64 | amd64) ;;
*)
	echo "error: prebuilt binaries are linux/amd64 only (this is $arch)" >&2
	echo "build from source instead: CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o $BIN ." >&2
	exit 1
	;;
esac

if [ "$VERSION" = "latest" ]; then
	url="https://github.com/$REPO/releases/latest/download/$ASSET"
else
	url="https://github.com/$REPO/releases/download/$VERSION/$ASSET"
fi

tmp=$(mktemp -d 2>/dev/null || mktemp -d -t systop)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "downloading $url"
if ! curl -fsSL "$url" -o "$tmp/$ASSET"; then
	echo "error: download failed (no network, or no release published yet)" >&2
	exit 1
fi

chmod 0755 "$tmp/$ASSET"

# Sanity check: it has to be a runnable Linux binary, not an HTML error page.
if ! "$tmp/$ASSET" -v >/dev/null 2>&1; then
	echo "error: downloaded file is not a working $ASSET binary" >&2
	exit 1
fi

if [ "$(id -u)" -eq 0 ]; then
	mkdir -p "$DEST"
	install -m 0755 "$tmp/$ASSET" "$DEST/$BIN"
elif command -v sudo >/dev/null 2>&1; then
	sudo mkdir -p "$DEST"
	sudo install -m 0755 "$tmp/$ASSET" "$DEST/$BIN"
else
	echo "error: need root or sudo to write to $DEST" >&2
	echo "hint: run again with PREFIX=\$HOME/.local (and add ~/.local/bin to PATH)" >&2
	exit 1
fi

echo "installed: $DEST/$BIN ($("$DEST/$BIN" -v 2>/dev/null || echo "version unknown"))"
case ":$PATH:" in
*":$DEST:"*) echo "run: $BIN" ;;
*) echo "note: $DEST is not in PATH, run it as $DEST/$BIN or add the directory to PATH" ;;
esac
