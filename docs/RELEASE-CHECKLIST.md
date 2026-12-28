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


## mai-mac build recipe (the release path, measured 2026-12-28)

```bash
# 1. from workstation: ship source. Only mygo is needed from the alma submodule
#    (app/go.mod replace directive); full submodules are NOT required (installer
#    fetches magpie from its upstream pin at runtime). 5.5MB total.
cd agent-runtime/valma
git bundle create /tmp/valma-bundle.bundle --branches main
tar -czf /tmp/valma-mygo.tgz alma/desktop-native/third_party/mygo --exclude '.git'
scp -O /tmp/valma-bundle.bundle /tmp/valma-mygo.tgz chance@mai-mac.angler-salak.ts.net:/tmp/

# 2. on mai-mac (~2 min build)
ssh chance@mai-mac.angler-salak.ts.net
  git clone /tmp/valma-bundle.bundle -b main /tmp/valma-release
  cd /tmp/valma-release
  mkdir -p alma/desktop-native/third_party
  tar -xzf /tmp/valma-mygo.tgz           # lays down alma/desktop-native/third_party/mygo
  PATH=/opt/homebrew/bin:$PATH bash build/macos/release.sh

# 3. pull artifacts back (workstation), then continue at "Publish to the site"
#
# NOTES (measured v0.1.0): (a) mai-mac needs magpie installed (~/.local/bin/magpie)
# for the helper bundle — install with `curl -fsSL https://usemagpie.ai/install.sh | sh -s --`;
# helper gate is >= pin (0.1.7918 >= 0.1.7862 passes). (b) canonical artifacts are
# pulled back and published to BOTH R2 and GitHub Releases from the workstation.
scp -O chance@mai-mac.angler-salak.ts.net:'/tmp/valma-release/dist/*.zip' agent-runtime/valma/dist/
```

## CI (GitHub Actions, no local Mac needed)

> **OPERATOR DECISION 2026-12-28 (supersedes any "pay for runners" suggestion):** do NOT pay for
> GitHub macOS runners. Releases are built on **`mai-mac`** (`ssh chance@mai-mac.angler-salak.ts.net`,
> M6 / 24 GB, the workstation's peer Mac over tailscale). Ship the source there (git bundle +
> pinned-submodule tarball — mai-mac cannot resolve Forgejo hostnames), run `build/macos/release.sh`,
> pull artifacts back, hash-check, then publish to R2 + GitHub Releases. CI stays best-effort only.

    git tag v0.2.0 && git push origin v0.2.0     # triggers release.yml
    # macos-latest arm64 runner; go test (both modules) -> release.sh ->
    # artifacts attached to the GitHub Release.
    # MEASURED 2026-12-28: free-org macOS arm64 runners are capacity-gated -
    # FOUR dispatches sat queued 5-15 min then died with "The job was not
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
