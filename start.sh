#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

echo "[RelayHub] 启动中..."
echo "首次启动会在终端打印初始管理员密码，请记录。"
echo

# 优先使用本地构建的二进制
if [ -x ./relayhub ]; then
    exec ./relayhub "$@"
fi

# 否则使用 go run
if command -v go >/dev/null 2>&1; then
    if [ ! -d web/dist ]; then
        echo "[RelayHub] 前端未构建，正在构建..."
        (cd web && npm ci || npm install) && (cd web && npm run build)
    fi
    exec go run . "$@"
fi

echo "[RelayHub] 未找到 relayhub 二进制或 go 命令"
echo "请先执行：make build"
exit 1
