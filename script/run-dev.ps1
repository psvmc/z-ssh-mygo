# 开发模式直接运行 ZLink（go run，不打包）
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $root
go run ./backend @args
exit $LASTEXITCODE
