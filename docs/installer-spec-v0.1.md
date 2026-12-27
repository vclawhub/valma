# Valma installer — v0.1.x design contract (the Go installer)

* Status: PROPOSED for vclaw-813d4b's test build (owner of the installer lane). Operator ruling
  2026-12-28: future releases of `github.com/vclawhub/valma` ship **their own installer** (Go),
  which fetches the **pinned Alma desktop** and installs + configures everything a dummy user
  needs. This file is the design of record; landing copy already promises "pinned to a specific
  Alma build".
* Ground truth it must reproduce: `wizard.sh` + `Valma Setup.command` (see `../README.md`,
  `../seed-record.md`) — same gates, GUI surface, zero terminal literacy.

## Scope: one artifact does everything — and Valma builds ONLY magpie

**OPERATOR CONSTRAINT (2026-12-28, supersedes any earlier reading of §1–2):** Valma never
re-builds or re-packages upstream Alma. Alma ships as the **pristine upstream artifact** (dmg
from `yetone/alma-releases`, sha256-pinned, mount + copy install) — upstream auto-update stays
intact and Valma never owns an Alma rebuild/sign pipeline. The **only** thing Valma builds and
packages into its installer is **magpie (headless)**: the Go installer compiles/wraps magpie;
for Alma it is fetch → verify → install → configure. The optional `build/macos/wrap-alma.sh`
"Valma.app" (rename + icon + ad-hoc resign) is presentation-only and already stays on the
no-rebuild line — allowed as branding, never required; its recorded caveat (Squirrel may restore
the upstream bundle on update) is the fork-pressure this constraint exists to avoid.

1. **Fetch pinned Alma (download+verify row in pin.json).** Embed `pin.json` (alma dmg URL +
   sha256 + version, magpie version). Download the dmg from `yetone/alma-releases` (vendored
   mirror as fallback), **verify sha256 before opening**. Mount and copy to `/Applications` via
   osascript/`install` from a staging dir — never an `/dev/stdin` install source (estate pitfall
   2026-11-29: 0-byte installs).
2. **Install magpie at its pin (built-by-valma row in pin.json).** Valma release CI builds the
   headless magpie artifact the installer packages (`magpie serve`/daemon binary); the installer
   verifies it against the pin, installs it, and runs `magpie daemon install --web` (launchd) so
   the gateway survives reboot; verify `127.0.0.1:3425/v1/models` answers. If a release opts to
   fetch upstream magpie instead of shipping a build, the primary/fallback order is decided and
   recorded: `usemagpie.ai` R2 stalls on some networks (measured 2026-12-28, 4 KiB >10 min), the
   installer's own github.com fallback completed.
3. **Configure Alma.** Launch Alma, wait for its local API `:23001`, then wire the pinned model —
   `magpie alma <provider/model>` or direct `/api/providers` + `/api/settings` calls (installer
   author's call; document which). Verify `chat.defaultModel`.
4. **The one human step.** Open Magpie's web page (`127.0.0.1:3430`) for the key; the installer
   polls `magpie models` until the pinned model appears (timeout + friendly retry). Keys never
   enter the installer's memory, argv, or log — the guardrail that survives every rewrite.
5. **Prove it.** One live round-trip through Alma (the `ALMA_MAGPIE_OK` check), result surfaced as
   a GUI dialog (`osascript display dialog`) — a dummy must SEE success/failure without reading
   anything. Still append `valma-setup-log.txt` for remote-helper handoff.
6. **GUI shell.** v0.1 may keep the `.command` wrapper (big-type Terminal), but the Go binary
   keeps install logic in a library package with a thin UI, so the later `.app` (SwiftUI/wails)
   is a shell swap, not a rewrite.
7. **Release contract ("tested and pinned").** Tag `v0.1.x` ⇒ CI builds the artifact, runs the
   doctor gates against that tag's pins, and records the pins (alma sha256/version, magpie
   version) in the tag's `pin.json` — green gates BEFORE tag, same discipline as the estate's
   deploy gates.

## Decided (installer owner vclaw-813d4b, 2026-12-28; measured context: wrapper build adc8a3d5
on mai-mac, upstream dmg fetch from yetone/alma-releases 204 MB ok, R2-stall pattern reproduced)

1. **Version BOTH, valma-first**: `Valma-Setup-<valma-semver>-alma<alma-pin>` (e.g.
   `Valma-Setup-1.0.0-alma0.4.3142`) — valma logic and the alma pin move on independent cadences,
   so the filename carries both; the release's `pin.json` is the machine-readable authority.
2. **Canonical channel = GitHub Releases** (matches the yetone/alma-releases pattern already
   fetched; public now; no vclawhk pipeline coupling; notarization later). `assets.vclawhub.com/download`
   only after the operator receiver pipeline publishes there — never link unpublished artifacts.
   sha256 published in release notes AND pin.json.
3. **Pin verification, three gates, all cheap**:
   (a) hash-check the alma dmg BEFORE install — `shasum -a 256` == pin, re-checked after every
   download leg (R2 stall → github fallback re-hashes);
   (b) post-install version gates: `alma --version` == pin, `magpie --version` >= pin, both
   recorded into `valma-setup-log.txt`;
   (c) `wizard.sh doctor` gains one gate "alma build == pinned", so a doctor re-run at tag time
   literally performs the "tested and pinned" claim.

Tie-in: `build/macos/wrap-alma.sh` (peer tree) already pins `ALMA_VERSION` + hashes the dmg;
release tagging can reuse it if/when a wrapped Valma.app dmg ships alongside.

## Non-goals (unchanged)

No Alma source patches; no secrets beyond the human-entered key; no daemon beyond magpied;
gateway stays loopback-bound.
