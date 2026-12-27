#!/bin/zsh
# Valma Installer.command — double-click launcher for the valma-installer
# binary sitting next to this file. Big-type Terminal for elderly/dummy
# users; the binary drives every step (see docs/installer-spec-v0.1.md).
# Keys are typed by the human in Magpie's own window — never here.

set -e
cd "$(dirname "$0")"

# Elderly-friendly: bump the Terminal font for this window (Terminal.app only).
if [[ "$TERM_PROGRAM" == "Apple_Terminal" ]]; then
  osascript -e 'tell application "Terminal" to set font size of front window to 20' >/dev/null 2>&1 || true
fi
export VALMA_BIG=1

BIN="./valma-installer"
if [[ ! -x "$BIN" ]]; then BIN="./valma-installer-arm64"; fi
if [[ ! -x "$BIN" ]]; then
  echo "valma-installer binary not found next to this launcher."
  echo "Get the release zip from github.com/vclawhub/valma/releases"
  pause="Press Enter to close…"; read -s -k -u 0 "?$pause" 2>/dev/null || read "?$pause"
  exit 1
fi

exec "$BIN"
