#!/usr/bin/env bash
# sync-contracts.sh — copy the single-source contracts into the Go packages that
# embed them (go:embed cannot reference parent directories).
#
# Sources of truth:
#   pin.json        -> app/internal/pin/pin.json, installer/internal/pin/pin.json
#   docs/gates.json -> app/internal/pin/gates.json
#
# Default: always copy; print CONTRACT-DRIFT lines for copies that changed.
# --check / -k (CI mode): do NOT copy; exit 1 if any copy is out of sync.
set -euo pipefail

check=0
for arg in "$@"; do
  case "$arg" in
    -k|--check) check=1 ;;
    *) echo "usage: $0 [-k|--check]" >&2; exit 2 ;;
  esac
done

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

copy() { # copy <source> <dest>
  local src="$1" dst="$2"
  if [[ "$check" -eq 1 ]]; then
    if [[ ! -f "$dst" ]] || ! cmp -s "$src" "$dst"; then
      echo "CONTRACT-DRIFT: $dst out of sync with $src"
      return 1
    fi
    return 0
  fi
  mkdir -p "$(dirname "$dst")"
  if [[ -f "$dst" ]] && ! cmp -s "$src" "$dst"; then
    echo "CONTRACT-DRIFT: $dst refreshed from $src"
  fi
  cp "$src" "$dst"
}

drift=0
copy "$root/pin.json" "$root/app/internal/pin/pin.json" || drift=1
copy "$root/pin.json" "$root/installer/internal/pin/pin.json" || drift=1
copy "$root/docs/gates.json" "$root/app/internal/pin/gates.json" || drift=1

if [[ "$check" -eq 1 && "$drift" -eq 1 ]]; then
  echo "contract drift detected; run scripts/sync-contracts.sh to refresh" >&2
  exit 1
fi
exit 0
