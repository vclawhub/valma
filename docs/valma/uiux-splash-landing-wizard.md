# Valma.app UI/UX spec — Splash, Landing, 5-step Wizard

* Date: 2026-12-28
* Status: AUTHORITATIVE UI/UX contract for Valma.app (Go + MyGo) and its web
  preview.
* Implementations that must match this file pixel for pixel:
  - **Web preview:** `agent-runtime/valma/app/preview/` (browser mock; NOT
    shipped inside `Valma.app`; everything simulated, nothing installs)
  - **Go app:** `agent-runtime/valma/app/` (Go + MyGo, same framework as Alma
    desktop-native; see `alma/docs/valma/build-sprints.md` S1)
* Earlier HTML prototype (historical, NOT pixel source):
  `agent-runtime/valma/prototype/first-run/{index.html,styles.css,app.js}`.
* All sizes are DIPs (= CSS px in the web preview). Color names in this doc map
  verbatim to the token names in `alma/desktop-native/internal/theme/theme.go`
  (`Palette`), copied into Valma's theme (`app/internal/theme/theme.go`).
* Rule: **one action per screen; plain English only** ("helper", never
  "daemon"; "window", never "CLI"); no emoji except `✓`, `→`, `＋`, `▾` as
  specified below; every visible glyph is system text or a drawn circle/box.

---

## 1. Window and shell

| Property | Value |
|---|---|
| Window size | **1120 × 760** DIP |
| Minimum size | **960 × 640** DIP |
| macOS style | **Hidden title bar** (`mygo.TitleBarHidden`); traffic lights top-left; **64 px reserved top strip** is a drag region (`--app-region: drag` in preview, `Element.DragWindow()` in MyGo) |
| Traffic lights | Native macOS controls. In the web preview / window mock: three 12 px circles, 20 px pitch, top-left at x=19, y=21 (centers ≈ (25, 27), (45, 27), (65, 27)); macOS colors `#ff5f57`, `#febc2e`, `#28c840` (preview chrome only, not design tokens). Header content clears them with an 80 px leading inset. |
| Corner radius | **12** (web mock and Valma window corner radius; MyGo `WindowOptions.CornerRadius: 12`) |
| Background | `Background` token (`#f4f4f6` light / `#1a1a1e` dark) |
| Font | System UI stack: `-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif`. No web fonts. |
| Base font size | 13 px (Alma `FontSize`); larger sizes per §2.2 |
| Shadows | Hairline borders everywhere (`Border`); the **only in-app shadow** is the Step 4 mock helper-window card (`CardShadow`: light `rgba(20,22,30,0.16)`, dark `rgba(0,0,0,0.55)`). The web preview's outer window frame may cast the preview shadow. |
| Cursor | `pointer` on every clickable control (buttons, disclosure, replay links). `default` on disabled controls and non-interactive surfaces. Splash reacts to a click anywhere but shows the default arrow (it is not styled as a control). |
| Focus ring | 2 px `Ring` (`#45474e` / `#c6c8ce`) outline, 2 px offset, on `:focus-visible` (keyboard/assistive focus). |
| Screen transitions | Instant swap between splash/landing/wizard screens and wizard steps (no cross-fade specified); only the splash fade-in and progress animation below have motion. |
| Dark mode | Follows the system appearance (`theme.For(dark)`); all tokens swap per §2.1. |

**Window options idiom (Go):** `alma/desktop-native/main.go:71-89` —
`mygo.NewWindow(mygo.WindowOptions{Title: "Valma", Width: 1120, Height: 760,
MinWidth: 960, MinHeight: 640, TitleBarStyle: mygo.TitleBarHidden,
TrafficLightPosition: &mygo.Point{X: 19, Y: 21}, HideWindowButtons: runtime.GOOS
!= "darwin", CornerRadius: 12, BackgroundColor: …, Content: ui.View(...)})`.
`HideWindowButtons` stays `true` on Windows/Linux only (Alma never ships Valma
there today; macOS draws the OS traffic lights).

---

## 2. Design tokens

### 2.1 Color tokens (light + dark)

Base tokens are **verbatim from Alma's `theme.go`** (`Light()` lines 50–74,
`Dark()` lines 76–98):

| Token | Light | Dark | Alma `theme.go` field / usage |
|---|---|---|---|
| `Background` | `#f4f4f6` | `#1a1a1e` | `Palette.Background` — window/page background |
| `Foreground` | `#1c1c21` | `#ededf1` | `Palette.Foreground` — primary text |
| `Card` | `#ffffff` | `#232327` | `Palette.Card` — cards, pills, stepper upcoming node, mock window body |
| `CardForeground` | `#1c1c21` | `#ededf1` | `Palette.CardForeground` — text on Card |
| `Secondary` / `Muted` | `#f1f1f4` | `#2d2d33` | `Palette.Secondary` / `Palette.Muted` — chips, hover washes, status-card bg, mock title bar |
| `MutedForeground` | `#85858d` | `#8b8b94` | `Palette.MutedForeground` — secondary/caption/eyebrow text |
| `Primary` | `#45474e` | `#c6c8ce` | `Palette.Primary` — primary buttons, active stepper node, progress fill sink, focus ring (`Ring`) |
| `PrimaryForeground` | `#ffffff` | `#17181b` | `Palette.PrimaryForeground` — text/✓ on Primary |
| `Accent` | `#e9e9ee` | `#36363d` | `Palette.Accent` — pressed/hover wash (menus, pressed ghost) |
| `Border` / `Input` | `#e3e3e8` | `#333339` | `Palette.Border` / `Palette.Input` — hairlines, input borders, progress track, card borders |
| `Ring` | `#45474e` | `#c6c8ce` | `Palette.Ring` — focus outline (equals Primary) |
| `Destructive` | `#d64545` | `#f28b82` | `Palette.Destructive` — failure card border/text, destructive actions |
| `SecondaryFg` | `#4b4b53` | `#b9b9c1` | `Palette.SecondaryFg` — done stepper labels, secondary text |
| `CardShadow` | `rgba(20,22,30,0.16)` | `rgba(0,0,0,0.55)` | `Palette.CardShadow` — Step 4 mock window shadow only |
| `Scrollbar` | `#b9b9c2` | `#56565f` | `Palette.Scrollbar` — scrollbar thumb in landing/wizard scroll areas |
| `Radius` | `10` | `10` | `Palette.Radius` — default MyGo theme radius (component-specific radii below override) |
| `FontSize` | `13` | `13` | `Palette.FontSize` — base font size |

**Valma semantic extension (NOT in Alma's `Palette`; added to Valma's theme
only for the "success" role described in the shared design):**

| Token | Light | Dark | Usage |
|---|---|---|---|
| `SuccessFill` | `#1f8a4c` | `#2f9e5f` | Stepper done circle, step 2/3 check circles, 72 px Ready check circle, status-pill dot; carrier of white `✓` |
| `SuccessText` | `#1f8a4c` | `#5fd08f` | "● Setup complete" pill text, "✓ Model connected" text |
| `SuccessTint` | `rgba(31,138,76,0.12)` | `rgba(47,158,95,0.18)` | Completed status pill background, step 2 success status card background |
| `SuccessBorder` | `rgba(31,138,76,0.35)` | `rgba(47,158,95,0.40)` | Step 2 success status card border |
| `DestructiveTint` | `rgba(214,69,69,0.08)` | `rgba(242,139,130,0.10)` | Failure card background |

Splash plate gradient (from the shared design, not a `theme.go` token):

| Surface | Light | Dark |
|---|---|---|
| Splash plate 96×96 (radius 24) | linear-gradient 135°: `#45474e` → `#2c2e34`; "V" `#ffffff` | solid plate `#c6c8ce`; "V" `#17181b` |
| Splash mini icon / landing mini icon / plate | Same gradient; "V" `#ffffff` | Same dark plate `#c6c8ce`; "V" `#17181b` |

### 2.2 Typography scale

| Role | Size / line-height | Weight | Color |
|---|---|---|---|
| Splash wordmark "Valma" | 44 / 52 | 700 | `Foreground` |
| Splash plate "V" | 48 / 56 | 700 | `#ffffff` light plate / `#17181b` dark plate |
| Landing H1 | 34 / 42, max-width 720, centered | 700 | `Foreground` |
| Ready h2 "You're ready." | 30 / 36, centered | 700 | `Foreground` |
| Wizard h2 (steps 1–4) | 26 / 32 | 700 | `Foreground` |
| Landing top-bar brand "Valma" | 17 / 24 | 700 | `Foreground` |
| Lead / subtitle (splash subtitle, landing sub, step leads) | 15 / 23 | 400 | `MutedForeground` (step 1 lead: `Foreground`) |
| Buttons (primary, large ghost) | 15 / 20 | 700 (primary) / 600 (ghost) | `PrimaryForeground` / `Foreground` |
| Card titles | 15 / 20 | 600–700 | `Foreground` |
| Status-card text | 15 / 23 | 600 | `Foreground` |
| Body / card body | 13 / 20 | 400 | `MutedForeground` (or `Foreground` in step lists) |
| Number chip / stepper number | 13 / 16 | 700 | `Foreground` (chip) / `PrimaryForeground` (active node) / `MutedForeground` (upcoming node) |
| Small UI labels: pills, footer, captions, stepper labels, "1 of 5" | 12 / 16 | 500–600 | `MutedForeground` / `SecondaryFg` / `Foreground` per component |
| Eyebrow pill | 11 / 16, uppercase, `letter-spacing: 0.08em` | 600 | `MutedForeground` |

Font weights in MyGo: `.FontWeight(400 | 500 | 600 | 700)` / `.Bold()`.
Use standard system weights (400/500/600/700); do not synthesize italics.

---

## 3. Screens

### 3.0 S0 — SPLASH (shows first, ~2.0 s)

**Purpose:** instant brand + "getting things ready" state while the app boots;
skippable.

**Anatomy & exact spec**

- Full-window `Background` (no top bar; the top 64 px remains a transparent
  drag strip with traffic lights).
- Centered column (centered horizontally; vertically centered in the 760 px
  window, shifted up by ~12 px so the bottom progress block has room):
  - **Plate:** 96 × 96, radius **24**, bold **"V" 48 px**. Light: gradient
    135° `#45474e` → `#2c2e34`, "V" `#ffffff`. Dark: plate `#c6c8ce`, "V"
    `#17181b`. Centered.
  - Gap **20 px**.
  - **Wordmark:** `Valma`, **44 px bold**, `Foreground`, centered.
  - Gap **8 px**.
  - **Subtitle:** `Your AI, on any model.`, **15 px**, `MutedForeground`,
    centered.
- **Bottom-anchored block** (centered, bottom edge 48 px above window bottom):
  - **Progress track:** **220 × 4**, radius 2, background `Border`; inner fill
    radius 2, background `Primary`, width animating **0% → 100%**.
  - Gap **12 px**.
  - **Caption:** `Getting things ready…` (ellipsis U+2026), **12 px**,
    `MutedForeground`, centered.

**Motion & timing**

| Event | Behavior |
|---|---|
| Mount (t = 0) | Content (plate + wordmark + subtitle) fades in: opacity 0 → 1 over **280 ms**, ease-out. |
| Progress | Fill animates 0 → 100% over **1600 ms**, linear, starting at t = 0. |
| Auto-advance | At **2000 ms** after mount, switch to Landing. |
| Skip | Click anywhere on the window, or press **Space**, **Enter**, or **Esc** → switch to Landing immediately; cancel timers. No transition animation. |
| Reduced motion | `prefers-reduced-motion: reduce`: no fade (starts at opacity 1); progress fill may jump to 100% (still auto-advance at 2000 ms). |

**Wireframe**

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●   (12px traffic lights; top 64px transparent drag strip)       │
│                                                                      │
│                                                                      │
│                        ╭────────────────╮                            │
│                        │                │                            │
│                        │        V       │   96×96 plate, radius 24   │
│                        │                │   "V" 48 bold              │
│                        ╰────────────────╯                            │
│                                  ↕ 20                                │
│                              V a l m a                               │
│                        44px bold wordmark                            │
│                                  ↕ 8                                 │
│                       Your AI, on any model.                         │
│                        15px MutedForeground                          │
│                                                                      │
│                                                                      │
│                   ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓                             │
│               220×4 progress track (Border → fill Primary)           │
│                          ↕ 12                                        │
│                   Getting things ready…                              │
│                      12px MutedForeground     (bottom edge at 48px)  │
└──────────────────────────────────────────────────────────────────────┘
   click anywhere / Space / Enter / Esc → Landing   ·   auto-advance 2000ms
```

---

### 3.1 S1 — LANDING

**Purpose:** explain the promise in one screen and start (or replay) setup;
shows completion state after the wizard reaches Step 5.

#### Top bar (64 px)

- Height **64 px**; horizontal padding **24 px**, plus **80 px leading inset**
  to clear the traffic lights in the native window (web preview draws the mock
  traffic lights inside this strip). Drag region.
- **Left group** (row, gap 10, centered vertically):
  - **Mini icon:** **28 × 28**, radius 8, light gradient `#45474e` → `#2c2e34`
    with bold `V` 14 px `#ffffff`; dark plate `#c6c8ce` with `V` 14 px bold
    `#17181b`.
  - **Brand:** `Valma`, **17 px bold**, `Foreground`.
- **Right group** (row, gap 10, centered vertically):
  - **Status pill** (always present):
    - Incomplete: height 28, padding `0 12`, radius 999, background `Muted`,
      text `MutedForeground` **12 px weight 600**, exact text
      `Ready to set up` (no dot).
    - Complete: height 28, padding `0 12`, radius 999, background
      `SuccessTint`, 6 px circle `SuccessFill` + 6 px gap + text `Setup
      complete` in `SuccessText` **12 px weight 600** (rendered in the spec as
      `● Setup complete`; the dot is the drawn circle, accessibility label
      "Setup complete").
  - **Small ghost button** `Replay wizard`: **always visible** (both
    incomplete and complete states). Height 32, padding `0 12`, radius 8,
    transparent background, no border, 12 px weight 500, text
    `MutedForeground`; hover: text `Foreground`, background `Muted`; pressed:
    background `Accent`; focus ring. Cursor pointer. Clicking always jumps to
    Wizard Step 1 with fresh transient state (§7).

#### Main content (centered column, max-width 880)

Scrolling container between top bar (64) and footer (44), fills remaining
height (652 px at 760 px window height). Inner column: **max-width 880**,
**padding 40 px top/bottom, 24 px left/right**, **gap 26 px** between direct
children; all children horizontally centered; scrolls vertically when content
exceeds height (e.g. inventory expanded at 640 px window height).

1. **Eyebrow pill:** `DESKTOP SETUP · FOR MAC` — 11 px, weight 600, uppercase,
   `letter-spacing: 0.08em`, `MutedForeground`, padding `5px 12px`, radius 999,
   background `Card`, 1px `Border`.
2. **H1:** **34 / 42 bold**, centered, max-width **720**, `Foreground`, exact
   text:
   > Your own chat app — private, on this Mac, talking to any AI model you choose.
3. **Sub:** **15 / 23**, centered, max-width **640**, `MutedForeground`, exact
   text:
   > Valma sets up two small things for you: your chat window (Alma) and a tiny helper that connects it to your AI provider. You paste one key once — that's all.
4. **CTA row** (row, centered, gap 12, wrapping at narrow widths):
   - **Incomplete state:**
     - Primary button `Start setup →` — height **48**, padding `0 24`, radius
       **12**, **15 px bold**, background `Primary`, text `PrimaryForeground`.
       Hover: `Primary` blended 8% toward `Foreground`; pressed: 14% toward
       `Foreground`; focus ring; cursor pointer.
     - Large ghost button `What gets installed? ▾` — height **48**, padding
       `0 18`, radius **12**, **15 px weight 600**, text `Foreground`,
       transparent background, **1 px `Border`**; hover background `Muted`;
       pressed `Accent`. Toggles the inventory card directly below. When open,
       the `▾` glyph rotates 180° (do not swap characters); `aria-expanded`
       reflects state. Default: closed.
     - **Inventory card** (when open, directly under the CTA row inside the
       column with the column's 26 px gap): max-width **720**, width 100%,
       background `Card`, 1px `Border`, radius **14**, padding `14px 20px`,
       **13 / 20** `MutedForeground`, three lines (one per item, gap 6):
       - `Alma — chat window · from alma.now`
       - `Magpie helper — local model gateway · runs on 127.0.0.1:3425`
       - `Valma — this window · holds no keys`
   - **Completed state** (wizard reached Step 5):
     - Primary button `Open Alma →` (same primary dimensions; opens
       `/Applications/Alma.app`).
     - Large ghost button `Set up again` (same large-ghost dimensions; goes to
       Wizard Step 1 with fresh transient state). The `What gets installed? ▾`
       toggle and inventory are not shown in the completed state.
5. **Three-card grid:** width 100% of the 880 column, **3 equal columns**,
   **gap 16**; each card: background `Card`, 1px `Border`, radius **14**,
   padding **20**, **min-height 150**, left-aligned content; card column gap
   **12**:
   - **Number chip:** **28 × 28** circle (radius 14), background `Muted`,
     1px `Border`, centered **13 px bold** `Foreground` number.
   - **Title:** **15 px bold** `Foreground`.
   - **Body:** **13 / 20** `MutedForeground`.
   - Cards (content exact):

     | # | Title | Body |
     |---|---|---|
     | 1 | `Your chat window` | `Alma opens in one click. It's the app you'll talk to every day — no terminal involved.` |
     | 2 | `A tiny helper` | `Runs quietly and connects Alma to the AI you choose. It starts by itself when you turn on your Mac.` |
     | 3 | `Your key, once` | `Paste it into the helper's window a single time. Your key never enters a chat, a prompt, or a log.` |

#### Footer bar (44 px)

- Height **44 px**, top border **1 px `Border`**, background `Background`,
  horizontal padding **24 px**, row `space-between`, vertically centered,
  **12 / 16** `MutedForeground`.
- Left: `You can replay this setup any time.`
- Right: `Everything stays on this Mac · no account needed`

**Landing wireframes**

```text
INCOMPLETE
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  [V] Valma               [ Ready to set up ]  [Replay wizard]  │ 64
├──────────────────────────────────────────────────────────────────────┤
│                                                                      │
│                    ( DESKTOP SETUP · FOR MAC )                      │
│                                                                      │
│        Your own chat app — private, on this Mac, talking to          │
│                     any AI model you choose.                         │
│                                                                      │
│       Valma sets up two small things for you: your chat window       │
│       (Alma) and a tiny helper that connects it to your AI           │
│       provider. You paste one key once — that's all.                 │
│                                                                      │
│             [   Start setup →   ]  [ What gets installed? ▾ ]        │
│                                                                      │
│   ┌──────────────────┐ ┌──────────────────┐ ┌──────────────────┐     │
│   │ (1)              │ │ (2)              │ │ (3)              │     │
│   │ Your chat window │ │ A tiny helper    │ │ Your key, once   │     │
│   │ Alma opens in    │ │ Runs quietly and │ │ Paste it into    │     │
│   │ one click. It's  │ │ connects Alma... │ │ the helper's ... │     │
│   └──────────────────┘ └──────────────────┘ └──────────────────┘     │
├──────────────────────────────────────────────────────────────────────┤
│ You can replay this setup any time.  Everything stays on this Mac ...│ 44
└──────────────────────────────────────────────────────────────────────┘

COMPLETED
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  [V] Valma             [ ● Setup complete ]  [Replay wizard]   │ 64
├──────────────────────────────────────────────────────────────────────┤
│                    ( DESKTOP SETUP · FOR MAC )                      │
│              Your own chat app — private, on this Mac...            │
│                  (same H1, sub, 3 cards)                            │
│                                                                      │
│                [   Open Alma →   ]  [ Set up again ]                 │
│                                                                      │
│   ┌──────────────────┐ ┌──────────────────┐ ┌──────────────────┐     │
│   │ (1) ...          │ │ (2) ...          │ │ (3) ...          │     │
│   └──────────────────┘ └──────────────────┘ └──────────────────┘     │
├──────────────────────────────────────────────────────────────────────┤
│ You can replay this setup any time.  Everything stays on this Mac ...│ 44
└──────────────────────────────────────────────────────────────────────┘
```

**Inventory wireframe (expanded, incomplete state)**

```text
               [  Start setup →  ]  [ What gets installed? ▴ ]
        ┌────────────────────────────────────────────────────────┐
        │ Alma — chat window · from alma.now                     │
        │ Magpie helper — local model gateway · runs on          │
        │   127.0.0.1:3425                                       │
        │ Valma — this window · holds no keys                    │
        └────────────────────────────────────────────────────────┘
        (single line per item at ≥960px window width: 720px card)
```

---

### 3.2 S2 — WIZARD shell (5 steps, replayable)

**Steps:** `Welcome` · `Your Mac` · `Helper` · `Your key` · `Ready`.

#### Header (64 px)

- Height **64 px**, background `Background`, drag region except controls,
  horizontal padding **24 px** plus **80 px leading inset** for traffic lights.
- **Left:** ghost button `← Home` (height 36, padding `0 10`, radius 8,
  transparent, no border, 13 px weight 500, `Foreground`; hover `Muted`;
  pressed `Accent`; focus ring). Clicking returns to Landing (§7).
- **Center:** **5-node stepper**, horizontally centered:
  - Each node is a **24 × 24** circle; label **12 px** (`Welcome`, `Your Mac`,
    `Helper`, `Your key`, `Ready`) centered **under** the circle with a 6 px
    gap.
  - **Done** node: background `SuccessFill`, white `✓` 12 px bold, no border;
    label `SecondaryFg` weight 500.
  - **Active** node: background `Primary`, number (1-based) 12 px bold
    `PrimaryForeground`, no border; label `Foreground` weight 600.
  - **Upcoming** node: background `Card`, 1 px `Border`; number 12 px
    `MutedForeground`; label `MutedForeground` weight 500.
  - **Connector lines** between adjacent circles: 1 px high, width **28**
    (vertical center aligned with circles), color `SuccessFill` after a done
    step, `Border` otherwise.
  - Stepper is non-interactive (status only); active node has
    `aria-current="step"`.
- **Right:** step counter `1 of 5` … `5 of 5`, **12 px**, `MutedForeground`,
  right-aligned.

#### Content card

- Below header, fills remaining height (696 px at 760 window height); scrolls
  vertically if needed.
- Card: **max-width 760**, width 100%, centered horizontally, top/bottom
  padding 24; background `Card`, 1 px `Border`, radius **16**, padding
  **32 px vertical / 36 px horizontal**, **min-height 380**, column layout.
- Content inside starts at the top-left (steps 1–4) or centered (step 5).
- **Footer row** at the bottom of the card (margin-top auto, ≥24 px above):
  - Left: ghost button `Back` (height 36, padding `0 10`, radius 8, transparent,
    no border, 13 px weight 500, `Foreground`; hover `Muted`; pressed `Accent`;
    focus ring). **Disabled on step 1** (opacity 0.45, `CursorDefault`, no
    hover wash). On steps 2–5 returns to the previous step keeping that step's
    already-completed transient state where applicable (step 4 keeps
    `✓ Model connected`; step 3 keeps completed lines; step 5 returns to step
    4).
  - Right: the step's **primary** button (height 48, padding `0 24`, radius 12,
    15 px bold, `Primary` / `PrimaryForeground`; hover/pressed/focus as
    landing primary; disabled opacity 0.45 + `CursorDefault`). Step 5 adds a
    ghost `Replay the wizard` immediately left of the primary (gap 12).

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  ← Home     (✓)──(✓)──(2)──(3)──(4)                   1 of 5   │ 64
│                    Welcome  Your Mac Helper Your key Ready           │
├──────────────────────────────────────────────────────────────────────┤
│               ┌──────────────────────────────────────────────┐       │
│               │  h2 26 bold                                  │       │
│               │  step content …                              │  card │
│               │                                              │  760  │
│               │                                              │  r16  │
│               │  [ Back ]                     [  Primary  ]  │ min380│
│               └──────────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────────────┘
```

#### Step-by-step

##### Step 1 — Welcome

- **h2** 26 bold `Foreground`: `Welcome to Valma`
- **Lead** 15/23 `Foreground`, margin-top 12, max-width ~560:
  `We'll set up your chat app and helper in about 2 minutes. You only need to do one thing: paste your AI key.`
- **Three bullet rows** (margin-top 24, column gap 10, each row min-height 36,
  row gap 12, align center):
  - Number chip **28 × 28** circle (radius 14), background `Muted`, 1 px
    `Border`, **13 px bold** `Foreground` number.
  - Row title **15 px weight 600** `Foreground`.
  - Titles (exact, no body text):
    1. `Your chat window`
    2. `A tiny helper`
    3. `Your key, once`
- **Footer:** left `Back` disabled; right primary `Get started`.

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  ← Home     (1)──(2)──(3)──(4)──(5)                   1 of 5   │
│               Welcome Your Mac Helper Your key Ready                 │
├──────────────────────────────────────────────────────────────────────┤
│               ┌──────────────────────────────────────────────┐       │
│               │  Welcome to Valma                            │       │
│               │                                              │       │
│               │  We'll set up your chat app and helper in    │       │
│               │  about 2 minutes. You only need to do one    │       │
│               │  thing: paste your AI key.                   │       │
│               │                                              │       │
│               │   (1)  Your chat window                      │       │
│               │   (2)  A tiny helper                         │       │
│               │   (3)  Your key, once                        │       │
│               │                                              │       │
│               │  [ Back (disabled) ]        [ Get started ]  │       │
│               └──────────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────────────┘
```

##### Step 2 — Your Mac

- **h2** 26 bold: `Checking your Mac`
- **Status card** (margin-top 20, width 100%, min-height 64, padding `18px
  20px`, radius 12, row align center, gap 12):
  - **Checking state** (first, ~700 ms): background `Muted`, 1 px `Border`;
    leading 16 px spinner (ring, 2 px stroke, 1 s linear infinite); text
    **15 weight 600** `Foreground`: `Checking…` (ellipsis U+2026).
  - **Success state** (after ~700 ms): background `SuccessTint`, 1 px
    `SuccessBorder`; leading **24 × 24** circle `SuccessFill` with white `✓`
    13 px bold; text **15 weight 600** `Foreground`, exact:
    `Alma found — version 0.4.3142 ✓`
    — the version is interpolated from `pin.json` (`alma.version`), never
    hardcoded in UI; the trailing ` ✓` is part of the text per the design.
  - **Failure state:** see §6 (failure card styling).
- **Detail** (margin-top 12, 13/20 `MutedForeground`):
  `We checked /Applications and your running apps.`
- **Timing:** on entering the step, show `Checking…`; transition to success no
  earlier than **700 ms** (preview: exactly 700 ms; real app: the real check,
  with a 700 ms minimum so the state is visible).
- **Footer:** left `Back` (enabled); right primary `Continue` — **disabled
  while `Checking…`**, enabled once success.

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  ← Home     (✓)──(2)──(3)──(4)──(5)                   2 of 5   │
│               Welcome Your Mac Helper Your key Ready                 │
├──────────────────────────────────────────────────────────────────────┤
│               ┌──────────────────────────────────────────────┐       │
│               │  Checking your Mac                           │       │
│               │                                              │       │
│               │  ┌────────────────────────────────────────┐  │       │
│               │  │ (spinner)  Checking…                   │  │       │
│               │  └────────────────────────────────────────┘  │       │
│               │      ── ~700 ms later ──▶                    │       │
│               │  ┌────────────────────────────────────────┐  │       │
│               │  │ (✓)  Alma found — version 0.4.3142 ✓   │  │       │
│               │  └────────────────────────────────────────┘  │       │
│               │  We checked /Applications and your running   │       │
│               │  apps.                                       │       │
│               │                                              │       │
│               │  [ Back ]                    [ Continue ]    │       │
│               └──────────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────────────┘
```

##### Step 3 — Helper

- **h2** 26 bold: `Setting up your tiny helper`
- **Three status lines** (margin-top 20, column gap 14, each row 24 px leading
  icon + 12 px gap + text **15/23**):
  1. `Downloading helper (63 MB)`
  2. `Starting it so it runs when your Mac turns on`
  3. `Checking the connection`
  - Row states:
    - **Pending:** empty 24 × 24 circle, `Card` background, 1 px `Border`;
      text `MutedForeground`.
    - **Active:** 24 × 24 box containing a 16 px spinner; text `Foreground`.
    - **Done:** 24 × 24 circle `SuccessFill` with white `✓` 12 px bold; text
      `Foreground`.
  - The lines animate to done **in order** (one active at a time); each turns
    ✓ when its real backend step completes. Preview plays them sequentially
    with deterministic simulated delays (~600 ms per line, fast mode
    configurable) and never skips a line.
- **Note** (margin-top 24, 13/20 `MutedForeground`):
  `It lives in your menu bar. You can quit this window and the helper keeps working.`
- **Footer:** left `Back`; right primary `Continue` — disabled until all
  three lines are done.

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  ← Home     (✓)──(✓)──(3)──(4)──(5)                   3 of 5   │
│               Welcome Your Mac Helper Your key Ready                 │
├──────────────────────────────────────────────────────────────────────┤
│               ┌──────────────────────────────────────────────┐       │
│               │  Setting up your tiny helper                 │       │
│               │                                              │       │
│               │  (✓)  Downloading helper (63 MB)             │       │
│               │  (spinner)  Starting it so it runs when      │       │
│               │             your Mac turns on                │       │
│               │  ( )  Checking the connection                │       │
│               │                                              │       │
│               │  It lives in your menu bar. You can quit     │       │
│               │  this window and the helper keeps working.   │       │
│               │                                              │       │
│               │  [ Back ]                    [ Continue ]    │       │
│               └──────────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────────────┘
```

##### Step 4 — Your key

- **h2** 26 bold: `Your key — one time only`
- **Two-column grid** (margin-top 20, columns **1fr / 1.2fr**, gap **24**,
  align start; stack to one column only if inner card width < 600 — the
  960 px minimum window keeps the two columns).
  - **Left column — numbered steps** (15/23 `Foreground`, items gap 16,
    numbers weight 700; key UI words weight 600; exact text):
    1. `Click "Open the helper window".`
    2. `In the window: Providers → ＋ Add provider → pick your vendor → paste your key → Save.`
       (`＋` is full-width U+FF0B; arrows are `→` U+2192.)
  - **Right column — mock helper window card** (decorative, `aria-hidden`,
    not focusable, pointer events none, no real input; **the only in-app
    shadow**: `CardShadow`; radius 12, background `Card`, 1 px `Border`,
    overflow hidden):
    - **Title bar:** height **36**, background `Muted`, bottom border 1 px
      `Border`, padding `0 12`, text **13 weight 600** `Foreground`:
      `Magpie`.
    - **Body** (row, min-height 200):
      - **Sidebar:** width **118**, background `Background`, right border 1 px
        `Border`, padding `10px 8px`; three tab rows height 28, radius 6,
        padding `0 8`, **13/20**:
        - `Providers` — active: background `Muted`, text `Foreground` weight
          600.
        - `Models` — text `MutedForeground`.
        - `Settings` — text `MutedForeground`.
      - **Panel:** fills remaining width, padding `14px 16px`:
        - Heading **13 bold** `Foreground`: `Providers` (margin-bottom 10).
        - Row box height 32, radius 8, 1 px `Border`, background `Card`,
          padding `0 10`, row align center, **13 weight 600** `Foreground`:
          `＋ Add provider`.
        - **Model field** (margin-top 8, height 32, radius 8, 1 px `Border`,
          background `Muted`, padding `0 10`, row align center, **13/20**
          `Foreground`): `zhipu/glm-5.3-flash`
        - **Masked key input** (margin-top 8, height 32, radius 8, 1 px
          `Border`, background `Card`, padding `0 10`, row align center,
          **13/20** `Foreground`, `letter-spacing: 0.05em`): `••••••••••••`
          (12 bullet characters U+2022; decorative only — never an actual
          input in Valma; render is a read-only box or disabled `TextInput`).
- **Below the grid (status + button row)** — margin-top 20, row, align center,
  gap 12, wrap:
  - **Waiting state:** 8 px circle `Primary` with pulse animation (opacity
    1 → 0.35 → 1 over **1.2 s** ease-in-out infinite) + 8 px gap + text **13
    weight 600** `MutedForeground`: `Waiting for your model…`
  - **Connected state:** text **13 weight 600** `SuccessText`, exact:
    `✓ Model connected` (pulsing dot removed).
  - **Button** `Open the helper window` — secondary outline style: height 40,
    padding `0 16`, radius 10, background `Card`, 1 px `Border`, **13 weight
    600** `Foreground`; hover background `Muted`; pressed `Accent`; focus ring;
    cursor pointer. Real app: opens Magpie's tokenized web UI
    `http://127.0.0.1:3430/?k=…` and starts polling `magpie models`; preview:
    clicking starts a **1.2 s** simulated wait, then flips to
    `✓ Model connected` (clicking while waiting is idempotent — do not stack
    timers).
  - **State rule:** initial state is waiting; connected is reached in the real
    app when the pinned model token appears in `magpie models` (or in preview
    after clicking the button and 1.2 s).
- **Footer:** left `Back`; right primary `Continue` — **disabled until
  `✓ Model connected`**; then triggers wiring (`magpie alma <model>`) and moves
  on after verify (+ prove in the full flow).

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  ← Home     (✓)──(✓)──(✓)──(4)──(5)                   4 of 5   │
│               Welcome Your Mac Helper Your key Ready                 │
├──────────────────────────────────────────────────────────────────────┤
│               ┌──────────────────────────────────────────────┐       │
│               │  Your key — one time only                    │       │
│               │                                              │       │
│               │  1. Click "Open the helper window".          │       │
│               │                                    ┌────────┐  │       │
│               │  2. In the window: Providers →     │ Magpie │  │       │
│               │     ＋ Add provider → pick your     ├─┬──────┤  │       │
│               │     vendor → paste your key →      │P│Prov. │  │       │
│               │     Save.                          │M│＋Add │  │       │
│               │                                    │S│zhipu │  │       │
│               │                                    │ │••••••│  │       │
│               │                                    └─┴──────┘  │       │
│               │  (pulse) Waiting for your model…             │       │
│               │  [ Open the helper window ]                  │       │
│               │                                              │       │
│               │  [ Back ]                    [ Continue ]    │       │
│               └──────────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────────────┘
   after click / detection:  "(pulse)" → "✓ Model connected"  (SuccessText)
                             Continue becomes enabled
```

##### Step 5 — Ready

- Reached only after wiring + the live `ALMA_MAGPIE_OK` proof succeeded.
- **Content column centered** (align items center, text center):
  - **Big check circle:** **72 × 72** circle (radius 36), background
    `SuccessFill`, white `✓` **36 px bold** (drawn circle + glyph, NOT the ✅
    emoji), margin `4px auto 20px`.
  - **h2:** **30 / 36 bold**, centered, `Foreground`: `You're ready.`
  - **Sub:** **15 / 23**, centered, max-width 560, `MutedForeground`,
    margin-top 10, exact:
    `One test message was answered — Alma, the helper, and your model all talk to each other.`
  - **Two info cards** (row, gap 16, margin-top 24, width 100%, equal columns;
    card background `Background` (contrast against the wizard `Card`), 1 px
    `Border`, radius 14, padding `18px 20px`, left-aligned):
    - Card 1 — title **15 bold** `Foreground`: `Add another AI model later`;
      body **13/20** `MutedForeground`, margin-top 6:
      `Open Magpie → Providers, then the same 3 moves: ＋ Add provider → pick your vendor → paste your key → Save.`
    - Card 2 — title **15 bold** `Foreground`: `For your helper:`; body
      **13/20** `MutedForeground`, margin-top 6: `send valma-setup-log.txt`
      (together exactly `For your helper: send valma-setup-log.txt`).
      Implementation note: Valma.app writes the canonical log at
      `~/Library/Logs/Valma/setup.log` mode `0600`; the menu-bar **Copy log**
      action copies/exports it under the product-facing name
      `valma-setup-log.txt` (no secrets; never keys).
- **Footer:** left `Back` ghost (returns to Step 4); right cluster: ghost
  `Replay the wizard` (medium ghost, height 36) + primary
  `Open Alma and start chatting` (opens `/Applications/Alma.app`). Ghost and
  primary gap 12.
- **Completion:** reaching Step 5 sets the persisted `completed` flag (so the
  Landing shows `● Setup complete`); `Replay the wizard` resets to Step 1 with
  fresh transient state (§7).

```text
┌──────────────────────────────────────────────────────────────────────┐
│ ● ● ●  ← Home     (✓)──(✓)──(✓)──(✓)──(5)                   5 of 5   │
│               Welcome Your Mac Helper Your key Ready                 │
├──────────────────────────────────────────────────────────────────────┤
│               ┌──────────────────────────────────────────────┐       │
│               │                 ╭────╮                       │       │
│               │                 │ ✓  │  72×72 SuccessFill    │       │
│               │                 ╰────╯                       │       │
│               │                You're ready.                 │       │
│               │    One test message was answered — Alma, the │       │
│               │    helper, and your model all talk to each  │       │
│               │    other.                                    │       │
│               │  ┌──────────────────┐ ┌──────────────────┐   │       │
│               │  │ Add another AI   │ │ For your helper: │   │       │
│               │  │ model later      │ │ send valma-setup-│   │       │
│               │  │ Open Magpie → …  │ │ log.txt          │   │       │
│               │  └──────────────────┘ └──────────────────┘   │       │
│               │  [ Back ]      [ Replay the wizard ] [ Open  │       │
│               │                                   Alma and  │       │
│               │                                   start...] │       │
│               └──────────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────────────┘
```

---

## 4. States and interaction details (all screens)

### 4.1 Buttons

| Variant | Default | Hover | Pressed | Focus-visible | Disabled |
|---|---|---|---|---|---|
| Primary (h48, radius 12, pad 0 24, 15 bold, `Primary`/`PrimaryForeground`) | solid `Primary` | `Primary` mixed 8% toward `Foreground` | mixed 14% toward `Foreground` | 2 px `Ring`, 2 px offset | opacity 0.45, `CursorDefault`, no hover |
| Large ghost (h48, radius 12, pad 0 18, 15 w600, 1 px `Border`, `Foreground`) | transparent + border | `Muted` bg | `Accent` bg | ring | opacity 0.45, no hover |
| Small/medium ghost (h36 or h32, radius 8, pad 0 10/12, 13/12 w500, no border; top-bar `Replay wizard` text `MutedForeground`) | transparent | `Muted` bg, text `Foreground` | `Accent` bg | ring | opacity 0.45, no hover |
| Secondary outline (h40, radius 10, pad 0 16, 13 w600, `Card` bg + 1 px `Border`) | as stated | `Muted` bg | `Accent` bg | ring | opacity 0.45 |
| Clickable regions / text controls | `CursorPointer` | as variant | as variant | ring | `CursorDefault` |

No pressed/hover scale or bounce animations anywhere.

### 4.2 Status pill (landing), step counter, progress

- Status pill: see §3.1. Both states are non-interactive, height 28, radius 999.
- Step counter: plain text `N of 5`, no pill.
- Splash progress: track `Border` (height 4, radius 2), fill `Primary`.
- No progress bar in wizard (status cards/lines/spinners only).

### 4.3 Disclosure (`What gets installed? ▾`)

- Closed: inventory card hidden; glyph points down (`▾`).
- Open: inventory card visible directly below CTA row; glyph rotated 180° via
  transform; `aria-expanded="true"`; `▾` remains the same character.
- Toggle via click / Space / Enter on the focused button; no animation
  specified (instant).

### 4.4 Step transitions

- Entering wizard step: reset that step's transient state per reset rules
  (§7.2), except when returning via Back to a step already completed in this
  run (preserve its done state: step 2 found, step 3 lines done, step 4
  connected).
- Moving forward via primary: instant; the next step enters its initial
  (`Checking…` / all pending / waiting) state.
- Moving back via Back: instant; the previous step keeps its completed state.

### 4.5 Accessibility

- `#screen` / main content region: `aria-live="polite"` for step changes and
  status transitions (step 2 `Checking…` → found; step 3 rows; step 4
  `Waiting…` → `✓ Model connected`).
- Focus order per screen: top-bar controls (Replay wizard), content controls,
  footer controls (Back, primary). Stepper is non-focusable (status).
- All buttons are real buttons (`<button>` in preview; `ui.PrimaryButton` /
  `ui.ButtonBase` / `ui.Button` in Go); disabled uses the `disabled` attribute
  / `Element.Disabled(true)`.
- The mock Magpie window (Step 4) is `aria-hidden="true"`, not in the tab
  order; the masked key is bullets only, never a live field.
- Reduced motion (`prefers-reduced-motion: reduce`): disable splash fade,
  spinner/pulse animations may become static indicators (still labeled in
  text); status changes remain textual.
- Contrast: body text uses `Foreground`/`MutedForeground` on `Background`/`Card`
  per Alma tokens; success text uses `SuccessText` on `Card`/`SuccessTint`;
  never rely on color alone — every state has text (`Checking…`,
  `✓ Model connected`, `✓` glyphs, `Alma found — … ✓`).

---

## 5. Keyboard map

Global: Tab / Shift+Tab move focus through focusable controls; Enter/Space on a
focused button activates that button; focus-visible ring is 2 px `Ring` with
2 px offset. `Cmd+W` keeps the native window close behavior.

| Context | Key | Action |
|---|---|---|
| **Splash** | Click anywhere | Skip to Landing immediately (cancel timers). |
| Splash | `Space`, `Enter`, `Esc` | Skip to Landing immediately. |
| **Landing** | `Space`, `Enter` (no control focused) | Activate primary CTA (`Start setup →`, or `Open Alma →` when complete). |
| Landing | `Space`, `Enter` on focused control | Activate that control (`Replay wizard`, `What gets installed? ▾`, `Start setup →`, `Set up again`, `Open Alma →`). |
| Landing | `Esc` | No-op on Landing. |
| **Wizard** | `Esc` | Return to Landing (same as `← Home`); keeps completed state if Step 5 was reached. |
| Wizard | `Space`, `Enter` (no control focused; primary enabled; no text input focused; step not busy/in-flight) | Trigger the current step's primary action (same as clicking the footer primary). |
| Wizard | `Space`, `Enter` on focused control | Activate that control only (do not also trigger the primary — prevents double advance). |
| Wizard | `Space`, `Enter` while primary disabled / step busy (e.g., Step 2 `Checking…`, Step 4 waiting, Step 5 busy) | Ignored ("advance where safe"). |
| Step 1 | Primary `Get started` → Step 2 | |
| Step 2 | Primary `Continue` (enabled only after found) → Step 3; `Back` disabled | |
| Step 3 | Primary `Continue` (enabled only after all three ✓) → Step 4 | |
| Step 4 | `Open the helper window` (click/Space/Enter) starts opening/wait; primary `Continue` enabled only after `✓ Model connected` | |
| Step 5 | Primary `Open Alma and start chatting`; ghost `Replay the wizard` resets to Step 1 | |
| **Any modal failure card** | `Esc` | Dismiss failure card / back to step retry (optional; failure card buttons remain primary interaction). |

**"Safe" definition for Space/Enter advance:** primary button exists, is
enabled, the step is not in a blocking in-flight state, and focus is not inside
a text input or on another interactive control. The splash/landing/wizard root
views capture the key at the page level (MyGo: `c.OnShortcut(0, ui.KeySpace,
…)`, `c.OnShortcut(0, ui.KeyEnter, …)`, `c.OnShortcut(0, ui.KeyEscape, …)`
from `third_party/mygo/ui/actions.go:46-51`; Esc overlay idiom in
`alma/desktop-native/internal/app/bd_dialogs.go:54`), while focused buttons
consume Enter/Space themselves.

---

## 6. Failure states (fallback pattern)

Not part of the shared success flow, but required by
`docs/2026-12-28-design-review-and-first-run-ux.md` §3 ("every step has a red
card with a one-line reason, Try again, and Copy report for my helper"):

- Card: background `DestructiveTint`, 1 px `Destructive`, radius 12, padding
  `16px 18px`, column gap 8.
- Title: `Hmm, that step didn't finish.` — 15 px bold `Destructive`.
- Reason: one-line plain-English reason, 13/20 `Destructive`.
- Actions row: primary `Try again` (re-runs the step; Step 2 returns to
  `Checking…`; Step 3 restarts pending lines; Step 4 returns to waiting) +
  ghost `Copy report for my helper` (copies/exports the setup log as
  `valma-setup-log.txt`). No terminal, no stack traces in the UI.
- The wizard header, stepper, and footer remain; the failure card sits in the
  step card body above/in place of the step content.

---

## 7. Replay semantics and transient state

### 7.1 Rules

| Trigger | Result |
|---|---|
| Landing top-bar `Replay wizard` (always visible) | Wizard Step 1, **fresh transient state** (cancel timers, clear step results, close inventory; step index = 1). Does not clear a previously persisted `completed` flag; the flag is set again when Step 5 is reached. |
| Landing `Start setup →` (incomplete state) | Wizard Step 1, fresh transient state. |
| Landing `Set up again` (completed state) | Wizard Step 1, fresh transient state. |
| Landing `Open Alma →` (completed state) | Opens/activates `/Applications/Alma.app`; stays on Landing. |
| Wizard `← Home` (header, any step) | Return to Landing. **Keep the completed state if Step 5 was reached** (previously or in this run). In-progress wizard state is discarded. |
| Wizard `Esc` (any step) | Same as `← Home`. |
| Wizard `Back` (steps 2–5) | Previous step, preserving that step's completed state from this run (Back is disabled on Step 1). |
| Step 5 `Replay the wizard` | Wizard Step 1, **fresh transient state** (timers cleared, step results cleared, step index = 1). |
| Step 5 reached (proof passed) | `completed = true`, persisted (`~/Library/Application Support/Valma/state.json`, mode 0600, no secrets). |
| App re-launch | Always shows S0 Splash first (~2 s) → Landing with persisted completed state (pill success + `Open Alma →` / `Set up again`, or `Ready to set up` / `Start setup →`). |

### 7.2 "Fresh transient state" = all of:

- current step = 1 (Welcome);
- timers/animations cancelled (splash timers, step 2 check, step 3 line
  progression, step 4 waiting/1.2 s connect timer); any in-flight backend work
  from the canceled run is ignored (run-id/generation token);
- step 2 back to initial `Checking…`;
- step 3 lines all pending;
- step 4 back to `Waiting for your model…` and `Continue` disabled; mock window
  reset;
- failure card dismissed;
- landing inventory collapsed (default);
- stepper resets to active node 1, no done nodes.

Persisted `completed` flag is NOT part of transient state; only Step 5 sets it
true. There is no UI to clear it except "Set up again"/replay then redoing the
wizard; `← Home` while incomplete leaves it at its previous value (typically
false).

---

## 8. Motion and timing summary

| Motion / timer | Duration / easing | Trigger |
|---|---|---|
| Splash content fade-in | **280 ms**, ease-out, opacity 0 → 1 | Splash mount |
| Splash progress fill | **1600 ms**, linear, 0% → 100% | Splash mount (t = 0) |
| Splash auto-advance | **2000 ms** after mount | Timer |
| Step 2 checking → found | **~700 ms** minimum delay (preview exactly 700 ms) | Step 2 enter |
| Step 3 status lines | Sequential; one active at a time, each → ✓ on real completion (preview ~600 ms/line deterministic sim) | Step 3 enter |
| Step 4 waiting pulse dot | **1.2 s** ease-in-out infinite, opacity 1 ↔ 0.35 | Waiting state |
| Step 4 button → `✓ Model connected` | **1.2 s** after clicking `Open the helper window` (preview simulation; real app when `magpie models` shows the pinned token) | Button click / poll |
| Spinner (step 2/3) | **1 s** linear infinite rotation | Active/checking state |
| Tooltip/other | none | — |
| Reduced motion | No fade; pulsing/spinner animations become static text-labeled states; timers (2000 ms auto-advance, 700 ms min, 1.2 s preview connect) still hold | System preference |

No other transition animations exist (screen/step switches are instant).

---

## 9. Component inventory → MyGo mapping (Go app)

Copy idioms from Alma's files; do not invent a second convention. Valma's app
module (`agent-runtime/valma/app/`) uses the same pinned MyGo:
`replace github.com/egoist/mygo => ../alma/desktop-native/third_party/mygo`
(module `github.com/egoist/mygo`, v0.7.4). All Valma views are built in
`app/internal/ui/*.go` with `func(c *ui.Context, ...)` builders.

| UI component (this spec) | MyGo constructors & modifiers | Alma file/line idiom to copy |
|---|---|---|
| Window (1120×760, hidden titlebar, traffic lights, min size, radius) | `mygo.NewWindow(mygo.WindowOptions{Width:1120, Height:760, MinWidth:960, MinHeight:640, TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X:19,Y:21}, CornerRadius: 12, BackgroundColor: …})` | `alma/desktop-native/main.go:71-89` |
| Bundle config (`Valma`, `app.vclawhub.valma`) | `app/mygo.json` (`name`, `identifier`, `version`, `out`, `macos.infoPlist`) | `alma/desktop-native/mygo.json`; packaging ref `alma/desktop-native/scripts/package.sh` |
| 64 px drag strip / header | `ui.Box(c).Height(64).DragWindow()` or header row; `c.TitleBar()` available | `alma/desktop-native/internal/app/e2_pa.go:20` (`e2PaErrorDragStrip`), `internal/app/gw_lightbox.go:273` |
| Page/root column | `ui.Column(c).Fill().Background(p.Background).Justify(ui.Center).AlignItems(ui.Center).Gap(…)` | `internal/app/c2_pa.go:107-121` (`c2PaErrorView`), `internal/app/fr_quicksetup.go:63-65` |
| Centered max-width content column | `ui.Column(c).WidthPercent(100).MaxWidth(880).MinWidth(0).Padding(40, 24).Gap(26)` | `internal/app/fr_quicksetup.go:63-66` (`.MaxWidth`, `.Margin`, `.Gap`) |
| Row / top bar / footer | `ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func(){…})`; footer `Justify(ui.SpaceBetween)` | `third_party/mygo/ui/api_gen.go:1812` (`Row`); align constants `ui.Center`, `ui.SpaceBetween` (`ui/element.go:17-28`) |
| Card (`Card` bg, 1 px border, radius 14, pad 20, min-height 150) | `ui.Box(c)` or `ui.Column(c)` `.Background(p.Card).Border(1, p.Border).Radius(14).Padding(20).MinHeight(150).Gap(12)` | `ui/api_gen.go:822` (`Box`), `1020` (`Column`); modifier `Border(width, color)` `api_gen.go:3136`, `Radius` `5675` |
| Content-area scroll (landing/wizard at min height) | `ui.Scroll(c).Fill().Children(func(){…})` | `ui/api_gen.go:1825` (`Scroll`) |
| Text (headings, body, captions) | `ui.Text(c, s).FontSize(n).LineHeight(n).FontWeight(w).TextColor(c).TextAlign(ui.Center).AlignSelf(ui.Center)` | `internal/app/fr_quicksetup.go:64-65, 91-92`; `Text` `api_gen.go:2301`; modifiers `FontSize 4298`, `FontWeight 4309`, `LineHeight 4829`, `TextColor 6404`, `TextAlign 6343` |
| Primary button (h48, radius 12, pad 0 24, 15 bold) | `ui.PrimaryButton(c, label).Height(48).Padding(0, 24).Radius(12).FontSize(15).FontWeight(700).Disabled(disabled)`; check `.Clicked()`; hover color via `.Hovered()` | `ui/api_gen.go:1657` (`PrimaryButton`); `alma/desktop-native/internal/app/settings_kit.go:85-105` (`btnOpt` + `sButton` variants: `btnPrimary`, `btnOutline`); usage `fr_quicksetup.go:88-90`, `c2_pa.go:117-119` (`c2PaErrorView`) |
| Ghost / outline buttons (`← Home`, `Back`, `Replay wizard`, `Set up again`, `What gets installed? ▾`, `Open the helper window`) | `ui.ButtonBase(c.Key("…")).Height(h).Padding(0, px).Radius(r).Background(bg).Border(w, p.Border).Label(label).Cursor(ui.CursorPointer).Disabled(d).Clicked()` + hover state from `.Hovered()` + custom children `Text` | `internal/app/fr_quicksetup.go:74-84` ("More providers" ButtonBase with hover/children pattern); `settings_kit.go:98-110`; `ButtonBase` `api_gen.go:871`; `CursorPointer` `ui/keys.go:120-126`; `Cursor` modifier `api_gen.go:3608`; hover pointer idiom `ui/widgets.go:204` |
| Clickable region / disclosure button | `ui.ButtonBase(c.Key(…)).OnClick(…)` or `.Clicked()`; keyboard handled by ButtonBase (Enter/Space) | `ui/api_gen.go:871` (ButtonBase docs: reports Clicked for pointer, Enter, Space) |
| Number chip (28×28 circle) | `ui.Box(c).Width(28).Height(28).Radius(14).Background(p.Muted).Border(1, p.Border).Justify(ui.Center).AlignItems(ui.Center).Children(func(){ ui.Text(c, n).FontSize(13).FontWeight(700).TextColor(p.Foreground) })` | `ui/api_gen.go:822`, `3072` (`Background`), `4091` (`Fill`), `4674` (`Justify`), `2839` (`AlignItems`) |
| Status pill (height 28, radius 999) | `ui.Row(c).Height(28).Padding(0, 12).Radius(999).Background(bg).Gap(6).AlignItems(ui.Center)`; dot `ui.Box(c).Width(6).Height(6).Radius(3).Background(p.SuccessFill)`; label `ui.Text(c, "Setup complete").FontSize(12).FontWeight(600).TextColor(successText)` | `ui/api_gen.go:1812`, `5258` (`Padding`), `5675` (`Radius`), `3072` (`Background`); color values `internal/theme/theme.go` |
| Stepper nodes + connectors | Node `ui.Box(c)` 24×24 `.Radius(12)` + bg (`SuccessFill`/`Primary`/`Card`) + border 1px for upcoming + centered `ui.Text` (`✓` or `n`); label `ui.Text(c, label).FontSize(12)`; connector `ui.Box(c).Width(28).Height(1).Background(color)` | `ui/api_gen.go:822`, `1812`, `5258`; per-node states as §3.2 |
| Status card (step 2) / status line rows (step 3) | `ui.Row(c).Padding(18,20).Radius(12).Background(bg).Border(1, borderColor).Gap(12).AlignItems(ui.Center)`; check circle 24×24 `Box.Radius(12).Background(p.SuccessFill)` + `Text("✓")`; spinner: 16 px ring element (2 px stroke via border or `ui.Painter` draw) animated by the flow ticker and repainted each frame. | `c2_pa.go:107-121` (row/column card idioms); `internal/theme/theme.go`; `ui/api_gen.go:2839` (`AlignItems`), `5258` (`Padding`) |
| Progress bar (splash 220×4) | `ui.Progress(c, 0..1).Width(220).Height(4)` styled by theme; if the theme's bar height cannot be overridden to 4 px, draw `ui.Box(c).Width(220).Height(4).Radius(2).Background(p.Border)` containing `ui.Box(c).Width(220*v).Height(4).Radius(2).Background(p.Primary)` | `ui/api_gen.go:1672` (`Progress`; value 0..1); background/corner boxes `3072`/`5675` |
| Collapsible inventory (`What gets installed? ▾`) | `ui.Collapsible(c, "What gets installed? ▾", &c.open, func(){ … })` or `ui.CollapsibleBase` if custom arrow rotation/header layout is needed; persist `open` in UI state | `ui/api_gen.go:959` (`Collapsible`), `CollapsibleBase` right below |
| Text input (masked key mock only) | `var masked = "••••••••••••"; ui.TextInput(c, &masked).Disabled(true)` or a read-only styled `ui.Box` + `ui.Text` (preferred for a decorative mock; never binds/reads a key). No real form input exists in Valma. | `ui/api_gen.go:2363` (`TextInput`), `api_gen.go:2377` (`TextInputBase`); disabled via `api_gen.go:3690` |
| Rich text / spans (optional for bold words in steps) | `ui.RichText(c, ui.Span{Text: …}, …)` or concatenate `Text` children | `ui/api_gen.go:1799` (`RichText`), `ui/richtext.go:15` (`Span`); usage `internal/app/fa3_rendersvg_test.go` |
| Spinner / pulsing dot | Animation driven by the flow clock (injectable `Ticker`/`AfterFunc` + `App.Update`), using `.Opacity(o)` / `.Transition(ui.ElementTransition{…})`; keep timings in one constants file | `ui/api_gen.go:5226` (`Opacity`), `6602` (`Transition`), `2867` (`Animate`); `ui/transition.go:20` (`ElementTransition`) |
| Esc / Space / Enter page-level keys | `c.OnShortcut(0, ui.KeyEscape, …)`, `c.OnShortcut(0, ui.KeySpace, …)`, `c.OnShortcut(0, ui.KeyEnter, …)` (guard focus/disabled per §5) | `third_party/mygo/ui/actions.go:46-51` (`OnShortcut`); `internal/app/bd_dialogs.go:54` (`OverlayShortcut` Esc idiom) |
| Theme (`Light`/`Dark`, `UI()`) | `package theme`: `Light()`, `Dark()`, `For(dark)`, `(p *Palette) UI() *ui.Theme`; copy values verbatim then add `SuccessFill/SuccessText/SuccessTint/SuccessBorder/DestructiveTint` | `alma/desktop-native/internal/theme/theme.go:50-160` (Light/Dark/For/UI), `143` `UI()` |
| Render tests (pixel/string snapshots) | `ui.Render(view, 1120, 760, 1)` / `ui.RenderSVG(view, width, height, scale)` in tests | `internal/app/fa3_rendersvg_test.go` (RenderSVG assertions), `internal/app/gwmine_trail_test.go:31-36` (`ui.Render`) |
| Split/columns (step 4 two columns) | `ui.Row(c).Gap(24).AlignItems(ui.Start)` with left `.Grow(1)`, right `.Grow(1.2)`; or `ui.Grid`/`ColumnTracks` | `ui/api_gen.go:1812` (`Row`), `.Grow(f)` `api_gen.go:4405`, `.Basis`? use `Grow`; `fr_quicksetup.go` |
| Failure card | `ui.Column(c).Background(p.DestructiveTint).Border(1, p.Destructive).Radius(12).Padding(16, 18).Gap(8)` + `PrimaryButton("Try again")` + ghost `Copy report for my helper` | `c2_pa.go:107-121` (destructive text + button row idiom); `theme.go:59` (`Destructive`) |

**MyGo API quick references (verified in the pinned tree):**
- Constructors in `alma/desktop-native/third_party/mygo/ui/api_gen.go`:
  `Box:822`, `Button:856`, `ButtonBase:871`, `Checkbox:902`, `Collapsible:959`,
  `Column:1020`, `PrimaryButton:1657`, `Progress:1672`, `Row:1812`,
  `Scroll:1825`, `Spacer:2062`, `Text:2301`, `TextInput:2363`, `Render:1769`.
- Element modifiers in `api_gen.go`: `AlignItems:2839`, `AlignSelf:2852`,
  `Background:3072`, `Border:3136`, `Cursor:3608`, `Disabled:3690`, `Fill:4091`,
  `FontSize:4298`, `FontWeight:4309`, `Gap:4333`, `Grow:4405`, `Height:4454`,
  `Hovered:4516`, `Justify:4674`, `Label:4740`, `LineHeight:4829`, `Margin:4907`,
  `MaxWidth:4994`, `MinHeight:5071`, `Opacity:5226`, `Padding:5258`,
  `Radius:5675`, `Shadow:6102`, `Shrink:6128`, `Transition:6602`,
  `TextAlign:6343`, `TextColor:6404`, `Width:6710`, `WidthPercent:6721`,
  `DragWindow:3846`.
- Other: `Element.Key` / `Children` `ui/frame.go:143-152`; `OnClick`
  `ui/actions.go:35`; `OnShortcut` `ui/actions.go:46-51`;
  `CursorPointer/CursorText/CursorDefault` `ui/keys.go:120-126`;
  `KeyEnter/KeyEscape/KeyTab/KeySpace` `ui/keys.go:16-20`; `ui.Theme` and
  `ui.Color`/`ui.Hex`/`ui.RGBA` used by `internal/theme/theme.go`.

**Implementation notes shared by Go app + web preview**

- Put every literal string from this document in one place per implementation
  (Go constants in `app/internal/ui/strings.go`; preview strings module) so
  the Go app and preview cannot drift.
- Exact typography exception: the `✓` in `Alma found — version <pin> ✓` and in
  `✓ Model connected` is a text glyph, in addition to the drawn check circles
  where the spec calls for a circle.
- Pin interpolation: step 2's version comes from `pin.json`; the mock model
  field uses the pinned model (`zhipu/glm-5.3-flash`) from `pin.json`/constants.
- Persistence: completion flag in
  `~/Library/Application Support/Valma/state.json` (0600) in the Go app; the
  web preview keeps state in memory + optional `localStorage` for convenience
  (`?fast=1` may shorten simulated delays without changing the documented
  timings in the final/normal mode).
- Both implementations must render the exact light/dark palettes from §2.1;
  the preview toggles from `prefers-color-scheme`, the Go app from the system
  appearance via `theme.For(dark)`.
