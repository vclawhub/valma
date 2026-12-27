#!/bin/bash
# Double-click launcher for the Valma seed wizard (elderly mode).
# Opens nothing new: Finder already ran this inside Terminal.app.
cd "$(dirname "$0")" || exit 1
# Big, readable type in this window (Terminal.app; iTerm2 users: Cmd+ manually).
sleep 0.5
osascript -e 'tell application "Terminal" to set font size of front window to 20' >/dev/null 2>&1
export VALMA_BIG=1
exec bash wizard.sh
