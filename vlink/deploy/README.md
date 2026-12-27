# VLink ASCII — deployment record (2026-11-19)

Operational record for the `ts-ascii-engine` deployment behind the VLink panel.
Companion artifacts in this directory: [`nginx-vlink.conf`](./nginx-vlink.conf)
(exact nginx blocks) and [`vlink-ascii.service`](./vlink-ascii.service) (the
systemd unit as deployed). Service source lives in [`../ts-ascii/`](../ts-ascii/);
engine provenance: vendored `vendors/ts-ascii-engine` in the parent repo =
upstream `mofirojean/ts-ascii-engine` v0.0.4 (remote name `github`,
blob:none partial clone).

## Service identity

- **App:** `@chatek/vlink-ascii` 0.1.0 — "Text-to-ASCII HTTP service for VLink —
  text-only slice of ts-ascii-engine" (MIT).
- **Where:** systemd `vlink-ascii.service` inside the incus container `vclawhk2`
  on host **ct18**.
- **ExecStart:** `/usr/local/bin/bun run /srv/vlink-ts-ascii/current/src/server.ts`
- **Release layout:** `/srv/vlink-ts-ascii/current -> releases/20261118T164003Z-76b2d5f9`,
  plus an `env` file (mode 0600; referenced by the unit, values not recorded here).
- **Listens:** `127.0.0.1:8099` and `100.106.171.112:8099` (tailnet).
- **Env var names (not values):** `VLINK_ASCII_BASE_PATH` — set to `/vlink`; the
  app self-strips the prefix, and nginx ALSO strips it via the trailing-slash
  `proxy_pass` — both layers agree. `VLINK_ASCII_TOKEN_FILE` is **not** set:
  no auth token configured (known gap). Also unit-level: `PORT`, `HOST` (via env
  file), `VLINK_ASCII_FONT_FILE`.

## Route table (server.ts `route()`, lines 271–350)

| Request | Response |
|---|---|
| `OPTIONS *` | 204 (CORS preflight) |
| `GET/HEAD /healthz`, `/v1/health` | 200 |
| `GET /v1/charsets` | 200 |
| `GET/POST /v1/ascii` | 200 (304 on etag match) |
| `GET /v1/ascii/random` (`?theme=`, `?seed=`) | 200 |
| anything else | 404 JSON |

## nginx (in-container, added 2026-11-19)

Blocks in [`nginx-vlink.conf`](./nginx-vlink.conf), added to
`/etc/nginx/sites-available/vizmaster-direct.conf` (the public
`listen 443 ssl; server_name vizmaster.app` block, inserted before
`location /api/`) and identically to `vizmaster.conf` (:8088 SPA vhost, with the
`X-Real-IP $http_cf_connecting_ip` variant). Backups left beside the originals:
`*.bak-vlink-20261119-1246`.

**Pre-change gotcha:** before this change the `/vlink` path served the SPA
`index.html` fallback (200 `text/html`), not a 404 — recorded so nobody
re-derives the "404 vs 200" confusion from old traces.

Verified 2026-11-19: `/vlink/healthz` → 200 JSON from inside the container and
from the ct18 host; SPA root intact.

## Public serving state

- **`https://vizmaster.app/vlink/` — LIVE** (direct A record 119.28.61.65 →
  container 443).
  **SUPERSEDED later the same day: rolled back** (vizmaster-lead ruling) —
  see "2026-11-19 final state" below.
- **`https://vlink.vclawhub.com` — PENDING operator Cloudflare steps.** This is
  the tunnel-subdomain shape: the ingress rule was added to the parent repo's
  `services/cloudflared-config.vclawhub.yml` (tunnel `08dc9703` on vchat3) →
  `hostname: vlink.vclawhub.com, service: http://100.106.171.112:8099`
  (reachability measured 2026-11-19: vchat3 → `:8099 /healthz` 200 in 0.5s).
  Remaining operator steps:
  1. CF DNS CNAME `vlink` → `08dc9703-44bc-4ab0-9217-1ae142c7c632.cfargotunnel.com` (proxied)
  2. Sync the ingress to `/home/debian/vchat/cloudflared-config-vclawhub.yml` on vchat3
  3. `systemctl restart cloudflared-vclawhub`
  4. Verify `https://vlink.vclawhub.com/healthz` → 200
- **Apex-path constraint:** `vclawhub.com/vlink/` is NOT tunnel-reachable (the
  apex is a Cloudflare Pages custom domain). A CF Worker route is the only
  apex-path primitive — ruled out for now.

## Peer lane

vizmaster-c4d07d measured **zero** references to either path in the VizMaster
estate — no coupling, no back-compat burden.

## 2026-11-19 later

- A second cloudflared connector for estate tunnel `08dc9703` was staged
  INSIDE vclawhk2 (`/etc/cloudflared/vclawhub-vlink.yml` + unit
  `cloudflared-vclawhub-vlink.service`, now copied verbatim into this
  directory) — validated but DISABLED pending operator credentials + CF DNS
  CNAME + the vchat3 ingress sync.
- Standing rule (vchat-email-lead, 2026-11-19): every future vclawhk2 live
  mutation lands with a repo record in the same change; a vclawhk2 deploy
  train is NOT chartered — an operator-chartered train must be idempotent,
  secret-free, and cover the connector unit + nginx snippet.
- Dated live-vs-repo diff (nginx + unit: semantically identical; connector
  status measured): see [`LIVE-VS-REPO.md`](./LIVE-VS-REPO.md).

## 2026-11-19 final state

The 2026-11-19 nginx addition was ROLLED BACK (vizmaster-lead ruling:
vclawhk2 is a shadow edge) — both vizmaster.app vhosts restored byte-exact
from the `-1246` backups, `nginx -t` clean, zero `/vlink` traces left in
nginx; `nginx-vlink.conf` here is history only. The public name was then
reshaped to the apex path **https://vclawhub.com/vlink** (CF Worker route
`vclawhub.com/vlink*` → `vlink-origin.vclawhub.com`, tunnel `08dc9703` →
`100.106.171.112:8099`; `vlink.vclawhub.com` RETIRED); the staged connector
copies here carry the `vlink-origin` hostname and remain DISABLED pending
operator steps. The reachable authority is the main-repo record
`docs/lanes/VLINK_TS_ASCII_DEPLOY_2026-11-19.md` (§3 apex-path + §3.R
rollback, commit `e427430484`).
