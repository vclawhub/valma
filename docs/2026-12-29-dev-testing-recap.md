# Valma — dev & testing progress recap (2026-12-29)

Dated recap of where the Valma repo stands after the 2026-12-28 sprint
(S0–S6, v0.1.0 artifacts, CI attempts). Two evidence classes:

- **MEASURED** — run on the workstation 2026-12-29 00:40–01:10 (+08) by
  `vclaw-66e912`: git, `go test`, `wizard.sh doctor`, live HTTP probes.
- **DOCUMENTED** — stated in a repo file (citation `path:line`); not
  re-measured today. Three read-only scouts covered `docs/`, `app/`,
  `installer/`, `build/`; their citations were spot-checked, not re-derived.

## 1. Snapshot

| Item | State | Class |
| --- | --- | --- |
| Valma `main` | `1ffe301` = `github/main` | MEASURED (`git ls-remote`) |
| `forgejo/main` | `14c390f` — **4 behind** (`8020039`, `5265943`, `f650f42`, `1ffe301`); push blocked 2026-12-28 by a forgejo-side auth regression, "operator attention needed" | MEASURED tip · DOCUMENTED cause (seed-record.md:145-148) |
| Parent gitlink (vchat.email `c391270d8`) | pins `14c390f` — 4 behind Valma HEAD; not bumped | MEASURED |
| Sprints | S0–S5 **LANDED**, S6 **PARTIAL** per the plan's own status table; "S6a" is named but has no section and no commit (docs/valma/build-sprints.md:6, :95-101) | DOCUMENTED |
| Unit tests | app: 11 files / **63 top-level tests**, all 8 packages `ok` (`go test -count=1 ./...`, go1.27.5 darwin/arm64); installer: **0 tests** (3 packages, no test files); `gofmt -l` clean; `scripts/sync-contracts.sh --check` ok | MEASURED |
| Live chain (`bash wizard.sh doctor`) | **4/7** green at 2026-12-28T16:40:55Z; last all-green 2026-12-27T18:28:07Z | MEASURED (valma-setup-log.txt) |
| Published v0.1.0 | R2 + vclawhub.com/apps serve the **workstation build** (app.zip 61,609,778 B, Setup.zip 2,713,921 B; HTTP 200); the **mai-mac canonical build** the release notes describe is NOT what is live; GitHub Releases page is **empty** (draft only) | MEASURED (HTTP) · DOCUMENTED (lineage, seed-record.md:120-141) |
| Release CI | best-effort by operator ruling: 5 dispatches on 2026-12-28, one got a runner (both module test steps passed, build died on gofmt divergence → `setup-go` pinned 1.27.x), the rest "not acquired by Runner" | DOCUMENTED (docs/RELEASE-CHECKLIST.md:46-61, nodes.md) |
| Signing | ad-hoc only; Developer ID + notarization + stapling are operator-only | DOCUMENTED (seed-record.md:131-134) |
| Working tree | `M app/testdata/render/splash.png` (render-test artifact, pre-existing); `?? installer/valma-installer-arm64` (6,507,664 B, 2026-12-28 10:57 — `build-installer.sh` never deletes its `WORK_BIN`, build/macos/build-installer.sh:22); `alma` submodule carries an untracked `docs/valma/` (stale copies of build-sprints.md + the UX spec) | MEASURED |

## 2. Dev progress — sprint by sprint

Plan of record: docs/valma/build-sprints.md. Status words are the plan's.

| Sprint | Commit | What exists today | Gaps vs plan (cited) |
| --- | --- | --- | --- |
| S0 repo consolidation | `5cfb561` | one root `pin.json`, `docs/gates.json` as the only 7-gate list, `scripts/sync-contracts.sh` embed check | Marked LANDED but its own acceptance items remain: root `pin.json:2` is `"schema": 2` (plan: 3); `docs/gates.json:2` still says "installer … next iteration" and `:14` still hints `curl … install.sh \| sh`; `wrap-alma.sh`/`verify-valma.sh` still present; no `docs/UNINSTALL.md`; wizard log redirect has no umask (only `ENV_FILE`, wizard.sh:150) |
| S1 MyGo shell | `5cfb561` | `app/main.go`, `app/app.go` (all screens), `app/theme.go`, `internal/flow`, `internal/sim`; splash → landing → replayable 5-step wizard; failure card | Layout deviates from plan (no `internal/theme`, no `internal/ui/*`); default backend stays sim (main.go:34) |
| S2 pristine Alma fetch/verify/install | `a67d64a` | `internal/realbackend` `CheckMac`; engine in `installer/internal/steps/steps.go` (fetchDMG, mount/inspect, installApp) with sha256+size per URL leg | Plan's `app/internal/steps/alma_*.go` never created |
| S3 helper lane | `06c4e6c` | `internal/helper` (`Resolve`/`EnsureDaemon`/`Status`); bundle assembly `build/macos/build-valma-app.sh` | Bundled helper is copied from the **build host's** `~/.local/bin/magpie` with only a `>= pin` check (build-valma-app.sh:87-104); no magpie sha256/size in `pin.json` (plan: "Deferred to S3" fields, never added) — so helper/magpie.go:104-105's "bundle is built from the pinned submodule … trusted without a version check" premise does not hold |
| S4 real backend | `1380d23` | `WaitForModel` (`ErrKeyTimeout`), `WireAlma` + default-model verify; `-live` flag | Launch self-heal (`magpie alma default` at launch) absent; `magpie models` poll still exact-line (steps.go:466-480) |
| S5 persist + menubar + doctor + uninstall | `7add61f` | `internal/persist` state.json `0600`; `internal/menubar` tray (summary, gates, Re-run wizard, Open Alma); `internal/doctor` 7-gate executor (`-doctor`); `internal/uninstall` Plan/Execute (`-uninstall-dry`); `Prove` → `ALMA_MAGPIE_OK` | No app setup-log package (only a Ready-card string); menu lacks Open Magpie / Copy log / Stop helper / Quit |
| S6 packaging, release, uninstall | `f1df0d4` + ci/release commits | `build/macos/release.sh` (one entrypoint, both artifacts, pin-drift FATAL, `RELEASE-PACK-OK`), `release-upload.sh` (R2 publish + GET-verify), `.github/workflows/release.yml`, uninstall | **PARTIAL**: no Developer ID / notarization (operator-gated); "S6a" undefined; legacy cleanup (delete retired installer, stale wrap-alma docs) not done |

Two mai-mac build bugs found and fixed on the release path (`8020039`, `5265943`):
the `(! read -r _)` gofmt gate under `pipefail`, and a MISSING-HELPER marker
inside `Contents/` breaking `codesign --verify`.

### Installer v0.1 — spec'd but with no code

Against docs/installer-spec-v0.1.md (nine stages are wired in
`installer/cmd/valma-installer/main.go`):

- CI-built magpie artifact with sha256 — the installer downloads and runs
  upstream `install.sh` instead (documented deviation, installer/README.md:38-41).
- Post-install `alma --version == pin` gate (only plist version is checked).
- "Doctor green at tag" contract — `release.yml` has **no doctor step**; its
  header claim "CI re-runs the doctor gates" (release.yml:5-7) has no backing step.
- Opening Magpie's web page `:3430` — code does `open -a magpie`.
- Exit code 4 "unexpected" — classifier only returns 2/3.
- Token-match `magpie models` poll (still exact-line).
- Live install untested by design (installer/README.md:76-77).

## 3. Testing progress

### What the 63 tests cover (app)

| Area | Tests | Notes |
| --- | --- | --- |
| flow state machine | 8 (`internal/flow/state_test.go`) | fake clock: splash auto-advance/skip, step boundaries, step-4 1200 ms after open, completed flag, replay, exit keeps completed |
| doctor executor | 8 (`internal/doctor/doctor_test.go`) | all 7 gates.json ids exercised green/broken/all-down; shell fallback; bounded exec (`sleep 30` capped at 150 ms); real `sh` fakes + loopback httptest; HOME/PATH via `t.Setenv` |
| helper lane | 12 (`internal/helper/magpie_test.go`) | Resolve 3 branches, EnsureDaemon install/poll/skip/fail, Status toggles (401 = web up) |
| real backend | 9 (`internal/realbackend/real_test.go`) | SetupHelper, OpenHelperWindow → `:3430`, WaitForModel timeout → key flip, WireAlma, Prove marker + bounded hang, default model = pin; fake `magpie`/`alma`/`open` CLIs |
| uninstall | 8 (`internal/uninstall/uninstall_test.go`) | plan contents, execute + idempotent, foreign daemon untouched, Alma never targeted, dry-run byte-identical, symlink-escape fenced, bounded vs 60 s hang |
| persist | 7 (`internal/persist/state_test.go`) | round-trip, corrupt → zero, dir `0700`/file `0600`, exactly 3 keys ("no secrets") |
| menubar | 5 (`internal/menubar/menubar_test.go`) | summary text, rows, template + click dispatch; **tray runtime untestable** (menubar_test.go:104-106: Start/NewTray, 60 s ticker, real SetMenu — "Covered by launching `go run .`") |
| UI strings / render / theme | 6 files' worth: `strings_test.go` (3), `render_test.go` (1, 9 subtests), `render_more_test.go` (1), `theme_parity_test.go` (1) | strings are asserted by grepping **app.go source text** (mygo has no text extraction); renders are written to PNG, never compared |

### Untested surfaces

- Keyboard map, accessibility, motion table of the UX spec
  (docs/valma/uiux-splash-landing-wizard.md:750-783, :842-859).
- Step-4 mock Magpie window layout (sidebar/tab/masked key) — only two strings checked.
- The real tray/ticker (manual only).
- The whole installer module (0 tests).
- Live end-to-end: sim backend is the default; the real-backend wizard walk
  has never been run by a human with a real key paste (README.md:63,
  docs/RELEASE-CHECKLIST.md:74).

### Live chain, measured today

`bash wizard.sh doctor` at 2026-12-28T16:40:55Z (00:40 +08):

| Gate | Result | Why |
| --- | --- | --- |
| magpie-cli, magpie-daemon, gateway-up, model-catalog | ✓ | magpie 0.1.7862 (= pin), launchd `com.yetone.magpie.serve` running (pid 3274), `:3425/v1/models` → 200, `zhipu/glm-5.3-flash` listed |
| alma-api | ✗ | Alma not running (`:23001/api/settings` → no answer) |
| default-model | ✗ | `alma` CLI check fails while Alma is closed |
| alma-pin | ✗ | CLI check as above — **and** see drift below |

The three reds are one class: "Alma is not open on this workstation". The
last all-green run is 2026-12-27T18:28:07Z; the four runs since share the
same three reds.

**Pin drift (new today):** the workstation's Alma is now **0.4.3143**
(`alma --version`; `/Applications/Alma.app` plist) while `pin.json` pins
**0.4.3142**, and `alma-pin` is an exact-match gate. Alma auto-updates itself
(pristine rule, by design), so this gate goes red on every upstream bump
until the pin is bumped — including for the dummy user the day after install.

### Test hygiene

- `render_test.go:73-100` **writes 9 PNGs into the committed
  `app/testdata/render/` on every run** (no golden compare); bytes depend on
  the machine/mygo version. One `go test` on this workstation dirtied all 9
  files (MEASURED; 8 restored, `splash.png` was already dirty before).
- `go test -short` in `build-valma-app.sh:47-48` is a no-op: no
  `testing.Short` guards exist (also zero `t.Skip`, zero `time.Sleep`).
- Landing-doctor render fixtures use a 3-gate mini-report, not the real 7.

## 4. Release & publish state

### Pipeline (build/macos/)

| Script | Role | Gates | Status |
| --- | --- | --- | --- |
| `release.sh` | builds both artifacts at the pin | `sync-contracts.sh --check` (pin drift = FATAL), `ls` + sha256, `RELEASE-PACK-OK` | current |
| `build-valma-app.sh` | Go app → `.app` (+ bundled helper) | gofmt + `go vet`, `go test -short`, helper `>= pin` (WARN only), ad-hoc codesign + `--verify --strict` → `SIGN-OK`, zip + sha256 | current |
| `build-installer.sh` | installer binary → Setup zip | gofmt (`-w`), `go vet`, ad-hoc codesign + verify, sha256 | current; leaves `installer/valma-installer-arm64` behind |
| `release-upload.sh` | build + upload `vclawhub-assets/download/` + public GET/sha verify; `--skip-build`, `--dry-run` | wrong-bucket guard, 200 + content-type + sha256 | current; **GitHub release upload not implemented** ("needs GH_TOKEN", manual `gh release create`) |
| `wrap-alma.sh`, `verify-valma.sh`, `genicon.go`, `build/macos/README.md` | retired renamed-Alma DMG lineage (README.md:93) | — | **stale**: still present; `build/macos/README.md` still leads with it |

No timeouts in any `build/macos/*.sh` (none of the current scripts fetch).

### Two v0.1.0 lineages — which one is the release?

| Lineage | app.zip | Setup.zip | Where it is |
| --- | --- | --- | --- |
| Workstation build, 2026-12-28 10:57 | 61,609,778 B, sha `145d4c3d…` | 2,713,921 B, sha `27d08deb…` | **LIVE**: `assets.vclawhub.com/download/` (HTTP 200, content-length matches), `landing/src/data/apps.json` (commit `67430b3`), vclawhub.com/apps (HTTP 200); local `dist/*.ws-bak` |
| mai-mac canonical build (go1.27.5, helper 0.1.7918) | sha `53dd6748…` (size not recorded) | 2,676,198 B, sha `fbd0fff2…` | Setup.zip pulled back to `dist/` (MEASURED sha match); app.zip **not** in local `dist/`; GitHub Release **draft** `v0.1.0` (id 500863266) carries these hashes (DOCUMENTED) |

The public README path ("get it from github.com/vclawhub/valma/releases",
README.md:29) dead-ends today: the releases page shows "There aren't any
releases here" (MEASURED, HTTP 200). `dist/Valma-app-tmp.zip` (6,979,584 B,
sha `a782c8f4…`, 21:48) matches neither lineage and is undocumented.

### Still operator-only (verbatim class)

- Developer ID signing + notarization + stapling (Apple credentials).
- `gh release create` / publishing the draft (GH_TOKEN).
- First-human wizard walk with a real key paste.
- Forgejo auth regression (all workstation keys rejected 2026-12-28 evening).
- mai-mac power/nap settings for build-host duty (it slept mid-session).
- Which lineage is v0.1.0 (see table above).

## 5. Doc contradictions to settle

1. README.md:68 installer "🚧 v0.1.x in progress" and `pin.json:34` "not yet
   packaged for distribution" vs seed-record.md:120-126 "Published (2026-12-28)".
2. `release.yml:67` describes the artifact as "the wrapped Valma.app (pristine
   upstream Alma inside…)" — the build produces the thin Go shell, no Alma inside.
3. `pin.json:6` `$comment` still defines Valma.app as the renamed-Alma wrapper
   built by `wrap-alma.sh` (retired lineage).
4. "Both are ad-hoc signed" (release.yml:70) vs the plan's "never ship
   unsigned" / "ad-hoc only for dev" (build-sprints.md:855-857, :973).
5. README.md:83 "the installer consumes the same file [gates.json]" — the
   installer consumes only `internal/pin` + `internal/steps`.
6. Published v0.1.0 bundles helper **0.1.7918** while `pin.json`/README say
   **0.1.7862**; the `>=` gate explains it, no doc says it.
7. `build-sprints.md:783-790` plans `app/internal/gates|log|steps`; the code
   has `internal/doctor|helper|realbackend`.

## 6. Open items, in order

**P0 — a dummy user following the README cannot finish today**
1. Publish a GitHub Release (or point README step 2 + landing at
   vclawhub.com/apps) — the linked releases page is empty.
2. Decide the v0.1.0 lineage; make R2/apps.json/the draft release agree on
   one pair of hashes; delete or document `dist/Valma-app-tmp.zip`.
3. Pin drift: bump `pin.json` Alma to the current upstream (0.4.3143 today) or
   change `alma-pin` to a compatible-range check — otherwise doctor is red
   the day after install.

**P1 — release integrity**
4. Forgejo mirror is 4 commits behind (auth regression, operator).
5. Developer ID + notarization: Gatekeeper blocks a downloaded ad-hoc app on
   first launch (build/macos/README.md:41-43).
6. First real-human wizard walk with a live key paste (the only untested
   end-to-end path).
7. Parent gitlink bump to Valma HEAD (lead's call).

**P2 — correctness gaps the plan already names**
8. Bundled helper has no sha256 pin; it is whatever the build host had.
9. Installer: post-install `alma --version == pin`, token-match models poll,
   exit code 4, `:3430` web page; a doctor step on the CI path.
10. S0 leftovers: `pin.json` schema 3, gates.json stale comment + `curl | sh`
    hint, wizard log umask, `docs/UNINSTALL.md`.
11. App setup-log package (only a Ready-card string exists).

**P3 — hygiene**
12. Render tests must write to `t.TempDir()` (or compare goldens) — every
    `go test` dirties 9 committed PNGs.
13. `build-installer.sh` must delete its `WORK_BIN`.
14. Remove the stale `docs/valma/` copies inside the `alma` submodule; retire
    `wrap-alma.sh`/`verify-valma.sh`/`genicon.go`/`build/macos/README.md` or
    mark them retired; fix the release.yml body copy.
15. Installer module has no tests.

## 7. Method / limits

- `gh` is not authenticated on this workstation (no GH_TOKEN), so CI run
  history and the draft release were taken from the repo docs, not the API.
- Alma was not launched for this recap (user's desktop); the live
  `ALMA_MAGPIE_OK` round-trip is the 2026-12-28 record (seed-record.md:15-27),
  not re-run.
- Scout citations were spot-checked (status table, release.yml copy, helper
  comment, render_test writes, build-installer WORK_BIN, pin.json schema);
  line numbers are as of `1ffe301`.

## 8. P0 resolution — 2026-12-29 (same day, `vclaw-66e912`)

| P0 | Status | Evidence (MEASURED unless noted) |
| --- | --- | --- |
| 1 Publish path | **Fixed in repo; live after push + deploy** | valma `README.md` step 2 and `installer/Valma-Installer.command` now send users to vclawhub.com/apps. landing `src/data/apps.json` ("Install Valma" link, both flow steps, comment) and `AppsIndex.astro` caption → vclawhub.com/apps; landing commit `893ae5cfd0` (local). `npm run build` green; rendered `dist/apps/index.html` + `dist/index.html` carry the new copy, 0 hits for the releases URL. |
| 2 Lineage | **Partially resolved — blocked on mai-mac** | R2 and apps.json already agree on the workstation pair (unchanged, still live). The ruling's canonical mai-mac pair cannot be re-published now: mai-mac unreachable (ssh timeout, 00:55 +08) and its `app.zip` (sha `53dd6748…`) never completed the pull-back. `dist/Valma-app-tmp.zip` was a truncated transfer (not a zip) → deleted. Exact state and the finish sequence are in seed-record.md ("2026-12-29 status"). |
| 3 Pin drift | **Fixed** | `alma-pin` passes on the pinned build OR NEWER — docs/gates.json fragment + native Go probe (`versionAtLeast`, first MAJOR.MINOR.PATCH triple); 5 new tests green. Root cause found on the way: wizard.sh's jq `@tsv` transport doubled backslashes, so the first fragment containing a regex reached `eval` as `\\.` and never matched — doctor now reads NUL-delimited fields (lossless). Doctor on this workstation: **5/7**, `✓ Alma build is pinned or newer (0.4.3142)` with Alma 0.4.3143; through wizard.sh end to end, fake `alma` older/equal/newer/no-triple → ✗/✓/✓/✗; empty or malformed gates.json → exit 2. The two remaining reds are "Alma app closed". |

Left as labelled (dated documents): `docs/valma/build-sprints.md:123` and
`docs/installer-spec-v0.1.md:67` still word the gate as "== pinned".
