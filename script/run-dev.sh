#!/usr/bin/env bash
# 开发模式直接运行 ZLink（go run，不打包）
set -euo pipefail
cd "$(dirname "$0")/.."
exec go run ./backend "$@"
