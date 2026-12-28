#!/usr/bin/env bash
# release-upload.sh — build + upload Valma release artifacts to Cloudflare R2
# (bucket vclawhub-assets, public via https://assets.vclawhub.com/download/).
#
# Usage (from anywhere):
#   bash build/macos/release-upload.sh [--skip-build] [--dry-run]
#     --skip-build  reuse existing dist/ artifacts (no rebuild)
#     --dry-run     build + hash + print would-be upload/verify commands only
#
# Credentials: sources <vchat.email workspace>/.env.d/cf-r2.env (set -a).
# Secret VALUES are never printed — only key names.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # build/macos
REPO_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

SKIP_BUILD=0
DRY_RUN=0
for arg in "$@"; do
  case "$arg" in
    --skip-build) SKIP_BUILD=1 ;;
    --dry-run) DRY_RUN=1 ;;
    *) echo "FATAL: unknown argument: $arg (usage: release-upload.sh [--skip-build] [--dry-run])" >&2; exit 1 ;;
  esac
done

# --- aws CLI present? -------------------------------------------------------
if ! command -v aws >/dev/null 2>&1; then
  echo "FATAL: aws CLI not found — install it first (brew install awscli)" >&2
  exit 1
fi

# --- version / pin ----------------------------------------------------------
read_pin() { python3 -c "
import json,sys
pin=json.load(open(sys.argv[1]))
if sys.argv[2]=='valma_version':
    print(pin['valma_version'])
else:
    print([c for c in pin.get('components',[]) if c.get('name')==sys.argv[2]][0]['version'])
" "$1" "$2"; }

VERSION="${VALMA_APP_VERSION:-$(read_pin "$REPO_DIR/pin.json" valma_version)}"
ALMA_PIN="$(read_pin "$REPO_DIR/pin.json" alma)"
ART_APP="Valma-${VERSION}-alma${ALMA_PIN}-mac-arm64.app.zip"
ART_SETUP="Valma-Setup-${VERSION}-alma${ALMA_PIN}-mac-arm64.zip"

echo "=== release pin: valma $VERSION, alma $ALMA_PIN"

# --- R2 credentials ---------------------------------------------------------
R2_ENV_FILE="$(cd "$REPO_DIR/../.." && pwd)/.env.d/cf-r2.env"
if [[ ! -r "$R2_ENV_FILE" ]]; then
  echo "FATAL: R2 credentials file not found or unreadable: $R2_ENV_FILE" >&2
  exit 1
fi
if ! grep -qE '^[[:space:]]*(R2_ACCOUNT_ID|R2_ACCESS_KEY_ID|R2_SECRET_ACCESS_KEY|R2_ENDPOINT|R2_BUCKET)=' "$R2_ENV_FILE"; then
  echo "FATAL: malformed R2 credentials file (missing expected keys): $R2_ENV_FILE" >&2
  exit 1
fi
set -a
# shellcheck disable=SC1090
source "$R2_ENV_FILE"
set +a
export AWS_ACCESS_KEY_ID="$R2_ACCESS_KEY_ID"
export AWS_SECRET_ACCESS_KEY="$R2_SECRET_ACCESS_KEY"
unset R2_ACCESS_KEY_ID R2_SECRET_ACCESS_KEY

if [[ "${R2_BUCKET:-}" != "vclawhub-assets" ]]; then
  echo "FATAL: R2_BUCKET in $R2_ENV_FILE is '${R2_BUCKET:-<unset>}' — expected vclawhub-assets (wrong bucket block guard)" >&2
  exit 1
fi
R2_BASE_URL="https://assets.vclawhub.com/download"

echo "=== R2: bucket vclawhub-assets, endpoint ${R2_ENDPOINT} (creds: cf-r2.env, key names only)"

# --- build ------------------------------------------------------------------
STAGE="$(mktemp -d /tmp/valma-release.XXXXXX)"
trap 'rm -rf "$STAGE"' EXIT

if [[ "$SKIP_BUILD" -eq 1 ]]; then
  echo "=== [skip-build] reusing existing dist/ artifacts"
else
  echo "=== building (build/macos/release.sh)"
  BUILD_LOG="$STAGE/build.log"
  if ! bash "$SCRIPT_DIR/release.sh" | tee "$BUILD_LOG"; then
    echo "FATAL: build failed; dist/ left untouched (log: $BUILD_LOG)" >&2
    exit 1
  fi
  if ! grep -q '^RELEASE-PACK-OK$' "$BUILD_LOG"; then
    echo "FATAL: build did not print RELEASE-PACK-OK marker; dist/ left untouched" >&2
    exit 1
  fi
fi

# --- hash -------------------------------------------------------------------
for f in "$ART_APP" "$ART_SETUP"; do
  if [[ ! -f "$REPO_DIR/dist/$f" ]]; then
    echo "FATAL: artifact missing: dist/$f (build it or use --skip-build with a fresh dist/)" >&2
    exit 1
  fi
done

declare -A SHA BYTES
for f in "$ART_APP" "$ART_SETUP"; do
  SHA[$f]="$(shasum -a 256 "$REPO_DIR/dist/$f" | awk '{print $1}')"
  BYTES[$f]="$(stat -f %z "$REPO_DIR/dist/$f")"
  printf 'artifact %s  %s bytes  sha256 %s\n' "$f" "${BYTES[$f]}" "${SHA[$f]}"
done

# --- upload -----------------------------------------------------------------
if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "=== DRY RUN: would upload (no upload, no verification):"
  for f in "$ART_APP" "$ART_SETUP"; do
    echo "  aws s3 cp \"$REPO_DIR/dist/$f\" \"s3://$R2_BUCKET/download/$f\" --endpoint-url \"$R2_ENDPOINT\" --region auto"
  done
  echo "DRY-RUN-OK"
  exit 0
fi

# Idempotent re-upload notice (object exists = same-version overwrite).
for f in "$ART_APP" "$ART_SETUP"; do
  if aws s3 ls "s3://$R2_BUCKET/download/$f" --endpoint-url "$R2_ENDPOINT" --region auto >/dev/null 2>&1; then
    echo "OVERWRITE: s3://$R2_BUCKET/download/$f already exists — will be overwritten (same-version re-upload allowed)"
  fi
done

echo "=== uploading both artifacts"
for f in "$ART_APP" "$ART_SETUP"; do
  echo "--- $f"
  aws s3 cp "$REPO_DIR/dist/$f" "s3://$R2_BUCKET/download/$f" --endpoint-url "$R2_ENDPOINT" --region auto
done

# --- verify -----------------------------------------------------------------
FAIL=0
n=0
for f in "$ART_APP" "$ART_SETUP"; do
  n=$((n + 1))
  url="$R2_BASE_URL/$f"
  tmp="/tmp/valma-dl-$n"
  echo "--- verifying $url"
  hdr="$(curl -fsS -D- -o "$tmp" "$url" 2>/dev/null)" || { echo "FAIL: GET $url failed (non-2xx or network error)"; FAIL=1; continue; }
  code="$(printf '%s' "$hdr" | head -1 | awk '{print $2}')"
  ctype="$(printf '%s' "$hdr" | tr -d '\r' | awk 'tolower($1)=="content-type:"{print $2}')"
  if [[ "$code" != "200" ]]; then
    echo "FAIL: $url returned HTTP $code (expected 200)"; FAIL=1; continue
  fi
  case "$ctype" in
    application/zip|application/octet-stream) ;;
    *) echo "FAIL: $url content-type '$ctype' not application/zip or application/octet-stream"; FAIL=1; continue ;;
  esac
  dsha="$(shasum -a 256 "$tmp" | awk '{print $1}')"
  if [[ "$dsha" != "${SHA[$f]}" ]]; then
    echo "FAIL: $url downloaded sha256 $dsha != local ${SHA[$f]}"; FAIL=1; continue
  fi
  echo "OK: HTTP 200, content-type $ctype, sha256 match"
  rm -f "$tmp"
done

if [[ "$FAIL" -ne 0 ]]; then
  echo "FATAL: verification failed above; uploaded objects were NOT auto-deleted (a human may keep or remove them)" >&2
  exit 1
fi

# --- GitHub release (skipped) ------------------------------------------------
# TODO: GitHub upload needs GH_TOKEN from the caller (the keychain gho_ token is
# not agent-accessible reliably). Run manually later via:
#   GH_TOKEN=... gh release create v<version> dist/<artifacts> --notes ...
gh_release_upload() {
  echo "SKIP: gh_release_upload not implemented — needs GH_TOKEN from the caller (manual 'gh release create')" >&2
  return 0
}
gh_release_upload || true

# --- summary ----------------------------------------------------------------
echo
echo "================ RELEASE UPLOAD SUMMARY ================"
for f in "$ART_APP" "$ART_SETUP"; do
  echo "  $R2_BASE_URL/$f"
  echo "    bytes : ${BYTES[$f]}"
  echo "    sha256: ${SHA[$f]}"
done
echo "========================================================"
echo "Reminders:"
echo "  (a) update landing/src/data/apps.json (urls + sha256 + size), then: npm run deploy:pages"
echo "  (b) GitHub Release is MANUAL: needs GH_TOKEN from the caller — run 'gh release create' yourself"
echo "RELEASE-UPLOAD-OK"
