#!/usr/bin/env bash
# Stop only the configured local model servers; leave Docker services running.
set -Eeuo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
exec bash "$SCRIPT_DIR/models.sh" stop
