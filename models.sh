#!/usr/bin/env bash
# ZhiShu WenYuan local llama.cpp model services.
# Usage: ./models.sh [start|stop|restart|status|check]
set -Eeuo pipefail

MODEL_ROOT="${MODEL_ROOT:-/home/adminroot/Downloads/llama-b11753/models}"
LLAMA_SERVER="${LOCAL_LLM_SERVER:-${LLAMA_SERVER:-/home/adminroot/Downloads/llama-src/build/bin/llama-server}}"
MODEL_BIND_HOST="${MODEL_BIND_HOST:-0.0.0.0}"
LLM_PORT="${LLM_PORT:-8081}"
# 主推理模型每槽上下文与槽数（总上下文 = LLM_CTX × LLM_PARALLEL）。
# 显存/内存紧张时可通过环境变量下调，例如 LLM_CTX=8192 LLM_PARALLEL=1。
LLM_CTX="${LLM_CTX:-196608}"
LLM_PARALLEL="${LLM_PARALLEL:-6}"
# MTP 投机解码（auto/on/off）。当前 llama.cpp 里 draft-mtp 与视觉投影器同时使用时，
# 图片请求会在采样阶段 std::bad_alloc 崩溃，因此 auto 会在开启图片识别时关闭 MTP。
LLM_MTP="${LLM_MTP:-auto}"
EMBEDDING_PORT="${EMBEDDING_PORT:-8083}"
RERANK_PORT="${RERANK_PORT:-8084}"
LLM_MODEL="${LOCAL_LLM_MODEL:-$MODEL_ROOT/Qwen3.6-35B-A3B-UD-Q4_K_M_MTP.gguf}"
# Qwen3.6-35B 的视觉投影器（mmproj）。与聊天模型同进程加载，图片走同一个
# /v1/chat/completions 端点（image_url），不需要额外端口。设为 none/off 可退回纯文本。
VISION_MMPROJ="${LOCAL_MMPROJ_GGUF:-$MODEL_ROOT/qwen3.6-mmproj-F16.gguf}"
EMBEDDING_MODEL="${LOCAL_EMBED_GGUF:-$MODEL_ROOT/Qwen3-Embedding-4B-Q4_K_M.gguf}"
RERANK_MODEL="${LOCAL_RERANK_GGUF:-$MODEL_ROOT/Qwen3-Reranker-4B.Q4_K_M.gguf}"
LOG_ROOT="${ZHISHU_MODEL_LOG_DIR:-${XDG_STATE_HOME:-${HOME:-/tmp}/.local/state}/zhishu/models}"
SERVER_REAL="$(readlink -f -- "$LLAMA_SERVER" 2>/dev/null || printf '%s' "$LLAMA_SERVER")"

usage() {
    cat <<'USAGE'
Usage: ./models.sh [start|stop|restart|status|check]

  start    Start the three configured model servers (default)
  stop     Stop only llama-server processes using these exact model files
  restart  Restart all three model servers
  status   Show process and HTTP health status
  check    Validate files and required llama-server options

The chat server also loads the Qwen3.6 vision projector (mmproj) so that
/v1/chat/completions accepts image_url content. Disable with
LOCAL_MMPROJ_GGUF=none when a text-only server is needed.

Default endpoints:
  Chat:      http://host.docker.internal:8081/v1   (text + image input)
  Embedding: http://host.docker.internal:8083/v1
  Rerank:    http://host.docker.internal:8084/v1

All models bind to 0.0.0.0 by default. Set MODEL_BIND_HOST=127.0.0.1 to
restrict access to this machine. Container clients use host.docker.internal.
USAGE
}

die() { printf '[FAIL] %s\n' "$*" >&2; exit 1; }

ACTION="${1:-start}"
case "$ACTION" in
    --stop) ACTION=stop ;;
    --status) ACTION=status ;;
    --check) ACTION=check ;;
    -h|--help) usage; exit 0 ;;
esac
case "$ACTION" in
    start|stop|restart|status|check) ;;
    *) usage >&2; die "unknown action: $ACTION" ;;
esac
[[ "$#" -le 1 ]] || die "unexpected arguments"

require_file() {
    [[ -f "$2" ]] || die "$1 model file not found: $2"
}

vision_enabled() {
    local value="${VISION_MMPROJ,,}"
    case "$value" in
        ""|none|off|no|0|false|disabled) return 1 ;;
    esac
    return 0
}

mtp_enabled() {
    case "${LLM_MTP,,}" in
        on|yes|1|true) return 0 ;;
        off|no|0|false) return 1 ;;
        auto|"")
            # 视觉与 draft-mtp 在本版本 llama.cpp 中不能共存（图片请求会崩溃）。
            vision_enabled && return 1
            return 0
            ;;
        *) return 1 ;;
    esac
}

check_config() {
    [[ -x "$LLAMA_SERVER" ]] || die "llama-server is missing or not executable: $LLAMA_SERVER"
    command -v setsid >/dev/null 2>&1 || die "setsid is required to keep model servers running after this script exits"
    require_file Qwen3.6-35B "$LLM_MODEL"
    require_file Qwen3-Embedding-4B "$EMBEDDING_MODEL"
    require_file Qwen3-Reranker-4B "$RERANK_MODEL"
    vision_enabled && require_file Qwen3.6-35B-vision "$VISION_MMPROJ"
    [[ -n "$MODEL_BIND_HOST" ]] || die "MODEL_BIND_HOST cannot be empty"
    [[ "$LLM_PORT" =~ ^[0-9]+$ && "$EMBEDDING_PORT" =~ ^[0-9]+$ && "$RERANK_PORT" =~ ^[0-9]+$ ]] \
        || die "ports must be numeric"
    [[ "$LLM_CTX" =~ ^[0-9]+$ && "$LLM_PARALLEL" =~ ^[0-9]+$ ]] \
        || die "LLM_CTX and LLM_PARALLEL must be numeric"
    (( LLM_CTX > 0 && LLM_PARALLEL > 0 )) || die "LLM_CTX and LLM_PARALLEL must be positive"
    [[ "$LLM_PORT" != "$EMBEDDING_PORT" && "$LLM_PORT" != "$RERANK_PORT" && "$EMBEDDING_PORT" != "$RERANK_PORT" ]] \
        || die "model ports must be unique"
    local help_text
    help_text="$("$LLAMA_SERVER" --help 2>&1 || true)"
    for option in --embedding --pooling --kv-unified-per-slot; do
        [[ "$help_text" == *"$option"* ]] || die "llama-server does not support required option $option"
    done
    if mtp_enabled; then
        for option in --spec-type --spec-draft-n-max; do
            [[ "$help_text" == *"$option"* ]] || die "llama-server does not support required option $option"
        done
    fi
    if vision_enabled; then
        for option in --mmproj --mmproj-offload; do
            [[ "$help_text" == *"$option"* ]] || die "llama-server does not support required option $option"
        done
        printf '[ OK ] llama-server and all GGUF files found (vision projector: %s)\n' "${VISION_MMPROJ##*/}"
    else
        printf '[ OK ] llama-server and all three GGUF files found (vision disabled)\n'
    fi
    if mtp_enabled; then
        printf '[ OK ] MTP speculative decoding: on (draft-mtp, spec-draft-n-max=5)\n'
    else
        printf '[ OK ] MTP speculative decoding: off%s\n' \
            "$(vision_enabled && printf ' (vision 与 draft-mtp 不能共存；LLM_MTP=on 可强制开启)' || printf '')"
    fi
    printf '[ OK ] bind=%s ports=%s/%s/%s\n' "$MODEL_BIND_HOST" "$LLM_PORT" "$EMBEDDING_PORT" "$RERANK_PORT"
}

model_path() {
    case "$1" in
        llm) printf '%s' "$LLM_MODEL" ;;
        embedding) printf '%s' "$EMBEDDING_MODEL" ;;
        rerank) printf '%s' "$RERANK_MODEL" ;;
    esac
}

model_port() {
    case "$1" in
        llm) printf '%s' "$LLM_PORT" ;;
        embedding) printf '%s' "$EMBEDDING_PORT" ;;
        rerank) printf '%s' "$RERANK_PORT" ;;
    esac
}

find_model_pids() {
    local model="$1" proc pid exe cmdline
    for proc in /proc/[0-9]*; do
        [[ -r "$proc/cmdline" ]] || continue
        pid="${proc##*/}"
        [[ "$pid" == "$$" ]] && continue
        exe="$(readlink -- "$proc/exe" 2>/dev/null || true)"
        [[ "$exe" == "$SERVER_REAL" ]] || continue
        cmdline="$(tr '\0' ' ' < "$proc/cmdline" 2>/dev/null || true)"
        [[ "$cmdline" == *"$model"* ]] && printf '%s\n' "$pid"
    done
}

has_pair() {
    [[ " $1 " == *" $2 $3 "* ]]
}

expected_command() {
    local role="$1" pid="$2" model="$3" port="$4" cmdline
    cmdline="$(tr '\0' ' ' < "/proc/$pid/cmdline" 2>/dev/null || true)"
    [[ "$cmdline" == *"$model"* ]] && has_pair "$cmdline" --host "$MODEL_BIND_HOST" \
        && has_pair "$cmdline" --port "$port" || return 1
    case "$role" in
        llm)
            if vision_enabled; then
                has_pair "$cmdline" --mmproj "$VISION_MMPROJ" || return 1
            else
                [[ "$cmdline" != *" --mmproj "* ]] || return 1
            fi
            if mtp_enabled; then
                has_pair "$cmdline" --spec-type draft-mtp \
                    && has_pair "$cmdline" --spec-draft-n-max 5 || return 1
            else
                [[ "$cmdline" != *" --spec-type "* ]] || return 1
            fi
            has_pair "$cmdline" --ctx-size "$LLM_CTX" \
                && has_pair "$cmdline" --parallel "$LLM_PARALLEL"
            ;;
        embedding)
            has_pair "$cmdline" --pooling last \
                && has_pair "$cmdline" --kv-unified-per-slot 8192 \
                && has_pair "$cmdline" --parallel 8 \
                && [[ "$cmdline" == *" --embedding "* ]]
            ;;
        rerank)
            has_pair "$cmdline" --kv-unified-per-slot 8192 \
                && has_pair "$cmdline" --parallel 8 \
                && has_pair "$cmdline" --predict 1 \
                && [[ "$cmdline" == *" --jinja "* ]]
            ;;
    esac
}

port_in_use() {
    if command -v ss >/dev/null 2>&1; then
        ss -H -ltn "sport = :$1" 2>/dev/null | grep -q .
    else
        (echo >"/dev/tcp/127.0.0.1/$1") >/dev/null 2>&1
    fi
}

stop_pid() {
    local pid="$1" i
    if ! kill -TERM "$pid" 2>/dev/null; then
        kill -0 "$pid" 2>/dev/null && return 1
        return 0
    fi
    for ((i = 0; i < 30; i++)); do
        kill -0 "$pid" 2>/dev/null || return 0
        sleep 1
    done
    printf '[WARN] PID %s did not exit within 30s; sending KILL\n' "$pid" >&2
    kill -KILL "$pid" 2>/dev/null || true
    sleep 1
    ! kill -0 "$pid" 2>/dev/null
}

stop_role() {
    local role="$1" pid result=0 pids
    # 不用 `<( )` 进程替换：部分环境不提供 /dev/fd，命令会直接失败。
    pids="$(find_model_pids "$(model_path "$role")")"
    for pid in $pids; do
        [[ -n "$pid" ]] || continue
        printf '[INFO] Stopping %s (PID %s)\n' "$role" "$pid"
        stop_pid "$pid" || { printf '[WARN] Could not stop PID %s\n' "$pid" >&2; result=1; }
    done
    return "$result"
}

healthy() {
    # 显式绕过 http_proxy：容器/终端里存在的代理会让 127.0.0.1 探测失败。
    curl -fsS --noproxy '*' --max-time 2 "http://127.0.0.1:$1/health" >/dev/null 2>&1
}

wait_healthy() {
    local role="$1" pid="$2" port="$3" seconds="$4" elapsed=0
    while (( elapsed < seconds )); do
        healthy "$port" && return 0
        kill -0 "$pid" 2>/dev/null || return 1
        sleep 2
        elapsed=$((elapsed + 2))
    done
    return 1
}

start_role() {
    local role="$1" model port pid expected="" timeout=120 log_file pids
    local -a args
    model="$(model_path "$role")"
    port="$(model_port "$role")"
    log_file="$LOG_ROOT/$role.log"

    pids="$(find_model_pids "$model")"
    for pid in $pids; do
        [[ -n "$pid" ]] || continue
        if [[ -z "$expected" ]] && expected_command "$role" "$pid" "$model" "$port"; then
            expected="$pid"
        else
            printf '[INFO] Replacing stale %s server (PID %s)\n' "$role" "$pid"
            stop_pid "$pid" || die "could not stop stale $role process $pid"
        fi
    done

    if [[ -n "$expected" ]]; then
        [[ "$role" == llm ]] && timeout=240
        printf '[INFO] %s is already configured (PID %s); checking health\n' "$role" "$expected"
        wait_healthy "$role" "$expected" "$port" "$timeout" \
            || die "$role PID $expected is not healthy; inspect $log_file"
        printf '[ OK ] %s healthy on port %s\n' "$role" "$port"
        return 0
    fi
    port_in_use "$port" && die "port $port is occupied by a process using another model"

    case "$role" in
        llm)
            args=(
                --model "$LLM_MODEL" --alias qwen3.6-35b
                --host "$MODEL_BIND_HOST" --port "$LLM_PORT"
                # 默认 6 槽 × 32K 上下文（总 196608）。qwen35moe 为混合注意力
                # （full_attention_interval=4），KV 约 21 KiB/token，6 路共约 4GB。
                --gpu-layers all --ctx-size "$LLM_CTX" --parallel "$LLM_PARALLEL"
                --batch-size 1024 --ubatch-size 256 --flash-attn on
                --jinja --reasoning off --chat-template-kwargs '{"enable_thinking":false}'
                --webui --predict 4096
            )
            if mtp_enabled; then
                args+=(--spec-type draft-mtp --spec-draft-n-max 5)
            fi
            if vision_enabled; then
                # 视觉投影器随聊天模型同一进程加载（显存约 +1GB），
                # 之后 /v1/chat/completions 可直接接收 image_url 内容。
                args+=(--mmproj "$VISION_MMPROJ" --mmproj-offload)
            else
                # 显式关闭，避免 llama-server 自动下载/加载投影器。
                args+=(--no-mmproj)
            fi
            ;;
        embedding)
            # ZhiShu caps embedding inputs at 8192 characters. Per-slot context
            # is set to 8192; eight slots absorb concurrent ingestion batches.
            args=(
                --model "$EMBEDDING_MODEL" --alias qwen3-embedding-4b
                --host "$MODEL_BIND_HOST" --port "$EMBEDDING_PORT"
                --gpu-layers all --kv-unified-per-slot 8192 --parallel 8
                --batch-size 8192 --ubatch-size 512 --flash-attn on
                --embedding --pooling last
            )
            ;;
        rerank)
            # The app reranks up to 30 candidates using batched completions,
            # one generated token and yes/no logprobs; eight slots handle waves.
            args=(
                --model "$RERANK_MODEL" --alias qwen3-reranker-4b
                --host "$MODEL_BIND_HOST" --port "$RERANK_PORT"
                --gpu-layers all --kv-unified-per-slot 8192 --parallel 8
                --batch-size 8192 --ubatch-size 512 --flash-attn on
                --jinja --predict 1
            )
            ;;
    esac

    mkdir -p -- "$LOG_ROOT"
    setsid -- "$LLAMA_SERVER" "${args[@]}" >>"$log_file" 2>&1 </dev/null &
    pid=$!
    [[ "$role" == llm ]] && timeout=240
    printf '[INFO] Starting %s at %s:%s (PID %s)\n' "$role" "$MODEL_BIND_HOST" "$port" "$pid"
    if wait_healthy "$role" "$pid" "$port" "$timeout"; then
        printf '[ OK ] %s healthy on port %s\n' "$role" "$port"
        return 0
    fi
    stop_pid "$pid" || true
    printf '[FAIL] %s did not become healthy; recent log follows:\n' "$role" >&2
    tail -n 50 "$log_file" >&2 || true
    return 1
}

show_status() {
    local role model port pid healthy_pid pids
    local result=0
    for role in llm embedding rerank; do
        model="$(model_path "$role")"
        port="$(model_port "$role")"
        healthy_pid=""
        pids="$(find_model_pids "$model")"
        for pid in $pids; do
            [[ -n "$pid" ]] || continue
            if expected_command "$role" "$pid" "$model" "$port" && healthy "$port"; then
                healthy_pid="$pid"
                break
            fi
        done
        if [[ -n "$healthy_pid" ]]; then
            printf '[ OK ] %-10s port=%s pid=%s healthy\n' "$role" "$port" "$healthy_pid"
        else
            printf '[DOWN] %-10s port=%s\n' "$role" "$port"
            result=1
        fi
    done
    # 视觉能力由 /props 的 modalities.vision 决定，避免只看到进程健康却漏装投影器。
    if vision_enabled; then
        if healthy "$LLM_PORT" && curl -fsS --noproxy '*' --max-time 2 "http://127.0.0.1:$LLM_PORT/props" 2>/dev/null | grep -q '"vision":true'; then
            printf '[ OK ] %-10s %s loaded\n' vision "${VISION_MMPROJ##*/}"
        else
            printf '[WARN] %-10s projector not loaded (run ./models.sh restart)\n' vision
            result=1
        fi
    fi
    return "$result"
}

case "$ACTION" in
    check)
        check_config
        ;;
    status)
        show_status
        ;;
    stop)
        for role in rerank embedding llm; do stop_role "$role"; done
        printf '[ OK ] configured model servers stopped\n'
        ;;
    start|restart)
        check_config
        if [[ "$ACTION" == restart ]]; then
            for role in rerank embedding llm; do stop_role "$role"; done
        fi
        for role in llm embedding rerank; do start_role "$role"; done
        printf '\n[ OK ] Chat bind:      %s:%s (ctx %s×%s, MTP %s)\n' \
            "$MODEL_BIND_HOST" "$LLM_PORT" "$LLM_CTX" "$LLM_PARALLEL" \
            "$(mtp_enabled && printf 'on' || printf 'off')"
        if vision_enabled; then
            printf '[ OK ] Vision:         %s (mmproj, image_url on the chat endpoint)\n' "${VISION_MMPROJ##*/}"
        else
            printf '[INFO] Vision:         disabled (LOCAL_MMPROJ_GGUF=none)\n'
        fi
        printf '[ OK ] Embedding bind: %s:%s (pooling=last)\n' "$MODEL_BIND_HOST" "$EMBEDDING_PORT"
        printf '[ OK ] Rerank bind:    %s:%s (completions + logprobs)\n' "$MODEL_BIND_HOST" "$RERANK_PORT"
        LAN_IP="$(hostname -I 2>/dev/null || true)"
        LAN_IP="${LAN_IP%% *}"
        LAN_IP="${LAN_IP:-127.0.0.1}"
        printf '[INFO] LAN endpoints: http://%s:%s/v1, http://%s:%s/v1, http://%s:%s/v1\n' \
            "$LAN_IP" "$LLM_PORT" "$LAN_IP" "$EMBEDDING_PORT" "$LAN_IP" "$RERANK_PORT"
        printf '[INFO] Container clients use host.docker.internal. Logs: %s\n' "$LOG_ROOT"
        ;;
esac
