#!/bin/sh
# Installs backbone from the locally built release binaries (binaries/)
# into PREFIX (default ~/.local/backbone). Run from a repo checkout:
#   ./install.sh
# Rebuild the binaries first with: make binaries
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
VERSION=$(tr -d '[:space:]' < "$ROOT/VERSION")

OS=$(uname -s)
ARCH=$(uname -m)
case "$OS" in
  Linux) PLATFORM_OS=linux ;;
  Darwin) PLATFORM_OS=macos ;;
  *) echo "install.sh does not support $OS; use install.ps1 on Windows" >&2; exit 1 ;;
esac
case "$ARCH" in
  x86_64|amd64) PLATFORM_ARCH=x64 ;;
  arm64|aarch64) PLATFORM_ARCH=arm64 ;;
  *) echo "unsupported architecture: $ARCH" >&2; exit 1 ;;
esac
PLATFORM="$PLATFORM_OS-$PLATFORM_ARCH"

SRC="$ROOT/binaries/$PLATFORM"
ADAPTERS_SRC="$ROOT/binaries/adapters/$PLATFORM"
if [ ! -d "$SRC" ] || [ ! -d "$ADAPTERS_SRC" ]; then
  echo "no release binaries at $SRC / $ADAPTERS_SRC" >&2
  echo "build them first: make binaries" >&2
  exit 1
fi

PREFIX=${PREFIX:-"$HOME/.local/backbone"}
case "$PREFIX" in
  ""|"/") echo "refusing to install into '$PREFIX'" >&2; exit 1 ;;
esac
if [ "$PREFIX" = "$ROOT" ]; then
  echo "refusing to install over the repository root" >&2
  exit 1
fi

rm -rf "$PREFIX"
mkdir -p "$PREFIX/adapters"
cp -R "$SRC"/. "$PREFIX"/
cp -R "$ADAPTERS_SRC"/. "$PREFIX/adapters"/
find "$PREFIX" -type f \( -name 'backbone' -o -name 'adapter-bridge' -o -name 'backbone-adapter-*' \) -exec chmod +x {} +

echo "installed backbone $VERSION ($PLATFORM) to $PREFIX"
echo "add it to your PATH: export PATH=\"$PREFIX:\$PATH\""
