# The manual test kit on Windows: runs the automatic tests, opens the
# programs one by one and packs the logs and the answers into results.zip.
# -Auto opens every program for a few seconds and fails if one ends by
# itself: CI checks the kit so.
param([switch]$Auto)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$bin = Join-Path $PSScriptRoot "bin\$arch"
$out = Join-Path $PSScriptRoot 'results'
$summary = Join-Path $out 'summary.txt'
if (Test-Path $out) { Remove-Item -Recurse -Force $out }
New-Item -ItemType Directory $out | Out-Null
$failed = $false

function Note($s) { Write-Host "  $s"; Add-Content -Encoding UTF8 $summary $s }

# Starts a program with its output in results\<name>.log and .out.txt.
function Start-Logged($name, $exe, $arguments) {
    $o = @{ FilePath = (Join-Path $bin $exe); PassThru = $true; WorkingDirectory = $bin; NoNewWindow = $true
        RedirectStandardOutput = (Join-Path $out "$name.out.txt"); RedirectStandardError = (Join-Path $out "$name.log") }
    if ($arguments) { $o.ArgumentList = $arguments }
    $p = Start-Process @o
    $null = $p.Handle # without it ExitCode stays empty
    return $p
}

function Test-Auto($name, $exe, $arguments) {
    $p = Start-Logged $name $exe $arguments
    if (-not $p.WaitForExit(180000)) { $p.Kill(); Note "${name}: FAIL, timeout"; $script:failed = $true; return }
    if ($p.ExitCode -eq 0) { Note "${name}: ok" } else { Note "${name}: FAIL, exit code $($p.ExitCode)"; $script:failed = $true }
}

function Test-Manual($step, $name, $exe, $title) {
    Write-Host ''
    Write-Host "[$step] $title" -ForegroundColor Cyan
    if ($Auto) {
        $p = Start-Logged $name $exe $null
        if ($p.WaitForExit(8000)) { Note "${name}: FAIL, ended by itself, exit code $($p.ExitCode)"; $script:failed = $true }
        else { $p.Kill(); Note "${name}: opened" }
        return
    }
    Write-Host "  Выполните раздел $step из README.txt, отмечайте ответы в answers.txt, затем закройте окно."
    Read-Host '  Нажмите Enter, чтобы открыть программу' | Out-Null
    $p = Start-Logged $name $exe $null
    $p.WaitForExit()
    Note "${name}: exit code $($p.ExitCode)"
    if ($p.ExitCode -ne 0) { Write-Host '  Программа завершилась с ошибкой: это записано в логи, продолжайте.' -ForegroundColor Yellow }
}

Write-Host '[0] Сведения о системе и автоматические тесты (до минуты)' -ForegroundColor Cyan
Write-Host '  На экране будут появляться и исчезать окна: не трогайте мышь и клавиатуру.'
Get-Content version.txt | Add-Content -Encoding UTF8 $summary
$os = Get-CimInstance Win32_OperatingSystem
Note "$($os.Caption) $($os.Version), $arch"
Get-CimInstance Win32_Processor | ForEach-Object { Note $_.Name }
Get-CimInstance Win32_VideoController | ForEach-Object { Note "$($_.Name), $($_.CurrentHorizontalResolution)x$($_.CurrentVerticalResolution) $($_.CurrentRefreshRate) Hz" }
Test-Auto 'win32-test' 'driver.test.exe' '-test.v'
$env:MAGO_SECRET_LIVE = '1'
Test-Auto 'secret-test' 'secret.test.exe' '-test.v'

if (-not $Auto) { Start-Process notepad.exe (Join-Path $PSScriptRoot 'answers.txt') }
Test-Manual 1 'events' 'events.exe' 'Окно, мышь, клавиатура, ввод на японском и китайском'
Test-Manual 2 'gallery' 'gallery.exe' 'Галерея компонентов, свой заголовок, перетаскивание'
Test-Manual 3 'dialogs' 'dialogs.exe' 'Системные диалоги файлов'
Test-Manual 4 'hello' 'hello.exe' 'Программа, собранная командой mago build'

Write-Host ''
if (-not $Auto) { Read-Host 'Сохраните answers.txt (Ctrl+S) и нажмите Enter' | Out-Null }
Copy-Item answers.txt $out
Compress-Archive -Force -Path (Join-Path $out '*') -DestinationPath results.zip
Write-Host 'Готово. Пришлите файл results.zip из этой папки.' -ForegroundColor Green
if ($Auto -and $failed) { exit 1 }
