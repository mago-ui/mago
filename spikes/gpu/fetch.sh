#!/usr/bin/env bash
# Downloads the wgpu-native release used by spike 1.2 into gpu/lib/.
# Needs gh (GitHub CLI). The library is not committed: it is ~9 MB per OS.
set -euo pipefail
VERSION=v29.0.1.1
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)  ASSET=wgpu-linux-x86_64-release.zip  LIB=libwgpu_native.so ;;
  Linux-aarch64) ASSET=wgpu-linux-aarch64-release.zip LIB=libwgpu_native.so ;;
  Darwin-arm64)  ASSET=wgpu-macos-aarch64-release.zip LIB=libwgpu_native.dylib ;;
  Darwin-x86_64) ASSET=wgpu-macos-x86_64-release.zip  LIB=libwgpu_native.dylib ;;
  *) echo "unsupported: $(uname -s)-$(uname -m); on Windows take wgpu-windows-x86_64-msvc-release.zip" >&2; exit 1 ;;
esac
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
gh release download "$VERSION" -R gfx-rs/wgpu-native -p "$ASSET" -D "$tmp"
unzip -q -o "$tmp/$ASSET" -d "$tmp/x"
mkdir -p lib
cp "$tmp/x/lib/$LIB" lib/
echo "gpu/lib/$LIB ($VERSION)"
