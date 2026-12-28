# Valma

**Valma gets you chatting with a real AI model on your Mac — in minutes, with
one double-click and typing your key exactly once.**

Valma is not another chat app. It sets up the pieces around your chat:

- **[Alma](https://alma.now/)** — the desktop chat window you'll use every day
  (always installed pristine, from its own maker; it keeps updating itself).
- **Magpie's helper** (`magpied`) — a small local service that connects Alma to
  model providers (GLM, DeepSeek, Claude, ChatGPT, …), pools your keys, and
  handles failover and usage behind the scenes.

You never see the helper. You see Alma.

```text
   you ── Alma (chat window)
            │
         magpied (local helper, runs quietly, starts with your Mac)
            │
         your providers (GLM, DeepSeek, Claude, ChatGPT, …)
```

## Setup — four steps

1. **Install Alma** — from [alma.now](https://alma.now/): drag it into
   Applications, then open it once.
2. **Get Valma** — from [vclawhub.com/apps](https://vclawhub.com/apps)
   (the Valma download) and double-click it. Big type, one screen at a time:
   it installs and starts the local helper, then wires your first model into
   Alma.
3. **Paste your key** in the Magpie window when it opens
   (Providers → ＋ Add provider → your vendor → Save). This is the only step
   Valma cannot do for you — and it's the only place your key ever goes.
   **Keys live only in Magpie.**
4. **Done** — one test chat runs automatically. Then start chatting in Alma.

## If something looks wrong

- Run `bash wizard.sh doctor` — it checks everything and tells you the fix in
  plain words. (In the app, the menu-bar doctor does the same check.)
- The setup keeps a full transcript in `valma-setup-log.txt` next to it — send
  that one file to whoever helps you. It cannot contain your key: the wizard
  captures no secrets.
- Day to day, just ask in the chat: *"is my chat working?"* — your agent runs
  the same checks and answers in plain English.

## Your key, your machine

- Provider keys are typed by **you**, in **Magpie's own window only**. They
  never pass through a terminal, a chat message, or any Valma code.
- The local helper listens only on your machine (`127.0.0.1`), never the
  internet.
- Alma is never modified by Valma — no patches, no re-signing. Valma only
  ever changes *settings* (which model Alma uses), so Alma keeps updating
  itself exactly as its maker intended.

## Status

| Piece | State |
| --- | --- |
| `wizard.sh` + `Valma Setup.command` | ✅ shipped — the guided terminal setup (big type, nothing wiped, full log) |
| Valma.app first-run shell (`app/`) | ✅ built — the friendly window you'll see instead of a terminal. Splash → landing → replayable 5-step wizard, run against a built-in simulator by default (`-live` switches to the real helper). The live wizard walk is **tested with simulated backend + component tests; first real-human walk pending.** |
| Setup doctor | ✅ built — `Valma.app -doctor` runs all 7 setup checks headless (same checks as `bash wizard.sh doctor`), and the landing screen has a "Run setup check" strip; the menu-bar tray re-runs them live |
| Menu bar | ✅ built — Valma lives in your menu bar: a status dot, live doctor, "Re-run the wizard", and "Open Alma". If the window can't show, it still works headless |
| Persistence | ✅ built — remembers what's done and when setup was last proven (a small file only you can read, mode `0600`) |
| Uninstall | ✅ built — removes only Valma's own pieces (`-uninstall-dry` prints the plan first); Alma and your keys stay |
| Go installer (`installer/`) | 🚧 v0.1.x in progress — the double-click installer that downloads a pinned Alma build and sets everything up; it already reads the shared version pins |
| First-run UX preview (`prototype/first-run`) | ✅ viewable — run `prototype/first-run/serve.sh`, open `localhost:4330` |

**Version pins** (tested together, from live measurement): Alma `0.4.3142`,
Magpie `0.1.7862` — the machine-readable authority is [`pin.json`](pin.json).
Every Valma release is tested against, and pinned to, a specific Alma build;
the pin travels with the download. The setup check asks for that build **or
newer** — Alma updates itself, and a newer Alma is never a problem.

## For maintainers and agents

- **Release publishing:** `bash build/macos/release-upload.sh` builds both
  artifacts and publishes them to the R2 bucket behind
  `assets.vclawhub.com/download/` (verify + summary included; see the script
  header for flags).
- **The gates are one file:** [`docs/gates.json`](docs/gates.json). The
  wizard's `doctor` executes it; the installer consumes the same file; the
  skill cites it. Add or fix a gate *there*, not in scripts.
- **The installer's design of record:**
  [`docs/installer-spec-v0.1.md`](docs/installer-spec-v0.1.md) — pinned
  fetch → verify → pristine install; the one human step; GUI-surfaced proof;
  release contract ("tested and pinned" = doctor green at tag time).
- **The redesign of record:**
  [`docs/2026-12-28-alma-review-thin-wrapper-redesign.md`](docs/2026-12-28-alma-review-thin-wrapper-redesign.md)
  — Valma.app is a thin companion shell (own bundle id, bundled headless
  magpie, delegates Alma wiring to magpie); Alma is never forked or renamed.
  This retires the older `wrap-alma.sh` renamed-Alma approach.
- **Handy flags on the app bundle:** `-doctor` (run all 7 setup checks
  headless) · `-helper-status` (is the local helper installed and answering?) ·
  `-live` (drive the wizard with the real helper instead of the simulator) ·
  `-uninstall-dry` (print what uninstall would remove — Valma's pieces only) ·
  `-version`.
- **Repo map:** `wizard.sh` (guided setup + `doctor`) · `Valma Setup.command`
  (double-click launcher, big-type mode) · `installer/` (Go installer) ·
  `app/` (Go/MyGo first-run shell: splash, landing, wizard, doctor, menu bar,
  persistence, uninstall) · `prototype/first-run` (UX spec) ·
  `docs/` (gates, installer spec, design reviews) ·
  `skills/` (the seed
  agent's model-lane skill) · `seed-record.md` (measured setup evidence) ·
  `alma/`, `magpie/` (upstream sources, vendored read-only for reference).
- **Principles, in order:** dummy-friendly first · powerful underneath ·
  out of Alma (compose upstream, never patch it) · keys never touch code.
- **Out of scope:** agent runtimes, identities, networking — Valma is only
  the model lane under a chat window.

## License

Valma's own code is MIT. Alma and Magpie are MIT (upstream notices preserved
in the vendored submodules).
