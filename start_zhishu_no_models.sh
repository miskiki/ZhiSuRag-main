#!/usr/bin/env bash
# Start the ZhiShu Docker stack without starting local model servers.
set -Eeuo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
exec "$SCRIPT_DIR/linux/start" --no-models "$@"
