#!/bin/bash
# Mago step 1 spikes: runs every check and packs the results into results.zip.
set -u
cd "$(dirname "$0")"
case "$(uname -m)" in arm64) ARCH=arm64 ;; *) ARCH=amd64 ;; esac
BIN=bin/$ARCH
xattr -dr com.apple.quarantine . 2>/dev/null
rm -rf results && mkdir results

echo "[0/5] System info"
{ sw_vers; echo "arch=$ARCH"; sysctl -n machdep.cpu.brand_string hw.ncpu hw.memsize;
  system_profiler SPDisplaysDataType 2>/dev/null | grep -E 'Chipset|Type:|Resolution|Retina|Refresh|Main Display|Metal'; } > results/system.txt 2>&1

echo
echo "[1/5] Window, automatic: opens for 15 seconds and closes by itself."
$BIN/window -timeout 15s > results/window-auto.log 2>&1

echo
echo "[2/5] Window, by hand. A window opens now. Please:"
echo "  - resize it by dragging an edge;"
echo "  - if you have a second display (or a Retina + external one), drag it there;"
echo "  - close it with the red button."
read -r -p "Press Enter to open the window..."
$BIN/window > results/window-manual.log 2>&1

echo
echo "[3/5] Text: renders sample paragraphs to PNG (a few seconds, first run indexes fonts)."
$BIN/text -out results/text > results/text.log 2>&1

echo
echo "[4/5] Software renderer: one 1920x1080 frame to PNG, then tests and benchmarks (1-2 minutes)."
$BIN/rastershot -out results/raster.png > results/raster.log 2>&1
$BIN/raster.test -test.v -test.bench . -test.benchmem > results/raster-bench.txt 2>&1

echo
echo "[5/5] Packing results.zip"
rm -f results.zip && zip -qr results.zip results
echo "Done. Send results.zip back."
