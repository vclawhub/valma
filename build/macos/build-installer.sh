#!/usr/bin/env bash
# build-installer.sh — build the Valma Go installer on a macOS arm64 host
# (mai-mac is the sanctioned build host). Stdlib-only; CLT + ad-hoc codesign.
#
# Usage: bash build-installer.sh            # build + verify + package zip
#        VERSION=0.1.0 bash build-installer.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # build/macos
INSTALLER_DIR="$(cd "$SCRIPT_DIR/../../installer" && pwd)"
VERSION="${VERSION:-$(python3 -c "import json;print(json.load(open('$INSTALLER_DIR/internal/pin/pin.json'))['valma_version'])" 2>/dev/null || echo 0.1.0)}"
ALMA_PIN="${ALMA_PIN:-$(python3 -c "import json;print(json.load(open('$INSTALLER_DIR/internal/pin/pin.json'))['alma']['version'])" 2>/dev/null || echo unknown)}"
OUT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)/dist"
ART="Valma-Setup-${VERSION}-alma${ALMA_PIN}-mac-arm64"

cd "$INSTALLER_DIR"
echo "== gofmt/vet"
gofmt -l . | tee /dev/stderr | (! read -r _ || true)
gofmt -w .
go vet ./...

echo "== build darwin/arm64"
go build -trimpath -ldflags "-s -w" -o "$WORK_BIN" ./cmd/valma-installer 2>/dev/null || true
WORK_BIN="$INSTALLER_DIR/valma-installer-arm64"
go build -trimpath -ldflags "-s -w" -o "$WORK_BIN" ./cmd/valma-installer

echo "== ad-hoc codesign"
codesign --force --sign - "$WORK_BIN"
codesign --verify --strict "$WORK_BIN" && echo SIGN-OK

echo "== package $ART.zip"
mkdir -p "$OUT_DIR"
STAGE="$OUT_DIR/$ART"; rm -rf "$STAGE"; mkdir -p "$STAGE"
cp "$WORK_BIN" "$STAGE/valma-installer"
cp "$INSTALLER_DIR/Valma-Installer.command" "$STAGE/"
chmod +x "$STAGE/Valma-Installer.command"
cp "$INSTALLER_DIR/internal/pin/pin.json" "$STAGE/PIN.json"
cat > "$STAGE/README-quick.txt" <<'EOF'
Valma Setup — 3 moves:
1. Double-click "Valma-Installer.command" (allow it in System Settings if asked).
2. When the Magpie window opens: Providers → + Add provider → your vendor →
   paste YOUR API key → Save.
3. Watch for the big green "Setup complete" dialog. Then chat in Alma.

If anything fails: send "valma-setup-log.txt" (next to the installer) to your helper.
EOF
( cd "$OUT_DIR" && rm -f "$ART.zip" && zip -q -r "$ART.zip" "$ART" )
rm -rf "$STAGE"
echo "== artifact:"
ls -la "$OUT_DIR/$ART.zip"
shasum -a 256 "$OUT_DIR/$ART.zip" | awk '{print "sha256:", $1}'
