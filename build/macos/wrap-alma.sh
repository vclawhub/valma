#!/usr/bin/env bash
#
# wrap-alma.sh — build "Valma.app" as a minimal branded wrapper of the upstream
# Alma.app: same binaries, our name + our icon, ad-hoc re-signed, packed as a
# drag-install DMG. Runs ON a macOS arm64 host (built for / tested on mai-mac).
#
# Usage:  bash wrap-alma.sh                    # download + wrap latest pinned
#         ALMA_VERSION=0.4.3142 bash wrap-alma.sh
#         SKIP_DOWNLOAD=1 ALMA_DMG=/path/to.dmg bash wrap-alma.sh
#
# What is NOT changed: the Alma executable, bundle id (com.yetone.alma, keeps
# the local API + URL schemes working), frameworks, resources. Only the bundle
# directory name, CFBundleName/CFBundleDisplayName, and the icons change, so
# the wrapper is presentation-only — "Out of Alma" per the Valma ladder.
# Caveat recorded in seed-record.md: Squirrel auto-update inside the wrapped
# app may replace/repair the bundle back to upstream Alma on an update.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_NAME="${APP_NAME:-Valma}"
ALMA_VERSION="${ALMA_VERSION:-0.4.3142}"
RELEASE_BASE="${RELEASE_BASE:-https://github.com/yetone/alma-releases/releases/download/v${ALMA_VERSION}}"
ALMA_DMG_URL="${ALMA_DMG_URL:-${RELEASE_BASE}/alma-${ALMA_VERSION}-mac-arm64.dmg}"
ALMA_DMG="${ALMA_DMG:-${TMPDIR:-/tmp}/alma-${ALMA_VERSION}-mac-arm64.dmg}"
WORK="${WORK:-${TMPDIR:-/tmp}/valma-wrap}"
OUT="${OUT:-${SCRIPT_DIR}/../../dist/${APP_NAME}-${ALMA_VERSION}-arm64.dmg}"
SRC_MOUNT=""; OUT_MOUNT=""

step()  { printf '\n\033[1;34m▸ %s\033[0m\n' "$*"; }
say()   { printf '  %s\n' "$*"; }
die()   { printf '\n\033[0;33m✗ %s\033[0m\n' "$*" >&2; exit 1; }

[[ "$(uname -s)/$(uname -m)" == "Darwin/arm64" ]] || die "needs macOS arm64"
command -v hdiutil >/dev/null || die "hdiutil not found"
command -v go      >/dev/null || die "go not found (brew install go)"
command -v iconutil >/dev/null || die "iconutil not found"

mkdir -p "$WORK" "$(dirname "$OUT")"
trap 'hdiutil detach "${SRC_MOUNT:-}" -force >/dev/null 2>&1 || true; hdiutil detach "${OUT_MOUNT:-}" -force >/dev/null 2>&1 || true' EXIT

# ── 1. the upstream DMG ───────────────────────────────────────────────────
step "Upstream Alma DMG"
if [[ "${SKIP_DOWNLOAD:-0}" != "1" && ( ! -f "$ALMA_DMG" || "$(stat -f %z "$ALMA_DMG")" -lt 100000000 ) ]]; then
  say "fetching $ALMA_DMG_URL"
  curl -L --fail -o "$ALMA_DMG" "$ALMA_DMG_URL"
fi
[[ -f "$ALMA_DMG" ]] || die "no DMG at $ALMA_DMG"
say "size: $(du -h "$ALMA_DMG" | cut -f1)  sha256: $(shasum -a 256 "$ALMA_DMG" | cut -d' ' -f1)"

# ── 2. mount + copy the app ───────────────────────────────────────────────
step "Mount upstream DMG"
SRC_MOUNT="$(hdiutil attach -nobrowse -readonly -noautoopen "$ALMA_DMG" | awk -F'\t' '/Apple_HFS|Apple_APFS/{print $NF; exit}')"
[[ -n "$SRC_MOUNT" && -d "$SRC_MOUNT" ]] || die "could not mount $ALMA_DMG"
SRC_APP="$(find "$SRC_MOUNT" -maxdepth 1 -name '*.app' -maxdepth 1 | head -1)"
[[ -n "$SRC_APP" ]] || die "no .app inside $SRC_MOUNT"
say "source: $SRC_APP ($(du -sh "$SRC_APP" | cut -f1))"

step "Copy to staging as ${APP_NAME}.app"
STAGE="$WORK/stage"; rm -rf "$STAGE"; mkdir -p "$STAGE"
cp -R "$SRC_APP" "$STAGE/$APP_NAME.app"
APP="$STAGE/$APP_NAME.app"

# ── 3. our icon ───────────────────────────────────────────────────────────
step "Generate $APP_NAME icon (Go, stdlib-only)"
ICONSET="$WORK/$APP_NAME.iconset"
go run "$SCRIPT_DIR/genicon.go" -out "$ICONSET"
ICNS="$WORK/$APP_NAME.icns"
iconutil -c icns "$ICONSET" -o "$ICNS"
cp "$ICNS" "$APP/Contents/Resources/$APP_NAME.icns"
cp "$ICNS" "$APP/Contents/Resources/AppIcon.icns"   # cover any internal ref
say "icons in place ($APP_NAME.icns + AppIcon.icns)"

# ── 4. brand the plist (presentation only) ────────────────────────────────
step "Brand Info.plist"
PLIST="$APP/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleName $APP_NAME" "$PLIST"
/usr/libexec/PlistBuddy -c "Set :CFBundleDisplayName $APP_NAME" "$PLIST"
/usr/libexec/PlistBuddy -c "Set :CFBundleIconFile $APP_NAME.icns" "$PLIST"
say "CFBundleName/DisplayName = $APP_NAME · id $(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$PLIST") (unchanged) · exe $(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$PLIST") (unchanged)"

# ── 5. ad-hoc re-sign (plist/resources changed) ───────────────────────────
step "Ad-hoc re-sign"
codesign --force --deep --sign - "$APP"
codesign --verify --deep --strict "$APP" && say "signature valid (ad-hoc)"

# ── 6. pack the DMG (drag-install: app + Applications symlink) ────────────
step "Pack $OUT"
hdiutil detach "$SRC_MOUNT" >/dev/null; SRC_MOUNT=""
ln -sf /Applications "$STAGE/Applications"
rm -f "$OUT"
hdiutil create -volname "$APP_NAME" -srcfolder "$STAGE" -format UDZO -ov "$OUT" >/dev/null
OUT_MOUNT="$(hdiutil attach -nobrowse -readonly "$OUT" | awk -F'\t' '/Apple_HFS|Apple_APFS/{print $NF; exit}')"
ls "$OUT_MOUNT" >/dev/null && hdiutil detach "$OUT_MOUNT" >/dev/null; OUT_MOUNT=""
say "$(du -h "$OUT" | cut -f1)  sha256: $(shasum -a 256 "$OUT" | cut -d' ' -f1)"
say "DONE → $OUT"
