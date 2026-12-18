#!/usr/bin/env bash
# 部署前端静态产物到 /opt/yingce/web，并自动把提示词库/灵感外链图片落到本地。
#
# 用法（服务器上，先把新 dist 解压到 staging 目录，例如 /opt/yingce/web-staging）：
#   bash scripts/deploy-web.sh /opt/yingce/web-staging
set -euo pipefail

STAGE="${1:-/opt/yingce/web-staging}"
WEB_ROOT="${2:-/opt/yingce/web}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
LOCALIZE="${LOCALIZE_SCRIPT:-$SCRIPT_DIR/localize-remote-images.py}"

if [ ! -f "$STAGE/index.html" ]; then
    echo "staging dir has no index.html: $STAGE" >&2
    exit 1
fi
if [ ! -f "$LOCALIZE" ]; then
    echo "localize script not found: $LOCALIZE" >&2
    exit 1
fi

mkdir -p "$WEB_ROOT" "$WEB_ROOT/remote-images"
# 保留已下载的 remote-images 缓存，避免每次部署都重新下载上千张图
rsync -a --delete --exclude 'remote-images/' "$STAGE"/ "$WEB_ROOT"/
chmod -R a+rX "$WEB_ROOT/remote-images" "$WEB_ROOT/assets" 2>/dev/null || true

rc=0
/usr/bin/python3 "$LOCALIZE" --root "$WEB_ROOT" || rc=$?
if [ "$rc" -eq 2 ]; then
    echo "部分外链图片抓取失败（详见 $WEB_ROOT/remote-images/failures.json），其余已本地化"
elif [ "$rc" -ne 0 ]; then
    exit "$rc"
fi