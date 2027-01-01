@echo off
setlocal
cd /d "%~dp0.."
go run ./backend %*
exit /b %ERRORLEVEL%
