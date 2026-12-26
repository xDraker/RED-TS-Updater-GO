@echo off
setlocal
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0builder\Compilar.ps1" %*
set "rc=%errorlevel%"
if not "%rc%"=="0" echo Error de compilacion: %rc%
pause
exit /b %rc%
