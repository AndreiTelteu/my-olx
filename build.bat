@echo off
rem build.bat - one-click Windows build entry for OLX Native.
rem
rem The build itself lives in scripts\build.ps1 (gofmt/vet/test, icon
rem resources, version stamp, smoke test) and writes bin\olx-native.exe.
rem This wrapper only finds the right PowerShell, forwards the arguments
rem and propagates the exit code, so there is a single build implementation.
rem
rem Usage:
rem   build.bat
rem   build.bat -SkipTests
rem   build.bat -Version 0.6.0 -SkipTests
rem   build.bat -Output bin\olx-native-dev.exe
setlocal EnableExtensions

set "ROOT=%~dp0"

where go >nul 2>nul
if errorlevel 1 (
    echo [build] Go was not found in PATH. Install a Go toolchain and retry.
    exit /b 1
)

rem Prefer PowerShell 7 when installed; Windows PowerShell 5.1 works too.
set "PS=powershell"
where pwsh >nul 2>nul
if not errorlevel 1 set "PS=pwsh"

"%PS%" -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\build.ps1" %*
set "CODE=%ERRORLEVEL%"

if not "%CODE%"=="0" (
    echo.
    echo [build] FAILED with exit code %CODE%.
)

exit /b %CODE%
