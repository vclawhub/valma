# Valma — overall code & design review, and the first-run UX spec (v0.1)

* Date: 2026-12-28
* Author: vclaw-813d4b (CEO lane), on operator direction: "overall code and design
  review… then build a local server to preview the UI/UX prototype a dummy first-time
  user sees upon first installing Valma.app."
* Inputs read today: `README.md`, `wizard.sh`, `Valma Setup.command`, `seed-record.md`,
  `pin.json`, `skills/valma-model-lane/SKILL.md`, `docs/installer-spec-v0.1.md` (a348459),
  `build/macos/*`, `vlink/README.md` (archived lane record), `nodes.md`, plus this
  session's measured work (wrapper build, mai-mac probe, installer WIP).
* Companion artifact: **`prototype/first-run/`** — a runnable, fully simulated preview of
  the dummy first-run experience (served at `http://127.0.0.1:4330/`, `bash serve.sh`).

## 1. Architecture as-is (what actually exists)

| Component | What it is | Owner of truth |
|---|---|---|
| `wizard.sh` (6 stages) | the seed installer: check/install Alma → magpie CLI → magpied daemon → key step (Magpie UI only) → wire → live check; `doctor` = 6 read-only gates | this repo |
| `Valma Setup.command` | elderly launcher: big Terminal type + `VALMA_BIG=1` | this repo |
| **magpied** | NOT our code — upstream Magpie's launchd daemon (gateway `127.0.0.1:3425`, web `:3430` token page). Our involvement: install, verify, restart | upstream `yetone/magpie` (vendored for reading) |
| `skills/valma-model-lane/SKILL.md` | chat-first support: the seed agent diagnoses the model lane in Alma chat; keys UI-only | this repo |
| `docs/installer-spec-v0.1.md` | the Go installer contract (pristine Alma fetch+verify+copy; magpie only build/package; 3 pin gates; GUI dialog) | this repo |
| `installer/` (WIP, uncommitted) | Go implementation of the spec: embedded `pin.json`, hash-gated fetch, locale-proof mount, staging+ditto install, version gates, key-wait poll, round-trip, dialogs | this repo (mine, in flight) |
| `build/macos/*` | wrapper (`wrap-alma.sh`, presentation-only branding — allowed, never required per spec) + icon generator + verify + installer build script | this repo |
| `pin.json` | version contract (alma 0.4.3142 + dmg sha256; magpie 0.1.7862) | this repo |
| `vlink/` | archived estate record, explicitly does not ship from Valma | archived |

## 2. Design gaps (the honest list)

* **G1 — the first run has no visual home.** Every path today ends in Terminal: wizard
  output, Setup.command big-type, even the Go installer's dialogs only announce the
  *result*. The process — especially the key step — lives in a terminal-less user's
  blind spot. **This is the single biggest dummy-UX gap**, and it is what
  `prototype/first-run/` previews: the installer's future GUI shell (spec §6), served as
  a local page, big type, one action per screen.
* **G2 — gates are duplicated in three places** (wizard doctor, skill diagnose list,
  installer verify) with no single source. Drift risk is concrete: doctor has 6 gates,
  the decided 7th ("alma build == pinned") exists only on paper. → Work order sent to the
  valma owner: extract `docs/gates.json` as the truth; wizard doctor + skill consume it;
  the installer consumes it next iteration.
* **G3 — pin verification not yet enforced in wizard** (decided 2026-12-28: dmg sha256
  before install, `alma --version` == pin, doctor gate). Part of the same work order;
  the WIP installer already implements all three.
* **G4 — no uninstall / update / rollback story.** Squirrel may restore upstream Alma
  over a wrapped bundle (recorded); nothing documents "how do I undo Valma?" A one-page
  UNINSTALL.md (rm `~/Library/LaunchDaemons/com.yetone.magpie.serve.plist`, `magpie
  daemon uninstall`, delete `/Applications/Alma.app` if user wants, models/config remain
  Alma's) is missing.
* **G5 — downloaded-file Gatekeeper path undocumented.** A double-clicked
  `Setup.command` from a zip gets quarantine-blocked ("right-click → Open" or System
  Settings → Privacy). The landing promise "one double-click" needs this caveat in the
  quickstart copy.
* **G6 — A2UI stays shelved, now with a precise seam.** The onboarding is deterministic
  (same steps every time) — generative UI is the wrong tool there, so the prototype is
  plain HTML. The honest A2UI seam is later: (a) LLM-*authored* surfaces inside Alma
  chat once Alma is an MCP-Apps host (`@a2ui/embed` single-file app drops in);
  (b) *status cards* could be rendered from a versioned A2UI blueprint — same
  deterministic data, richer rendering — but that is polish, not onboarding.
* **G7 — log file permissions.** `valma-setup-log.txt` is created by shell redirect →
  default umask (0644). It contains no keys (guardrail verified) but is operational
  detail a shared Mac shouldn't expose: write it `0600` (wizard + installer + prototype
  docs agree).
* **G8 — multi-machine (alpha/beta) topology was dropped** from the README during the
  seed rewrite. Correct scope discipline (one machine first); recorded here so the
  "pool across machines" lane keeps its spec (`tailscale serve`, keys stay in the one
  Magpie) when it returns.
* **G9 — beyond the first model** there is no guided path (adding DeepSeek etc.). The
  chat-first skill covers it conversationally; the prototype's "Ready" screen hands the
  same 3 moves. Good enough for v0.1; revisit after real-user feedback.

## 3. What the dummy first run should BE (UX spec, implemented by the prototype)

**Principles.** One action per screen; 20 px body / 30+ px headings; 48 px+ buttons;
plain English only ("helper", never "daemon"; "window", never "CLI"); honest progress;
friendly failure with a helper handoff; the key step is the only human input and it
happens in Magpie's own window.

**Flow (stepper always visible: Welcome · Your Mac · Connect · Your key · Ready):**

* **S0 Welcome** — promise + the 3-step picture row (chat app / tiny helper / your key
  once) + collapsible honest inventory of what gets installed.
* **S1 Your Mac** — "Checking…" → "Alma found, version ✓" (fresh Macs: guided download).
* **S2 Connect** — installing magpied, playful status lines, "starts automatically when
  you turn on your Mac."
* **S3 Your key** — the one manual step: numbered moves + a CSS mock of the Magpie
  window (Providers → ＋ Add provider → tile → paste → Save) + "Open the Magpie window"
  button; pulsing "Waiting for your model…" until the catalog shows it.
* **S4 Wire** — "Connecting Alma to your model ✓".
* **S5 Test** — a real-looking chat bubble exchange (the ALMA_MAGPIE_OK check).
* **S6 Ready** — big ✅, "Open Alma and start chatting", "add another model later" card,
  helper handoff (`valma-setup-log.txt`), and the honest inventory line.

**Failure design**: every step has a red card with a one-line reason, **Try again**, and
**Copy report for my helper** — the log file is the support channel, not a terminal.

## 4. Decisions recorded

1. First-run shell = local page (prototype now; the Go installer or a wails shell hosts
   it later). Terminal `.command` remains the fallback lane for helpers.
2. Gates converge on `docs/gates.json` (peer work order, 2026-12-28).
3. A2UI: shelved with a precise seam (G6); onboarding stays deterministic.
4. Valma product name (operator ruling); wrapper `Valma.app` = branding lane only; the
   installer ships pristine Alma (spec a348459).
5. Installer WIP (`installer/`, Go) continues against the spec after this review lands;
   dry-run tested on mai-mac (fetch 204 MB + sha verify + mount/inspect pass).
