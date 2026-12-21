@echo off
rem Starts run.ps1; its messages are in Russian, which batch files do not hold well.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" %*
if not "%1"=="-Auto" pause
