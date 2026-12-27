# valma-installer — the Go installer (v0.1.x)

One artifact that turns a fresh Mac into a working Valma: fetch the pinned
Alma dmg (sha256-verified before opening), install it **pristine** (mount +
copy; upstream auto-update intact — Valma never rebuilds or re-signs Alma),
install magpie at its pin, install the launchd daemon, wire the pinned model
into Alma, wait for THE one human step (the API key, typed in Magpie's own
window), and prove the chain with one live round-trip — surfaced as a GUI
dialog. Design of record: `../docs/installer-spec-v0.1.md`.

## Layout

```
installer/
├── cmd/valma-installer/main.go      # thin shell: flags, big-type UI, dialogs
├── internal/pin/pin.go + pin.json   # embedded release manifest (alma dmg URL +
│                                    #   sha256 + size + version; magpie pin; endpoints)
├── internal/steps/steps.go          # ALL install logic (library — future .app swaps UI only)
└── Valma-Installer.command          # double-click launcher (big-type Terminal)
```

## Usage

```sh
./valma-installer                 # full install (the dummy path)
./valma-installer --dry-run       # fetch + verify + inspect; installs nothing
```

Stage map (each stage logs to stdout AND `valma-setup-log.txt`, mode 0600,
for remote-helper handoff):

1. Fetch pinned Alma dmg — primary URL then mirror; **sha256 + size verified
   on every leg, before anything is opened**.
2. Mount (explicit mountpoint, locale-proof) + verify bundle id/version == pin.
3. Install pristine `Alma.app` into `/Applications` — staging dir + `ditto`,
   administrator dialog only if a direct write is denied, **never** a
   `/dev/stdin` install source (estate pitfall 2026-11-29); post-copy binary
   size + version verification (the 0-byte-install detector).
4. magpie at its pin: v0.1 runs the upstream installer script downloaded to a
   real file (it self-falls-back R2 → github.com, measured 2026-12-28) and
   verifies `magpie --version` ≥ pin; skips if already satisfied.
5. `magpie daemon install --web` (launchd) + wait for `127.0.0.1:3425/v1/models`.
6. Launch Alma + wait for `:23001/api/settings`.
7. Wire pinned model: shells out to `magpie alma <model>` (upstream CLI owns
   the `/api/providers` dance), verifies `chat.defaultModel == magpie:<model>`.
8. THE key step: opens Magpie's window; polls `magpie models` for the pinned
   model for up to 15 min. **The key is typed in Magpie's UI only** — it never
   enters this process's memory, argv, or log.
9. Live round-trip (`ALMA_MAGPIE_OK`) + GUI dialog (success/failure).

Exit codes: 0 ok · 2 key-timeout · 3 verification · 4 unexpected.

## Release contract ("tested and pinned")

Tag `v0.1.x` ⇒ CI builds `Valma-Setup-<ver>-alma<alma-pin>-mac-arm64.zip`
(`build/macos/build-installer.sh`: gofmt/vet/build/ad-hoc sign/zip with
`PIN.json` snapshot + `README-quick.txt`) and re-runs the doctor-equivalent
gates against the tag's pins BEFORE tagging. Artifact canonical on GitHub
Releases; sha256 in release notes AND `PIN.json`. (Wrapper build
`wrap-alma.sh` stays an optional branding lane, separate from the installer.)

## Build

```sh
bash build/macos/build-installer.sh       # on a macOS arm64 host (mai-mac)
```

Requires Go ≥ 1.24 (stdlib-only — no third-party deps), CLT for `codesign`.

## Measured so far (2026-12-28, mai-mac dry-run)

`--dry-run` completes all 9 stages in seconds, rc 0, zero GUI dialogs (dry-run
never pops osascript dialogs — tests run over ssh on real people's Macs),
never touches /Applications. Bug found by the first dry run and fixed: the
proof step treated dry-run as "chain not proven" and raised the failure
dialog; Alert() is now dry-run-guarded. Live install untested (by design —
needs a real dummy Mac + a real key).
