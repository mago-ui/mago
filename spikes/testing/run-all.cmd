@echo off
rem Mago step 1 spikes: runs every check and packs the results into results.zip.
setlocal
cd /d "%~dp0"
set ARCH=amd64
if /I "%PROCESSOR_ARCHITECTURE%"=="ARM64" set ARCH=arm64
set BIN=bin\%ARCH%
if exist results rmdir /s /q results
mkdir results

echo [0/8] System info
powershell -NoProfile -Command "Get-CimInstance Win32_OperatingSystem | Format-List Caption,Version,OSArchitecture; Get-CimInstance Win32_Processor | Format-List Name,NumberOfCores,NumberOfLogicalProcessors; Get-CimInstance Win32_VideoController | Format-List Name,DriverVersion,CurrentHorizontalResolution,CurrentVerticalResolution,CurrentRefreshRate; Get-WinUserLanguageList | Format-List LanguageTag,InputMethodTips" > results\system.txt 2>&1
echo arch=%ARCH% >> results\system.txt

echo.
echo [1/8] 1.1 Window, automatic: opens for 15 seconds and closes by itself.
%BIN%\window.exe -timeout 15s > results\window-auto.log 2>&1

echo.
echo [2/8] 1.1 Window, by hand. A window opens now. Please:
echo   - resize it by dragging an edge;
echo   - if you have a second monitor with another scale, drag it there;
echo   - optionally change Display scale in Settings while it is open;
echo   - close it with the X button.
pause
%BIN%\window.exe > results\window-manual.log 2>&1

echo.
echo [2b/8] 1.1 The same window, frames shown through Direct3D/DXGI like the GPU window (-present dxgi). Please:
echo   - watch the square right after the window opens;
echo   - drag an edge, stop moving the mouse but keep the button pressed:
echo     does the square keep moving?
echo   - close it with the X button.
pause
%BIN%\window.exe -present dxgi > results\window-manual-dxgi.log 2>&1

echo.
echo [3/8] 1.3 Software renderer in a window: 1600x900 M3 screen, 15 seconds.
%BIN%\window.exe -scene m3 -w 1600 -h 900 -timeout 15s > results\window-m3.log 2>&1

echo.
echo [4/8] 1.2 GPU (wgpu-native, embedded): 15 seconds, then 10 seconds with 2000 rectangles.
%BIN%\gpu.exe -timeout 15s > results\gpu.log 2>&1
%BIN%\gpu.exe -rects 2000 -timeout 10s > results\gpu-2000.log 2>&1

echo.
echo [5/8] 1.5 IME, by hand. A text field opens now. See README.txt, section "IME".
echo   Type Japanese (e.g. nihongo + Space + Enter) and Chinese (zhongwen + Space),
echo   switching input languages with Win+Space. Then close the window.
pause
%BIN%\window.exe -scene ime -w 720 -h 400 > results\ime.log 2>&1

echo.
echo [5b/8] 1.5 The same field, frames shown through Direct3D/DXGI (-present dxgi).
echo   Is the field visible right after the window opens? Type a few characters
echo   in Japanese or Chinese, then close the window.
pause
%BIN%\window.exe -scene ime -w 720 -h 400 -present dxgi > results\ime-dxgi.log 2>&1

echo.
echo [6/8] 1.4 Text: renders sample paragraphs to PNG (a few seconds, first run indexes fonts).
%BIN%\text.exe -out results\text > results\text.log 2>&1

echo.
echo [7/8] 1.3 Software renderer: one 1920x1080 frame to PNG, then tests and benchmarks (1-2 minutes).
%BIN%\rastershot.exe -out results\raster.png > results\raster.log 2>&1
%BIN%\raster.test.exe -test.v -test.bench . -test.benchmem > results\raster-bench.txt 2>&1

echo.
echo [8/8] Packing results.zip
powershell -NoProfile -Command "Compress-Archive -Force -Path results\* -DestinationPath results.zip"
echo.
echo Done. Send results.zip back.
pause
