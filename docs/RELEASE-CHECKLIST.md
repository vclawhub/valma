# Valma release checklist (the "next time" runbook)

Next release = ONE command, plus two small follow-ups. Tag-driven CI or
local build both work; artifacts land on R2 and go live on vclawhub.com.

## Local (macOS, arm64, this workstation)

    cd agent-runtime/valma
    # 1. bump pins (root pin.json): valma_version + components[alma].version
    #    + components[magpie].version; keep installer/internal/pin/pin.json in
    #    sync (scripts/sync-contracts.sh --check enforces).
    bash build/macos/release-upload.sh          # build + upload + verify
    #    (or --skip-build / --dry-run; VALMA_APP_VERSION=x.y.z overrides)

## CI (GitHub Actions, no local Mac needed)

    git tag v0.2.0 && git push origin v0.2.0     # triggers release.yml
    # macos-latest arm64 runner; go test (both modules) -> release.sh ->
    # artifacts attached to the GitHub Release.
    # MEASURED 2026-12-28: free-org macOS arm64 runners are capacity-gated -
    # three dispatches sat queued 5-15 min then died with "The job was not
    # acquired by Runner of type hosted even after multiple attempts". Both
    # module test steps DID pass on the one run that got a runner. Treat CI
    # as best-effort until the org pays for larger macOS runners; the local
    # build (this Mac or mai-mac) is the reliable path.

## Publish to the site (two small steps)

1. `landing/`: apps.json — new artifacts block (state published, measured
   bytes + sha256 from the upload summary), version bump; commit; push.
2. Deploy: `cd landing && npm run deploy:pages` (needs clean tree + pushed
   commit; wrangler uses CLOUDFLARE_API_TOKEN from workspace .env).
   Then `node scripts/verify-app-funnel.mjs https://vclawhub.com` → PASS.

## Still operator-only

- Developer ID signing + notarization + stapling (Apple credentials).
- `gh release create` for the GitHub Releases page (GH_TOKEN).
- First-human wizard walk with a real key paste.
