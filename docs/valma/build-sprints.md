# Valma.app — build sprints S0–S6

* Date: 2026-12-28
* Status: build plan of record for the thin-wrapper redesign. S0–S5 LANDED
  2026-12-28 (see the per-sprint status column below); S6 partially landed —
  release script landing with S6a; Developer ID/notarization/operator-gated.
* Lives in: `agent-runtime/valma/alma/docs/valma/` (Alma tree, per the docs
  assignment). All `agent-runtime/valma/...` paths below are relative to the
  **Valma repo root** `agent-runtime/valma/` (the submodule parent), not to the
  `alma/` submodule, unless prefixed with `alma/`.
* Governing inputs (read for this plan):
  - `docs/2026-12-28-alma-review-thin-wrapper-redesign.md` — architecture split
    and the S0–S6 verdicts
  - `docs/installer-spec-v0.1.md` — pristine-Alma fetch/verify/copy contract,
    three pin gates, "tested and pinned" release discipline
  - `docs/2026-12-28-design-review-and-first-run-ux.md` — UX gaps G1–G9
  - `docs/gates.json` — the only gate list (7 gates)
  - `pin.json` — the version contract (single source after S0)
  - `installer/` (Go installer WIP), `build/macos/` (wrapper + build scripts),
    `prototype/first-run/` (earlier HTML first-run prototype), `wizard.sh`,
    `Valma Setup.command`
  - Companion UI/UX spec: `alma/docs/valma/uiux-splash-landing-wizard.md`
* Framework constraint: **Valma.app is Go + MyGo**, the exact framework Alma
  desktop uses (`alma/desktop-native/`: Go 1.27.x, `github.com/egoist/mygo`
  v0.7.4 required in `alma/desktop-native/go.mod`, vendored/patched at
  `alma/desktop-native/third_party/mygo`, configured by
  `alma/desktop-native/mygo.json`). Valma reuses the pinned submodule's MyGo
  unchanged (see S1).

---

## 0. Product definition and ownership

**Valma.app** is the thin wrapper app bundled with headless `magpie`, running
alongside pristine **Alma desktop**:

- The human double-clicks **one** app, `Valma.app` (own bundle id
  `app.vclawhub.valma`, `LSUIElement=YES` menu-bar agent + one onboarding
  window). No terminal, no config file, no words like "gateway" or "daemon" on
  screen.
- Under the hood the machine needs exactly two existing upstreams: Alma (the
  chat window, `com.yetone.alma`, self-updating) and Magpie (the local pooled
  model gateway, `magpied` on `127.0.0.1:3425`, web UI on `127.0.0.1:3430`,
  wiring Alma through `magpie/internal/agent/alma.go`).
- Valma.app orchestrates the two upstreams and displays state. It holds no
  model logic, no provider keys, and no Alma bundle.

### 0.1 Ownership note — Alma.app pristine / magpie upstream / Valma ours

| Piece | Owner | Valma **may** | Valma **must never** |
|---|---|---|---|
| **Alma.app** (`Alma.app`, bundle id `com.yetone.alma`, MIT, upstream `yetone/alma`, submodule @ `266a82bdf`) | Upstream `yetone/alma` + `yetone/alma-releases` | Locate by bundle id; fetch the pinned upstream DMG; sha256-verify before mount; staging dir + `ditto` copy into `/Applications`; launch it; check `/api/health` (`:23001`); read `alma config get chat.defaultModel`; install its CLI side effect (`~/.local/bin/alma` on first start, `alma/desktop-native/internal/app/fa6_cli.go:11-81`) | Fork, patch, rename, rebrand, re-sign, bundle inside Valma.app, rebuild, or stop its self-update; write `/api/providers` or `/api/settings` directly; read/log `/api/providers` (returns plaintext `apiKey`, `alma/server-go/internal/providers/row.go:33-40`) |
| **magpie / `magpied`** (MIT, upstream `yetone/magpie`, submodule @ `5ac6a95b2`; launchd label `com.yetone.magpie.serve`) | Upstream `yetone/magpie` | Ship the pinned headless magpie CLI binary inside `Contents/Helpers/magpie`; copy it to a stable path; run `magpie daemon install --web`, `daemon status`, `daemon web`, `models`, `alma <model>`, `doctor --json`, `uninstall`; poll the gateway `:3425/v1/models` and the tokenized web UI `:3430/?k=…` | Fork or replace the Magpie web app (rejected in the design review); run the unpinned `curl … install.sh \| sh`; write provider keys anywhere; write Alma's provider row/settings itself instead of calling `magpie alma` |
| **Valma.app** (ours, bundle id `app.vclawhub.valma`) | **Valma repo** (`agent-runtime/valma/`) | Own the Go + MyGo shell: window, theme tokens, splash, landing, replayable 5-step wizard, render tests, menu-bar status/menu, doctor executor over `docs/gates.json`, setup log, bundle `pin.json`/`gates.json`, uninstall UX, Developer ID signing/notarization, release CI | Hold, capture, log, or proxy provider keys; embed model routing logic; bundle or mutate Alma.app; touch `/Applications/Alma.app` other than installing the pristine pinned copy |

**Wiring ownership is Magpie's**: `magpie/internal/agent/alma.go` creates and
maintains the Alma provider row named `magpie` (type `openai`, base URL
`http://127.0.0.1:3425/v1`, gateway key per agent), syncs models/settings,
stashes keys (`alma.takeout`, `alma.through`, `alma.wasoff`), and deletes only
the row it made (`alma.go:826-877, 983-1068, 1103-1166`). It talks to Alma at
`http://localhost:23001` (`alma.go:56-65`). Valma therefore delegates every
Alma write to `magpie alma <provider/model>` / `magpie alma default` /
`magpie alma disconnect` and only *reads* `alma config get chat.defaultModel`
to verify.

### 0.2 Single sources of truth (established in S0)

| Contract | Canonical file | Consumers | Embedding mechanism |
|---|---|---|---|
| Versions, DMG URL/sha256/size, model, endpoints | root `pin.json` | build scripts, installer lib, Valma.app, docs | Generated build-time copy into each Go package dir (gitignored) because Go `go:embed` cannot reference parent directories; `scripts/sync-contracts.sh` does the copy and a drift check fails if a duplicate is tracked |
| Doctor gates (7) | `docs/gates.json` | `wizard.sh doctor`, Valma.app doctor (`valma --doctor` and menu), skill `skills/valma-model-lane/SKILL.md` cites it | Same generated-copy mechanism; bundle also carries `Contents/Resources/gates.json` |
| UI/UX | `alma/docs/valma/uiux-splash-landing-wizard.md` (this tree) | `app/` (Go app), `app/preview/` (web preview) | Doc only |
| Website/web preview | `app/preview/` | reviewers, design QA | Static preview, not shipped in `Valma.app` |

### 0.3 Guardrails that hold across every sprint

1. Provider keys enter **Magpie's own UI only** — never Valma memory, argv,
   env, state files, logs, prompts, or repo.
2. Never write Alma providers/settings directly; call `magpie alma …`.
3. Never modify, rename, re-sign, or bundle `Alma.app`; its updater
   (`nupdate`, `Resources/app-update.yml` → `https://updates.alma.now/`) stays
   intact.
4. magpied binds loopback only (`127.0.0.1:3425`); no public port.
5. No `curl | sh`: helper binary ships pinned inside Valma.app; DMG downloads
   are sha256-verified before opening.
6. One log, mode `0600`; no secrets ever; "Copy report for my helper" is the
   support channel, never a terminal.

---

## 1. Sprint summary and dependency table

| Sprint | Title | Depends on | Can parallelize with | Effort (engineer-days)* | Exit gate (short) | Status |
|---|---|---|---|---|---|---|
| **S0** | Repo consolidation | — | — | 0.5–1 | One pin, one gate list, wrapper retired, doc bugs fixed | **LANDED** 2026-12-28 (`5cfb561`) |
| **S1** | Valma.app MyGo shell | S0 | (S2/S3 backend can start after S1 window exists; UI data fake) | 3–4 | Splash + landing + 5-step wizard render & replay tests green | **LANDED** 2026-12-28 (`5cfb561`) |
| **S2** | Pristine Alma fetch/verify/install | S0, S1 | S3 | 2–2.5 | Gates `alma-pin`, `alma-api`; pristine bundle verified | **LANDED** 2026-12-28 (`a67d64a`) |
| **S3** | Headless magpie bundle + daemon | S0, S1 | S2 | 1.5–2 | Gates `magpie-cli`, `magpie-daemon`, `gateway-up` | **LANDED** 2026-12-28 (`06c4e6c`) |
| **S4** | Key step + wiring | S0, S1, S2, S3 | — | 1.5–2 | Gates `model-catalog`, `default-model`; no direct Alma writes | **LANDED** 2026-12-28 (`1380d23`) |
| **S5** | Prove + doctor | S0–S4 | — | 1.5–2 | All 7 gates green; `ALMA_MAGPIE_OK`; log 0600; menu bar | **LANDED** 2026-12-28 (`7add61f`) |
| **S6** | Packaging, signing, notarization, update, uninstall | S0–S5 | — | 3–4 | Signed + notarized + stapled app; release CI; uninstall leaves Alma | PARTIAL — uninstall + bundle assembly landed in S5/S3; release script landing with S6a; Developer ID/notarization/operator-gated |

\* Effort is for one engineer familiar with Go and MyGo; S2 and S3 run in
parallel after S1 (S1 only needs to provide the step 2/3 screen containers, or
S2/S3 can be built backend-first and bound when S1 lands). Total **14–17.5
engineer-days** (~3–4 calendar weeks single-threaded; ~2 weeks with S2‖S3).

```text
S0 ──▶ S1 ──┬──▶ S2 ──┬──▶ S4 ──▶ S5 ──▶ S6
            └──▶ S3 ──┘
```

### 1.1 Gate → sprint ownership (`docs/gates.json`, 7 gates, in order)

| Gate id | Title (from gates.json) | Green after | Verified in app by |
|---|---|---|---|
| `alma-api` | Alma local API on 23001 | S2 | `curl -m 3 -sf http://127.0.0.1:23001/api/settings` |
| `magpie-cli` | magpie CLI installed | S3 | stable `~/Library/Application Support/Valma/bin/magpie` non-empty |
| `magpie-daemon` | magpie daemon service installed | S3 | `magpie daemon status` exits 0 |
| `gateway-up` | gateway answers on 3425 | S3 | `curl -m 3 -sf http://127.0.0.1:3425/v1/models` |
| `model-catalog` | model in catalog: `$MODEL` | S4 | `magpie models` contains exact `provider/model` token |
| `default-model` | Alma default model = `magpie:$MODEL` | S4 | `alma config get chat.defaultModel` == `magpie:$MODEL` |
| `alma-pin` | Alma build == pinned (`$ALMA_PIN`) | S2 | `alma --version` contains pin `0.4.3142` |

`$MODEL` = `zhipu/glm-5.3-flash` (from `pin.json`), `$ALMA_PIN` = `0.4.3142`.

---

## S0 — Repo consolidation

**Goal.** One product boundary, one version contract, one gate list, and the
retirement of the "Valma.app = renamed Alma" lineage before any app code is
written.

### Scope (in)

- **Retire the wrapper lineage.** Delete `build/macos/wrap-alma.sh` and
  `build/macos/verify-valma.sh` (they rename `CFBundleName` to `Valma`, ad-hoc
  re-sign, and keep `com.yetone.alma`; they break Alma's updater TeamIdentifier
  check and the bundle-id+name single-instance lock — see redesign §1.3 and
  §2.5). Keep `build/macos/genicon.go` for Valma.app's own icon (re-paletted to
  the Valma design tokens in S6). Rewrite `build/macos/README.md` so it
  documents only what remains.
- **Single `pin.json`.** Promote the root `pin.json` to schema 3 and make it
  the sole version contract by folding in the installer manifest shape:
  - `valma_version` (`"0.1.0"` at S0),
  - `alma`: `version` `"0.4.3142"`, `dmg_url`
    `https://github.com/yetone/alma-releases/releases/download/v0.4.3142/alma-0.4.3142-mac-arm64.dmg`,
    `dmg_url_fallback_prefix` `"https://gh-proxy.com/"`, `sha256`
    `"0fd3cda89a57b908dfa5f359f19b817d1ee4c8f1eb6500d1b32a9fcd67b166c7"`,
    `size` `204103350`, `app_name` `"Alma"`, `bundle_id` `"com.yetone.alma"`,
  - `magpie`: `version` `"0.1.7862"`, `model` `"zhipu/glm-5.3-flash"`
    (artifact asset/sha256/size fields are added in S3),
  - `gateway`: `base` `"http://127.0.0.1:3425"`, `models`
    `"http://127.0.0.1:3425/v1/models"`, `web` `"http://127.0.0.1:3430"`,
  - `alma_api`: `"http://127.0.0.1:23001"`.
  Delete the duplicate tracked `installer/internal/pin/pin.json`; make
  `installer/internal/pin/pin.go` embed a build-time copy generated by
  `scripts/sync-contracts.sh` from root `pin.json` (written to the ignored
  path `installer/internal/pin/pin.json`), so there is one tracked truth. The
  same mechanism later feeds `app/internal/contract/pin.json` and
  `app/internal/gates/gates.json` (S5) and `Contents/Resources/pin.json` (S6).
- **Gates single source.** Keep `docs/gates.json` as the only list; fix it:
  - `magpie-cli` `fix_hint` currently tells the user to run `curl -fsSL
    https://usemagpie.ai/install.sh | sh` — replace with a Valma-native hint
    ("open Valma and choose Set up again / Replay the wizard; the helper is
    bundled with Valma.app").
  - `model-catalog` check: tighten from substring `grep -q "$MODEL"` to exact
    `provider/model` token match (e.g. match `(^|[[:space:]])$MODEL([[:space:]]|$)`
    so `zhipu/glm-5.3-flash-low` cannot satisfy `zhipu/glm-5.3-flash`).
  - Update the `$comment` to name the consumers: `wizard.sh doctor`,
    `skills/valma-model-lane/SKILL.md`, and Valma.app's doctor executor (S5);
    remove "installer consumes next iteration" once S0 lands the generated-copy
    wiring.
- **WIP bug fixes in the existing assets** (redesign §2.5):
  - `installer/internal/steps/steps.go:466-477` `modelListed` exact-line parse →
    token match on `magpie models` output (ported into `app` in S4; fix here
    first so the legacy installer is not wrong while it remains).
  - `build/macos/build-installer.sh:23-24` uses `$WORK_BIN` before assignment
    under `set -u` (and has a bogus `go build … || true` line) → order the
    assignment before the build, drop the `|| true` build.
  - `wizard.sh:214` `exec > >(tee -a valma-setup-log.txt) 2>&1` creates the log
    at default umask (0644) → set `umask 077` before the redirect and/or
    `chmod 600` the log; installer already opens `valma-setup-log.txt` mode
    `0600` (`installer/cmd/valma-installer/main.go:126`).
  - `wizard.sh:338` opens `http://127.0.0.1:3425` (gateway API, no UI) → open
    the tokenized web UI URL printed by `magpie daemon status` / `magpie daemon
    web` (`http://127.0.0.1:3430/?k=…`).
  - Freeze `wizard.sh` + `Valma Setup.command` as the **terminal fallback +
    doctor** (no new features; product surface moves to Valma.app).
- **Doc fixes.**
  - `docs/2026-12-28-design-review-and-first-run-ux.md` G4: LaunchAgent path is
    `~/Library/LaunchAgents/com.yetone.magpie.serve.plist`
    (`magpie/internal/daemon/launchd.go:17-25`), **not** LaunchDaemons. Add a
    one-page `docs/UNINSTALL.md` (or a stub linking S6's uninstall section).
  - `README.md`: "Version contract" still says Alma `0.4.3137` — fix to
    `0.4.3142` (pin); replace the "Wrapped desktop app — Valma.app" section
    (which describes `build/macos/wrap-alma.sh`) with the thin-wrapper
    description and pointer to this plan; state the quickstart is Valma.app,
    with `wizard.sh` as fallback.
  - `docs/installer-spec-v0.1.md`: mark the `build/macos/wrap-alma.sh` statement
    as RETIRED per the redesign; keep the pristine-Alma + magpie-only-build
    contract.
  - Update `build/macos/README.md` (wrapper instructions removed; probe tables
    can stay as historical build-host notes).
- **Leave untouched as UX history:** `prototype/first-run/` is the earlier
  HTML prototype; the authoritative UI spec is
  `alma/docs/valma/uiux-splash-landing-wizard.md`, the web preview lives at
  `agent-runtime/valma/app/preview/`, and the Go app lives at
  `agent-runtime/valma/app/` (created in S1 and the parallel preview work).
- **Deferred to S3:** the magpie artifact `asset`/`sha256`/`size` fields are
  added to `pin.json` in S3 after the helper is built and measured; S0 does
  not invent hashes.

### Scope (out)

- No app code, no new UI, no installer rewrite, no packaging/signing.
- Do not delete `installer/` yet (its `steps.go` is still the reference
  implementation until S2 ports it and S5/S6 retire it).
- Do not run or modify the upstream submodules `alma/` or `magpie/`.

### Deliverables (files)

| Path (relative to `agent-runtime/valma/`) | Action |
|---|---|
| `build/macos/wrap-alma.sh` | delete |
| `build/macos/verify-valma.sh` | delete |
| `build/macos/README.md` | rewrite (no wrapper; genicon + build-host notes) |
| `build/macos/genicon.go` | keep as-is in S0 (re-tokenized in S6) |
| `pin.json` | rewrite to schema 3 single contract |
| `installer/internal/pin/pin.json` | delete (build artifact copy, gitignored) |
| `installer/internal/pin/pin.go` | embed generated copy; struct matches schema 3 |
| `scripts/sync-contracts.sh` | new: copy root `pin.json`/`docs/gates.json` to each embed dir (gitignored) + drift check |
| `.gitignore` | ignore generated embed copies (`installer/internal/pin/pin.json`, later `app/internal/contract/pin.json`, `app/internal/gates/gates.json`) |
| `docs/gates.json` | fix `magpie-cli` hint, `model-catalog` token check, comment |
| `build/macos/build-installer.sh` | fix `$WORK_BIN` ordering; source pin via generated copy; log 0600 check |
| `installer/internal/steps/steps.go` | `modelListed` token match |
| `wizard.sh` | log 0600, open `:3430/?k=…`, keep guide/doctor as fallback |
| `README.md` | pin version, thin-wrapper section, quickstart rewrite |
| `docs/installer-spec-v0.1.md` | retire wrap-alma clause |
| `docs/2026-12-28-design-review-and-first-run-ux.md` | fix G4 LaunchAgent path |
| `docs/UNINSTALL.md` | new (or link to S6 uninstall contract) |
| `skills/valma-model-lane/SKILL.md` | confirm cites `docs/gates.json`; no `:3425` UI pointer |

### Acceptance gates

- `git ls-files '*pin.json'` returns exactly `pin.json`; root pin carries
  Alma `0.4.3142` + sha256 `0fd3cda…66c7` + size `204103350` + bundle id
  `com.yetone.alma`, Magpie `0.1.7862`, model `zhipu/glm-5.3-flash`,
  `gateway.*`, `alma_api`, `valma_version`.
- `docs/gates.json` parses; gate ids in order are exactly
  `alma-api, magpie-cli, magpie-daemon, gateway-up, model-catalog,
  default-model, alma-pin`; no `curl … | sh` anywhere in product hints/docs.
- `grep -R "wrap-alma\|LaunchDaemons/com.yetone.magpie" agent-runtime/valma
  --exclude-dir={alma,magpie,.git}` hits only dated historical docs
  (`seed-record.md`, the 2026-12-28 review); `build/macos/` has no wrapper.
- `bash -n wizard.sh`; `bash wizard.sh doctor` runs read-only and names the
  first failed gate with non-zero exit; log file after a run is mode `600`.
- `installer` `--dry-run` (after `scripts/sync-contracts.sh`) exits 0 with no
  dialogs and verifies the root pin's DMG hash.
- Docs: README version equals pin; G4 shows `LaunchAgents`; UNINSTALL.md
  exists.

### Dependencies

None. Blocks S1–S6.

### Effort

0.5–1 engineer-day.

---

## S1 — Valma.app MyGo shell

**Goal.** A standalone **Valma.app** skeleton in Go + MyGo (same framework and
visual language as Alma desktop), with its own bundle identity and the full
splash → landing → replayable 5-step wizard UI driven by a simulated backend,
proven by render and state tests. Visual/behavioral contract:
`alma/docs/valma/uiux-splash-landing-wizard.md`.

### Scope (in)

- **Go module at `app/`** (`agent-runtime/valma/app/`, module
  `github.com/vclawhub/valma/app`):
  - `go.mod`: `require github.com/egoist/mygo v0.7.4` with
    `replace github.com/egoist/mygo => ../alma/desktop-native/third_party/mygo`
    so Valma compiles against the **exact** vendored/patched MyGo Alma uses
    (submodule `alma/` @ `266a82bdf`). Release CI must initialize submodules;
    if a standalone clone is ever needed, vendor an unmodified copy of that
    directory — never a different MyGo version or fork.
  - `app/mygo.json` modeled on `alma/desktop-native/mygo.json`: `name` `"Valma"`,
    `identifier` `"app.vclawhub.valma"` (own bundle id — never
    `com.yetone.alma`), `version` from pin `valma_version`, `out` `"build"`,
    `macos.infoPlist` minimal (mic/documents entries not needed; `LSUIElement`
    finalized in S6 packaging).
- **Window** (`app/main.go`): `mygo.NewWindow(mygo.WindowOptions{…})` per UI
  spec — 1120×760 DIP, min 960×640, `TitleBarStyle: mygo.TitleBarHidden`,
  `TrafficLightPosition: &mygo.Point{X: 19, Y: 21}`,
  `HideWindowButtons: runtime.GOOS != "darwin"`, `Title: "Valma"`,
  `CornerRadius: 12` (web mock / native), background from theme. Copy the
  window-option idiom from `alma/desktop-native/main.go:71-89` (not the sidecar
  or menus code — Valma owns no sidecar).
- **Theme** (`app/internal/theme/theme.go`): copy Alma's token values and
  `UI()` builder from `alma/desktop-native/internal/theme/theme.go` (`Light()`
  lines 50–74, `Dark()` lines 76–98, `For()`, `UI()`): Background `#f4f4f6` /
  `#1a1a1e`, Foreground `#1c1c21` / `#ededf1`, Card `#ffffff` / `#232327`,
  Secondary/Muted `#f1f1f4` / `#2d2d33`, MutedForeground `#85858d` / `#8b8b94`,
  Primary `#45474e` / `#c6c8ce`, PrimaryForeground `#ffffff` / `#17181b`,
  Border `#e3e3e8` / `#333339`, Destructive `#d64545` / `#f28b82`, Ring = Primary,
  Radius 10, FontSize 13. Add only Valma's semantic success extension
  (`SuccessFill`/`SuccessText`/`SuccessTint`) documented in the UI spec; do not
  diverge from Alma tokens.
- **Flow state machine** (`app/internal/flow/`):
  - States: `Splash`, `Landing` (incomplete / completed), `Wizard{step 1..5}`.
  - Replay/keyboard semantics exactly as the UI spec §"Replay semantics" and
    §"Keyboard map": splash skips on click/Space/Enter/Esc and auto-advances at
    2000 ms; landing `Replay wizard`/`Set up again` → step 1 fresh transient
    state; `← Home`/Esc exits wizard keeping completed if step 5 was reached;
    Ready `Replay the wizard` resets to step 1; reaching step 5 sets completed
    and persists it to `~/Library/Application Support/Valma/state.json`
    (0600; no secrets).
  - `Backend` interface (methods: `CheckMac`, `SetupHelper`,
    `OpenHelperWindow`, `WaitForModel`, `WireAlma`, `Prove`, `OpenAlma`,
    `Completed`) with a `sim` implementation in
    `app/internal/sim/sim.go` that reproduces the spec's simulated delays
    (step 2 ~700 ms "Checking…" → result; step 4 1.2 s wait after button →
    "✓ Model connected") using an injectable clock/ticker so tests are
    deterministic and never sleep.
  - Transient step state cleared on replay; splash timers cancelled on skip;
    in-flight step cannot be advanced by Space/Enter.
- **Screens** (`app/internal/ui/`): `splash.go`, `landing.go`, `wizard.go`,
  `wizard_steps.go`, `components.go` implementing every component/size/string
  in the UI spec (window shell, top bars, landing hero/cards/inventory
  collapsible/footer, stepper, step cards, status cards, mock Magpie window,
  big check, buttons, pills, progress bar). Include the failure card pattern
  from `docs/2026-12-28-design-review-and-first-run-ux.md` §3 (Destructive
  card, reason line, `Try again`, `Copy report for my helper`) for step errors;
  no terminal output.
  - Use MyGo idioms from `alma/desktop-native/`:
    `internal/app/fr_quicksetup.go:63-95` (Column max-width, Text styling,
    ButtonBase hover/click with `Key`), `internal/app/c2_pa.go:78-121`
    (c2PaErrorWindow/c2PaErrorView: hidden-titlebar window + centered Column +
    Text + outline button `sButton`), `internal/app/settings_kit.go:85-110`
    (btnOpt/sButton look variants). Valma copies the idioms into its own
    package; it cannot import Alma's `internal/app`.
- **Render tests** (`app/internal/ui/render_test.go`, `flow/state_test.go`):
  - `ui.Render(view, 1120, 760, 1)` / `ui.RenderSVG(...)` (idiom:
    `alma/desktop-native/internal/app/fa3_rendersvg_test.go`,
    `gwmine_trail_test.go:31-36`): assert non-nil frames at 1120×760 and
    min-size 960×640 for splash, landing (incomplete + completed), and each
    wizard step; assert key strings render (splash wordmark/subtitle; landing
    H1/sub/CTA/cards; each wizard step's exact strings), legend/pixel checks for
    background/card/primary tokens, no panics at min size.
  - Deterministic state tests with fake clock: splash auto-advance at 2000 ms
    and skip keys; step 2 700 ms transition; step 4 button → 1.2 s connected;
    replay resets transient state and keeps completed rules; Esc/Home paths;
    Space/Enter guards; disabled Continue until connected.
  - Theme parity test asserting the exact Alma hex values in both palettes.
- **Non-goals in S1:** no subprocess execution, no filesystem install actions,
  no network, no menu-bar item, no signing/bundling; the preview HTML at
  `app/preview/` (parallel work unit) is the browser mirror and is not
  embedded in the app in S1.

### Scope (out)

- Real install/network/CLI calls (S2–S5), menu-bar status/menu (S5), packaging,
  signing, notarization, release CI (S6).

### Deliverables (files)

| Path (relative to `agent-runtime/valma/`) | What |
|---|---|
| `app/go.mod`, `app/go.sum` | module `github.com/vclawhub/valma/app`; MyGo replace to `../alma/desktop-native/third_party/mygo` |
| `app/main.go` | mygo.App bootstrap, window options (1120×760 etc.), app view entry |
| `app/mygo.json` | bundle config (`Valma`, `app.vclawhub.valma`, version from pin) |
| `app/internal/theme/theme.go` | Light/Dark palettes from Alma `theme.go`, success extension, `UI()` |
| `app/internal/flow/state.go` | screen/step state machine, replay + keyboard rules, persistence interface |
| `app/internal/flow/state_test.go` | fake-clock state tests |
| `app/internal/flow/backend.go` | `Backend` interface definitions |
| `app/internal/sim/sim.go` | simulated backend with injectable clock/delays |
| `app/internal/ui/splash.go` | S0 splash screen |
| `app/internal/ui/landing.go` | S1 landing (incomplete/completed) |
| `app/internal/ui/wizard.go`, `wizard_steps.go` | wizard shell + 5 steps |
| `app/internal/ui/components.go` | cards, buttons, pill, stepper, mock Magpie window, progress |
| `app/internal/ui/render_test.go` | render/SVG assertions at 1120×760 and 960×640 |
| `app/preview/` | (parallel unit) web preview mirror, not shipped |

### Acceptance gates

- `docs/gates.json`: **not exercised** by S1 (simulated backend; the app must
  not report any gate as green from the sim backend — the sim is dev/test only
  and compiled out/behind a build flag for release).
- S1 exit checks: `go test ./...` and `go vet ./...` in `app/` pass; render
  tests cover splash, landing (2 states), wizard (5 steps) at 1120×760 and
  960×640; state tests prove replay/keyboard/delay semantics; theme token test
  matches Alma values; no network/subprocess/time.Sleep in tests.
- UI conformance review against `alma/docs/valma/uiux-splash-landing-wizard.md`
  (every string/size/color/timing/state present).

### Dependencies

S0. Can begin immediately after S0; S2/S3 backends can develop in parallel once
the `Backend` interface freezes.

### Effort

3–4 engineer-days.

---

## S2 — Pristine Alma fetch / verify / install

**Goal.** Find or install **pristine upstream Alma** (bundle id
`com.yetone.alma`) at the pinned version, preserving Alma's own self-update,
without ever re-signing/renaming/rebundling it.

### Scope (in)

- **Port the proven installer logic** from `installer/internal/steps/steps.go`
  (fetchDMG `:96-136`, mountPoint `:137-150`, inspectApp `:151-182`,
  installApp `:183-229`, LaunchAlmaAndWait `:395-424`) into
  `app/internal/steps/` as a Go library owned by Valma.app; keep the legacy
  installer compiling until S5 parity, then retire it in S6.
- **Locate by bundle id.** Search `/Applications/Alma.app` and running apps by
  `CFBundleIdentifier == com.yetone.alma` (read Info.plist via
  `/usr/libexec/PlistBuddy`/`plutil`; `/Applications` plus a LaunchServices
  query for a running/moved copy). Read `CFBundleShortVersionString`:
  - `== pin.alma.version` (`0.4.3142`): found; ensure running/launchable.
  - `< pin`: **launch and let Alma self-update** (upstream `nupdate`); never
    replace, re-sign, or download over it. If update fails/stays old, surface
    the failure card with the reason and retry (doctor gate `alma-pin` will
    name the mismatch).
  - missing (fresh Mac): fetch pinned DMG.
- **Fetch + verify + install** (reusing installer guarantees):
  - Download from `pin.alma.dmg_url` (`yetone/alma-releases` v0.4.3142) to a
    temp file; fallback leg prepends `dmg_url_fallback_prefix`
    (`https://gh-proxy.com/`); **sha256 verified against
    `pin.alma.sha256` and byte size against `pin.alma.size` on every leg
    before the DMG is opened/mounted** (R2-stall lesson, seed-record.md).
  - Mount with explicit mountpoint, `hdiutil attach -nobrowse -readonly
    -mountpoint …` (locale-proof; installer `mountPoint`).
  - Inspect mounted `Alma.app`: bundle id `com.yetone.alma`, version == pin,
    `CFBundleExecutable` present and non-zero size.
  - Install to `/Applications` from a **staging dir + `ditto`**; administrator
    dialog only if a direct write is denied; never an `/dev/stdin` install
    source (estate pitfall 2026-11-29: 0-byte installs); post-copy binary size
    + version verification; detach mount; clean temp files.
  - Launch `Alma.app` (`open -a /Applications/Alma.app`), wait for local API
    `http://127.0.0.1:23001/api/health` (or `/api/settings`) to answer with
    timeout/backoff (installer `LaunchAlmaAndWait`).
- **Self-update intact checks:** do not touch `CFBundleName`/`CFBundleIdentifier`
  (`com.yetone.alma`), `Resources/app-update.yml`, code signature, or
  TeamIdentifier; never bundle Alma. Preserve single-instance semantics (lock
  keyed by bundle id + app name, `third_party/mygo/single_instance.go`).
- **UI binding (wizard Step 2 "Your Mac"):** show the "Checking…" state
  (~700 ms minimum in the real app only if the check returns faster, so the
  state is visible; in sim exactly 700 ms), then
  `Alma found — version <pin.alma.version> ✓` with the version read from the
  installed app/pin, or drive the download/install flow with progress and the
  failure card on errors. Gate `alma-pin` needs the `alma` CLI at
  `~/.local/bin/alma`, which Alma installs on first start
  (`alma/desktop-native/internal/app/fa6_cli.go:11-81`) — Step 2 must leave
  Alma launched before reporting success.
- **No direct Alma writes:** this sprint only locates/installs/launches and
  reads health/version via the `alma` CLI.

### Scope (out)

- Bundling/installing magpie (S3), key step/wiring (S4), proving (S5), Alma
  version comparison feedback beyond the fixed failure card, updates of
  Valma.app itself (S6).

### Deliverables (files)

| Path (relative to `agent-runtime/valma/`) | What |
|---|---|
| `app/internal/steps/alma_locate.go` | bundle-id detection, version/arch read, running-app lookup |
| `app/internal/steps/alma_fetch.go` | download primary/fallback, sha256+size verification before open |
| `app/internal/steps/alma_install.go` | locale-proof mount, inspect, staging + `ditto`, admin fallback, post-copy verify, launch + health wait |
| `app/internal/steps/alma.go` | `CheckAndInstallAlma(ctx, pin)` entrypoint used by wizard step 2 |
| `app/internal/steps/alma_test.go` | fixture Info.plist detection, version compare, verify-before-open test, staging/0-byte detector, fake runner tests (no network) |
| `app/internal/platform/admin.go` | macOS admin prompt helper (osascript/authorization) used only when write denied |
| `app/internal/ui/wizard_steps.go` (edit) | Step 2 binds real backend + `Checking…`/found states + failure retry |
| `scripts/sync-contracts.sh` (edit) | feed generated pin copy into `app/internal/contract/` |

### Acceptance gates

- From `docs/gates.json`:
  - `alma-pin`: after Step 2 on a Mac without Alma, pristine 0.4.3142 is
    installed and launched; `~/.local/bin/alma --version` contains `0.4.3142`;
    `/Applications/Alma.app` `CFBundleShortVersionString` == `0.4.3142`, bundle
    id == `com.yetone.alma`; DMG sha256 == pin before mount; signature and
    TeamIdentifier are upstream's (not ad-hoc), `app-update.yml` untouched.
  - `alma-api`: while Alma runs, `curl -m 3 -sf
    http://127.0.0.1:23001/api/settings` succeeds (health check used by
    Valma).
- Fresh-Mac test (or clean `/Applications` snapshot in a VM) and
  already-installed-at-pin test both pass; older-version path launches Alma and
  leaves its updater alone; sha256 mismatch aborts before mount and shows the
  failure card; no 0-byte install; no prompts in automated tests.

### Dependencies

S0 (single pin + gates), S1 (window/step container). Can run in parallel with
S3 after S1's `Backend` interface is frozen.

### Effort

2–2.5 engineer-days.

---

## S3 — Headless magpie bundle + daemon

**Goal.** Ship the pinned headless magpie CLI inside `Valma.app`, copy it to a
stable install path, register the launchd service with the web UI enabled, and
verify the loopback gateway answers.

### Scope (in)

- **Build/obtain the headless helper at its pin.** First task: resolve the
  redesign's open question — upstream `make release-cli`
  (`magpie/Makefile:178-186`) builds `dist/magpie-cli-<os>-<arch>` with tags
  `nogui packedassets conptypair`; confirm it includes `daemon`, `alma`,
  `models`, `doctor`, `uninstall`, **and** the web server used by `daemon
  install --web` (`127.0.0.1:3430`). If the `nogui` target lacks the web
  server, bundle the pinned full CLI build instead and record the decision in
  this sprint + `build/macos/README.md`. Build from the `magpie/` submodule at
  its committed SHA (`5ac6a95b2`), assert `magpie --version` ==
  `pin.magpie.version` (`0.1.7862`; bump pin only after a measured run), and
  write the artifact `sha256`/`size` into root `pin.json`
  (`magpie.artifact{asset, sha256, size}`). **Never** run the unpinned
  `curl … install.sh | sh` from Valma.
- **Bundle layout:** `Valma.app/Contents/Helpers/magpie` (0755) built by
  `build/macos/build-helper.sh` (release packaging in S6).
- **Verify + stable path.** On first run, sha256-verify
  `Contents/Helpers/magpie` against `pin.magpie.artifact.sha256`; copy to
  `~/Library/Application Support/Valma/bin/magpie` (dir 0700, binary 0755;
  atomic temp+rename) **before** `magpie daemon install --web`, because the
  LaunchAgent records the invoking binary path
  (`magpie/internal/daemon/daemon.go:395-422`). If the installed binary already
  matches the pin hash, skip the copy.
- **Daemon install + web UI.** Run the stable binary:
  `magpie daemon install --web` (launchd label `com.yetone.magpie.serve`,
  plist at `~/Library/LaunchAgents/com.yetone.magpie.serve.plist`,
  `magpie/internal/daemon/launchd.go:17-25`; logs at
  `~/Library/Logs/magpie/serve.log`). Capture `magpie daemon status` output to
  obtain the tokenized web URL `http://127.0.0.1:3430/?k=<token>` (or use
  `magpie daemon web`); hold the URL in memory/state only, do not write the
  token to the log. Re-run `magpie daemon install --web` on Valma/helper
  version change so the service tracks the new binary; skip when unchanged.
- **Health poll.** Poll `http://127.0.0.1:3425/v1/models` with timeout/backoff
  until HTTP 200; error with the failure card if it never answers. Also verify
  `magpie daemon status` reports installed/running.
- **UI binding (wizard Step 3 "Helper"):** three status rows driven by real
  events, exact strings in the UI spec:
  1. `Downloading helper (63 MB)` → ✓ (in S3 the bytes come from the bundled
     helper; the row reflects prepare/verify/copy progress; keep the exact
     spec label),
  2. `Starting it so it runs when your Mac turns on` → ✓ (`daemon install
     --web`),
  3. `Checking the connection` → ✓ (gateway `/v1/models` 200).
  Note text: `It lives in your menu bar. You can quit this window and the
  helper keeps working.` (actual menu-bar item lands in S5). Failure at any
  row shows the failure card with retry; no terminal.
- **Menu-bar lifecycle note:** "Stop helper" (`magpie daemon stop`) and
  service persistence semantics documented for S5's menu; quitting Valma must
  leave the magpie LaunchAgent running.

### Scope (out)

- Provider key entry, model polling, `magpie alma` wiring (S4); prove/doctor
  menu (S5); signing/notarization/release CI (S6); uninstall (S6).

### Deliverables (files)

| Path (relative to `agent-runtime/valma/`) | What |
|---|---|
| `pin.json` | add `magpie.artifact{asset, sha256, size}` (measured in this sprint) |
| `build/macos/build-helper.sh` | build `magpie-cli` from pinned submodule (`release-cli` or decided full CLI), assert version, print sha256/size |
| `app/internal/steps/magpie_bundle.go` | locate bundled helper, sha256 verify, copy to `~/Library/Application Support/Valma/bin/magpie` |
| `app/internal/steps/magpie_daemon.go` | `daemon install --web`, status parsing (installed/PID/web token URL), gateway `/v1/models` poll, reinstall on version change |
| `app/internal/steps/magpie.go` | `SetupHelper(ctx, pin)` orchestration + progress events for the three rows |
| `app/internal/steps/magpie_test.go` | fake `magpie` script tests: install args, skip-if-hash-match, URL parse, health retry/timeout; no real launchd in unit tests |
| `app/internal/ui/wizard_steps.go` (edit) | Step 3 real progress rows + failure retry |

### Acceptance gates

- From `docs/gates.json`:
  - `magpie-cli`: `$MAGPIE_BIN` resolves to
    `~/Library/Application Support/Valma/bin/magpie` and is executable;
  - `magpie-daemon`: `magpie daemon status` exits 0; plist exists at
    `~/Library/LaunchAgents/com.yetone.magpie.serve.plist`;
  - `gateway-up`: `curl -m 3 -sf http://127.0.0.1:3425/v1/models` succeeds.
- Helper binary sha256 == pin and `magpie --version` == pin (measured); daemon
  survives logout/reboot (launchd `RunAtLoad`/KeepAlive from `daemon install`);
  web UI URL is `http://127.0.0.1:3430/?k=…` (never `:3425`); no `curl | sh`
  in any Valma code path; loopback only (`lsof -iTCP:3425` bound to 127.0.0.1).

### Dependencies

S0 (single pin), S1 (step container/Backend interface). Parallel-safe with S2.

### Effort

1.5–2 engineer-days.

---

## S4 — Key step + wiring

**Goal.** Make the one human step happen in Magpie's own web UI (never in
Valma), then wire Alma to the pinned model **through Magpie's own `magpie alma`
command**, never by writing Alma providers/settings directly.

### Scope (in)

- **Open Magpie's tokenized web UI.** Button `Open the helper window` (wizard
  Step 4) opens the URL parsed from `magpie daemon status` / `magpie daemon web`
  — `http://127.0.0.1:3430/?k=<token>` — in the default browser (`open <url>`);
  never `http://127.0.0.1:3425` (gateway API, no UI — the old `wizard.sh:338`
  bug). Valma embeds no copy/fork of the Magpie web app.
- **Key-wait poll.** Poll `magpie models` until the pinned model token
  (`pin.magpie.model` = `zhipu/glm-5.3-flash`) appears, using an **exact
  `provider/model` token match** (split lines into whitespace fields; compare
  exact field; display names/effort suffix rows in
  `magpie/internal/cli/providers_cli.go:580-586` must not break it, and
  `zhipu/glm-5.3-flash-low` must not match `zhipu/glm-5.3-flash`). Poll with
  backoff (e.g. start 2 s, cap 5 s) and a user-facing timeout (15 min, matching
  the installer; friendly retry on timeout). The key is typed only in Magpie's
  UI; Valma never reads `/api/providers`, env, or process memory for keys.
- **Wire via Magpie.** Once the model is in the catalog and Alma's local API is
  reachable (`http://127.0.0.1:23001/api/health`; launch Alma via S2 if
  needed):
  - run `magpie alma <provider/model>` (exact pinned model), which creates /
    updates the Alma provider row `magpie` and sets `chat.defaultModel`
    (`magpie/internal/agent/alma.go:826-877`), then
  - verify with `alma config get chat.defaultModel` ==
    `magpie:<provider/model>` (gate `default-model`).
  - **Never** call Alma `/api/providers` or `/api/settings` from Valma (no
    PUT/POST/DELETE); `magpie` owns stash keys and cleanup.
- **Launch self-heal.** On Valma launch (after splash, non-blocking), if
  Alma is reachable and `chat.defaultModel` is not `magpie:*` and the helper is
  running with the model in catalog, run `magpie alma default` (redesign §2.6
  "re-run `magpie alma default` at launch if `chat.defaultModel` is not
  `magpie:*`") — prevents Alma Quick Setup overlap on a mid-wired state.
- **Port drift detection.** Read Alma health on `:23001`. Magpie hardcodes
  `http://localhost:23001` (`magpie/internal/agent/alma.go:56-65`); if Alma
  serves on another port (`ALMA_PORT` or port walk `23001..23100`), wiring
  silently no-ops. Valma detects this and surfaces a doctor failure with fix
  hint (upstream fix out of scope).
- **UI binding (wizard Step 4 "Your key"):**
  - two columns: left numbered steps, right decorative mock Magpie window
    (title `Magpie`, tabs `Providers`/`Models`/`Settings`, model field
    `zhipu/glm-5.3-flash`, masked key input) — exact strings/layout in UI spec;
  - below: pulsing `Waiting for your model…` + button `Open the helper
    window`; when the model token is detected (or in preview after the
    specified 1.2 s simulation) the status becomes `✓ Model connected` and the
    footer primary `Continue` enables; `Continue` runs `WireAlma`, verifies
    `default-model`, then advances to Step 5 once S5 lands (in S4 the wiring
    result is visible/verified; the prove screen is S5);
  - timeout/error shows the failure card with retry and `Copy report for my
    helper`; no terminal.
- **Guard tests:** static test/grep that app code contains no `/api/providers`
  or `/api/settings` write calls, no `magpie install.sh`/`curl | sh`, and no
  key capture; step 4 mock field is decorative (non-focusable/read-only).

### Scope (out)

- Live round-trip prove and doctor executor/menu bar (S5); packaging/signing
  (S6); adding providers beyond the pinned model (explicitly "later" per Ready
  screen).

### Deliverables (files)

| Path (relative to `agent-runtime/valma/`) | What |
|---|---|
| `app/internal/steps/key.go` | web UI URL retrieval/open, `magpie models` token poll with backoff/timeout, connectivity detection |
| `app/internal/steps/wire.go` | `magpie alma <model>` invocation, `alma config get chat.defaultModel` verify, launch-time `magpie alma default` heal, port-drift detection |
| `app/internal/steps/key_test.go`, `wire_test.go` | token-match fixtures (display names, effort suffixes, suffix traps), fake-runner command args tests, timeout/backoff (fake clock), no-write guard test |
| `app/internal/ui/wizard_steps.go` (edit) | Step 4 real bindings: waiting/connected states, Open helper button, Continue enable/disable, failure card |
| `app/internal/flow/backend.go` (edit) | real backend implementation wired for CheckMac/SetupHelper/Key/Wire |

### Acceptance gates

- From `docs/gates.json`:
  - `model-catalog`: `magpie models` output contains the exact token
    `zhipu/glm-5.3-flash` after the human saved the key in Magpie's UI;
    negative fixture tests reject `zhipu/glm-5.3-flash-low` / display-name-only
    lines;
  - `default-model`: `alma config get chat.defaultModel` ==
    `magpie:zhipu/glm-5.3-flash` after Valma's wire step.
- `magpie alma <model>` is the only Alma-mutating call (grep of app code: zero
  `/api/providers` or `/api/settings` writes; zero key reads/log lines); helper
  window opens `:3430/?k=…`; token URL never written to the setup log; wiring
  succeeds with Alma launched fresh and when already running at pin; no
  provider key is ever requested or stored by Valma.

### Dependencies

S0, S1, S2, S3.

### Effort

1.5–2 engineer-days.

---

## S5 — Prove + doctor

**Goal.** Prove the whole chain end to end (`ALMA_MAGPIE_OK`), unify doctor on
`docs/gates.json`, write the helper log mode `0600`, and add the menu-bar
status/menu so a dummy never sees Terminal.

### Scope (in)

- **Live prove (the ALMA_MAGPIE_OK check).** After wiring, run one real
  round-trip through Alma using the `alma` CLI seam installed by Alma
  (`~/.local/bin/alma`): create a thread with the seed prompt
  (`alma thread spawn "valma check" "Reply with exactly this one word and
  nothing else: ALMA_MAGPIE_OK"`, then wait on it — seed-record.md measured
  ~45 s) and verify the answer contains exactly `ALMA_MAGPIE_OK`; enforce a
  timeout (e.g. 90 s) and retry/failure card. Never dump provider data or
  credentials to UI/log; only the pass/fail and timing. Reaching Step 5
  "Ready" requires this proof to have passed (the Step 5 sub reads "One test
  message was answered — Alma, the helper, and your model all talk to each
  other.").
- **Doctor executor over the single gate list.** Embed/generate root
  `docs/gates.json` into the app (generated copy `app/internal/gates/gates.json`
  via `scripts/sync-contracts.sh`; also copied to bundle resources in S6). The
  executor evaluates the gates **in file order** with env vars `MAGPIE_BIN`
  (stable path), `ALMA_BIN` (`~/.local/bin/alma` or resolved), `MODEL`
  (`pin.magpie.model`), `ALMA_PIN` (`pin.alma.version`), running each `check`
  shell fragment read-only (`/bin/bash -c`, because gates use `[[ … ]]` and
  `$MAGPIE_BIN`/`$ALMA_BIN`; short timeout per gate) and returning
  ok/fail + title + `fix_hint`. The app binary supports a headless
  `valma --doctor` mode (same executor; exits non-zero naming the first failed
  gate) for CI pre-tag gates and remote helpers. UI "Run doctor" renders the
  list with success/destructive states.
- **Setup log (0600, no secrets).** Canonical log
  `~/Library/Logs/Valma/setup.log` (directory 0700, file created/opened with
  mode `0600` and `chmod 0600` on existing files), append per run with a run
  header (timestamp, pins, Valma version), stage results, gate results, prove
  result. Never keys, never Alma provider payloads, never the Magpie web token.
  The "Copy log" menu action copies/exports the log as `valma-setup-log.txt`
  (the product-facing name on the Ready helper card); the Ready card's exact
  string stays `For your helper: send valma-setup-log.txt` per the UI spec.
- **Menu-bar agent + menu.** Add the menu-bar status item (MyGo tray/menu
  idiom; final `LSUIElement=YES` activation policy in S6 packaging): status dot
  green iff all 7 gates pass / red otherwise; items: **Open Alma**, **Open
  Magpie window** (tokenized `:3430/?k=…`), **Run doctor**, **Copy log**,
  **Stop helper** (`magpie daemon stop`, per redesign §2.2 lifecycle), **Quit**.
  Quit Valma leaves the magpie LaunchAgent running; Dock icon only while the
  onboarding window is open (window close hides Dock, keeps menu bar).
- **Completion + landing state.** Reaching Step 5 marks completed, persists to
  `~/Library/Application Support/Valma/state.json` (0600, no secrets); landing
  shows `● Setup complete`, primary `Open Alma →`, secondary `Set up again`;
  replay semantics as the UI spec. `Open Alma` launches `/Applications/Alma.app`
  (or activates it).
- **Retire legacy onboarding duplication.** After app doctor parity with
  `wizard.sh doctor` on the same machine (all 7 gates same results), mark
  `installer/` + `build/macos/build-installer.sh` + `installer/Valma-Installer.command`
  legacy for removal in S6; `wizard.sh` remains the terminal fallback/doctor.
  `wizard.sh doctor` and Valma doctor consume the identical `gates.json`.

### Scope (out)

- Signing, notarization, release CI, uninstall UX (S6). Adding providers/models
  beyond the pinned model is out of scope for v0.1 (Ready card explains the
  three moves for later).

### Deliverables (files)

| Path (relative to `agent-runtime/valma/`) | What |
|---|---|
| `app/internal/steps/prove.go` | `alma thread spawn`/wait round-trip, `ALMA_MAGPIE_OK` assertion, timeout |
| `app/internal/gates/gates.go` | JSON load, ordered executor, env resolution, per-gate timeout, result model |
| `app/internal/gates/gates_test.go` | fixture gate results (fake commands), order parity vs `docs/gates.json`, fix_hint passthrough, first-failure exit naming |
| `scripts/sync-contracts.sh` (edit) | generate `app/internal/gates/gates.json` from root docs; drift check |
| `app/internal/log/log.go` | 0600 append log at `~/Library/Logs/Valma/setup.log`, redaction guard, export name helper |
| `app/internal/log/log_test.go` | mode 0600 assertion, dir 0700, no-secret fixture pass |
| `app/internal/app/menubar.go` | status item + menu (Open Alma, Open Magpie window, Run doctor, Copy log, Stop helper, Quit) |
| `app/cmd/valma` / `app/main.go` (edit) | `--doctor` headless mode; completion persistence; launch self-heal hook from S4 |
| `app/internal/ui/wizard_steps.go` (edit) | Step 5 Ready real prove result; failure card handoff |
| `app/internal/ui/landing.go` (edit) | completed state from persisted completion; Open Alma action |
| `app/internal/flow/backend.go` (edit) | real Prove/Doctor/OpenAlma/StopHelper/OpenMagpieWindow |

### Acceptance gates

- From `docs/gates.json` — all seven green after a fresh run with the human key
  entered in Magpie:
  `alma-api`, `magpie-cli`, `magpie-daemon`, `gateway-up`, `model-catalog`,
  `default-model`, `alma-pin`.
- Prove: one live round-trip answers `ALMA_MAGPIE_OK`; Step 5 is reachable only
  after prove passes; failure at any step shows the failure card with `Try
  again` + `Copy report for my helper` (no Terminal).
- Doctor parity: `valma --doctor` and `wizard.sh doctor` agree on a fixture/mid
  state (same first failing gate, same order, same 7 ids); executor is
  read-only (no installs/prompts/UI).
- Log: `stat -f %Lp ~/Library/Logs/Valma/setup.log` == `600`; directory `700`;
  grep over log + state finds no key/token patterns; log contains pins, stage
  and gate results.
- Menu bar: status dot reflects doctor; every menu action works; Quit leaves
  magpie running; Dock icon only while onboarding window is open (config in
  S6).

### Dependencies

S0, S1, S2, S3, S4.

### Effort

1.5–2 engineer-days.

---

## S6 — Packaging, signing, notarization, update, uninstall

**Goal.** Ship a signed, notarized, stapled `Valma.app` through release CI,
with an update path that preserves pristine Alma and the helper service, and a
one-click uninstall that leaves Alma intact.

### Scope (in)

- **Bundle layout** (`Valma.app`):
  - `Contents/MacOS/valma` — Go native binary (built from `app/` via MyGo
    packaging configured by `app/mygo.json`; reference packaging idioms:
    `alma/desktop-native/mygo.json`, `alma/desktop-native/scripts/package.sh`
    and `alma/desktop-native/packaging/entitlements.mac.plist`);
  - `Contents/Helpers/magpie` — pinned headless magpie CLI (0755);
  - `Contents/Resources/pin.json` — single version contract snapshot;
  - `Contents/Resources/gates.json` — doctor gate snapshot;
  - `Contents/Resources/AppIcon.icns` — generated with `build/macos/genicon.go`
    (re-paletted to the Valma plate gradient tokens from the UI spec: light
    `#45474e` → `#2c2e34`, dark plate `#c6c8ce` with `#17181b` "V");
  - `Info.plist`: `CFBundleIdentifier` `app.vclawhub.valma`, `CFBundleName`
    `Valma`, `CFBundleShortVersionString` = pin `valma_version`,
    `LSUIElement` `YES` (menu-bar agent; Dock icon only while the onboarding
    window is open via activation policy), `LSMinimumSystemVersion` aligned to
    the pinned Alma arm64 target, no Alma bundle id anywhere.
- **Developer ID signing + hardened runtime:**
  - Sign inside-out with Developer ID Application: `Contents/Helpers/magpie`
    first (`codesign --force --options runtime --timestamp --sign "$ID"
    Valma.app/Contents/Helpers/magpie`), then `Valma.app` (`--force --options
    runtime --timestamp --entitlements …`), minimal entitlements (no JIT/
    library-validation unless MyGo requires; verify with a real launch); never
    ad-hoc for release (ad-hoc dev-only — Gatekeeper blocks downloaded copies);
  - Notarize with `xcrun notarytool submit <artifact> --wait
    --keychain-profile <profile>`, then `xcrun stapler staple Valma.app` (and
    the DMG/ZIP), verify `codesign --verify --deep --strict --verbose=2`,
    `spctl -a -vvv -t exec`, `xcrun stapler validate`.
  - Signing identity remains owned by upstream Alma (different Team ID from
    Valma; Valma never touches Alma's signature). CI secrets/credentials never
    in the repo; if no Developer ID/notary credentials exist in the estate,
    release is blocked and this is recorded as a dependency risk (do not ship
    ad-hoc).
- **Release CI** (GitHub Actions, `macos-14`/arm64 runner or the sanctioned
  mai-mac runner with the same workflow):
  - checkout with submodules (`alma/` @ `266a82bdf`, `magpie/` @ `5ac6a95b2`);
  - run `scripts/sync-contracts.sh`; build `magpie` helper via
    `build/macos/build-helper.sh`; build Valma.app binary;
  - run `go test ./...`, `go vet ./...` in `app/`;
  - run `valma --doctor` / doctor gates against the tag's pins BEFORE tagging
    (green gates before tag — "tested and pinned" discipline from
    `docs/installer-spec-v0.1.md`), and record the measured pin snapshot;
  - produce `Valma-<valma_version>-alma<alma_pin>-mac-arm64.dmg` (and/or
    `.zip`); version both `valma-first`
    (`Valma-0.1.0-alma0.4.3142-mac-arm64.dmg`); publish sha256 in release notes
    and in the release's `pin.json`; tag `vX.Y.Z` only after gates green;
  - release artifact canonical on GitHub Releases (`github.com/vclawhub/valma`);
    no unpublished links.
- **Update story:**
  - Alma updates itself via its own updater (S2 preserves it); Valma never
    replaces Alma except when missing.
  - Valma.app v1 has no Sparkle/self-updater: update = download the new DMG,
    replace `/Applications/Valma.app`; on next launch S3 detects the helper
    hash/version change and re-runs `magpie daemon install --web` so the
    LaunchAgent tracks the new stable binary; `pin.json`/`gates.json` in the
    bundle update with the app; persist completion across updates in
    `~/Library/Application Support/Valma/state.json`.
  - Re-run launch self-heal (`magpie alma default` when `chat.defaultModel` is
    not `magpie:*`) after updates.
- **Uninstall UX (`Valma → menu → Uninstall…` confirm dialog):**
  - `magpie uninstall --yes` (disconnects every agent including Alma's Magpie
    row, removes the launchd service `com.yetone.magpie.serve`, removes magpie
    files — `magpie/internal/cli/uninstall_cli.go`); call stable binary or
    bundled helper;
  - remove `~/Library/Application Support/Valma` (helper bin, state) and
    `~/Library/Logs/Valma` (after offering to copy/reveal the log? User chose
    uninstall; remove), remove Valma's login item if any;
  - move `Valma.app` itself to Trash (or tell the user to delete it);
  - **never** remove `/Applications/Alma.app`, `~/.config/alma`, `~/.local/bin/alma`,
    or Alma threads/config;
  - also "Stop helper" (`magpie daemon stop`) remains available without
    uninstalling;
  - ship `docs/UNINSTALL.md` with manual commands and the corrected LaunchAgent
    path `~/Library/LaunchAgents/com.yetone.magpie.serve.plist`.
- **Legacy cleanup:**
  - delete the superseded Go installer (`installer/`,
    `build/macos/build-installer.sh`, `installer/Valma-Installer.command`) once
    Valma.app covers S2–S5 and release CI uses the app build;
  - keep `wizard.sh` + `Valma Setup.command` as the documented terminal
    fallback + doctor; keep `build/macos/genicon.go`; remove stale build docs
    referencing `wrap-alma.sh`.

### Scope (out)

- Windows/Linux Valma.app (Alma pinned DMG is mac-arm64 only); auto-updater for
  Valma.app; Mac App Store distribution; pooling across machines (tailscale)
  — explicitly later lanes.

### Deliverables (files)

| Path (relative to `agent-runtime/valma/`) | What |
|---|---|
| `app/mygo.json` (finalize) | name/identifier/version/out + macos Info.plist (`LSUIElement`, etc.) |
| `app/internal/app/dock.go` | accessory/regular activation policy tied to onboarding window visibility |
| `app/internal/steps/uninstall.go` | `magpie uninstall --yes`, remove Valma dirs, Trash app, leave Alma intact |
| `build/macos/build-app.sh` | build Valma.app (Go + MyGo), helper, resources (pin/gates/icon), bundle layout |
| `build/macos/sign-notarize.sh` | inside-out Developer ID signing, notarytool submit/wait, staple, verify |
| `build/macos/build-helper.sh` (finalize) | deterministic helper build from pinned submodule + sha256 check against pin |
| `build/macos/genicon.go` (edit) | Valma token plate gradient/dark plate + `V`; produce `.icns` |
| `.github/workflows/release.yml` | release CI: submodules, build, tests, doctor pre-tag gates, sign/notarize, package, release notes + pin snapshot, sha256 |
| `docs/UNINSTALL.md` | user + helper uninstall/rollback instructions |
| `build/macos/README.md` (edit) | final build/release/sign/notarize host notes |
| `installer/` + `build/macos/build-installer.sh` + `installer/Valma-Installer.command` | delete (superseded) |
| `wizard.sh` | remains terminal fallback + doctor only |

### Acceptance gates

- Fresh-Mac double-click of the downloaded, notarized `Valma.app` passes
  Gatekeeper with no right-click workaround; `codesign --verify --deep --strict`
  exits 0; `spctl -a -vvv -t exec` says accepted; `xcrun stapler validate`
  succeeds; helper signature validates inside the app.
- `Info.plist` has `CFBundleIdentifier=app.vclawhub.valma`, `LSUIElement=YES`;
  Dock icon appears only while the onboarding window is open; menu-bar item and
  Quit behavior verified.
- CI release pipeline is green and records: Valma version, Alma pin + DMG
  sha256, magpie pin + helper sha256; `valma --doctor` all 7 gates green on the
  release candidate before tag; artifact sha256 published in notes and release
  `pin.json`; artifact name
  `Valma-<valma_version>-alma<alma_pin>-mac-arm64.dmg`.
- Update path: replacing the app updates helper binary in the stable path and
  re-registers the LaunchAgent (service runs from
  `~/Library/Application Support/Valma/bin/magpie`); Alma's own update still
  works and is never blocked by Valma; completion state persists.
- Uninstall: `magpie uninstall --yes` disconnects Alma, removes
  `~/Library/LaunchAgents/com.yetone.magpie.serve.plist`, removes Valma dirs;
  `/Applications/Alma.app` and `~/.config/alma` remain; `magpie daemon status`
  afterwards reports not installed; UNINSTALL.md commands verified.

### Dependencies

S0–S5.

### Effort

3–4 engineer-days (plus notarization account/credentials availability — see
risks).

---

## 2. Risks and open decisions tracked across sprints

| Risk / decision | Where resolved | Mitigation |
|---|---|---|
| Headless `magpie-cli` (`release-cli`/`nogui`) may omit the web server / `daemon`/`alma`/`models`/`doctor`/`uninstall` commands (redesign §2.6) | S3 first task | Verify command surface; fall back to bundling the pinned full CLI; record decision |
| Magpie hardcodes Alma at `http://localhost:23001` (`alma.go:56-65`); `ALMA_PORT` or port >23001 silently no-ops wiring | S4 | Detect via `/api/health`; doctor failure with fix hint (upstream fix out of scope) |
| Alma Quick Setup overlap on a mid-wired machine | S4 | Launch self-heal `magpie alma default` when `chat.defaultModel` is not `magpie:*` |
| `pin.json` drift / duplicated pins | S0 | One tracked root pin; generated embed copies + drift check |
| `gates.json` drift between wizard/doctor/app/skill | S0 + S5 | One tracked `docs/gates.json`; app executes the same file; parity test |
| No Developer ID / notary credentials in the estate | S6 | Treat as release blocker; ad-hoc only for dev; never ship unsigned |
| Alma self-update changes version beyond pin | S2/S5 | Launch and let Alma self-update; doctor `alma-pin` reports mismatch with fix hint ("update/install pinned build"); Valma may later bump pin after measured gates |
| Unpinned `curl \| sh` magpie install | S0/S3 | Never run it; bundle pinned helper with sha256 pin |
| Provider key leakage into Valma memory/logs | All sprints | Human enters key in Magpie UI only; no `/api/providers` reads/writes; log no-secret tests; static guard grep |
| R2/GitHub download stalls for Alma DMG | S2 | Primary GitHub release + `gh-proxy.com` fallback; sha256+size re-verified per leg; resume-capable download |
| Local MCP/agent runtimes leaking into scope | All sprints | Out of Valma's scope by definition; Valma is purely the model lane under a chat window |

---

## 3. What "done" looks like (end-to-end)

A non-technical person downloads `Valma-<ver>-alma<ver>-mac-arm64.dmg`,
double-clicks, sees the Valma splash → landing, clicks **Start setup →**,
walks the 5-step wizard (Alma found/installed pristine, helper running as a
launchd service, key pasted **once** in Magpie's own window, wiring done by
`magpie alma`), watches one live message answer `ALMA_MAGPIE_OK`, lands on
"Ready", and clicks **Open Alma and start chatting**. No terminal, no config
file, no key in Valma, no modified Alma, and `valma --doctor` / `wizard.sh
doctor` share the same seven green gates from `docs/gates.json` with setup log
mode `0600` at `~/Library/Logs/Valma/setup.log`.
