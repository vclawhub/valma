# Alma code review & Valma.app thin-wrapper redesign

* Date: 2026-12-28
* Author: vclaw-813d4b (CEO lane)
* Framing (operator, 2026-12-28): **Valma.app is the thin wrapper app bundled with
  headless `magpie`, running alongside Alma desktop.**
* Reviewed read-only: `alma/` (`yetone/alma` submodule @ `266a82bdf`), `magpie/`
  (`yetone/magpie` submodule @ `5ac6a95b2`), and our own assets in this repo.
* Companion outputs: three parallel read-only review slices (desktop-native,
  server-go/electron + magpie `alma.go`, our assets/wrapper) — findings folded below
  with `file:line` evidence.

## 0. The goal, restated

A non-technical person downloads **one** app — `Valma.app` — double-clicks it, and is
chatting with a model minutes later. No terminal, no config file, no words like
"gateway" or "daemon". Under the hood the machine needs exactly two existing
upstreams:

- **Alma** — the chat window (`com.yetone.alma`, self-updating, MIT). Own product,
  own releases, own auto-updater, **never forked, never re-signed, never rebranded**.
- **Magpie** — the local pooled model gateway (`magpied`: `127.0.0.1:3425`, web UI
  `:3430`, MIT). Owns provider keys (entered by the human in its UI only), routing,
  failover, usage, and — already today — the Alma wiring (`magpie/internal/agent/alma.go`).

**The problem being solved:** today "Valma" is five overlapping artifacts (shell
wizard, Go installer, HTML prototype, `wrap-alma.sh`, skill) with no single product
boundary, and the thing called `Valma.app` is a renamed, ad-hoc re-signed copy of
Alma — 616 MB, same bundle id, no Magpie in it. It contradicts the pristine-Alma
ruling, fights Alma's own updater, and gives a dummy no real first-run app. The
re-design below makes `Valma.app` a genuinely **thin companion shell** (menu-bar
agent + onboarding window, own bundle id, bundled headless `magpie`) that
orchestrates the two upstreams and displays state — and holds no model logic,
no keys, and no Alma bundle.

## 1. Code review of `alma/` — what a companion app must know

### 1.1 Process & sidecar model

- Desktop app is Go + MyGo (`alma/desktop-native/`, MyGo 0.7.4, Go 1.27.3); the React
  UI is gone since 0.4.491 (`alma/CLAUDE.md` "Every UI is MyGo"). The app starts and
  owns `alma-server` (Node backend, Go port in `server-go/` behind it).
- Local API: **`127.0.0.1:23001`** default; `ALMA_PORT` overrides; non-daemon mode
  walks `port+1..+99` when taken, daemon mode stays fixed (`server-go/cmd/alma-server/main.go:47,181-193,224-243`).
  Health = `GET /api/health` (`{status,version,daemon,uid,dataDir,execPath,…}`, 800 ms
  timeout, `desktop-native/internal/sidecar/sidecar.go:48-62`).
- **Attach-not-own logic** (`sidecar/fa6_claim.go:85-173`): a healthy server that
  belongs to another app instance → the second app *attaches*, it does not own it;
  server is stopped when the owning app quits (`main.go:151-153`). Single instance
  lock is keyed by **bundle id + app name** (`third_party/mygo/single_instance.go:39-114,167-184`).
- **Alma can run its own headless daemon**: Settings → General, or `alma daemon
  install` — LaunchAgent `com.yetone.alma.server` (`internal/daemon/daemon.go:26-28`).
  So there is never a need for Valma to run a server on 23001.
- `alma` CLI is installed by Alma on first start at `~/.local/bin/alma`
  (`internal/app/fa6_cli.go:11-81`): `status`, `health`, `config get|set|list`,
  `providers`, `model set`, `thread spawn|wait|messages`, `daemon …` – a stable seam
  used by Magpie's own wiring and by our wizard.

### 1.2 API surface & trust boundary

- 854 routes (830 HTTP, 24 WS), documented in `server-go/contract/ROUTES.md:4`, no
  versioning/public contract; the human-readable dump is written to
  `~/.config/alma/api-spec.md`.
- **No auth on loopback**; instead an **Origin/Host/Sec-Fetch-Site guard** blocks web
  pages (`server-go/internal/originguard/originguard.go:1-34`). Consequence: a Valma
  browser page cannot call `:23001`; a native/CLI Valma is a "program" and is allowed.
  `ALMA_ALLOWED_ORIGINS` exists for reverse-proxy pages only.
- Any local process can read `/api/providers` **including plaintext `apiKey`**
  (`server-go/internal/providers/row.go:33-40`). Valma must never proxy, log, or
  cache that — another reason Valma touches no provider rows.
- Relevant seams (if ever needed): `GET /api/health`, `GET/PUT /api/settings`,
  `/api/providers` CRUD, `/api/threads` + `/api/threads/:id/messages` +
  `/send` + `/run-status`, `/api/herdr/*` (83 routes), `/api/bots`, `/api/mcp-servers`,
  `alma://` deep links (`alma://thread/<id>`, `alma://new?prompt=`).
  Extension seams for a later slice: plugins (`/api/plugins`, manifest permissions
  `settings:read/write`, `providers:manage`…), `~/.config/alma/hooks.json`, inbound
  webhooks, MCP server registration.
- **Wiring ownership is Magpie's, not Alma's and not Valma's**: `magpie/internal/agent/alma.go`
  creates/updates the provider row named `magpie` (type `openai`, `baseURL
  http://127.0.0.1:3425/v1`, gateway key per agent), syncs `models` +
  `availableModels`, sets `chat.defaultModel` / `imageGen.model` / `memory.embeddingModel`,
  keeps stash keys (`alma.takeout`, `alma.through`, `alma.wasoff`) for disconnect, and
  DELETEs only the row it made (`:826-877, 983-1068, 1103-1166`). It uses the fixed
  `http://localhost:23001` with 1.5 s timeout, no retries (`:56,65`); if Alma is down
  it silently no-ops (`:1294-1326`).
- **Therefore: Valma must not write Alma providers/settings.** Delegate to
  `magpie alma <provider/model>` / `magpie alma default` / `magpie alma disconnect`.
  Writing both sides would race last-writer-wins on an unversioned API and break
  Magpie's stash/cleanup.

### 1.3 Auto-update & wrapper conflicts (why `wrap-alma.sh` must retire)

- Updater `nupdate` reads `Resources/app-update.yml` → `https://updates.alma.now/`
  (`product: alma-native`, `internal/nupdate/feed.go:25-34`), verifies size+sha512
  and **requires the replacement app's TeamIdentifier to equal the running app's**
  (`internal/nupdate/update.go:511-548`).
- `build/macos/wrap-alma.sh` keeps `com.yetone.alma` but renames `CFBundleName` to
  `Valma` and ad-hoc re-signs (`--sign -`). Consequences:
  1. ad-hoc signing → TeamIdentifier empty → upstream update is refused [inference
     from `verifyApp`], and if it did pass, the helper replaces the whole `.app`,
     erasing the wrapper (`update.go:604-616`);
  2. single-instance lock keyed by id **+ name** → `Valma.app` and `Alma.app` do not
     exclude each other; the second attaches to the first's server and dies with it
     [inference from `single_instance.go`];
  3. the one LaunchAgent `com.yetone.alma.server` is rewritten to whichever bundle
     last launched (`fa6_claim.go:199-219`);
  4. it is a modified redistribution of Alma — contradicts the pristine-Alma ruling.
- Alma's own first-run exists and overlaps ours: cinematic onboarding (dismissed flag
  in settings, `chatview_onboarding.go:49-97`), macOS permissions step, and the
  **Quick Setup card** that probes Claude Code/Codex/Magpie/Ollama and accepts a
  pasted API key (`fr_quicksetup.go:32-99`). Our onboarding must hand over to Alma
  with the model already wired so Quick Setup is not what a dummy sees first.

## 2. Re-design: `Valma.app` = thin launcher/companion, Magpie headless bundled

### 2.1 Responsibility split (one owner per concern)

| Concern | Owner | Seam Valma uses |
|---|---|---|
| Chat window, threads, agents, self-update | **Alma.app** (pristine upstream, `com.yetone.alma`) | launch `Alma.app`; never modify its bundle |
| Gateway `3425`, web UI `3430`, provider keys, routing, usage | **magpied** (upstream daemon, user LaunchAgent `com.yetone.magpie.serve` at `~/Library/LaunchAgents/`) | `magpie daemon install --web`, `daemon status`, `daemon web`, `models`, `doctor --json`, `uninstall` |
| Alma⇄Magpie wiring (provider row, default model, catalog) | **Magpie** (`magpie alma`) | `magpie alma <provider/model>`; `magpie alma default`; `magpie alma disconnect` |
| First-run window, menu-bar status, doctor, logs, uninstall UX | **Valma.app** (ours) | local process calls only; no keys, no model logic |

### 2.2 `Valma.app` shape

- **Own bundle id** (e.g. `app.vclawhub.valma`) — never `com.yetone.alma`.
  `LSUIElement=YES` menu-bar agent + one onboarding window; Dock icon only while the
  window is open.
- **Bundle contents:** `Contents/MacOS/valma` (Go native), `Contents/Helpers/magpie`
  (headless `magpie-cli` `nogui` build; upstream has `make release-cli` producing
  `dist/magpie-cli-<os>-<arch>`, `magpie/Makefile:178-186`), `Contents/Resources/pin.json`
  (single version contract), UI assets.
- **Stable install path for the helper:** copy bundled `magpie` to
  `~/Library/Application Support/Valma/bin/magpie` **before** `magpie daemon install`,
  because the LaunchAgent records the invoking binary path (`magpie/internal/daemon/daemon.go:395-422`);
  re-run `daemon install` on Valma updates so the service tracks the new binary.
- **Code signing/notarization:** Developer ID + hardened runtime for Valma.app and the
  nested magpie binary; ad-hoc is dev-only (Gatekeeper).
- **Lifecycle:** Quit Valma leaves the magpie LaunchAgent running (Alma keeps working);
  "Stop helper" → `magpie daemon stop`; Uninstall → `magpie uninstall --yes`
  (disconnects Alma, removes service), delete Valma.app — Alma stays.

### 2.3 First-run flow (what the dummy sees; one action per screen, big type)

1. **Welcome** — what this is, deliver the 3-picture row (chat app / helper / your key once).
2. **Install/find Alma** — locate `/Applications/Alma.app` by bundle id; if missing,
   fetch pinned DMG (sha256 verified before mount, staging dir → `ditto` copy; never
   a `/dev/stdin` source), verify `CFBundleShortVersionString == pin`, launch; if
   present and older, launch and let Alma self-update — **never re-sign or rename**.
3. **Install helper** — put headless magpie at the stable path; `magpie daemon install --web`;
   wait until `http://127.0.0.1:3425/v1/models` answers.
4. **Your key (only human step)** — open the tokenized Magpie web UI
   (`magpie daemon web`/`status` prints `http://127.0.0.1:3430/?k=…`; note the old
   wizard fallback to `http://127.0.0.1:3425` (`wizard.sh:338`) is wrong — no UI there).
   Poll `magpie models` until the pinned model appears (match the `provider/model`
   token, not a whole line — the current installer `modelListed` exact-line parse
   misses rows with display names/effort, `installer/internal/steps/steps.go:466-477`
   vs `magpie/internal/cli/providers_cli.go:580-586`).
5. **Wire** — once Alma's `/api/health` answers: `magpie alma <provider/model>`; verify
   `alma config get chat.defaultModel` == `magpie:<model>`.
6. **Prove** — `alma thread spawn … "reply exactly ALMA_MAGPIE_OK"`; show result in a
   native dialog (success/failure, no terminal); write `~/Library/Logs/Valma/setup.log`
   (0600 — fix wizard's `tee` umask issue) for helper handoff.
7. **Ready** — "Open Alma and start chatting" + "add another model later" (Magpie
   Providers → same three moves).

### 2.4 Diagnostics & doctor (single source)

- `docs/gates.json` stays the only gate list: Alma found+pin match+health,
  magpie daemon running, gateway `/v1/models`, model in catalog, Alma default model
  == `magpie:<model>`, live round-trip. Valma runs them; wizard doctor consumes the
  same file; installer embeds the same file — **delete the duplicate
  `installer/internal/pin/pin.json`** and embed root `pin.json`.
- Menu-bar menu: status dot (green/red), Open Alma, Open Magpie window, Run doctor,
  Copy log, Quit. A dummy never sees Terminal.

### 2.5 What to retire / consolidate in this repo

| Artifact | Verdict |
|---|---|
| `build/macos/wrap-alma.sh` + `Valma.app = renamed Alma` | **retire** (conflicts with pristine-Alma + updater; keep `genicon.go` for our own icon) |
| three onboarding implementations (`wizard.sh`, `installer/`, `prototype/first-run/`) | one owner: Valma.app flow; `wizard.sh` becomes terminal fallback/doctor only; prototype stays UX spec |
| duplicated pins (root `pin.json` lacking dmg hash; `installer/internal/pin/pin.json`; `wrap-alma.sh` hardcoded 0.4.3142; README says 0.4.3137) | single root `pin.json` (version, url, sha256, model), consumed by build + installer |
| `docs/2026-12-28-design-review-and-first-run-ux.md` G4 path | wrong: LaunchAgent is `~/Library/LaunchAgents/com.yetone.magpie.serve.plist` (`magpie/internal/daemon/launchd.go:12-67`), not LaunchDaemons |
| bug fixes in installer WIP | `modelListed` token match; `build/macos/build-installer.sh:23-24` `$WORK_BIN` used before assignment under `set -u`; log 0600; wizards opens `:3430` |

### 2.6 Open questions / risks

- **Headless magpie build:** upstream `release-cli` target is `nogui` — confirm it
  includes `daemon`, `alma`, `models` CLI and the web server (needed for key entry),
  or Valma releases wrap the full CLI.
- **Upstream `magpie` install.sh is unpinned** — the Valma installer must not run
  `curl | sh`; it ships/installs the pinned binary itself (spec a348459).
- **Alma Quick Setup overlap:** when both `Alma.app` and the Magpie provider exist,
  Alma shows no Quick Setup; on a mid-wired state it can. Valma should re-run
  `magpie alma default` at launch if `chat.defaultModel` is not `magpie:*`.
- **Port drift:** Magpie hardcodes `23001` (`alma.go:56`); if Alma runs on
  `ALMA_PORT` or port >23001, wiring silently no-ops. Valma can detect via
  `/api/health` and surface a doctor failure (upstream fix out of scope).
