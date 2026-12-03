#!/usr/bin/env bash
# 启动「主推理模型 + 图片识别」整套本地模型服务。
#
# 与 ./models.sh start 相同，只是强制要求视觉投影器（mmproj）可用：
# Qwen3.6-35B 聊天服务会同时加载 qwen3.6-mmproj-F16.gguf，
# /v1/chat/completions 因而可以直接接收 image_url（base64 data URI）内容。
#
# 用法:
#   ./start-vision-models.sh
#   LLM_CTX=8192 LLM_PARALLEL=1 ./start-vision-models.sh     # 低内存调试
#   LOCAL_MMPROJ_GGUF=/path/to/other-mmproj.gguf ./start-vision-models.sh
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
MODEL_ROOT="${MODEL_ROOT:-/home/adminroot/Downloads/llama-b11753/models}"
VISION_MMPROJ="${LOCAL_MMPROJ_GGUF:-$MODEL_ROOT/qwen3.6-mmproj-F16.gguf}"
LLM_PORT="${LLM_PORT:-8081}"

die() { printf '[FAIL] %s\n' "$*" >&2; exit 1; }

case "${VISION_MMPROJ,,}" in
    ""|none|off|no|0|false|disabled)
        die "LOCAL_MMPROJ_GGUF=$VISION_MMPROJ 表示关闭图片识别；本脚本要求开启"
        ;;
esac
[[ -f "$VISION_MMPROJ" ]] || die "视觉投影器不存在: $VISION_MMPROJ"

# 交给 models.sh 统一处理启动参数，避免两份配置漂移。
export MODEL_ROOT LLM_PORT
export LOCAL_MMPROJ_GGUF="$VISION_MMPROJ"

printf '[INFO] 视觉投影器: %s\n' "$VISION_MMPROJ"
"$SCRIPT_DIR/models.sh" check
"$SCRIPT_DIR/models.sh" start

# 启动后校验：只有 /props 报告 vision=true 才算图片识别真的生效。
if command -v curl >/dev/null 2>&1; then
    if curl -fsS --noproxy '*' --max-time 5 "http://127.0.0.1:$LLM_PORT/props" 2>/dev/null \
        | grep -q '"vision":true'; then
        printf '[ OK ] 图片识别已生效（端口 %s，model=qwen3.6-35b）\n' "$LLM_PORT"
    else
        printf '[WARN] 服务已启动，但 /props 未报告 vision=true，请检查日志：%s/llm.log\n' \
            "${ZHISHU_MODEL_LOG_DIR:-${XDG_STATE_HOME:-$HOME/.local/state}/zhishu/models}" >&2
        exit 1
    fi
fi
