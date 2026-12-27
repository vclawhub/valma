# macOS build — minimal Valma wrapper of the Alma app

Produces `dist/Valma-<alma-version>-arm64.dmg`: the upstream Alma.app with our
name + icon, ad-hoc re-signed, packed as a drag-install DMG. The Alma
executable, bundle id (`com.yetone.alma`), frameworks and resources are
**unchanged** — the wrapper is presentation-only ("Out of Alma" ladder).

## Run (on a macOS arm64 host — mai-mac is the sanctioned build host)

```sh
bash build/macos/wrap-alma.sh                                  # fetch + wrap latest pinned
ALMA_VERSION=0.4.3142 SKIP_DOWNLOAD=1 ALMA_DMG=/tmp/alma.dmg bash build/macos/wrap-alma.sh
```

Requirements: `hdiutil`/`iconutil` (macOS built-ins), `go` (icon generator,
stdlib-only), `codesign` (CLT is enough — ad-hoc sign, no Developer ID).

## mai-mac probe (2026-12-28, profile c2b6 tailnet)

| Probe | Result |
| --- | --- |
| RTT workstation → mai-mac | 322–608 ms via DERP relay `lax` (no direct path, 0% loss) |
| ssh session open | 0.8–4.7 s |
| Relay throughput workstation → mai-mac | ~90–200 KB/s upload |
| Relay throughput mai-mac → workstation | ~352 KB/s download |
| mai-mac → GitHub releases | 0.3–11 MB/s (varies run to run; `gh-proxy.com` hit 30 MB/s) |
| Host | Apple M6, 12 cores, 24 GB, macOS 27.2.1, 349 GiB free; go 1.27.5, bun 1.4.5 (USTC brew mirror) |

## Round-trip estimate for a 204 MB DMG

| Leg | Path | Time |
| --- | --- | --- |
| Upload local dmg via relay | 195 MB @ ~91 KB/s | ~36 min — **avoided**: the wrapper script fetches the upstream DMG directly on mai-mac from GitHub releases |
| mai-mac fetch from GitHub releases | 204 MB @ 0.3–11 MB/s | 20 s – 11 min (run-to-run variance) |
| Wrap (copy 616 MB + icon + codesign + hdiutil) | local disk | ~2–4 min |
| Pull result back via relay | 204 MB @ ~352 KB/s | ~10 min |
| **Total** | | **~13–26 min** |

## Caveats (by design, not bugs)

* Ad-hoc signature: Gatekeeper will block first launch of a *downloaded* DMG
  ("right-click → Open" once, or `xattr -d com.apple.quarantine`). No Developer
  ID / notarization exists in this estate.
* `CFBundleIdentifier` stays `com.yetone.alma` so Alma's local API (`:23001`)
  and URL schemes keep working — which also means **Squirrel auto-update inside
  the wrapped app may replace/repair the bundle back to upstream Alma**. The
  wrapper is therefore a *presentation* overlay; treat an update as "rebuild
  the wrapper".
