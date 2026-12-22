@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0"
echo.
echo   邮迹  Postmark Ledger  ·  本机演示
echo.
echo   请在浏览器打开 http://localhost:8094/
echo   登录页提供管理员和普通成员两组演示账号。
echo   本模式使用临时数据，关闭窗口后清空。请勿录入真实资料。
echo.
"postmark.exe" -addr 127.0.0.1:8094 -demo -web "web"
if errorlevel 1 pause
