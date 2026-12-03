#!/usr/bin/env bash
# 关闭「主推理模型 + 图片识别」整套本地模型服务（chat/vision、embedding、rerank）。
#
# 只会停止命令行里引用了对应 GGUF 文件的 llama-server 进程，
# 不会误杀机器上其它 llama.cpp 实例。
#
# 用法:
#   ./stop-vision-models.sh
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
LLM_PORT="${LLM_PORT:-8081}"
EMBEDDING_PORT="${EMBEDDING_PORT:-8083}"
RERANK_PORT="${RERANK_PORT:-8084}"

export LLM_PORT EMBEDDING_PORT RERANK_PORT

"$SCRIPT_DIR/models.sh" stop

# models.sh 找不到进程时也会打印成功，这里再用端口确认一次。
port_open() {
    if command -v ss >/dev/null 2>&1; then
        ss -H -ltn "sport = :$1" 2>/dev/null | grep -q .
    else
        (echo >"/dev/tcp/127.0.0.1/$1") >/dev/null 2>&1
    fi
}

result=0
for port in "$RERANK_PORT" "$EMBEDDING_PORT" "$LLM_PORT"; do
    if port_open "$port"; then
        printf '[WARN] 端口 %s 仍在监听：可能是别的进程占用，或该进程不在当前命名空间内\n' "$port" >&2
        result=1
    fi
done

if (( result == 0 )); then
    printf '[ OK ] 端口 %s/%s/%s 均已释放\n' "$LLM_PORT" "$EMBEDDING_PORT" "$RERANK_PORT"
fi
exit "$result"
