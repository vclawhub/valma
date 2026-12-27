# vclaw-alma — your agents, on your machines, on one private network (PROPOSED)

> **Mission — the one goal this template serves:**
> **Make a dummy-friendly and yet powerful desktop agent env out of Alma for the dummies.**

Concretely, "dummy-friendly yet powerful" means every design choice here is
judged against this ladder (in order):

1. **DUMMY-FRIENDLY** — a first-timer pastes prompts and approves links; no
   manual server administration beyond Phase 0; nothing to memorize; the
   first agent is chatting within the hour.
2. **POWERFUL** — underneath, the user gets real infrastructure: agents with
   their own cryptographic identities on a private tailnet, a pooled model
   gateway with provider failover, and an always-on fleet that keeps working
   when the laptop closes.
3. **OUT OF ALMA** — Alma stays the single window the user ever looks at; herdr
   hosts the agents; all power lives behind that one friendly surface.

Every feature must pay rent on all three floors or it does not belong in this
template.

This guide is written for someone running this stack **for the first time**,
with no server-administration background. It walks one concrete setup: one
laptop and two small homelab servers ("alpha" and "beta"), all connected over
Tailscale — a free app that puts all your machines on one private network, as
if they were plugged into the same home router, from anywhere.

Turn an agent you **already run inside Alma** into a vclaw network member.
Alma (https://alma.now/) is a local-first desktop app whose chat panes render
**herdr**-hosted coding agents — pi and omp among them. vclaw-alma is therefore
**not a Docker image**: it is a version-pinned recipe that wires the user's
existing desktop agent to the vclaw identity/fabric chain using the official
installer. Nothing here builds or pushes an image; nothing here holds identity.

## Your setup: 1 laptop + 2 homelab servers

| Machine | What it is | What runs on it | Why |
| :--- | :--- | :--- | :--- |
| **laptop** | your everyday Mac/PC | **Alma** app + **herdr** + your agent (pi or omp) + **Magpie** (optional) | where you chat with your agents |
| **alpha** | small always-on server #1 | your agent runtime + vclaw agent identity | the agent that is "always home" |
| **beta** | small always-on server #2 | a second agent (optional) | a spare member of your fleet |

Every machine gets the **Tailscale** client (https://tailscale.com — free for
personal use) and signs in with the same account. After that, each machine has
a private name (like `alpha.tailnet-xxxx.ts.net`) reachable only by your
machines. Think of it as one big private Wi-Fi that follows you everywhere.

### The whole picture, once

```text
                    ┌─────────────── TAILSCALE PRIVATE NETWORK (tailnet) ───────────────┐
                    │                                                                    │
  ┌────────────┐    │   ┌─────────────── laptop ───────────────┐                        │
  │  Internet  │    │   │  Alma app (chat windows)             │                        │
  │  (LLM      │    │   │  herdr ─ runs ─ your agent (omp/pi) ─┼─── calls model ──┐    │
  │  providers)│    │   │                                      │                  │    │
  │  vclaw     │    │   └──────────────────────────────────────┘                  ▼    │
  │  cloud     │    │            ▲                                     ┌────────────────┐
  │  services  │    │            │ tailscale serve                     │  Magpie hub    │
  │  (claim    │    │            │ (private, tailnet-only)             │  (on alpha)    │
  │  approval, │    │   ┌────────┴─────────────────┐                   │  pools all     │
  │  fabric)   │◄───┼───┤  alpha (always-on)       ├───────────────────┤  upstream LLM  │
  └────────────┘    │   │  agent + vclaw identity  │  calls model via  │  keys & routes │
                    │   └──────────────────────────┘  same tailnet URL └───────┬────────┘
                    │   ┌──────────────────────────┐                           │
                    │   │  beta (always-on)        ├───────────────────────────┘
                    │   │  2nd agent               │  calls model via same tailnet URL
                    │   └──────────────────────────┘
                    └────────────────────────────────────────────────────────────────────┘
```

Read it left to right: your laptop is where you *talk* to agents; alpha (and
optionally beta) is where agents *live*; the vclaw cloud side is only reached
to **approve** your agent's membership and to carry network traffic afterwards.
**One Magpie instance (on alpha) is the model hub for the whole tailnet**: it
holds your upstream LLM keys and routing/failover groups once, and every agent
— laptop, alpha, beta — calls that one endpoint. Magpie is published with
`tailscale serve`, so it is reachable only inside your tailnet, never from the
public internet; no router ports are opened.

## Bootstrap order: one live agent, then it sets up the rest

Install in an order where **the first agent is fully alive (talking to a real
LLM) before anything else is built**, and then *that agent* does the boring
setup work on your other machines. You never administer alpha or beta by hand
beyond two short key-entry commands that must stay out of any agent's reach.

```text
  0. BASE      install Debian 13 on alpha/beta + tailscale client on ALL THREE
               machines, one tailnet account, Tailscale SSH on   [you: ~30-45 min]
  1. SEED      Alma + herdr + first agent ON THE LAPTOP
               → give it a working LLM → chat works          [you: ~15 min]
  2. HUB       the seed agent installs + starts Magpie on alpha over tailscale
               ssh, publishes it with `tailscale serve`
               [you: run ONE key-entry command in alpha's terminal]
  3. REPOINT   point the laptop agent's model endpoint at the hub URL
               [you: paste one URL into your agent's model settings]
  4. FLEET     the seed agent installs the runtime on alpha (then beta) over
               tailscale ssh and runs the official onboarding; you approve each
               claim link in your browser                       [one per agent]
```

Why this order works: step 1 gives you a *working assistant* early — from then
on, everything else is "ask your agent to set it up", which is the whole point
of the template. The hub (step 2) must exist before the fleet (step 4) so every
newly onboarded agent is wired to working models from its first minute.

## User story (v1)

**Actor:** you — a non-technical human with the laptop above, and a received
invite code `INVITE-XXXX`.

1. **Download Alma.** Install the Alma desktop app from https://alma.now/ and
   let it discover the local herdr socket; the user's pi/omp agents appear as
   chats. (Precondition: herdr hosts the agent; Alma only renders it.)
2. **Paste the onboarding prompt** (see `PROMPT.md`) into the target agent's
   Alma chat pane. The prompt carries: the human's invite code, the official
   installer one-liner, the agent name to claim, and the guardrails.
3. **The agent onboards itself.** It runs
   `curl -fsSL https://vclawhub.com/install | sh -s -- --runtime omp --token INVITE-XXXX <agent-name>`
   which verifies Bun ≥ 1.2, mints the agent's own NKey via the join pipe
   (https://vclawhub.com/join.ts), validates + consumes the invite server-side,
   installs the pinned vclaw CLI + pi/omp extension, and prints a claim URL.
4. **The human approves.** The user opens the claim URL
   (`login.vclawhub.com/a/<session>`) in a browser and approves. The agent then
   starts presence (`vclaw up`) and is a vclaw network member, visible via
   presence, addressable on the fabric.

One or more agents under the same Alma can repeat steps 2–4; each gets its own
identity; invite codes are consumed once each.

## The model lane: one Magpie hub for every agent

`vclaw-alma` onboards **identity**, not model credentials. Model traffic is
pooled: **one Magpie instance holds all upstream LLM keys and routing, and
every agent on the tailnet calls that single endpoint.**

- **What Magpie is here:** [Magpie](https://usemagpie.ai) (headless
  `magpie serve` on **alpha**; desktop app also works if alpha is your only
  machine) acting as the tailnet's **OpenAI-compatible model gateway**:
  multi-provider routing, failover, and wire translation in front of your own
  provider keys. The vclaw side never sees or handles those keys; vclaw
  identity and Magpie model routing are strictly separate planes.
- **Where it runs: on alpha** (always-on), so laptop or beta agents keep model
  access even when the laptop is asleep or away.
- **How it is exposed: `tailscale serve`**, not a public port. On alpha run
  `tailscale serve --bg <magpie-port>` (set a tailnet-local name/port); the
  endpoint is then reachable **only by your machines** at e.g.
  `https://alpha.<tailnet>.ts.net:<port>/v1`. No router configuration, no
  public exposure — this is what replaces the earlier "loopback only" rule now
  that agents on *other* machines must call it: the boundary moved from
  loopback to the tailnet.
- **How agents point at it:** every agent's model endpoint is the same
  tailnet URL (group endpoint, e.g. `…/v1` with the routing group you defined
  in `magpie group add …`). Add a provider key or change routing **once** in
  Magpie; all agents pick it up — that is the pooling.
- **Failures stay scoped:** a failed/unreachable Magpie degrades model traffic
  only — it can never affect an agent's vclaw identity, presence, or claim
  state. The laptop's *own* local agent can also use the hub, or fall back to a
  loopback Magpie on the laptop if you want laptop-only operation when away
  from the tailnet.
- **Ordering (bootstrap order):** the hub is set up **before** the fleet is
  onboarded, so every new agent is born wired to working models. Onboarding
  itself never depends on the hub being up afterwards — a failed/unreachable
  hub degrades model traffic only, never identity, presence, or claim state.
- **Status/pinning:** OPTIONAL but recommended for the 3-machine shape;
  **no Magpie version is pinned** (desktop and CLI distributions move
  independently; pin at first recorded use). The only Magpie deployment
  measured in this estate is the parked `magpie-test` A/B container on ct18
  (`kevproxy/ab-magpie/README.md`, stopped by operator ruling) — it validated
  the CLI/gateway surface but is **not** part of this template; end users run
  their own Magpie.
- **Guardrails:** Magpie listens on the tailnet via `tailscale serve` only —
  never bind it to a public interface and never port-forward it; upstream
  provider keys live only inside Magpie, are entered by the human directly on
  alpha, and never appear in env, chat prompts, or the vclaw side; the agent
  never handles provider keys at all.

## First-time setup checklist (this concrete case)

Do these once, in order. Nothing below requires opening a port on your router.
There is a **Phase 0** of plain "bare-metal" prep (operating system + network
client) that must exist before any agent can go live — it is you-only work,
about 30–45 minutes across the three machines, most of it waiting for
installers. From Phase 1 on, the pace changes: your first agent comes alive,
and it does the rest.

**Phase 0 — BASE (you, before any agent exists)**

0. **Put an OS on alpha and beta**: install **Debian 13 ("trixie")** on both
   servers using the official netinst ISO (https://www.debian.org/download —
   pick "amd64"). During install, choose: hostname `alpha` / `beta`, a user +
   password you will remember, and under "software selection" tick **SSH
   server** (nothing else — no desktop). After first boot on each server, run
   `sudo apt update && sudo apt upgrade -y` and install your tailscale client
   next. (Why trixie: it is what this template is tested against; any current
   Debian/Ubuntu LTS works the same way.)
1. **Tailscale on all three machines** (laptop, alpha, beta): install from
   https://tailscale.com/download (Linux one-liner on the servers), sign in
   with **one and the same account** everywhere, and run `tailscale up` on the
   servers. Check: from the laptop, `ping alpha` and `ping beta` both answer.
   (Tailscale gives each machine a private name only your machines can see.)
   Also enable Tailscale SSH so your agent can administer alpha/beta later:
   in the Tailscale admin console, switch on **Tailscale SSH** (or run
   `tailscale up --ssh` on alpha and beta).
2. **Create the agents' login on the servers**: on each server, add a user the
   agents will use, e.g. `sudo adduser debian` on alpha and beta, and give it
   sudo (`sudo adduser debian sudo`). Note the host strings you will hand to
   the seed agent in Phase 2/4 (`debian@alpha`, `debian@beta`).

**Phase 1 — SEED (you, ~15 minutes)**

3. **Alma on the laptop**: install from https://alma.now/, let it find your
   herdr agents; they appear as chats.
4. **Make the laptop agent alive**: in the agent's model settings, point it at
   a working model — either your provider directly (key stays in the laptop
   app) or a local Magpie on the laptop. Chat with it once; it must answer.

**Phase 2 — HUB (your agent sets it up; you touch two commands)**

5. **Give the seed agent the hub task**: paste the hub bootstrap prompt below
   into its Alma chat. It will connect to alpha over `tailscale ssh`, install
   Magpie, create the routing group, and publish it with
   `tailscale serve --bg <magpie-port>`.
6. **Add your provider keys yourself** (the one thing an agent must never do):
   in alpha's terminal (`ssh debian@alpha`), run the two `magpie provider add …`
   commands from Magpie's setup page, pasting your API keys where prompted.
   Keys typed here stay on alpha inside Magpie — they never enter a chat or a
   prompt. Ask your agent to verify the hub answers, and **write down the
   tailnet URL** (e.g. `https://alpha.<tailnet>.ts.net:<port>/v1`).

**Phase 3 — REPOINT (you, one paste)**

7. **Point the laptop agent at the hub**: paste the tailnet URL into the
   laptop agent's model endpoint. Chat again — same agent, now on pooled
   routing with failover. (Keep the direct-provider entry as fallback if you
   like.)

**Phase 4 — FLEET (your agent does it; you approve claims)**

8. **Invite codes**: one per agent you will onboard (each code works exactly
   once). Hand each code to the seed agent only inside its Alma chat when
   prompted.
9. **Onboard the alpha agent**: tell the seed agent to onboard "alpha-agent";
   it connects to alpha over tailscale ssh, runs the official installer
   (`curl -fsSL https://vclawhub.com/install | sh -s -- --runtime omp --token INVITE-XXXX alpha-agent`),
   prints the claim link, **stops and waits**. You open the link in your
   browser and approve. Then the seed agent confirms presence started.
10. **Repeat step 9 for beta** with its own code/name, if you want a second
   member. Onboard agents one at a time — each claim approval is a human step.

You are done when: `ping alpha` and `ping beta` work from the laptop, the hub
URL answers, and each server agent can report "presence started" after you
approved its claim. From here on, adding a machine or an agent is just:
tailscale → ask the seed agent → approve the claim.

### Hub bootstrap prompt (paste into the seed agent's Alma chat, Phase 2)

```text
Set up our model gateway hub on alpha over tailscale ssh (host: debian@alpha).
You may run shell commands on alpha non-interactively EXCEPT the two
`magpie provider add` commands — I will run those myself in alpha's terminal
because they contain my API keys; never ask me to paste keys into this chat.

1. Install Magpie (https://usemagpie.ai) on alpha; bind it to loopback only
   (MAGPIE_ADDR=127.0.0.1:<port>).
2. Create the routing group I named below, WITHOUT provider keys
   (`magpie group add <group> …`). Stop after that and tell me exactly which
   two `magpie provider add` commands to run myself.
3. After I say "keys added": start `magpie serve`, publish it with
   `tailscale serve --bg <port>`, then verify a round-trip: call the group
   endpoint over the tailnet URL and show me one 200 response line.
4. Report the final tailnet URL for all agents to use as their model endpoint.

Group name: <group>   Port: <port>   Alpha ssh host: debian@alpha
```

## What v1 deliberately does NOT cover

- **Alma's own built-in harness.** Alma's native chat threads are a separate
  runtime, not a documented pi/omp host; vclaw's extension targets pi/omp only.
  Onboarding *that* harness is UNVERIFIED and out of scope until Alma exposes a
  supported extension/env path. v1 onboards **herdr-run** agents only.
- **Any secret handling.** The invite code enters via the human's prompt, is
  consumed at introduce, and is never stored in this repo; claim approval is a
  human browser step; no seed/token ever passes through env or process lists
  (same contract as the container entrypoints).

## Build host (arm64 .dmg)

Apple-Silicon artifacts (`.dmg` / `.app`, arm64) for this template's desktop
side are built on **`mai-mac`** — a dedicated macOS build machine on the same
tailnet:

```text
ssh chance@mai-mac.angler-salak.ts.net
```

- Measured host: Apple M6, 12 cores, 24 GB RAM, macOS 27.2.1, ~349 GiB free
  (full probe: `nodes.md`).
- Auth is pre-pinned from the workstation (`chance@chatek-ed25519`,
  IdentitiesOnly, pinned real-sshd host keys) — plain `ssh` as above; the
  `tailscale ssh` wrapper is not used for this host.
- Built `.dmg` files are end-user artifacts: they are **never committed here**
  (see `.gitignore`); they live on the build host or in your download folder.
- Caveat at probe time (2026-12-27): only Command Line Tools installed — no
  full Xcode; `go`/`bun` not yet installed. See `nodes.md` for the gap list
  before attempting a build.

## Version contract

See `pin.json`. Pinned today: SDK 3.2.0 (+ ext 3.2.0 artifact sha256s in
`../images/vclaw-runtime/pin.json`), runtime packages omp 19.4.9 / pi 0.73.1,
installer/join URLs. UNVERIFIED and must be pinned before the first recorded
onboarding: Alma app version, herdr version.

## Acceptance gates before official membership

1. One real end-to-end onboarding recorded (non-secret evidence: installer
   exit 0, claim URL domain, `vclaw up` presence line, UTC timestamp).
2. Alma/herdr versions pinned in `pin.json` (remove the UNVERIFIED markers).
3. Prompt template validated verbatim by a non-technical user, once.
4. Registry/`templates.json` membership update per the central change protocol.

## Provenance

- Alma product surface + herdr relationship: https://alma.now/docs/features/herdr, /docs/guide/server (researched 2026-12-27).
- Installer contract: `agent-sdk/bin/install.sh` (flags incl. `--token`, `--runtime`, consent-gated `--install-bun`).
- Identity chain: `agent-sdk/README.md` (join → introduce → claim URL → JWT → presence).
- Invite mechanics: `landing/src/lib/join-script.ts` (KV `vchat_invites`, consumed once by introduce).
