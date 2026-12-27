# Valma.app (Go + MyGo)

The thin Valma wrapper window: a native desktop app drawn by MyGo — the exact
same Go UI framework Alma's desktop app is built on
(`github.com/egoist/mygo`, vendored and patched by Alma at
`../alma/desktop-native/third_party/mygo`, which `go.mod` uses via a local
`replace`).

It shows the Valma first-run experience:

- **S0 Splash** — 96px Valma plate, wordmark, progress bar; auto-advances after
  2s, or click / Space / Enter / Esc to skip.
- **S1 Landing** — what Valma sets up (Alma chat window, Magpie helper, your
  key), expandable inventory, 3-step cards, footer; switches to the completed
  state ("Open Alma →" / "Set up again") once the wizard is finished.
- **S2 Wizard** — 5 replayable steps (Welcome · Your Mac · Helper · Your key ·
  Ready) with a stepper, Back/Continue, "← Home" and transient check/install/
  key-wait animations. The key step shows a mock Magpie window; no real key is
  entered or stored.

All colours and type sizes come from Alma's `internal/theme/theme.go` tokens
(see `theme.go`).

## Build and run

Requires Go 1.27.3 (the module builds the MyGo UI natively; macOS is the
primary target).

```sh
cd agent-runtime/valma/app
go run .
```

Development flags / env:

```sh
go run . -splash=false          # skip splash, start at landing
go run . -screen landing        # start at landing
go run . -screen wizard         # start at wizard step 1
VALMA_START_SCREEN=landing go run .   # same via env
```

## Render proof

`render_test.go` renders every screen/step in memory at 1120x760 @2x and
writes PNGs to `testdata/render/` (`splash`, `landing`, `landing-done`,
`wizard-1` … `wizard-5`).

```sh
go test ./...
```

## Relation to the rest of Valma

- `../alma/desktop-native` — upstream Alma desktop app (MyGo source of truth
  for the patched framework, theme tokens and native window options).
- `../prototype/first-run` — the earlier HTML prototype of the first-run UX
  (preview only; this Go app is the real native shell).
- `../magpie` — the helper (model gateway on `127.0.0.1:3425`) whose window
  step 4 previews.
