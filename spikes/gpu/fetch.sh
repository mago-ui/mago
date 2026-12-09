#!/usr/bin/env bash
# Downloads the wgpu-native release used by spike 1.2 into
# gpu/lib/<goos>_<goarch>/. Needs gh (GitHub CLI). Libraries are not committed.
#
#   gpu/fetch.sh              # this machine
#   gpu/fetch.sh windows/amd64
#   gpu/fetch.sh all          # every target the spikes are built for
#
# Windows x64 uses the MinGW (gnu) build: it needs only system DLLs and the
# UCRT that ships with Windows 10+. The MSVC build also needs
# VCRUNTIME140.dll, which a fresh Windows may lack; for ARM64 only an MSVC
# build exists.
set -euo pipefail
VERSION=v29.0.1.1
cd "$(dirname "$0")"

fetch() {
  local goos=$1 goarch=$2 asset lib
  case "$goos/$goarch" in
    linux/amd64)   asset=wgpu-linux-x86_64-release.zip;         lib=libwgpu_native.so ;;
    linux/arm64)   asset=wgpu-linux-aarch64-release.zip;        lib=libwgpu_native.so ;;
    darwin/amd64)  asset=wgpu-macos-x86_64-release.zip;         lib=libwgpu_native.dylib ;;
    darwin/arm64)  asset=wgpu-macos-aarch64-release.zip;        lib=libwgpu_native.dylib ;;
    windows/amd64) asset=wgpu-windows-x86_64-gnu-release.zip;   lib=wgpu_native.dll ;;
    windows/arm64) asset=wgpu-windows-aarch64-msvc-release.zip; lib=wgpu_native.dll ;;
    *) echo "unsupported target $goos/$goarch" >&2; return 1 ;;
  esac
  local tmp
  tmp=$(mktemp -d)
  gh release download "$VERSION" -R gfx-rs/wgpu-native -p "$asset" -D "$tmp"
  unzip -q -o "$tmp/$asset" -d "$tmp/x"
  mkdir -p "lib/${goos}_${goarch}"
  cp "$tmp/x/lib/$lib" "lib/${goos}_${goarch}/"
  echo "gpu/lib/${goos}_${goarch}/$lib ($VERSION)"
}

target=${1:-$(go env GOOS)/$(go env GOARCH)}
if [ "$target" = all ]; then
  for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
    fetch "${t%/*}" "${t#*/}"
  done
else
  fetch "${target%/*}" "${target#*/}"
fi
