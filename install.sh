#!/bin/sh
# systop installer: installs a GitHub release (latest tag by default).
#
#   curl -fsSL https://raw.githubusercontent.com/REPO/main/install.sh | sh
#
# Environment:
#   VERSION=latest    tag to install ("0.2.0" and "v0.2.0" both work)
#   PREFIX=/usr/local prefix, the binary goes to $PREFIX/bin
#   BIN=systop          file name on this machine
set -eu

REPO="MASHINISTPROJECT/systop"
ASSET="systop"
BIN="${BIN:-systop}"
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

if [ "$VERSION" = "latest" ]; then
	TAG=$(resolve_tag)
	if [ -n "$TAG" ]; then
		# теги в релизах бывают и "0.2.0", и "v0.2.0" — пробуем оба вида
		case "$TAG" in
		v*) urls="https://github.com/$REPO/releases/download/$TAG/$ASSET
https://github.com/$REPO/releases/download/${TAG#v}/$ASSET" ;;
		*) urls="https://github.com/$REPO/releases/download/$TAG/$ASSET
https://github.com/$REPO/releases/download/v$TAG/$ASSET" ;;
		esac
	else
		TAG="latest"
		urls="https://github.com/$REPO/releases/latest/download/$ASSET"
	fi
else
	TAG="$VERSION"
	case "$TAG" in
	v*) urls="https://github.com/$REPO/releases/download/$TAG/$ASSET
https://github.com/$REPO/releases/download/${TAG#v}/$ASSET" ;;
	*) urls="https://github.com/$REPO/releases/download/$TAG/$ASSET
https://github.com/$REPO/releases/download/v$TAG/$ASSET" ;;
	esac
fi

tmp=$(mktemp -d 2>/dev/null || mktemp -d -t systop)
trap 'rm -rf "$tmp"' EXIT INT TERM

got=0
old_ifs=$IFS
IFS='
'
for url in $urls; do
	IFS=$old_ifs
	[ -n "$url" ] || continue
	echo "downloading $TAG: $url"
	if curl -fsSL "$url" -o "$tmp/$ASSET" 2>/dev/null; then
		got=1
		break
	fi
done
IFS=$old_ifs
if [ "$got" != 1 ]; then
	echo "error: cannot download $TAG (no such release, or no network)" >&2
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

echo "installed: $DEST/$BIN ($("$DEST/$BIN" -v 2>/dev/null || echo "version unknown"), release $TAG)"
case ":$PATH:" in
*":$DEST:"*) echo "run: $BIN" ;;
*) echo "note: $DEST is not in PATH, run it as $DEST/$BIN or add the directory to PATH" ;;
esac
