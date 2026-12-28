#!/usr/bin/env bash
# release.sh — one entrypoint building BOTH release artifacts at the SAME pin
# versions. Root pin.json is the source of truth:
#   valma_version, components[alma].version, components[magpie].version
#
# Section 1: Valma.app bundle (build-valma-app.sh, env passthrough: SKIP_TESTS,
#            SKIP_HELPER_WARNING, VERSION, ALMA_PIN overrides).
# Section 2: installer zip (build-installer.sh) — after verifying the
#            installer's pin copy matches root via ../scripts/sync-contracts.sh --check.
# Section 3: dist/ summary + sha256; final line RELEASE-PACK-OK.
#
# Usage: bash build/macos/release.sh        # from any cwd
#        SKIP_TESTS=1 bash build/macos/release.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # build/macos
REPO_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

read_pin() { python3 -c "
import json,sys
pin=json.load(open(sys.argv[1]))
if sys.argv[2]=='valma_version':
    print(pin['valma_version'])
else:
    print([c for c in pin.get('components',[]) if c.get('name')==sys.argv[2]][0]['version'])
" "$1" "$2"; }

VERSION="$(read_pin "$REPO_DIR/pin.json" valma_version)"
# CI override: a v* tag drives the version (VALMA_APP_VERSION set by the release
# workflow, tag without the leading v). Pin value stays the local default.
if [[ -n "${VALMA_APP_VERSION:-}" ]]; then VERSION="$VALMA_APP_VERSION"; fi
ALMA_PIN="$(read_pin "$REPO_DIR/pin.json" alma)"
export VERSION ALMA_PIN

echo "=== release pin: valma $VERSION, alma $ALMA_PIN"

echo
echo "=== [1/3] Valma.app bundle"
bash "$SCRIPT_DIR/build-valma-app.sh"

echo
echo "=== [2/3] installer zip"
if ! bash "$REPO_DIR/scripts/sync-contracts.sh" --check; then
  echo "FATAL: installer/internal/pin/pin.json drifted from root pin.json — run scripts/sync-contracts.sh and retry" >&2
  exit 1
fi
bash "$SCRIPT_DIR/build-installer.sh"

echo
echo "=== [3/3] dist/ summary"
ART_APP="Valma-${VERSION}-alma${ALMA_PIN}-mac-arm64.app.zip"
ART_SETUP="Valma-Setup-${VERSION}-alma${ALMA_PIN}-mac-arm64.zip"
for f in "$ART_APP" "$ART_SETUP"; do
  ls -la "$REPO_DIR/dist/$f"
  shasum -a 256 "$REPO_DIR/dist/$f" | awk -v f="$f" '{print "sha256", f":", $1}'
done
echo "RELEASE-PACK-OK"
