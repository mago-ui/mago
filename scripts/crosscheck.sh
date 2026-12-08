#!/usr/bin/env bash
# Cross-checks the module for every supported GOOS/GOARCH from a single machine:
#   1. no non-standard package in the dependency tree (including tests) uses cgo;
#   2. `go build` and `go vet` pass with CGO_ENABLED=0.
#
# Usage: scripts/crosscheck.sh [goos/goarch ...]   (default: all targets below)
#        MODULE=spikes scripts/crosscheck.sh       (check a nested module)
set -euo pipefail

cd "$(dirname "$0")/../${MODULE:-.}"

targets=(
	windows/amd64
	windows/arm64
	darwin/amd64
	darwin/arm64
	linux/amd64
	linux/arm64
)
if [ $# -gt 0 ]; then
	targets=("$@")
fi

# Packages whose cgo code is an optional backend: with CGO_ENABLED=0 the
# library switches to a pure-Go path, which step 2 builds and vets.
#   purego/internal/cgo: purego's real-cgo mode; without cgo it uses its own
#   internal/fakecgo to call dlopen'ed code.
allowed_cgo=(
	github.com/ebitengine/purego/internal/cgo
)

failed=0
for target in "${targets[@]}"; do
	goos=${target%/*}
	goarch=${target#*/}
	echo "==> $goos/$goarch"

	# With CGO_ENABLED=1 files guarded by the "cgo" build tag are included, so
	# any `import "C"` shows up in CgoFiles. The standard library is excluded:
	# it always has a pure-Go fallback (net, os/user, runtime/cgo).
	cgo_pkgs=$(CGO_ENABLED=1 GOOS=$goos GOARCH=$goarch go list -deps -test \
		-f '{{if and (not .Standard) (or .CgoFiles .CFiles .CXXFiles .MFiles .SwigFiles)}}{{.ImportPath}}{{end}}' ./... |
		grep -vxF -f <(printf '%s\n' "${allowed_cgo[@]}") || true)
	if [ -n "$cgo_pkgs" ]; then
		echo "error: packages using cgo for $goos/$goarch:" >&2
		echo "$cgo_pkgs" | sed 's/^/  /' >&2
		failed=1
	fi

	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build ./... || failed=1
	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go vet ./... || failed=1
done

if [ "$failed" -ne 0 ]; then
	echo "crosscheck: FAILED" >&2
	exit 1
fi
echo "crosscheck: OK (${#targets[@]} targets)"
