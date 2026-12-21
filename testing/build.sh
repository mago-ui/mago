#!/usr/bin/env bash
# Builds testing/out/mago-test-{windows,macos}.zip, for amd64 and arm64:
# the drivers' and the secret store's tests, the programs to try by hand,
# the run script, the instructions and the form for the answers.
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd .. && pwd)
out=$root/testing/out
rm -rf "$out"
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export CGO_ENABLED=0

commit=$(git rev-parse --short HEAD)
[ -z "$(git status --porcelain --untracked-files=no)" ] || commit="$commit с незакоммиченными изменениями"
version="Mago $commit, $(go env GOVERSION), $(date -u +%Y-%m-%d)"

(cd "$root" && go build -o "$tmp/mago" ./cmd/mago)
(cd "$tmp" && ./mago new -mago "$root" -id com.example.hello example.org/hello > /dev/null)

for os in windows darwin; do
  if [ $os = windows ]; then name=windows ext=.exe driver=win32; else name=macos ext='' driver=cocoa; fi
  kit=$out/mago-test-$name
  for arch in amd64 arm64; do
    bin=$kit/bin/$arch
    mkdir -p "$bin"
    export GOOS=$os GOARCH=$arch
    for p in ./examples/events ./examples/gallery ./testing/dialogs; do
      (cd "$root" && go build -trimpath -ldflags "-s -w" -o "$bin/$(basename "$p")$ext" "$p")
    done
    (cd "$root" && go test -c -trimpath -o "$bin/driver.test$ext" "./internal/platform/$driver" &&
      go test -c -trimpath -o "$bin/secret.test$ext" ./secret)
    unset GOOS GOARCH
    (cd "$tmp/hello" && "$tmp/mago" build -os $os -arch $arch -o "$tmp/dist" > /dev/null)
    cp -R "$tmp/dist/$os-$arch/." "$bin/"
  done
  if [ $os = windows ]; then # Notepad and PowerShell 5: a byte order mark, CRLF
    text() { { printf '\xef\xbb\xbf'; sed 's/\r$//; s/$/\r/' "$1"; } > "$2"; }
    sed 's/\r$//; s/$/\r/' run.cmd > "$kit/run.cmd"
    text run.ps1 "$kit/run.ps1"
  else
    text() { cp "$1" "$2"; }
    cp run.sh "$kit/"
    chmod +x "$kit/run.sh"
  fi
  text README.md "$kit/README.txt"
  text answers.txt "$kit/answers.txt"
  echo "$version" > "$tmp/version" && text "$tmp/version" "$kit/version.txt"
  (cd "$out" && zip -qr "mago-test-$name.zip" "mago-test-$name")
done
ls -lh "$out"/*.zip
