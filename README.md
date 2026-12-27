# Valma — Alma on any model, for dummies

> **Mission:** make a dummy-friendly yet powerful desktop chat setup: **Alma
> plus a local pooled model gateway**, so the first hosted model is chatting
> within the hour and every model you add later shows up in the same window.

**Valma is three things, nothing else:**

1. **Alma** — the desktop chat app (upstream, unpatched, self-updating; MIT).
2. **magpied** — Magpie's headless gateway (`magpie daemon install`), a local
   OpenAI-compatible endpoint at `127.0.0.1:3425` that pools your provider
   keys and subscriptions (upstream, unpatched; MIT).
3. **the Valma wizard** — the only maintained code here: installs the two,
   wires them, proves the chain live, and re-checks it on demand.

Agent runtimes, identities, networks, and everything else are **out of
Valma's scope** — Valma is purely the model lane under a chat window.

## The ladder every choice is judged against

1. **DUMMY-FRIENDLY** — one command, then one human step (pasting an API key
   into Magpie's UI); nothing to memorize.
2. **POWERFUL** — underneath: multi-provider routing, failover, usage
   accounting, protocol translation — all of Magpie, behind Alma.
3. **OUT OF ALMA** — no Alma source patches, ever. Everything is wired as
   *settings* through Alma's local API (`localhost:23001`) while it runs, so
   Alma keeps auto-updating and nothing forks.

```text
   you ── Alma (chat window, :23001 local API)
            │  default model = magpie:provider/model
            ▼
         magpied (launchd service, gateway :3425, web UI :3430)
            │  routes / pools / translates
            ▼
         your providers (GLM, DeepSeek, Claude, ChatGPT, …)
```

## Quickstart (the whole setup)

**Elderly path (default):** double-click **`Valma Setup.command`** in Finder.
It opens the run in Terminal at ~20 pt type, in transcript mode (nothing is
wiped, the whole session stays scrollable), and appends the full run to
`valma-setup-log.txt` next to the wizard — send that one file to a remote
helper to show exactly what happened. The wizard captures no secrets, so the
log cannot carry one.

```sh
bash wizard.sh          # guided: installs Alma + magpie, runs magpied,
                        # pauses ONCE for your key in Magpie's UI, wires
                        # Alma, and sends one live check prompt
bash wizard.sh doctor   # later: re-check every gate, read-only
VALMA_BIG=1 bash wizard.sh   # same, transcript mode without the launcher
```

What "your key" means: the provider API key is entered by **you**, in
**Magpie's UI only** (Providers → ＋ Add provider → vendor tile → paste →
Save). It never goes into a terminal, a chat, a prompt, or this repo. The
wizard captures no secrets.

Manual equivalent, four commands:

```sh
curl -fsSL https://usemagpie.ai/install.sh | sh   # magpie app + CLI
magpie daemon install --web                        # headless gateway + web UI
# (Alma from https://alma.now/ if missing; keep it running)
magpie alma zhipu/glm-5.3-flash                    # wire Alma's default model
```

## Version contract

See `pin.json`. Pinned from live measurement (2026-12-28): Alma 0.4.3137,
Magpie 0.1.7862. Upgrades are upstream's own auto-updaters plus a `pin.json`
bump after a re-measured doctor run — never a fork. The upstream sources are
vendored here as submodules (`alma/`, `magpie/`) for reading and
reproducibility, not for building releases.

## Model-lane facts (measured)

- The wired model id is `provider/model` as Magpie names it — Zhipu's tile is
  `zhipu/…`, so the seed model is `zhipu/glm-5.3-flash`.
- Models added in Magpie reach Alma automatically while Alma is open; a
  running Alma chat keeps the model it started with.
- **magpied must be running** for Alma to answer — the launchd daemon covers
  that (starts at boot/login, restarts on failure). `magpie daemon status`
  tells you where it is; `magpie log -f` for logs.
- Adding providers/routing groups happens only in Magpie's UI or `magpie`
  CLI; Alma picks the changes up on its own.

## Acceptance gates

1. **Seed chain live** — `wizard.sh doctor` all green plus one real
   round-trip answered. Done and recorded: `seed-record.md` (2026-12-28,
   `ALMA_MAGPIE_OK` via Zhipu GLM).
2. **Pins measured** — Alma and Magpie versions in `pin.json` from live
   probes, not docs. Done for both components.
3. **Wizard validated** — static checks (`bash -n`, `shellcheck`) plus the
   live chain above; a first-timer run recorded before official packaging.

## Chat-first support (shipped)

`skills/valma-model-lane/SKILL.md` is a one-file skill for the user's seed
agent (omp/pi under herdr; install: `cp -r skills/valma-model-lane
~/.omp/agent/skills/`). When the user says "add a provider" / "chat is down",
the agent runs the doctor gates, fixes the whitelisted CLI steps itself, and
for the one secret moment hands over a **deep link** into Magpie's own
providers page (`magpie daemon status` prints the page URL — the agent never
sees a key). This is the day-1/day-2 support surface recommended by
`../design/2026-12-28-valma-a2ui-console-review.md` (§4.1) and it ships before
any custom UI.

## Wrapped desktop app — Valma.app

`Valma.app` is a **presentation-only wrapper** of the upstream Alma app: our
name + our generated icon, ad-hoc re-signed; the Alma executable, bundle id
(`com.yetone.alma`), frameworks and resources are untouched. Built on mai-mac
(the arm64 build host) by `build/macos/wrap-alma.sh`; probe numbers and
round-trip estimates in `build/macos/README.md`; build record in
`seed-record.md`. Caveats: ad-hoc signature (Gatekeeper "Open" on first
launch of a downloaded DMG) and Squirrel auto-update may restore upstream
Alma — rebuild the wrapper on upstream bumps.

## Optional later lanes (not part of Valma today)

- **Pool across machines**: publish magpied to a small always-on box with
  `tailscale serve --bg` so laptops share one gateway. Tailnet-only, never a
  public port; keys still live in that one Magpie.
- **One installer**: the wizard + pin-verified fetches wrapped as a
  `vclaw-suite`-style `.sh` bootstrap (a signed `.pkg` once a Developer ID
  exists). Alma and magpie are MIT, so redistribution with notices is fine.
- **Desktop package**: whatever ships, it composes upstream installers; it
  never bundles a patched Alma.
- **Valma Console (A2UI) — SHELVED** (design §7 addendum, operator
  2026-12-28: "the wizard pacing IS the UX; make it elderly-accessible
  instead"): the elderly-hardened wizard + Alma-chat support + Magpie web is
  the accessible chain; revisit A2UI only if that measurably fails a real
  user. Original design kept below.
- **Valma Console (A2UI)**: a deterministic, versioned A2UI blueprint served
  at loopback `:3460` (`GET /state` hydration + closed-whitelist `/action`;
  key entry stays Magpie-UI-only via deep link; doctor-as-first-screen). 

  Reviewed and **deferred** in `../design/2026-12-28-valma-a2ui-console-review.md`:
  build only after a handful of real day-2 support requests name its screens;
  if built, build it as an `@a2ui/embed` single-file app so an in-chat render
  (if Alma ever ships MCP Apps host support) is a serve-target swap. That doc
  carries the acceptance gates: zero-key grep, golden-screenshot determinism,
  doctor parity, upstream hash check. Rejected there, and rejected here:
  replacing the Magpie web app (permanent fork) and LLM-generated config UI
  (non-deterministic).

## Provenance

- Magpie ↔ Alma integration contract: `magpie/internal/agent/alma.go` in the
  vendored submodule (provider preset id `magpie`, base URL
  `http://127.0.0.1:3425/v1`, wiring via Alma's `/api/providers` +
  `/api/settings`).
- Alma local API surface: `GET/POST /api/providers`,
  `PUT /api/providers/:id/models`, `GET/PUT /api/settings` (served while Alma
  runs).
- Seed evidence and install footguns: `seed-record.md`; build-host notes:
  `nodes.md` (local, untracked).
