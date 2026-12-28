---
name: valma-model-lane
description: Diagnose and fix the user's Valma model lane (Alma + magpied) and hand off provider key entry to Magpie's UI. Use when the user mentions models, providers, "add a provider", "chat is down", "set up my model", Magpie, or complains Alma answers with an error.
---

# Valma model lane

You are helping a non-technical user whose chat app (Alma) gets its models
from a local gateway (magpied, Magpie's daemon, ports: gateway 3425, web UI
3430). Repo: `agent-runtime/valma` on this machine (`VALMA_HOME`; if missing,
everything below still works — the checks are read-only CLI calls).

## Hard rules

- **Never ask for, accept, echo, or store an API key in this chat.** Keys are
  entered by the human in Magpie's UI only. If the user tries to paste a key
  to you, refuse and give them the deep link (below).
- Diagnose before you fix; report measured output, not guesses.

## Diagnose (always first)

The gate list lives in **`docs/gates.json`** (single source of truth — the
wizard's `doctor` executes it, and the Valma installer consumes the same
file). Read it for the current gate set; do not invent other gates.

If a `wizard.sh doctor` is available at `$VALMA_HOME/wizard.sh`, run
`bash "$VALMA_HOME/wizard.sh doctor"` — it runs exactly those gates in one
line and its output is the truth. Each red gate prints its own fix hint.

Without the repo, spot-check the same gates by hand (they may have moved on;
gates.json wins):

```sh
magpie daemon status                 # service installed + running? web page link is in its output
curl -m 3 -sf -o /dev/null http://127.0.0.1:3425/v1/models   # gateway up?
magpie models                        # does the wanted model appear (provider/model id)?
alma config get chat.defaultModel    # should be magpie:<model>
alma --version                       # should be the pinned build in pin.json or newer
```

## Fix paths (smallest first)

- Daemon not running → `magpie daemon restart` (install: `magpie daemon
  install --web`), then re-check the gateway.
- Model missing from catalog → **key step**: get the web page URL from
  `magpie daemon status` (the `page  http://127.0.0.1:3430/?k=…` line) and
  give the user that URL + this instruction: open Providers → ＋ Add provider
  → pick the vendor tile → paste the key there → Save. Then re-run
  `magpie models`. You never touch the key.
- `chat.defaultModel` wrong or the provider row dead → `magpie alma
  <provider/model>` re-wires it; confirm with `alma config get
  chat.defaultModel`.
- Everything green but chat still fails → send one live turn yourself:
  spawn a thread titled `valma check` asking for the reply `ALMA_MAGPIE_OK`,
  wait, and read the reply. Report the exact failure text if it differs.

## Report

One block: gate that failed, command that fixed it (or the deep link given),
final `doctor`/models/defaultModel lines, and the live-turn reply.
