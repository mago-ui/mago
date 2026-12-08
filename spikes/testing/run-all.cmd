@echo off
rem Mago step 1 spikes: runs every check and packs the results into results.zip.
setlocal
cd /d "%~dp0"
set ARCH=amd64
if /I "%PROCESSOR_ARCHITECTURE%"=="ARM64" set ARCH=arm64
set BIN=bin\%ARCH%
if exist results rmdir /s /q results
mkdir results

echo [0/5] System info
powershell -NoProfile -Command "Get-CimInstance Win32_OperatingSystem | Format-List Caption,Version,OSArchitecture; Get-CimInstance Win32_Processor | Format-List Name,NumberOfCores,NumberOfLogicalProcessors; Get-CimInstance Win32_VideoController | Format-List Name,DriverVersion,CurrentHorizontalResolution,CurrentVerticalResolution,CurrentRefreshRate" > results\system.txt 2>&1
echo arch=%ARCH% >> results\system.txt

echo.
echo [1/5] Window, automatic: opens for 15 seconds and closes by itself.
%BIN%\window.exe -timeout 15s > results\window-auto.log 2>&1

echo.
echo [2/5] Window, by hand. A window opens now. Please:
echo   - resize it by dragging an edge;
echo   - if you have a second monitor with another scale, drag it there;
echo   - optionally change Display scale in Settings while it is open;
echo   - close it with the X button.
pause
%BIN%\window.exe > results\window-manual.log 2>&1

echo.
echo [3/5] Text: renders sample paragraphs to PNG (a few seconds, first run indexes fonts).
%BIN%\text.exe -out results\text > results\text.log 2>&1

echo.
echo [4/5] Software renderer: one 1920x1080 frame to PNG, then tests and benchmarks (1-2 minutes).
%BIN%\rastershot.exe -out results\raster.png > results\raster.log 2>&1
%BIN%\raster.test.exe -test.v -test.bench . -test.benchmem > results\raster-bench.txt 2>&1

echo.
echo [5/5] Packing results.zip
powershell -NoProfile -Command "Compress-Archive -Force -Path results\* -DestinationPath results.zip"
echo.
echo Done. Send results.zip back.
pause
