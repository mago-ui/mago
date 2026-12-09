#!/bin/bash
# Mago step 1 spikes: runs every check and packs the results into results.zip.
set -u
cd "$(dirname "$0")"
case "$(uname -m)" in arm64) ARCH=arm64 ;; *) ARCH=amd64 ;; esac
BIN=bin/$ARCH
xattr -dr com.apple.quarantine . 2>/dev/null
rm -rf results && mkdir results

echo "[0/8] System info"
{ sw_vers; echo "arch=$ARCH"; sysctl -n machdep.cpu.brand_string hw.ncpu hw.memsize;
  system_profiler SPDisplaysDataType 2>/dev/null | grep -E 'Chipset|Type:|Resolution|Retina|Refresh|Main Display|Metal';
  defaults read com.apple.HIToolbox AppleEnabledInputSources 2>/dev/null | grep -E 'InputSourceKind|Input Mode|KeyboardLayout Name' ; } > results/system.txt 2>&1

echo
echo "[1/8] 1.1 Window, automatic: opens for 15 seconds and closes by itself."
$BIN/window -timeout 15s > results/window-auto.log 2>&1

echo
echo "[2/8] 1.1 Window, by hand. A window opens now. Please:"
echo "  - resize it by dragging an edge;"
echo "  - if you have a second display (or a Retina + external one), drag it there;"
echo "  - close it with the red button."
read -r -p "Press Enter to open the window..."
$BIN/window > results/window-manual.log 2>&1

echo
echo "[3/8] 1.3 Software renderer in a window: 1600x900 M3 screen, 15 seconds."
$BIN/window -scene m3 -w 1600 -h 900 -timeout 15s > results/window-m3.log 2>&1

echo
echo "[4/8] 1.2 GPU (wgpu-native + Metal, embedded): 15 seconds, then 10 seconds with 2000 rectangles."
$BIN/gpu -timeout 15s > results/gpu.log 2>&1
$BIN/gpu -rects 2000 -timeout 10s > results/gpu-2000.log 2>&1

echo
echo "[5/8] 1.5 IME, by hand. A text field opens now. See README.txt, section \"IME\"."
echo "  Type Japanese (nihongo + Space + Return) and Chinese (zhongwen + Space),"
echo "  switching input sources with Ctrl+Space or the Globe key. Then close the window."
read -r -p "Press Enter to open the field..."
$BIN/window -scene ime -w 720 -h 400 > results/ime.log 2>&1

echo
echo "[6/8] 1.4 Text: renders sample paragraphs to PNG (a few seconds, first run indexes fonts)."
$BIN/text -out results/text > results/text.log 2>&1

echo
echo "[7/8] 1.3 Software renderer: one 1920x1080 frame to PNG, then tests and benchmarks (1-2 minutes)."
$BIN/rastershot -out results/raster.png > results/raster.log 2>&1
$BIN/raster.test -test.v -test.bench . -test.benchmem > results/raster-bench.txt 2>&1

echo
echo "[8/8] Packing results.zip"
rm -f results.zip && zip -qr results.zip results
echo "Done. Send results.zip back."
