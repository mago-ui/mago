#!/usr/bin/env bash
# Builds out/dist/mago-spikes-{windows,macos}.zip: step 1 spike binaries for
# amd64 and arm64 (the GPU spike with wgpu-native embedded), on Windows also
# the step 2 Win32 driver test and demo and the step 5 todo example, the
# run-all script and the instructions as README.txt.
set -euo pipefail
cd "$(dirname "$0")/.."
rm -rf out/dist
for os in windows darwin; do
  name=$([ $os = darwin ] && echo macos || echo windows)
  ext=$([ $os = windows ] && echo .exe || true)
  root=out/dist/mago-spikes-$name
  for arch in amd64 arm64; do
    dir=$root/bin/$arch
    mkdir -p "$dir"
    for p in window text raster/cmd/rastershot; do
      CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$dir/$(basename $p)$ext" ./$p
    done
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go test -c -trimpath -o "$dir/raster.test$ext" ./raster
    if [ $os = windows ]; then # steps 2 and 5 from the main module; no macOS driver yet
      (cd .. && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "spikes/$dir/events$ext" ./examples/events &&
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "spikes/$dir/todo$ext" ./examples/todo &&
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go test -c -trimpath -o "spikes/$dir/win32.test$ext" ./internal/platform/win32)
    fi
    [ -d "gpu/lib/${os}_${arch}" ] || gpu/fetch.sh "$os/$arch"
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -tags wgpuembed -o "$dir/gpu$ext" ./gpu
  done
  cp TESTING-WINDOWS-MACOS.md "$root/README.txt"
  if [ $os = windows ]; then
    cp testing/run-all.cmd "$root/"
  else
    cp testing/run-all.sh "$root/"
    chmod +x "$root/run-all.sh" "$root"/bin/*/*
  fi
  (cd out/dist && rm -f "mago-spikes-$name.zip" && zip -qr "mago-spikes-$name.zip" "mago-spikes-$name")
done
ls -la out/dist/*.zip
