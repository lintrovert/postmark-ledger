@echo off
setlocal
chcp 65001 >nul
if not defined POSTMARK_TEST_PHP set "POSTMARK_TEST_PHP=D:\xampp\php\php.exe"
"%POSTMARK_TEST_PHP%" -d extension=gd -d extension=sodium "%~dp0tests\letter-ai-storage.php" --preview
set "result=%errorlevel%"
if not "%result%"=="0" pause
exit /b %result%
