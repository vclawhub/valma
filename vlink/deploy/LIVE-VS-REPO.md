# Live-vs-repo diff + connector staging record (2026-11-19)

Dated measurement of live container `vclawhk2` (host ct18) against this
directory's copies, per the vchat-email-lead ruling of 2026-11-19. Live state
fetched read-only via `tailscale ssh debian@ct18` → `sudo -n incus exec
vclawhk2 -- sh -c '...'`.

## nginx — verdict: IDENTICAL (semantically) — measured pre-rollback, 2026-11-19

**SUPERSEDED same day by the rollback below** — recorded anyway as the
verification that the addition matched this repo copy while it was live.

Compared the `location = /vlink` + `location /vlink/` blocks in
`/etc/nginx/sites-available/vizmaster-direct.conf` (443 public vhost) and
`vizmaster.conf` (:8088 SPA vhost) against [`nginx-vlink.conf`](./nginx-vlink.conf),
whitespace-normalized:

- **vizmaster-direct.conf:** directive-for-directive identical, same order
  (`include`, `proxy_pass`, `Host`, `X-Real-IP $remote_addr`,
  `X-Forwarded-For`, `X-Forwarded-Proto https`).
- **vizmaster.conf:** identical except the documented, expected
  `X-Real-IP $http_cf_connecting_ip` variant — matches the repo copy's variant.
- **Only differences found (formatting, not content):** live blocks were
  indented two levels (nested inside the `server { }` block); the repo copy is
  flattened to top level, with a blank line between redirect and block.

## nginx — post-rollback: ROLLED BACK byte-exact

Full rollback narrative (vizmaster-lead ruling, backup names, digests,
`nginx -t`, SPA-fallback re-verification) is in the "2026-11-19 later"
section below. Independent read-only re-measurement 2026-11-19: `grep -c
vlink` → **0** on both vhosts, and live `sha256sum` equals the pre-edit
backup digests. [`nginx-vlink.conf`](./nginx-vlink.conf) carries the ROLLED
BACK banner and is history only.

## vlink-ascii.service — verdict: IDENTICAL (semantically)

Compared `cat /etc/systemd/system/vlink-ascii.service` (live file) against
[`vlink-ascii.service`](./vlink-ascii.service). All non-comment lines are
byte-identical (`diff` of comment-stripped files: empty). Differences are
comment-only: the repo copy carries a 4-line provenance header and a
description of the runtime LXC drop-in (`zzz-lxc-service.conf`) that relaxes
several hardening directives inside the container — the drop-in is applied at
runtime, not part of the on-disk unit file.

## Staged cloudflared connector (recorded here, staged after fba3ea8f)

A second connector for estate tunnel `08dc9703` was staged INSIDE vclawhk2 on
2026-11-19, after the original record commit fba3ea8f — this file closes that
Copies in this directory (synced verbatim to the live files on 2026-11-19,
byte-identical, after the hostname reshape):

- [`cloudflared-vclawhub-vlink.yml`](./cloudflared-vclawhub-vlink.yml) —
  from `/etc/cloudflared/vclawhub-vlink.yml`. Locally-managed ingress:
  `vlink-origin.vclawhub.com` → `http://127.0.0.1:8099`, catch-all 404.
  `credentials-file` is a PATH reference only; contents never recorded.
- [`cloudflared-vclawhub-vlink.service`](./cloudflared-vclawhub-vlink.service) —
  from `/etc/systemd/system/cloudflared-vclawhub-vlink.service` (Description
  updated to the vlink-origin hostname).

Measured state 2026-11-19 (post-reshape):

    systemctl is-enabled cloudflared-vclawhub-vlink  → disabled
    systemctl is-active  cloudflared-vclawhub-vlink  → inactive
    systemctl is-active  vlink-ascii                 → active

Validated (`cloudflared` config check passed on the vlink-origin ingress) but
DISABLED pending operator steps: credentials file
`/etc/cloudflared/credentials-vclawhub.json`, CF DNS for
`vlink-origin.vclawhub.com` → tunnel `08dc9703`, the CF Worker route
`vclawhub.com/vlink*`, and the vchat3 ingress sync/restart.
`vlink.vclawhub.com` is RETIRED (operator apex-path ruling: public name
`https://vclawhub.com/vlink`).

## Standing rule

Every future vclawhk2 live mutation lands with a repo record in the same
change (vchat-email-lead ruling, 2026-11-19); a vclawhk2 deploy train is NOT
chartered — an operator-chartered train must be idempotent, secret-free, and
cover the connector unit + nginx snippet.

## 2026-11-19 later (post-rollback + reshape)

**nginx — ROLLED BACK.** Per the vizmaster-lead ruling (vizmaster.app
publicly resolves to the VizMaster edge, not vclawhk2 — a shadow edge), both
vhosts were restored byte-exact from backups
`vizmaster-direct.conf.bak-vlink-20261119-1246`
(sha256 `919dabed2f4ae7318d3a1854ab26678c6f10836f71ec894cc6f77a85635c1f49`)
and `vizmaster.conf.bak-vlink-20261119-1246`
(sha256 `68aaa7c0154ee8271d24463bc8afac9f26c66e71fb2f4163a7d9d9d267ec8749`),
identical to the pre-edit originals. `nginx -t` clean ("syntax is ok… test is
successful"); reloaded; SPA fallback verified restored on BOTH vhosts
(`/vlink/healthz` → 200 text/html); zero `/vlink` traces remain in nginx
config. [`nginx-vlink.conf`](./nginx-vlink.conf) is now marked ROLLED BACK
and kept as history.

**Connector — reshaped, still DISABLED.** Ingress hostname changed to
`vlink-origin.vclawhub.com` (operator apex-path ruling: public name
https://vclawhub.com/vlink via CF Worker route `vclawhub.com/vlink*` dialing
this origin; `vlink.vclawhub.com` RETIRED). Config validated OK
(`cloudflared` check passed); unit `cloudflared-vclawhub-vlink.service`
still DISABLED/inactive (Description updated to vlink-origin). The copies in
this directory are the DISABLED STAGED versions.

**Reachable authority:** the main-repo record
`docs/lanes/VLINK_TS_ASCII_DEPLOY_2026-11-19.md` — §3 (apex-path
architecture + operator steps) and §3.R (the rollback record), commit
`e427430484` in the parent repo.
