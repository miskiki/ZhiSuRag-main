#!/usr/bin/env bash
# Linux entry point for the ZhiShu stack and configured local model services.
set -Eeuo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
exec "$SCRIPT_DIR/linux/start" "$@"
