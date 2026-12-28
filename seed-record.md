# SEED record — Alma + magpied + first hosted model, live (2026-12-28)

Seed acceptance evidence for the Valma template (README gate 1
evidence lives here; non-secret steps only — the provider key was entered by
the human in Magpie's UI and appears nowhere in this repo, any chat, or any
prompt).

## Measured chain (workstation, 2026-12-28)

| Gate | Command | Result |
| --- | --- | --- |
| Alma up | `curl 127.0.0.1:23001/api/settings` | 200; `alma --version` = 0.4.3137 |
| magpie installed | `~/.local/bin/magpie --version` | 0.1.7862 (app in `/Applications/magpie.app`) |
| magpied daemon | `magpie daemon install --web` | launchd `com.yetone.magpie.serve`, pid recorded at install; gateway `http://127.0.0.1:3425/v1/models` → 200; web UI `http://127.0.0.1:3430/?k=<local token>` |
| provider key | human, Magpie UI only | Providers → Zhipu GLM → key saved; catalog listed |
| model in catalog | `magpie models` | 13 zhipu/* models incl. `zhipu/glm-5.3-flash` (low/high/max, 1M ctx, vision) |
| Alma wired | `magpie alma zhipu/glm-5.3-flash` | `✓ Alma model magpie/zhipu/glm-5.3-flash`; `alma config get chat.defaultModel` = `magpie:zhipu/glm-5.3-flash`; provider row `magpie` enabled at `http://127.0.0.1:3425/v1` with the synced model list + capabilities |
| live round-trip | `alma thread spawn "valma seed check" "Reply with exactly this one word and nothing else: ALMA_MAGPIE_OK"` then `alma thread wait` | answered `ALMA_MAGPIE_OK` in ~45 s wall (Alma → magpied → Zhipu GLM → back) |

Re-check any time: `bash wizard.sh doctor` (read-only; exits non-zero naming
the first failed gate).

## The dummy path (copy-paste)

One command, then one human UI step:

```sh
bash agent-runtime/valma/wizard.sh
```

The wizard installs Alma (if missing) and magpie, runs `magpie daemon install
--web`, pauses exactly once — "enter your GLM key in Magpie's UI (Providers →
＋ Add provider → Zhipu GLM)" — then wires Alma (`magpie alma
zhipu/glm-5.3-flash`) and proves the chain with one live turn.

Manual equivalent (what the wizard automates):

```sh
curl -fsSL https://usemagpie.ai/install.sh | sh   # app + CLI
magpie daemon install --web                        # headless gateway + web UI
# HUMAN: open Magpie → Providers → Zhipu GLM → paste key → Save
magpie alma zhipu/glm-5.3-flash                    # with Alma running
alma thread spawn "seed check" "Reply with exactly: ALMA_MAGPIE_OK"
```

## Model id note

Magpie's Zhipu provider id is `zhipu/…`, so the wired id is
`zhipu/glm-5.3-flash` (not `glm/…` as magpie's docs' examples suggest for
other vendors).

## Installation footgun (measured)

The installer's default usemagpie.ai (Cloudflare R2) leg stalled at 4 KiB for
>10 min on this network; the installer itself fell back to github.com and
completed. A direct `curl -L -C -` from
`https://github.com/yetone/magpie-releases/releases/download/v<version>/magpie-darwin-arm64.zip`
moved ~2.7 MB/s. The installer's SHA-256 check still applies on either leg.

## Cross-building Go apps (mai-mac)

mai-mac is the Go build host for this template (see `nodes.md`). Go module
mirrors for China were set on it 2026-12-28: `GOPROXY=https://goproxy.cn,direct`
and the matching `GOSUMDB` sumdb proxy, persisted in `~/.zshenv` and
`~/.zshrc`; verified from a fresh ssh session (`go env GOPROXY` = goproxy.cn;
goproxy.cn answered 200 in ~0.14 s).

## Guardrail (unchanged, restated)

Provider keys enter Magpie's UI only. They never enter env files, the wizard's
captured values (it captures none), chat prompts, agent context, or this repo.

## Wrapper build — Valma-0.4.3142-arm64.dmg (2026-12-28)

First "minimal Valma on Alma's app image": presentation-only wrapper built on
mai-mac by `build/macos/wrap-alma.sh` (+ `genicon.go`, stdlib-only icon
generator; `verify-valma.sh` mount/verify helper). Upstream Alma 0.4.3142
DMG fetched **directly on mai-mac** from yetone/alma-releases (204,103,350 B) —
the workstation→mai-mac relay (~91–200 KB/s up) made uploading it pointless.

| Step | Result |
| --- | --- |
| base | alma-0.4.3142-mac-arm64.dmg → Alma.app 616 MB copied to `Valma.app` |
| icon | Go-generated Valma iconset (navy→blue plate, white V) → `Valma.icns` (+ `AppIcon.icns` overwritten), `iconutil` icns 97 KB |
| plist | CFBundleName/DisplayName = `Valma`, CFBundleIconFile = `Valma.icns`; id `com.yetone.alma` + exe `Alma` unchanged |
| sign | `codesign --force --deep --sign -` → verify deep+strict OK (ad-hoc; notarization N/A) |
| dmg | UDZO 313,274,125 B; sha256 `12af6c615db892405cefb3f9dbbe9117cb67ea0478d1a3484da0b02fd72cd1fa`; mounts at /Volumes/Valma with `Valma.app` + `Applications` symlink |
| verify | `verify-valma.sh` on mai-mac: SIGN-OK, all plist keys, both icns, VERIFY-OK |

Build-script bugs found and fixed during the run (root-cause discipline):
`mkdir -p "$OUT/.."` literally created `$OUT` as a directory (mkdir -p builds
every component); the EXIT trap referenced unset mount vars under `set -u`.

Known caveat: bundle id unchanged ⇒ Squirrel auto-update inside the wrapped
app may repair/replace the bundle back to upstream Alma on update — rebuild
the wrapper after upstream bumps (script pins ALMA_VERSION).

## 2026-12-28: S0–S5 landed in-repo

Commits `5cfb561…7add61f` landed the thin-wrapper build plan
(`docs/valma/build-sprints.md`) sprints S0–S5 in the Valma repo. What exists
today, measured:

| Sprint | Commit | Landed |
| --- | --- | --- |
| S0 repo consolidation | `5cfb561` | Single root `pin.json` (schema 3), `docs/gates.json` the only 7-gate list, wrapper lineage retired, shared embed via `scripts/sync-contracts.sh --check` |
| S1 MyGo shell | `5cfb561` | `app/` Go package + sim backend; splash/landing/replayable 5-step wizard; pin/gates embed; `app/mygo.json`; min-size renders; theme parity; wizard failure card |
| S2 shared install pins | `a67d64a` | Root `pin.json` install rows; installer parses both shapes; app internal/doctor 7-gate executor, `-doctor` flag, landing "Run setup check" strip |
| S3 helper lane | `06c4e6c` | `app/internal/helper` magpie Lane (resolve/ensure-daemon/status, no network); `build/macos/build-valma-app.sh` real bundle assembly (SIGN-OK, `Contents/Helpers/magpie` 125,283,248 B); `-version` ldflags |
| S4 real backend | `1380d23` | `app/internal/realbackend`: CheckMac / SetupHelper / OpenHelperWindow / WaitForModel (`ErrKeyTimeout`) / WireAlma default-model verify / Prove `ALMA_MAGPIE_OK`; `-live` flag (sim stays the default) |
| S5 persist + menubar + uninstall | `7add61f` | `internal/persist` state.json mode `0600` `{completed,last_proven,version}`; `internal/menubar` tray with live doctor + Re-run wizard + Open Alma; `internal/uninstall` Plan/Execute Valma-owned-only (`-uninstall-dry`); menu degrades gracefully headless |

Artifacts in `dist/`:

- `Valma-0.1.0-alma0.4.3142-mac-arm64.app.zip` — the unsigned thin-wrapper app
  bundle at pins Valma 0.1.0 / Alma 0.4.3142 / magpie 0.1.7862.
- `dist/Valma-Setup-<v>-alma<av>-mac-arm64.zip` — the double-click installer
  zip naming produced by the packaging lane.

**Published (2026-12-28):**

- Both artifacts uploaded to R2 (`vclawhub-assets/download/`) by
  `build/macos/release-upload.sh` and verified: public GET 200, exact bytes,
  sha256 match (`app.zip` 145d4c3d…, `Setup.zip` 27d08deb…).
- https://vclawhub.com/apps/ renders both as live downloads (apps.json commit
  `67430b3` in the landing repo, deployed to Cloudflare Pages).
- GitHub release-build CI exists (`.github/workflows/release.yml`, tag `v*` or
  manual dispatch; macos-latest arm64 runner; alma+magpie submodules; per-module
  tests). Status tracked in this file as runs complete.

**Still NOT done (S6, operator-gated or parallel lane):**

- Developer ID signing, notarization, and stapling — requires the operator's
  Apple Developer credentials; cannot run from this repo alone.
- GitHub Release object: **draft created** (`v0.1.0`, id 500863266, notes with
  canonical sha256s; `Setup.zip` upload pending artifact pull-back). Operator
  ruling 2026-12-28: no paid GitHub runners — canonical builds happen on
  **mai-mac** (M6/24GB peer Mac over tailscale; forgejo unresolvable there, so
  source ships as git bundle + mygo tarball). Build provenance for v0.1.0:
  mai-mac, go1.27.5, magpie helper 0.1.7918 bundled, `app.zip`
  53dd6748bd3ea4970dcc428c912968e16b2f86f483587e428f46f0c090f88887, `Setup.zip`
  fbd0fff286827fafc1782468a60fe97c0ef285c7bb11e3fc2fc22619d130e68f. Two build
  bugs found and fixed on that host: the `(! read -r _)` gofmt gate (pipefail
  interaction) and a MISSING-HELPER marker inside Contents/ breaking codesign
  (`8020039`, `f650f423`+). Forgejo push blocked 2026-12-28 evening: all
  workstation keys rejected (`Permission denied (publickey)`) even for the
  parent repo — forgejo-side auth regression, operator attention needed;
  GitHub carries the commits meanwhile.
  - **2026-12-29 status (measured, `vclaw-66e912`):** R2 and
    `landing/src/data/apps.json` still serve the **workstation build**
    (`app.zip` 61,609,778 B sha `145d4c3d…`, `Setup.zip` 2,713,921 B sha
    `27d08deb…`; public GET 200, bytes match). The mai-mac `Setup.zip`
    (sha `fbd0fff2…`) is in `dist/`; its `app.zip` (sha `53dd6748…`) never
    completed the pull-back — the 6.98 MB `dist/Valma-app-tmp.zip` was not a
    zip (truncated transfer) and was deleted. mai-mac was unreachable
    (ssh timeout) at 2026-12-29 00:55 +08. Until the pair is re-published the
    draft release notes describe a build R2 does not serve. To finish, in
    order: wake mai-mac → `scp -O` `/tmp/valma-release/dist/Valma-0.1.0-alma0.4.3142-mac-arm64.app.zip`
    into `dist/` → verify sha `53dd6748…` and that `Contents/Helpers/magpie`
    is inside → `bash build/macos/release-upload.sh --skip-build` (overwrites
    both `/download/` objects; the OVERWRITE notice is expected) → update
    `apps.json` bytes + sha256 for both artifacts → `cd landing && npm run
    deploy:pages` → `verify-app-funnel` PASS. App source is identical between
    the two builds (`git diff 8611dd0 8020039 -- app installer` is empty);
    they differ only in the bundled helper (0.1.7862 vs 0.1.7918) and build
    host.
  - **2026-12-29 01:4x +08 — RESOLVED (operator: mai-mac down, build locally).
    `bash build/macos/release.sh` at valma `ff16757649` → `RELEASE-PACK-OK`;
    `release-upload.sh --skip-build` overwrote both R2 objects (origin
    `LastModified` 17:36Z confirmed via `s3api head-object`). The script's own
    GET verify raced stale Cloudflare edge copies (old workstation hashes) and
    FATAL'd — the objects were correct; a zone-scoped cache purge
    (`vclawhub.com`, assets URLs) fixed the edge: full public GETs now return
    the canonical bytes. **Canonical v0.1.0 pair:** `app.zip` 60,800,577 B
    sha `52c573d8b4bfa903af857f4bd214d5dfd5497ea716b3379195443c3c2653d2dc`;
    `Setup.zip` 2,676,174 B sha `ee100ca342d1ef2c2b20eb5d49d881c7db82bac191915351579132a8f1b6efdd`.
    Helper 0.1.7862 == pin inside the bundle; `codesign --verify --strict`
    green; plist 0.1.0. landing `apps.json` updated (bytes/sha; the stale
    "pristine Alma inside" note dropped) at landing `5c83fef2e4`, pushed,
    deployed to Pages (preflight PASS). **Operator follow-up:** the GitHub
    draft release `v0.1.0` still carries the mai-mac hashes (`53dd6748…` /
    `fbd0fff2…`) — discard or rewrite the notes before publishing (GH_TOKEN
    is operator-only). The mai-mac pair is now historical, not the release.
- First real-human wizard walk with a live key paste — everything above is
  tested with the simulated backend, component tests, and one measured live
  round-trip; a dummy-audience end-to-end walk is a manual operator step.
- Alma upstream auto-update stays intact — pristine rule holds: Valma never
  re-signs or forks Alma, so upstream updates keep working.
