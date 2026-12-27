#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
echo "Valma preview: http://127.0.0.1:4340"
exec python3 -m http.server 4340 --bind 127.0.0.1
