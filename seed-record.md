# SEED record — Alma + magpied + first hosted model, live (2026-12-28)

Phase 1 SEED acceptance evidence for the vclaw-alma template (README gate 3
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
| live round-trip | `alma thread spawn "vclaw-alma seed check" "Reply with exactly this one word and nothing else: ALMA_MAGPIE_OK"` then `alma thread wait` | answered `ALMA_MAGPIE_OK` in ~45 s wall (Alma → magpied → Zhipu GLM → back) |

Re-check any time: `bash wizard.sh doctor` (read-only; exits non-zero naming
the first failed gate).

## The dummy path (copy-paste)

One command, then one human UI step:

```sh
bash agent-runtime/vclaw-alma/wizard.sh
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
