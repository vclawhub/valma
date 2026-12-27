# ts-ascii — VLink text→ASCII HTTP service

Text-only HTTP door built on the `ts-ascii-engine` fork (`vendors/ts-ascii-engine`,
MIT, pin `fd27f902`). One job: turn a string into monospace ASCII art that the
VLink panel (320×172, no touch) and any agent can fetch.

**Status:** service code + tests complete (24 passing). **Live public door:
`https://vclawhub.com/vlink`** — CF Worker route → tunnel `08dc9703` →
`http://localhost:8099` on `vchat3` (`vlink-ascii.service`, deployed by the
vchat-email edge lane, cutover 2026-11-19). The former `vclawhk2` deployment
was stopped/disabled in that cutover (measured: unit inactive+disabled, port
closed), and `vizmaster.app/vlink` now **301s** to `vclawhub.com/vlink`.
Auth: none (operator decision; §2b security rulings pending). Rate limit:
120/min per client per instance.

| | |
|---|---|
| Runtime | Bun ≥ 1.4 (container has 1.4.3) |
| Native dep | `@napi-rs/canvas` (prebuilt linux-x64) — rasterises text with a real font |
| Font | bundled IBM Plex Sans (`assets/fonts/IBMPlexSans-Regular.ttf`); override with `VLINK_ASCII_FONT_FILE` |
| Origin bind | `127.0.0.1:8099` (add the tailnet address only for a foreign-host tunnel) |
| State | none — no database, no disk writes, no NATS |

---

## 1. What is exposed, and what is not

Exposed routes are **text input only**. Image, video, canvas, colour-map and HTML
output are not routes, not query parameters, and not body fields.

| Route | Method | Purpose |
|---|---|---|
| `/healthz` · `/v1/health` | GET | liveness + version + cache size (bypasses rate limit) |
| `/v1/charsets` | GET | preset ramps and themes |
| `/v1/ascii` | GET, POST | render `text` → ASCII rows |
| `/v1/ascii/random` | GET | deterministic-or-random banner from the corpus |

Every request accepts only these fields: `text`, `charset`, `width`, `inverted`,
`fontSize`, `fontWeight`, `fontStyle`, `aspectRatio`, `trim`, `theme`, `seed`.
Anything else is refused:

| Client tries | Response |
|---|---|
| `image`, `images`, `img`, `src`, `url`, `video`, `canvas`, `file`, `fontfile`, `fontpath` | `400 UNSUPPORTED_FIELD` |
| `colored`, `colors`, `color`, `backgroundColor`, `html`, `generateColorMap` | `400 UNSUPPORTED_FIELD` |
| any other unknown field | `400 UNKNOWN_FIELD` |
| any other path (`/v1/image`, `/v1/video`, …) | `404 NOT_FOUND` |

The refusal is by field name at the boundary, and the fork has no image code at
all — two independent reasons the hidden surface stays hidden.

---

## 2. Features and API

### 2.1 Feature inventory

| Feature | How |
|---|---|
| Text → ASCII art | `GET/POST /v1/ascii` with `text` |
| Four built-in ramps | `charset=block\|standard\|minimal\|extended` |
| Custom ramp | any 2..64 character string, ordered dark → light (`charset=@#+.`) |
| Grid control | `width` 8..200 cols; `height` 1..80 rows or aspect-derived |
| Aspect correction | `aspectRatio` 0.2..1.5 (cell height/width, default 0.5) |
| Inversion | `inverted=true` flips light/dark mapping |
| Font control | `fontSize` 8..400, `fontWeight` normal/bold/100..900, `fontStyle` normal/italic/oblique |
| Blank-row trim | `trim=true` (default) drops empty bands; `false` keeps them |
| Raw text mode | `Accept: text/plain` returns the art without JSON |
| Deterministic caching | strong `ETag` + `304`; `cache-control: public, max-age=3600` |
| Themed random art | `GET /v1/ascii/random?theme=vlink\|agent\|maker\|status` |
| Seeded random | `seed=<any>` makes the pick stable for a given theme |
| Discovery | `GET /v1/charsets` lists ramps and themes |
| Device profile | `width=40&height=14` fits the VLink 320×172 panel |

Not available by design: image/video input, colour output, HTML emission,
`generateColorMap`. Those are refused at the field and path boundary (§1).

### 2.2 Quick start

```bash
BASE=http://127.0.0.1:8099        # in-container
BASE=https://vclawhub.com/vlink   # public door (same routes; /vlink prefix optional)

# art as JSON
curl -s "$BASE/v1/ascii?text=VLink&width=40"

# art as plain text (no JSON parsing)
curl -s -H 'accept: text/plain' "$BASE/v1/ascii?text=VLink&width=40"

# POST with body fields
curl -s -X POST "$BASE/v1/ascii" -H 'content-type: application/json' \
  -d '{"text":"hello agent","width":88,"charset":"standard","height":12}'

# random themed banner, reproducible
curl -s "$BASE/v1/ascii/random?theme=vlink&width=40&seed=demo"

# cap/dicover surface
curl -s "$BASE/v1/charsets"
```

### 2.3 What the art looks like

`text=VLink`, `charset=block`, `width=40` (6 rows):

```text
  ░▒░    ▒▒░▒▒     ▓▓░         ▓▓       
  ░██   ░██░██     ░▒ ░░░░░░   ██  ░░░  
   ▒█▒ ░██░ ██     ██ ░█████▓  ██░▓█▓░  
   ░██░▓█░  ██     ██ ░█▓  ▓█░ ████░    
    ░███▓   ██     ██ ░█▓  ▓█░ ██░██░   
     ▓██░   ██████░██ ░█▓  ▒█░ ██ ░▓█▒  
```

`text=hello agent`, `charset=standard`, `width=88`, `height=12` (7 rows — the
ramp's denser glyphs read like stencil letters at this column count):

```text
   .%+                =%: :%*                                                    :-.    
   .@*-==-.   .-==-.  +@- -@#   .---:.      .:===-.   :-==***  :-==:.  :-:-=-. .-%@=-   
   .@%---@%..#@+--#%: +@- -@# .*@+==*@-     -#=-=%%. *@+--%%..#%=-=%%: *@+--#@-.=@@=-   
   .@*   #@.=@%****%* +@- -@# :@*   .@%     -**+*%@. +@*=+@#.-@%****%+ *@.  -@+  %@.    
   .@*   #@..#@=--+*. +@*::@%=.*@=--+@=    .%@---%@=.+@#*+=-..#%=--+#. *@.  -@+  %@=-   
   .-:   :-.  :===-.  .:-: :--  :-==-.      .-==-.--:%#=--=%@: :===-.  :-.  .-:  .---   
                                                    .+#*****=.                          
```

`GET /v1/ascii/random?theme=vlink&width=40&seed=demo` → phrase `beep boop`,
`charset=block` (5 rows):

```text
 ░▒                  ░░                 
 ░█▒▒░░▒▒░░▒▒▒░▒▒▒░  █▓▓▒ ▒▒▒░░▒▒░░▒▒▒░ 
 ░█ ▒▓█▓▓█▓█▒█░█░░█  █▒░█▒█░▓▓█░░█▒█ ▓▓ 
 ░▓▒▓░▒▓▒▒░▒▒▒░█▒▓▒  ▓▓▓▓░▓▒▓░▒▓▓▒▒█▒▓░ 
              ░▓                  ░▒    
```

**Legibility rule of thumb:** each source character needs ~6–8 grid columns to
resolve. `VLink` (5 chars) is crisp at `width=40`; `hello agent` (11 chars) needs
`width≈80`. Squeezing long text into fewer columns produces noise, not art.

### 2.4 Ramps

| Preset | Ramp (dark → light) | Look |
|---|---|---|
| `block` | `██▓▒░ ` | chunky CRT blocks (default) |
| `standard` | `@%#*+=-:. ` | stencil/typewriter |
| `minimal` | `@+. ` | 3-tone, smallest output |
| `extended` | 70+ glyphs | photographic gradients, widest |

Custom examples: `charset=%#*+.`, `charset=█▓▒░`, `charset=01 `.

### 2.5 Parameters

| Field | Type | Default | Range / notes |
|---|---|---|---|
| `text` | string | — | required; 1..200 chars (`VLINK_ASCII_MAX_TEXT`); newlines/tabs collapse to spaces |
| `charset` | string | `block` | preset name or custom ramp, 2..64 chars, dark → light |
| `width` | int | `48` | 8..200 columns |
| `height` | int | derived | 1..80 rows; overrides aspect derivation |
| `inverted` | bool | `false` | swap dark/light |
| `fontSize` | int | `64` | 8..400 px (render resolution only) |
| `fontWeight` | string | `bold` | `normal`, `bold`, `100`..`900` |
| `fontStyle` | string | `normal` | `normal`, `italic`, `oblique` |
| `aspectRatio` | number | `0.5` | 0.2..1.5, cell height/width |
| `trim` | bool | `true` | drop blank leading/trailing rows |
| `cache` | bool | `true` | reuse identical renders in-process |

Booleans accept `true`/`false` or `1`/`0` on the query string.

### 2.6 Response

```json
{
  "v": 1,
  "text": "  ░▒░    ▒▒░▒▒ ...",
  "rows": ["  ░▒░    ▒▒░▒▒ ...", "..."],
  "width": 40,
  "height": 6,
  "charset": "██▓▒░ ",
  "processingTimeMs": 1.2,
  "cached": false
}
```

| Field | Meaning |
|---|---|
| `text` | rows joined by `\n` |
| `rows` | pre-split lines — device contract, each exactly `width` chars |
| `width` / `height` | grid size in characters |
| `charset` | resolved ramp actually used |
| `processingTimeMs` | server render time |
| `cached` | `true` when served from the in-process cache |
| `phrase` / `theme` | random route only |

Headers on deterministic renders: strong `ETag`, `cache-control: public,
max-age=3600`; `If-None-Match` → `304` with no body. `Accept: text/plain` returns
the art only (same ETag). Random responses are `cache-control: no-store`.

### 2.7 Device profile (VLink panel)

320×172 landscape, monospace ≈8 px per cell → 40 columns × 21 rows; UI zones A/C
leave ~14 rows for art.

```bash
curl -s -H 'accept: text/plain' \
  "$BASE/v1/ascii?text=ping&width=40&height=14&charset=block"
```

Firmware should read `rows` + `height` and allocate a fixed row buffer; do not
split `text` client-side.

### 2.8 Client examples

```ts
// Browser or Bun — plain fetch, no SDK
const base = "https://vclawhub.com/vlink";
const art = await fetch(
  `${base}/v1/ascii?text=VLink&width=40&charset=block`,
  { headers: { accept: "text/plain" } },
).then((r) => {
  if (!r.ok) throw new Error(`ascii ${r.status}`);
  return r.text();
});
console.log(art);
```

```ts
// JSON variant with device-friendly rows
const res = await fetch(`${base}/v1/ascii`, {
  method: "POST",
  headers: { "content-type": "application/json" },
  body: JSON.stringify({ text: "build green", width: 64, height: 10 }),
});
const { rows, width, height } = await res.json();
```

### 2.9 Random banners

```bash
curl -s "$BASE/v1/ascii/random"                                  # any theme, random pick
curl -s "$BASE/v1/ascii/random?theme=agent&width=56"             # themed
curl -s "$BASE/v1/ascii/random?theme=status&seed=sprint14"      # stable pick
```

`theme` ∈ `all` (default), `vlink`, `agent`, `maker`, `status`. `seed` hashes
into a stable phrase selection; omit it for per-request randomness. Corpus
phrases are rendered through the same text path, so every parameter above
(`charset`, `width`, `inverted`, …) applies.

### 2.10 Errors

```json
{ "v": 1, "error": { "code": "UNSUPPORTED_FIELD", "message": "image is not available on this service (text input only)" } }
```

| Status | Code | When |
|---|---|---|
| 400 | `MISSING_TEXT` | `text` absent |
| 400 | `TEXT_TOO_LONG` | over `VLINK_ASCII_MAX_TEXT` |
| 400 | `INVALID_ARGUMENT` | range/type violation (`width=500`, bad bool, bad charset) |
| 400 | `UNSUPPORTED_FIELD` | hidden surface by field name (`image`, `colored`, `html`, …) |
| 400 | `UNKNOWN_FIELD` | unrecognised field |
| 400 | `INVALID_JSON` / `INVALID_BODY` | malformed or non-object body |
| 404 | `NOT_FOUND` | unknown path (`/v1/image`, `/v1/video`) |
| 405 | `METHOD_NOT_ALLOWED` | PUT/DELETE on `/v1/ascii` |
| 413 | `BODY_TOO_LARGE` | body over `VLINK_ASCII_MAX_BODY` |
| 429 | `RATE_LIMITED` | over 120 req/min for the client |
| 500 | `INTERNAL` | unexpected; no stack trace, no internals |

---

## 3. Limits

| Limit | Value | Where |
|---|---|---|
| text length | 200 chars (env-tunable 1..2000) | HTTP |
| body size | 4096 bytes | HTTP (`maxRequestBodySize`) |
| grid width | 8..200 columns | engine |
| grid cells | 24 000 | engine |
| charset length | 2..64 chars | engine |
| font size | 8..400 px | engine |
| rate limit | 120 req/min per IP (fixed window) | HTTP |
| cache | 256 entries, LRU | HTTP |

Rate-limit key: `CF-Connecting-IP` when present (set by Cloudflare), else the
socket peer address. Behind the tunnel this keys per end user; direct
loopback/tailnet calls key per peer. Tighten with the token in §7 if abused.

---

## 4. Layout

```text
ts-ascii/
├── src/
│   ├── engine/charset.ts     # ramps (from upstream CHARSET_MAP)
│   ├── engine/luminance.ts   # Rec.601 luma + ramp mapping (upstream math)
│   ├── engine/raster.ts      # text → RGBA via @napi-rs/canvas (upstream renderTextToCanvas, headless)
│   ├── engine/text.ts        # text → rows: grid sampling, trim, limits
│   ├── config.ts             # env → Config, fail-fast font resolution
│   ├── corpus.ts             # random phrases per theme
│   ├── store.ts              # LRU cache + fixed-window limiter
│   ├── server.ts             # Bun.serve routes, validation, logging
│   └── index.ts              # barrel
├── scripts/render.ts         # CLI: bun run scripts/render.ts "VLink" 48
├── tests/                    # bun:test — engine + HTTP contract (19 tests)
└── deploy/                   # systemd unit, cloudflared stanza, deploy.sh
```

---

## 5. Develop and verify

```bash
cd vclaw-desktop/vlink/ts-ascii
bun install
bun test                       # 19 pass
bun run typecheck
bun run dev                    # http://127.0.0.1:8099
curl -s localhost:8099/healthz
bun run scripts/render.ts "VLink" 48   # bytes to stdout, metadata to stderr
```

Determinism check (same font, same host → identical bytes):

```bash
bun run scripts/render.ts "SAMPLE BANNER" 40 > /tmp/a.txt
bun run scripts/render.ts "SAMPLE BANNER" 40 > /tmp/b.txt
cmp /tmp/a.txt /tmp/b.txt
```

---

## 6. Configuration

| Env var | Default | Purpose |
|---|---|---|
| `PORT` | `8099` | listen port |
| `HOST` | `127.0.0.1` | comma-separated bind list; add the container's tailnet address only when a tunnel on another host must reach it — never `0.0.0.0` |
| `VLINK_ASCII_BASE_PATH` | `/vlink` (unit) | when the edge forwards the prefix un-stripped; the service accepts both `/vlink/v1/...` and `/v1/...` either way |
| `VLINK_ASCII_FONT_FILE` | `/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf` | TTF/OTF path; boot fails loudly if missing |
| `VLINK_ASCII_FONT_FAMILY` | `DejaVu Sans` | family name used for rendering |
| `VLINK_ASCII_DEFAULT_WIDTH` | `48` | default grid width |
| `VLINK_ASCII_MAX_TEXT` | `200` | max characters accepted |
| `VLINK_ASCII_MAX_BODY` | `4096` | max request body bytes |
| `VLINK_ASCII_RATE_LIMIT` | `120` | requests/minute/IP |
| `VLINK_ASCII_CACHE_ENTRIES` | `256` | render cache size (0 disables) |
| `VLINK_ASCII_TOKEN_FILE` | *(unset)* | 0600 file with a bearer token; enables auth when set |
| `VLINK_ASCII_TRUSTED_PROXIES` | *(empty)* | comma-separated peer IPs whose `X-Forwarded-For` sets the rate-limit key (e.g. the VPS nginx `100.90.13.44`) |

Environment defaults are safe alone; the only secret is the optional token file,
which the operator creates. The service never writes state.

---

## 7. Auth (optional, env-gated)

With `VLINK_ASCII_TOKEN_FILE` set, every route except `/healthz` requires
`Authorization: Bearer <token>` or `X-VLink-Token: <token>`. The file must be
mode `0600` (group/world-readable is a boot error) and hold ≥16 characters.
Comparison is constant-time. Without the file the service is unauthenticated —
the same public posture as the rest of `vizmaster.app`, until the vclaw IDP gate
(the account model the vizmaster SPA uses via `auth.vclawhub.com`) is applied at
the edge or here.

---

## 8. Deploy

**Target (since 2026-11-19):** **`debian@vchat3`** — the estate hub, chosen so the
service sits on the SAME VPS as tunnel `08dc9703` (ingress
`http://localhost:8099`, no cross-host hop, no second connector). Capacity
measured before the move: 2 vCPU, load 0.24, 1261 MB available of 1973, 25 GB
free; app RSS ~55 MB (MemoryMax 512M). Historical: deployed on the `vclawhk2`
incus container (ct18) 2026-11-18→19 — unit stopped + disabled, files left for
rollback; `vclaw-omp` was decommissioned earlier.

```bash
VLINK_ASCII_SSH_CMD="ssh" VLINK_ASCII_SSH=debian@vchat3 \
VLINK_ASCII_CONTAINER=none bash deploy/deploy.sh
```

(These are the script's current defaults — `CONTAINER=none` means the ssh
target IS the host. The edge lane's relocation record:
`docs/lanes/VLINK_TS_ASCII_DEPLOY_2026-11-19.md` in the estate repo.)

**Layout on the host:**

```text
/srv/vlink-ts-ascii/
├── releases/<stamp>-<sha>/   # source + node_modules per release
├── current -> releases/<...>
└── env                       # 0600, non-secret runtime defaults
                              # (HOST=127.0.0.1, VLINK_ASCII_BASE_PATH=/vlink)
```

**Unit:** `deploy/vlink-ascii.service` (root unit, `ProtectSystem=strict`,
`MemoryMax=512M`, restart on failure; `EnvironmentFile=-/srv/vlink-ts-ascii/env`).

**Operate:**

```bash
bash deploy/deploy.sh              # new release, install unit, restart, health-check
bash deploy/deploy.sh --status     # unit state + healthz + release listing
bash deploy/deploy.sh --rollback   # repoint current to the previous release
```

`deploy.sh` refuses to continue when `curl /healthz` does not return `ok:true`
after restart. Logs: `journalctl -u vlink-ascii -n 50` (on the host).

**Verification ladder:**

```bash
# 1. on the host
ssh debian@vchat3 'curl -sS localhost:8099/healthz'
# 2. the tunnel origin hostname
curl -sS https://vlink-origin.vclawhub.com/healthz
# 3. the public door
curl -sS https://vclawhub.com/vlink/healthz
```

Failure signatures: `502` = origin unreachable (unit down / wrong port);
`404` = route missing (Worker route, or the dashboard Public Hostname);
`403` = Cloudflare Access gating the path.

## 9. Edge routing

### Active door — `https://vclawhub.com/vlink` (CF Worker → tunnel `08dc9703` → vchat3)

Chain: **CF Worker route `vclawhub.com/vlink*`** (reverse proxy, URL preserved)
→ **`https://vlink-origin.vclawhub.com`** (tunnel `08dc9703`) →
**`http://localhost:8099`** on `vchat3` (`vlink-ascii.service`).

**Cutover correction (2026-11-19, measured):** tunnel `08dc9703` is
**REMOTELY-MANAGED** — cloudflared logs `Updated to new configuration` and
applies the Zero Trust dashboard ingress, overriding any local config file. The
authoritative edit target is **Zero Trust → Networks → Tunnels → Public
Hostnames**; the repo node mirror and its MANIFEST row document the list but do
not route. The first cutover attempt 404'd exactly because the remote config
lacked the hostname the local mirror had.

Recorded doors (measured 2026-11-19, public path):
- `https://vclawhub.com/vlink/healthz` → 200 `application/json` (the live app)
- `https://vclawhub.com/vlink/v1/charsets`, `/v1/ascii` → 200
- bare `/vlink` → 404 from the app's own table (canonical is `/vlink/`)
- shadow gate: `vclawhub.com/` 200 (Pages), `/apps/` 200, `/apps`+`/docs` 308 —
  the Worker route captures ONLY `/vlink*`

### Retired doors (kept as record — none route today)

- **`https://vizmaster.app/vlink/*`** → **301 → `vclawhub.com/vlink/*`**
  (VizMaster edge, their rule). The earlier vclawhk2 nginx `/vlink/` location
  was ROLLED BACK byte-exact on 2026-11-19 (vizmaster.app publicly resolves to
  the VizMaster edge, not the container) — nothing of it remains in nginx.
- **Tunnel `3c6e9335…`** (vizmaster.app): recorded, NOT in this API's path. It
  is locally-managed on `vclawhk2` and its connector is cold.
- **Second connector on `08dc9703`** (staged in vclawhk2 2026-11-19): validated,
  **never enabled**, now unnecessary — the app lives on the tunnel's own host.
- **`vclawhk2` service**: unit stopped + disabled at the relocation; files left
  for rollback. **`vclaw-omp`**: decommissioned 2026-11-19.

### Auth on the public door

**None configured** (the app supports `VLINK_ASCII_TOKEN_FILE`; it is unset).
App-level rate limit 120/min per client and caps (200 chars / 4 KiB body) are ON.
Enabling token auth remains an operator decision.
