#!/bin/bash
# The manual test kit on macOS: runs the automatic tests, opens the
# programs one by one and packs the logs and the answers into results.zip.
# --auto opens every program for a few seconds and fails if one ends by
# itself: CI checks the kit so. Written for the bash 3.2 of macOS.
set -u
cd "$(dirname "$0")" || exit 1
AUTO=0
[ "${1:-}" = "--auto" ] && AUTO=1
case "$(uname -m)" in arm64) ARCH=arm64 ;; *) ARCH=amd64 ;; esac
BIN=bin/$ARCH
FAILED=0
xattr -dr com.apple.quarantine . 2>/dev/null
chmod +x "$BIN"/* "$BIN"/Hello.app/Contents/MacOS/* 2>/dev/null
rm -rf results && mkdir results
touch results/.started

note() { echo "  $1"; echo "$1" >> results/summary.txt; }

auto() { # name, program, arguments: a test that ends by itself
  local name=$1; shift
  "$@" > "results/$name.log" 2>&1
  local code=$?
  if [ $code = 0 ]; then note "$name: ok"; else note "$name: FAIL, exit code $code"; FAILED=1; fi
}

manual() { # step, name, title, program
  local step=$1 name=$2 title=$3 code
  shift 3
  echo
  echo "[$step] $title"
  if [ $AUTO = 1 ]; then
    "$@" > "results/$name.log" 2>&1 &
    local pid=$!
    sleep 8
    if kill -0 $pid 2>/dev/null; then
      kill $pid; wait $pid 2>/dev/null; note "$name: opened"
    else
      wait $pid; note "$name: FAIL, ended by itself, exit code $?"; FAILED=1
    fi
    return
  fi
  echo "  Выполните раздел $step из README.txt, отмечайте ответы в answers.txt, затем закройте окно."
  read -r -p "  Нажмите Enter, чтобы открыть программу... "
  "$@" > "results/$name.log" 2>&1
  code=$?
  note "$name: exit code $code"
  [ $code = 0 ] || echo "  Программа завершилась с ошибкой: это записано в логи, продолжайте."
}

echo "[0] Сведения о системе и автоматические тесты (до минуты)"
echo "  На экране будут появляться и исчезать окна: не трогайте мышь и клавиатуру."
cat version.txt >> results/summary.txt
note "macOS $(sw_vers -productVersion) ($(sw_vers -buildVersion)), $ARCH, $(sysctl -n machdep.cpu.brand_string)"
system_profiler SPDisplaysDataType 2>/dev/null | grep -E 'Chipset|Resolution|UI Looks like|Main Display' >> results/summary.txt
auto cocoa-test "$BIN/driver.test" -test.v
MAGO_SECRET_LIVE=1 auto secret-test "$BIN/secret.test" -test.v

[ $AUTO = 1 ] || open -e answers.txt
manual 1 events "Окно, мышь, клавиатура, ввод на японском и китайском" "$BIN/events"
manual 2 gallery "Галерея компонентов, меню, перетаскивание" "$BIN/gallery"
manual 3 dialogs "Системные диалоги файлов" "$BIN/dialogs"
if [ $AUTO = 1 ]; then
  manual 4 hello "Программа, собранная командой mago build" "$BIN/Hello.app/Contents/MacOS/hello"
else # as from the Finder: the bundle's icon and name
  manual 4 hello "Программа, собранная командой mago build" open -W -n "$BIN/Hello.app"
fi

echo
[ $AUTO = 1 ] || read -r -p "Сохраните answers.txt (Cmd+S) и нажмите Enter... "
cp answers.txt results/
# Crash reports of these programs made during the run.
find "$HOME/Library/Logs/DiagnosticReports" -newer results/.started \
  \( -name 'events*' -o -name 'gallery*' -o -name 'dialogs*' -o -name 'hello*' -o -name 'driver*' -o -name 'secret*' \) \
  -exec cp {} results/ \; 2>/dev/null
rm -f results/.started results.zip
zip -qr results.zip results
echo "Готово. Пришлите файл results.zip из этой папки."
[ $AUTO = 0 ] || exit $FAILED
