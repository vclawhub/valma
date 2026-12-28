#!/usr/bin/env bash
# build-valma-app.sh — assemble the Valma.app bundle from the Go app
# (S3b): Contents/MacOS/Valma built with the pinned version plumbed in,
# Resources carrying the release pin.json + gates.json copies, and the
# bundled magpie helper under Contents/Helpers/magpie when available.
#
# Usage: bash build-valma-app.sh
#        SKIP_TESTS=1 bash build-valma-app.sh     # skip `go test`
#        SKIP_HELPER_WARNING=1 ...                # hush the missing-helper warning
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # build/macos
REPO_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
APP_DIR="$REPO_DIR/app"
ROOT_PIN="$REPO_DIR/pin.json"
OUT_DIR="$REPO_DIR/dist"

read_pin() { python3 -c "import json,sys;print(json.load(open(sys.argv[1])).get(sys.argv[2],''))" "$1" "$2"; }

VALMA_VERSION="${VERSION:-$(read_pin "$ROOT_PIN" valma_version)}"
[ -n "$VALMA_VERSION" ] || VALMA_VERSION=0.1.0
ALMA_PIN="${ALMA_PIN:-$(python3 -c "
import json,sys
pin=json.load(open(sys.argv[1]))
print([c for c in pin.get('components',[]) if c.get('name')=='alma'][0]['version'])
" "$ROOT_PIN" 2>/dev/null || echo unknown)}"
MAGPIE_VERSION="$(python3 -c "
import json,sys
pin=json.load(open(sys.argv[1]))
print([c for c in pin.get('components',[]) if c.get('name')=='magpie'][0]['version'])
" "$ROOT_PIN" 2>/dev/null || echo unknown)"
ART="Valma-${VALMA_VERSION}-alma${ALMA_PIN}-mac-arm64"
APP="$OUT_DIR/$ART.app"

# mygo.json consistency check (static JSON; warn only, do not edit it).
MYGO_VERSION="$(read_pin "$APP_DIR/mygo.json" version)"
if [ -n "$MYGO_VERSION" ] && [ "$MYGO_VERSION" != "$VALMA_VERSION" ]; then
  echo "WARN: app/mygo.json version ($MYGO_VERSION) != pin valma_version ($VALMA_VERSION)"
fi

echo "=== build darwin/arm64 Go app (valma $VALMA_VERSION, alma pin $ALMA_PIN)"
cd "$APP_DIR"
echo "== gofmt/vet"
UNFMT="$(gofmt -l .)"; [ -z "$UNFMT" ] || { echo "unformatted files:"; echo "$UNFMT"; exit 1; }
go vet ./...
if [ "${SKIP_TESTS:-0}" != "1" ]; then
  echo "== go test (short)"
  go test -short ./...
fi
WORK_BIN="$APP_DIR/valma-app-arm64"
echo "== go build"
go build -trimpath -ldflags "-s -w -X main.version=$VALMA_VERSION -X main.almaPin=$ALMA_PIN" -o "$WORK_BIN" .

echo "=== assemble $APP"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" "$APP/Contents/Helpers"
cat > "$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>Valma</string>
	<key>CFBundleIdentifier</key>
	<string>app.vclawhub.valma</string>
	<key>CFBundleShortVersionString</key>
	<string>$VALMA_VERSION</string>
	<key>CFBundleVersion</key>
	<string>$VALMA_VERSION</string>
	<key>CFBundleExecutable</key>
	<string>Valma</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>LSMinimumSystemVersion</key>
	<string>13.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
EOF
install -m 0755 "$WORK_BIN" "$APP/Contents/MacOS/Valma"
cp "$ROOT_PIN" "$APP/Contents/Resources/pin.json"
cp "$APP_DIR/internal/pin/gates.json" "$APP/Contents/Resources/gates.json"

echo "== magpie helper (pin $MAGPIE_VERSION)"
HELPER_SRC="$HOME/.local/bin/magpie"
HELPER_OK=0
if [ -x "$HELPER_SRC" ]; then
  HELPER_REPORTED="$( "$HELPER_SRC" --version 2>/dev/null | grep -Eo '[0-9]+\.[0-9]+\.[0-9]+' | head -1 || true )"
  if [ -n "$HELPER_REPORTED" ]; then
    HELPER_OK="$(python3 -c "
import sys
def t(v): return tuple(int(p) for p in v.split('.'))
print(1 if t(sys.argv[1]) >= t(sys.argv[2]) else 0)" "$HELPER_REPORTED" "$MAGPIE_VERSION")"
  fi
fi
if [ "$HELPER_OK" = "1" ]; then
  cp "$HELPER_SRC" "$APP/Contents/Helpers/magpie"
  chmod 0755 "$APP/Contents/Helpers/magpie"
  codesign --force --sign - "$APP/Contents/Helpers/magpie"
  echo "   bundled $HELPER_SRC ($HELPER_REPORTED)"
else
  if [ "${SKIP_HELPER_WARNING:-0}" != "1" ]; then
    echo "WARNING: no usable magpie helper at $HELPER_SRC (pin $MAGPIE_VERSION); bundling without Contents/Helpers/magpie. Helper lane (S3a) handles bundled-path absence at runtime."
  fi
  # record the absence OUTSIDE the bundle: a marker inside Contents/ would be
  # codesigned (and codesign --verify rejects unsigned extraneous files).
  MARKER="$OUT_DIR/MISSING-HELPER.txt"
  { echo "helper: magpie"; echo "pinned_version: $MAGPIE_VERSION"; echo "searched: $HELPER_SRC"; } > "$MARKER" 2>/dev/null || MARKER=/dev/null
fi

echo "== ad-hoc codesign"
codesign --force --sign - "$APP"
codesign --verify --strict "$APP" && echo SIGN-OK

rm -f "$WORK_BIN"
echo "== package $ART.app.zip"
mkdir -p "$OUT_DIR"
( cd "$OUT_DIR" && rm -f "$ART.app.zip" && zip -q -r "$ART.app.zip" "$ART.app" )
echo "== artifact:"
ls -la "$APP" "$OUT_DIR/$ART.app.zip"
shasum -a 256 "$OUT_DIR/$ART.app.zip" | awk '{print "sha256:", $1}'
