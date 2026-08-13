#!/usr/bin/env bash
set -euo pipefail

REPO="Samsung/netcoredbg"
VERSION="${DAP_NETCOREDBG_VERSION:-3.2.0-1092}"
INSTALL_DIR="${DAP_NETCOREDBG_INSTALL_DIR:-$HOME/.dap-cli/netcoredbg}"

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH" >&2
    exit 1
    ;;
esac

case "$OS-$ARCH" in
  linux-amd64)
    ASSET="netcoredbg-linux-amd64.tar.gz"
    SHA256="080eb3b2d2152465f599d3b33d1ee6e747794e11cc0a3773ec689f5e5f2c5afa"
    ;;
  linux-arm64)
    ASSET="netcoredbg-linux-arm64.tar.gz"
    SHA256="065ff49badec8a695dbea2de6ab6a330c774a191e426a217ab8cc05250627ccb"
    ;;
  darwin-arm64)
    ASSET="netcoredbg-osx-arm64.zip"
    SHA256="f4fa33b3ff874910cc184b4bb3b9c56d0abdf5c6521cee0b144d7c6e4a6e59ea"
    ;;
  darwin-amd64)
    echo "Official netcoredbg releases do not currently provide a macOS amd64 binary." >&2
    echo "Build netcoredbg from source or use an arm64 macOS host." >&2
    exit 1
    ;;
  *)
    echo "Unsupported platform: $OS-$ARCH" >&2
    echo "Windows users can download netcoredbg-win64.zip from https://github.com/$REPO/releases/latest" >&2
    exit 1
    ;;
esac

if [ "$VERSION" != "3.2.0-1092" ]; then
  echo "Unsupported netcoredbg version $VERSION: this installer only has checksums for 3.2.0-1092." >&2
  exit 1
fi

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT
ARCHIVE="$TMP_DIR/$ASSET"
EXTRACT_DIR="$TMP_DIR/extracted"
URL="https://github.com/$REPO/releases/download/$VERSION/$ASSET"

echo "Downloading $ASSET ($VERSION)..."
curl -fsSL "$URL" -o "$ARCHIVE"
if command -v sha256sum >/dev/null 2>&1; then
  printf '%s  %s\n' "$SHA256" "$ARCHIVE" | sha256sum --check --status
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$ARCHIVE" | awk '{print $1}')
  [ "$actual" = "$SHA256" ] || { echo "SHA-256 verification failed for $ASSET" >&2; exit 1; }
else
  echo "sha256sum or shasum is required to verify the download." >&2
  exit 1
fi
mkdir -p "$EXTRACT_DIR"
case "$ASSET" in
  *.tar.gz) tar -xzf "$ARCHIVE" -C "$EXTRACT_DIR" ;;
  *.zip)
    if ! command -v unzip >/dev/null 2>&1; then
      echo "unzip is required to install $ASSET" >&2
      exit 1
    fi
    unzip -q "$ARCHIVE" -d "$EXTRACT_DIR"
    ;;
esac

BINARY=$(find "$EXTRACT_DIR" -type f -name netcoredbg -print -quit)
if [ -z "$BINARY" ]; then
  echo "The downloaded archive did not contain netcoredbg." >&2
  exit 1
fi
rm -rf "$INSTALL_DIR"
mkdir -p "$INSTALL_DIR"
cp -a "$(dirname "$BINARY")/." "$INSTALL_DIR/"
chmod +x "$INSTALL_DIR/netcoredbg"

"$INSTALL_DIR/netcoredbg" --version
echo "Installed netcoredbg to $INSTALL_DIR/netcoredbg"
