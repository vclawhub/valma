#!/usr/bin/env bash
# verify-valma.sh — mount the wrapped DMG, verify branding + signature, detach.
# Usage: bash verify-valma.sh <path-to-dmg> <app-name>
set -euo pipefail
DMG="${1:?dmg path}"; APP="${2:-Valma}"
export LC_ALL=en_US.UTF-8 LANG=en_US.UTF-8
M="$(hdiutil attach -nobrowse -readonly "$DMG" | awk -F'\t' '$NF ~ /^\//{mp=$NF} END{print mp}')"
[[ -d "$M/$APP.app" ]] || { echo "FAIL: $APP.app not in $M"; exit 1; }
echo "mount: $M"
codesign --verify --deep --strict "$M/$APP.app" && echo "SIGN-OK (ad-hoc, deep, strict)"
P="$M/$APP.app/Contents/Info.plist"
for k in CFBundleName CFBundleDisplayName CFBundleIconFile CFBundleIdentifier CFBundleExecutable CFBundleShortVersionString; do
  printf '%s = %s\n' "$k" "$(/usr/libexec/PlistBuddy -c "Print :$k" "$P")"
done
ls "$M/$APP.app/Contents/Resources/" | grep -i '\.icns'
ls "$M" | head -4
hdiutil detach "$M" >/dev/null || diskutil eject "$M" >/dev/null
echo "VERIFY-OK"
