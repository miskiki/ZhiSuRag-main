#!/usr/bin/env bash
# Linux entry point for stopping ZhiShu and its configured local model services.
set -Eeuo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
exec "$SCRIPT_DIR/linux/stop" "$@"
