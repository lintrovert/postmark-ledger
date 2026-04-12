@echo off
setlocal
powershell.exe -NoProfile -ExecutionPolicy RemoteSigned -File "%~dp0scripts\local-services.ps1" -Action stop
set "result=%errorlevel%"
pause
exit /b %result%
