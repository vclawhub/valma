package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/vclawhub/valma/app/internal/doctor"
	"github.com/vclawhub/valma/app/internal/flow"
	"github.com/vclawhub/valma/app/internal/persist"
	"github.com/vclawhub/valma/app/internal/realbackend"
)

const (
	screenSplash  = "splash"
	screenLanding = "landing"
	screenWizard  = "wizard"

	// Header clearance for the macOS traffic lights (64px reserved strip).
	headerLeft = 84.0
)

// Options configures how Valma starts, for development previews.
type Options struct {
	// StartScreen is "splash", "landing" or "wizard". Empty starts at the
	// splash unless SkipSplash is set.
	StartScreen string
	SkipSplash  bool
	Dark        bool
	// Backend drives the wizard steps. nil keeps the sim semantics: the
	// flow.State timers play the scripted delays and nothing real runs.
	// The -live flag injects a realbackend.Real.
	Backend flow.Backend
	// PersistDir enables completion persistence (§S1): New seeds Completed
	// from $dir/state.json, and reaching step 5 or a live Prove saves it
	// back. Empty (tests) keeps the app hermetic.
	PersistDir string
	// Version lands in state.json's version field (build-time -ldflags).
	Version string
}

// App holds all Valma window state.
type App struct {
	// State is Valma's flow state machine: screens, wizard step, completed
	// flag and the per-step timing state.
	flow.State

	win  *mygo.Window
	dark bool

	keyInput string // mock masked key in the helper window preview

	// backend drives the wizard steps (nil → sim semantics via flow.State
	// timers). Step outcomes land in stepDone/stepErrPtr; atomics because
	// the step goroutines write while View renders on other frames.
	backend    flow.Backend
	stepRun    atomic.Bool // a backend step is in flight
	stepDone   [flow.StepCount]atomic.Bool
	stepErrPtr atomic.Pointer[string] // non-nil → failure card

	// almaVersion is the real --version string captured by step 2's
	// CheckMac ("" under sim).
	almaVersion atomic.Pointer[string]

	// Landing setup-check (doctor) state. doctorReport lands once the
	// goroutine behind "Run setup check" finishes; atomics because View
	// renders on other frames while the goroutine writes.
	doctorReport  atomic.Pointer[doctor.Report]
	doctorRunning atomic.Bool

	// Completion persistence (§S1): where state.json lives, the version
	// recorded in it, and a single-flight flag for the async save.
	// persistDir "" disables persistence (hermetic tests).
	persistDir    string
	version       string
	persistSaving atomic.Bool

	frameScheduled atomic.Bool
}

// ---------------------------------------------------------------------------
// backend step plumbing

// errorText returns the wizard failure-card text ("" when none).
func (a *App) errorText() string {
	if p := a.stepErrPtr.Load(); p != nil {
		return *p
	}
	return ""
}

// setStepErr shows the failure card; empty clears it.
func (a *App) setStepErr(s string) {
	if s == "" {
		a.stepErrPtr.Store(nil)
		return
	}
	a.stepErrPtr.Store(&s)
}

// setAlmaVersion records step 2's real version string for the result line.
func (a *App) setAlmaVersion(v string) {
	if v == "" {
		a.almaVersion.Store(nil)
		return
	}
	a.almaVersion.Store(&v)
}

func (a *App) almaVersionText() string {
	if p := a.almaVersion.Load(); p != nil {
		return *p
	}
	return ""
}

// real reports whether a live backend drives the steps (vs sim timers).
func (a *App) real() bool { return a.backend != nil }

// stepFinished reports the live backend's done condition for a step.
func (a *App) stepFinished(n flow.Step) bool {
	if !a.real() {
		return a.CanAdvance(time.Now())
	}
	return a.stepDone[n].Load()
}

// kickStep runs an auto-start backend step (2: CheckMac, 3: SetupHelper,
// 5: Prove) off the UI thread. Step 4 is button-driven (openHelperWindow).
func (a *App) kickStep(n flow.Step) {
	var f func(context.Context) error
	switch n {
	case flow.StepYourMac:
		f = a.backend.CheckMac
	case flow.StepHelper:
		f = a.backend.SetupHelper
	case flow.StepReady:
		f = a.backend.Prove
	default:
		return
	}
	if !a.stepRun.CompareAndSwap(false, true) {
		return
	}
	a.scheduleFrame()
	go func() {
		err := f(context.Background())
		if err == nil {
			a.stepDone[n].Store(true)
			if n == flow.StepReady {
				a.backend.OpenAlma()
				a.persistCompleted() // live Prove success is proof too (§S1)
			}
			if n == flow.StepYourMac {
				if rb, ok := a.backend.(*realbackend.Real); ok {
					a.setAlmaVersion(rb.AlmaVersion)
				}
			}
		} else {
			a.setStepErr(err.Error())
		}
		a.stepRun.Store(false)
		a.scheduleFrame()
	}()
}

// openHelperWindow is step 4's button flow: open Magpie's UI, then wait
// for the model — the one human step — off the UI thread.
func (a *App) openHelperWindow() {
	if !a.stepRun.CompareAndSwap(false, true) {
		return
	}
	a.Step4Opened = true
	a.Step4OpenedAt = time.Now()
	a.scheduleFrame()
	go func() {
		err := a.backend.OpenHelperWindow(context.Background())
		if err == nil {
			err = a.backend.WaitForModel(context.Background())
		}
		if err == nil {
			a.stepDone[flow.StepYourKey].Store(true)
		} else {
			a.setStepErr(err.Error())
		}
		a.stepRun.Store(false)
		a.scheduleFrame()
	}()
}

// retryStep re-runs the current step after "Try again".
func (a *App) retryStep() {
	switch a.Step {
	case flow.StepYourMac, flow.StepHelper, flow.StepReady:
		a.kickStep(a.Step)
	case flow.StepYourKey:
		a.openHelperWindow()
	}
}

// continueStep is the wizard's advance affordance (footer button and
// Space/Enter). Under sim it is the old flow.State advance; with a live
// backend it advances only when the step's work finished, and step 5 runs
// the real Prove → OpenAlma.
func (a *App) continueStep(c *ui.Context) {
	if a.real() {
		if a.stepRun.Load() {
			return
		}
		switch a.Step {
		case flow.StepWelcome:
			a.enterStep(1)
		case flow.StepYourMac, flow.StepHelper, flow.StepYourKey:
			if a.stepFinished(a.Step) {
				a.enterStep(int(a.Step) + 1)
			}
		case flow.StepReady:
			a.kickStep(flow.StepReady)
		}
		return
	}
	if a.CanAdvance(time.Now()) {
		last := a.Advance(time.Now()) == flow.ActionOpenAlma
		a.persistCompleted() // no-op until step 5 was reached
		if last {
			a.openAlma(c)
		}
	}
}

// launchAlma is the "Open Alma" affordance: the live backend opens Alma
// (`open -a Alma`); sim keeps the old URL open.
func (a *App) launchAlma(c *ui.Context) {
	if rb, ok := a.backend.(*realbackend.Real); ok {
		go rb.OpenAlma()
		return
	}
	a.openAlma(c)
}

// runDoctor executes the setup gates off the UI thread and stores the
// report for the landing strip. Bounded per gate (5s exec / 3s HTTP),
// so the button never leaves the UI hanging on a dead helper.
func (a *App) runDoctor() {
	if !a.doctorRunning.CompareAndSwap(false, true) {
		return
	}
	a.scheduleFrame()
	go func() {
		rep := doctor.Run(context.Background(), doctor.Options{})
		a.doctorReport.Store(&rep)
		a.doctorRunning.Store(false)
		a.scheduleFrame()
	}()
}

// helperReportText composes the "Copy report for my helper" payload: the
// step failure line plus the doctor's plain-text section. Outcome data
// only — no keys, no tokens.
func (a *App) helperReportText() string {
	var b strings.Builder
	if errText := a.errorText(); errText != "" {
		fmt.Fprintf(&b, "Setup failed at step %d (%s): %s\n",
			int(a.Step)+1, stepInfos[a.Step].label, errText)
	}
	if rep := a.doctorReport.Load(); rep != nil {
		b.WriteString(rep.PlainText())
	}
	return strings.TrimRight(b.String(), "\n")
}

// New builds the app state for the requested start screen.
func New(opts Options) *App {
	a := &App{
		State:      flow.NewSplash(time.Now()),
		dark:       opts.Dark,
		keyInput:   "valma-demo-key",
		backend:    opts.Backend,
		persistDir: opts.PersistDir,
		version:    opts.Version,
	}
	switch opts.StartScreen {
	case screenLanding:
		a.Screen = flow.Landing
	case screenWizard:
		a.Screen = flow.Wizard
		a.enterStep(0)
	case screenSplash:
		// stay on the splash
	default:
		if opts.SkipSplash {
			a.Screen = flow.Landing
		}
	}
	if a.persistDir != "" {
		// §S1 persistence: seed a previously completed setup so the
		// landing shows its completed state again. Never overwrites a
		// completion this session already reached; a live backend's
		// completed flag follows so its Prove-era state stays consistent.
		st := persist.Load(a.persistDir, func(msg string) { log.Printf("persist: %s", msg) })
		if st.Completed && !a.State.Completed {
			a.State.Completed = true
			if b, ok := a.backend.(interface{ MarkCompleted() }); ok {
				b.MarkCompleted()
			}
		}
	}
	return a
}

// SetWindow attaches the native window so animations can request frames.
func (a *App) SetWindow(w *mygo.Window) {
	a.win = w
	if w != nil {
		w.Invalidate()
	}
}

func (a *App) scheduleFrame() {
	if a.win == nil {
		return
	}
	if a.frameScheduled.CompareAndSwap(false, true) {
		time.AfterFunc(16*time.Millisecond, func() {
			a.frameScheduled.Store(false)
			if a.win != nil {
				a.win.Invalidate()
			}
		})
	}
}

// enterStep moves to wizard step n (App adapter over flow.State with the
// real clock). With a live backend, steps 2 and 3 kick their work on
// entry; step 5's Prove runs on the footer button.
func (a *App) enterStep(n int) {
	a.State.EnterStep(flow.Step(n), time.Now())
	if a.State.Completed {
		a.persistCompleted()
	}
	if a.real() {
		switch flow.Step(n) {
		case flow.StepYourMac, flow.StepHelper:
			a.kickStep(flow.Step(n))
		}
	}
}

// startWizard replays the wizard from step 1 with fresh transient state,
// keeping completed.
func (a *App) startWizard() {
	a.State.StartWizard(time.Now())
}

// replayWizardMenu is the menu bar's "Re-run wizard": the same replay the
// landing uses, plus a frame so the switch shows without further input.
func (a *App) replayWizardMenu() {
	a.startWizard()
	a.scheduleFrame()
}

// openAlmaFromMenu is the menu bar's "Open Alma": the live lane launches
// Alma; otherwise a best-effort `open -a Alma` (the menu click has no
// ui.Context to open the sim's file URL with).
func (a *App) openAlmaFromMenu() {
	if rb, ok := a.backend.(*realbackend.Real); ok {
		go rb.OpenAlma()
		return
	}
	go func() { _ = exec.Command("open", "-a", "Alma").Run() }()
}

// persistCompleted records setup completion in state.json off the UI
// thread (§S1: 0600, no secrets). No-op until Completed is set and
// persistence is configured; the CAS coalesces a burst of events (the
// step flip and the live Prove land together) into one write — the
// skipped event carried the same content but an older LastProven.
func (a *App) persistCompleted() {
	if a.persistDir == "" || !a.Completed ||
		!a.persistSaving.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.persistSaving.Store(false)
		st := persist.State{
			Completed:  true,
			LastProven: time.Now().UTC(),
			Version:    a.version,
		}
		if err := persist.Save(a.persistDir, st); err != nil {
			log.Printf("persist: save state: %v", err)
		}
	}()
}

func (a *App) openAlma(c *ui.Context) {
	c.OpenURL("file:///Applications/Alma.app")
}

// View builds one frame of the Valma window.
func (a *App) View(c *ui.Context) {
	now := time.Now()
	switch a.Screen {
	case flow.Splash:
		if a.SplashAutoAdvance(now) ||
			c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) || c.Shortcut(0, ui.KeyEscape) {
			a.SplashSkip()
		}
	case flow.Wizard:
		if c.Shortcut(0, ui.KeyEscape) {
			a.ExitToLanding()
		} else if c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) {
			a.continueStep(c)
		}
	case flow.Landing:
		if c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) {
			if a.Completed {
				a.launchAlma(c)
			} else {
				a.startWizard()
			}
		}
	}

	p := palette(a.dark)
	ui.Themed(c, uiTheme(a.dark)).Fill().Children(func() {
		switch a.Screen {
		case flow.Splash:
			a.viewSplash(c, p)
		case flow.Wizard:
			a.viewWizard(c, p)
		default:
			a.viewLanding(c, p)
		}
	})
}

// ---------------------------------------------------------------------------
// shared controls

func primaryButton(c *ui.Context, p *Palette, label string, disabled bool) ui.Element {
	fg := p.PrimaryForeground
	b := ui.ButtonBase(c).Height(48).Padding(0, 24).Radius(12).
		Background(p.Primary).Justify(ui.Center).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label(label).Disabled(disabled)
	if disabled {
		b.Background(p.Muted).Cursor(ui.CursorDefault)
		fg = p.MutedForeground
	} else if b.Hovered() {
		b.Background(p.Primary.Mix(p.Foreground, 0.08))
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(15).FontWeight(700).LineHeight(1.2).
			TextColor(fg).SingleLine()
	})
}

func ghostButton(c *ui.Context, p *Palette, label string, height, padX, fontSize float32, disabled bool) ui.Element {
	fg := p.Foreground
	b := ui.ButtonBase(c).Height(height).Padding(0, padX).Radius(10).
		Background(ui.Transparent).Justify(ui.Center).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label(label).Disabled(disabled)
	if disabled {
		fg = p.MutedForeground
		b.Cursor(ui.CursorDefault)
	} else if b.Hovered() {
		b.Background(p.Muted)
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(fontSize).FontWeight(600).LineHeight(1.2).
			TextColor(fg).SingleLine()
	})
}

func outlineButton(c *ui.Context, p *Palette, label string) ui.Element {
	b := ui.ButtonBase(c).Height(40).Padding(0, 16).Radius(10).
		Background(p.Card).Border(1, p.Border).Justify(ui.Center).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label(label)
	if b.Hovered() {
		b.Background(p.Muted)
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600).LineHeight(1.2).
			TextColor(p.Foreground).SingleLine()
	})
}

func checkCircle(c *ui.Context, p *Palette, size float32) ui.Element {
	return ui.Box(c).Width(size).Height(size).Radius(size / 2).
		Background(p.Success).Justify(ui.Center).AlignItems(ui.Center).Shrink(0).
		Children(func() {
			ui.Text(c, "✓").FontSize(size * 0.55).FontWeight(800).
				LineHeight(1).TextColor(p.SuccessForeground)
		})
}

func h2(c *ui.Context, p *Palette, s string, size float32) ui.Element {
	return ui.Text(c, s).FontSize(size).FontWeight(700).
		LineHeight(size * 1.22 / size).TextColor(p.Foreground).FillWidth()
}

// ---------------------------------------------------------------------------
// S0 — splash

func (a *App) viewSplash(c *ui.Context, p *Palette) {
	elapsed := time.Since(a.SplashStart)
	if elapsed < 2000*time.Millisecond {
		a.scheduleFrame()
	}

	fade := float32(elapsed) / float32(280*time.Millisecond)
	if fade > 1 {
		fade = 1
	}
	if fade < 0 {
		fade = 0
	}
	progress := float32(elapsed) / float32(1600*time.Millisecond)
	if progress > 1 {
		progress = 1
	}
	if progress < 0 {
		progress = 0
	}
	opacity := 0.35 + 0.65*fade

	plateFrom, plateTo := ui.Hex("#45474e"), ui.Hex("#2c2e34")
	letterColor := p.PrimaryForeground
	if p.Dark {
		plateFrom, plateTo = ui.Hex("#c6c8ce"), ui.Hex("#b3b6bd")
		letterColor = ui.Hex("#17181b")
	}

	ui.Column(c).Fill().Background(p.Background).
		OnClick(func() {
			a.SplashSkip()
			c.Invalidate()
		}).Children(func() {
		ui.Column(c).FillWidth().Grow(1).Justify(ui.Center).AlignItems(ui.Center).
			Gap(14).Opacity(opacity).Children(func() {
			ui.Box(c).Width(96).Height(96).Radius(24).
				Gradient(plateFrom, plateTo, 135).
				Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "V").FontSize(48).FontWeight(800).LineHeight(1).
					TextColor(letterColor)
			})
			ui.Text(c, "Valma").FontSize(44).FontWeight(800).LineHeight(1.1).
				TextColor(p.Foreground)
			ui.Text(c, "Your AI, on any model.").FontSize(15).LineHeight(1.4).
				TextColor(p.MutedForeground)
		})
		ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(12).
			Padding(0, 0, 44, 0).Shrink(0).Children(func() {
			ui.Box(c).Width(220).Height(4).Radius(2).Background(p.Border).
				Clip().Children(func() {
				if progress > 0 {
					ui.Box(c).Width(220 * progress).Height(4).Radius(2).
						Background(p.Primary)
				}
			})
			ui.Text(c, "Getting things ready…").FontSize(12).LineHeight(1.3).
				TextColor(p.MutedForeground)
		})
	})
}

// ---------------------------------------------------------------------------
// S1 — landing

func (a *App) viewLanding(c *ui.Context, p *Palette) {
	ui.Column(c).Fill().Background(p.Background).Children(func() {
		a.landingTopBar(c, p)
		if rep := a.doctorReport.Load(); rep != nil {
			a.doctorStrip(c, p, rep)
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(40, 24).
				Children(func() {
					ui.Column(c).MaxWidth(880).FillWidth().AlignItems(ui.Center).
						Gap(26).Children(func() {
						a.landingHero(c, p)
						a.landingCards(c, p)
					})
				})
		})
		a.landingFooter(c, p)
	})
}

func (a *App) landingTopBar(c *ui.Context, p *Palette) ui.Element {
	return ui.Row(c).Height(64).Shrink(0).FillWidth().
		Padding(0, 24, 0, headerLeft).AlignItems(ui.Center).
		Justify(ui.SpaceBetween).DragWindow().Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(28).Height(28).Radius(8).Background(p.Primary).
				Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "V").FontSize(15).FontWeight(800).LineHeight(1).
					TextColor(p.PrimaryForeground)
			})
			ui.Text(c, "Valma").FontSize(17).FontWeight(800).LineHeight(1.2).
				TextColor(p.Foreground)
		})
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			// Status pill.
			var pill ui.Element
			if a.Completed {
				pill = ui.Box(c).Padding(5, 12).Radius(999).
					Background(p.Success.Alpha(0.14)).Children(func() {
					ui.Text(c, "● Setup complete").FontSize(12).FontWeight(600).
						LineHeight(1.2).TextColor(p.Success)
				})
			} else {
				pill = ui.Box(c).Padding(5, 12).Radius(999).
					Background(p.Muted).Children(func() {
					ui.Text(c, "Ready to set up").FontSize(12).FontWeight(500).
						LineHeight(1.2).TextColor(p.MutedForeground)
				})
			}
			_ = pill
			if !a.Completed {
				label := "Run setup check"
				running := a.doctorRunning.Load()
				if running {
					label = "Checking setup…"
				}
				if ghostButton(c, p, label, 30, 10, 12, running).Clicked() {
					a.runDoctor()
				}
			}
			if ghostButton(c, p, "Replay wizard", 30, 10, 12, false).Clicked() {
				a.startWizard()
			}
		})
	})
}

// doctorStrip renders the landing setup-check result under the status
// pill: one compact line per gate, ✓ in Success, ✗ in Destructive with
// the fix hint as a secondary line. It shares the failure-card surface
// (Card background, Destructive border when anything failed).
func (a *App) doctorStrip(c *ui.Context, p *Palette, rep *doctor.Report) {
	anyFail := !rep.AllOK()
	border := p.Border
	if anyFail {
		border = p.Destructive
	}
	heading := "Setup check"
	if a.doctorRunning.Load() {
		heading = "Running setup check…"
	}
	ui.Column(c).FillWidth().Shrink(0).Padding(12, 24).Children(func() {
		ui.Column(c).FillWidth().Padding(14, 18).Gap(10).
			Background(p.Card).Border(1, border).Radius(12).
			Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).
					Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, heading).FontSize(13).FontWeight(700).
						LineHeight(1.3).TextColor(p.Foreground)
					if anyFail {
						if ghostButton(c, p, "Copy report for my helper", 28, 10, 12, false).Clicked() {
							c.WriteClipboard(a.helperReportText())
						}
					}
				})
				for _, g := range rep.Gates {
					color, mark := p.Success, "✓"
					if !g.OK {
						color, mark = p.Destructive, "✗"
					}
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, mark).FontSize(12).FontWeight(700).
								LineHeight(1.2).TextColor(color)
							ui.Text(c, g.Title).FontSize(12.5).LineHeight(18.0 / 12.5).
								TextColor(p.Foreground)
						})
						if !g.OK && g.FixHint != "" {
							ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
								ui.Box(c).Width(12).Height(1).Shrink(0)
								ui.Text(c, g.FixHint).FontSize(12).LineHeight(17.0 / 12.0).
									TextColor(p.MutedForeground)
							})
						}
					})
				}
			})
	})
}

func (a *App) landingHero(c *ui.Context, p *Palette) {
	ui.Column(c).AlignItems(ui.Center).Gap(16).Children(func() {
		ui.Box(c).Padding(6, 13).Radius(999).Background(p.Card).
			Border(1, p.Border).Children(func() {
			ui.Text(c, "DESKTOP SETUP · FOR MAC").FontSize(11).
				FontWeight(600).LetterSpacing(0.88).LineHeight(1.2).
				TextColor(p.MutedForeground)
		})
		ui.Text(c, "Your own chat app — private, on this Mac, talking to any AI model you choose.").
			FontSize(34).FontWeight(700).LineHeight(42.0 / 34.0).
			TextAlign(ui.Center).MaxWidth(720).FillWidth().
			TextColor(p.Foreground)
		ui.Text(c, "Valma sets up two small things for you: your chat window (Alma) and a tiny helper that connects it to your AI provider. You paste one key once — that's all.").
			FontSize(15).LineHeight(23.0 / 15.0).TextAlign(ui.Center).
			MaxWidth(640).FillWidth().TextColor(p.MutedForeground)

		ui.Row(c).Gap(12).AlignItems(ui.Center).Justify(ui.Center).
			Margin(4, 0, 0, 0).Children(func() {
			if a.Completed {
				if primaryButton(c, p, "Open Alma →", false).Clicked() {
					a.launchAlma(c)
				}
				if ghostButton(c, p, "Set up again", 48, 18, 15, false).Clicked() {
					a.startWizard()
				}
			} else {
				if primaryButton(c, p, "Start setup →", false).Clicked() {
					a.startWizard()
				}
				if ghostButton(c, p, "What gets installed? ▾", 48, 18, 15, false).Clicked() {
					a.Inventory = !a.Inventory
				}
			}
		})

		if a.Inventory && !a.Completed {
			ui.Column(c).MaxWidth(640).FillWidth().Background(p.Card).
				Border(1, p.Border).Radius(14).Padding(18, 20).Gap(8).
				Children(func() {
					for _, line := range []string{
						"Alma — chat window · from alma.now",
						"Magpie helper — local model gateway · runs on 127.0.0.1:3425",
						"Valma — this window · holds no keys",
					} {
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "•").FontSize(13).TextColor(p.MutedForeground)
							ui.Text(c, line).FontSize(13).LineHeight(20.0 / 13.0).
								TextColor(p.MutedForeground)
						})
					}
				})
		}
	})
}

func (a *App) landingCards(c *ui.Context, p *Palette) {
	cards := []struct{ num, title, body string }{
		{"1", "Your chat window", "Alma opens in one click. It's the app you'll talk to every day — no terminal involved."},
		{"2", "A tiny helper", "Runs quietly and connects Alma to the AI you choose. It starts by itself when you turn on your Mac."},
		{"3", "Your key, once", "Paste it into the helper's window a single time. Your key never enters a chat, a prompt, or a log."},
	}
	ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Stretch).Children(func() {
		for _, card := range cards {
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(150).Padding(20).Gap(8).
				Background(p.Card).Border(1, p.Border).Radius(14).
				Children(func() {
					ui.Box(c).Width(28).Height(28).Radius(14).Background(p.Muted).
						Justify(ui.Center).AlignItems(ui.Center).Children(func() {
						ui.Text(c, card.num).FontSize(13).FontWeight(700).
							LineHeight(1).TextColor(p.Foreground)
					})
					ui.Text(c, card.title).FontSize(15).FontWeight(700).
						LineHeight(1.3).TextColor(p.Foreground)
					ui.Text(c, card.body).FontSize(13).LineHeight(20.0 / 13.0).
						TextColor(p.MutedForeground)
				})
		}
	})
}

func (a *App) landingFooter(c *ui.Context, p *Palette) ui.Element {
	return ui.Row(c).Height(44).Shrink(0).FillWidth().Padding(0, 24).
		BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, "You can replay this setup any time.").FontSize(12).
			LineHeight(1.3).TextColor(p.MutedForeground)
		ui.Text(c, "Everything stays on this Mac · no account needed").FontSize(12).
			LineHeight(1.3).TextColor(p.MutedForeground)
	})
}

// viewFailure renders the step-error card: a Destructive-bordered card with
// the reason line and the recovery actions. "Try again" clears the error so
// the step can retry; "Copy report for my helper" exposes the copy affordance
// (the native window owns the clipboard).
func (a *App) viewFailure(c *ui.Context, p *Palette) {
	ui.Column(c).FillWidth().Gap(12).Padding(16, 18).
		Background(p.Card).Border(1, p.Destructive).Radius(12).
		Children(func() {
			ui.Text(c, "Something went wrong").FontSize(15).FontWeight(700).
				LineHeight(1.3).TextColor(p.Destructive).FillWidth()
			ui.Text(c, a.errorText()).FontSize(13).LineHeight(1.4).
				TextColor(p.Foreground).FillWidth()
			ui.Row(c).Gap(10).AlignItems(ui.Center).Margin(4, 0, 0, 0).
				Children(func() {
					if outlineButton(c, p, "Try again").Clicked() {
						a.setStepErr("")
						if a.real() {
							a.retryStep()
						}
					}
					if ghostButton(c, p, "Copy report for my helper", 40, 16, 13, false).Clicked() {
						c.WriteClipboard(a.helperReportText())
					}
				})
		})
}

// ---------------------------------------------------------------------------
// S2 — wizard

func (a *App) viewWizard(c *ui.Context, p *Palette) {
	ui.Column(c).Fill().Background(p.Background).Children(func() {
		a.wizardHeader(c, p)
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(24).
				Children(func() {
					a.wizardCard(c, p)
				})
		})
	})
}

func (a *App) wizardHeader(c *ui.Context, p *Palette) ui.Element {
	return ui.Row(c).Height(64).Shrink(0).FillWidth().
		Padding(0, 24, 0, headerLeft).AlignItems(ui.Center).
		Justify(ui.SpaceBetween).DragWindow().Children(func() {
		ui.Box(c).Width(120).Children(func() {
			if ghostButton(c, p, "← Home", 30, 10, 12.5, false).Clicked() {
				a.ExitToLanding()
			}
		})
		ui.Row(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			a.stepper(c, p)
		})
		ui.Box(c).Width(120).AlignItems(ui.End).Justify(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d of %d", int(a.Step)+1, flow.StepCount)).
				FontSize(12).LineHeight(1.2).TextColor(p.MutedForeground)
		})
	})
}

type stepInfo struct {
	label string
}

var stepInfos = [flow.StepCount]stepInfo{
	{"Welcome"},
	{"Your Mac"},
	{"Helper"},
	{"Your key"},
	{"Ready"},
}

func (a *App) stepper(c *ui.Context, p *Palette) {
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		for i, info := range stepInfos {
			if i > 0 {
				conn := ui.Box(c).Width(28).Height(1).Background(p.Border)
				if i <= int(a.Step) {
					conn.Background(p.Success)
				}
			}
			done := i < int(a.Step)
			active := i == int(a.Step)
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				circle := ui.Box(c).Width(24).Height(24).Radius(12).
					Justify(ui.Center).AlignItems(ui.Center).Shrink(0)
				var fg ui.Color
				switch {
				case done:
					circle.Background(p.Success)
					fg = p.SuccessForeground
				case active:
					circle.Background(p.Primary)
					fg = p.PrimaryForeground
				default:
					circle.Background(p.Card).Border(1, p.Border)
					fg = p.MutedForeground
				}
				circle.Children(func() {
					label := fmt.Sprint(i + 1)
					if done {
						label = "✓"
					}
					ui.Text(c, label).FontSize(11.5).FontWeight(700).
						LineHeight(1).TextColor(fg)
				})
				labelColor := p.MutedForeground
				if active || done {
					labelColor = p.Foreground
				}
				ui.Text(c, info.label).FontSize(12).FontWeight(600).
					LineHeight(1.2).TextColor(labelColor).SingleLine()
			})
		}
	})
}

func (a *App) wizardCard(c *ui.Context, p *Palette) {
	ui.Column(c).MaxWidth(760).FillWidth().MinHeight(380).
		Padding(32, 36).Gap(18).Background(p.Card).Border(1, p.Border).
		Radius(16).Children(func() {
		ui.Column(c).FillWidth().Grow(1).Gap(16).Children(func() {
			if errText := a.errorText(); errText != "" {
				a.viewFailure(c, p)
				return
			}
			switch int(a.Step) {
			case 0:
				a.stepWelcome(c, p)
			case 1:
				a.stepYourMac(c, p)
			case 2:
				a.stepHelper(c, p)
			case 3:
				a.stepYourKey(c, p)
			case 4:
				a.stepReady(c, p)
			}
		})

		// Footer row: Back on the left, step-specific primary on the right.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Children(func() {
				back := ghostButton(c, p, "Back", 40, 16, 14, a.Step == 0)
				if back.Clicked() && a.Step > 0 {
					a.enterStep(int(a.Step) - 1)
				}
				label, disabled := "Continue", false
				switch int(a.Step) {
				case 0:
					label = "Get started"
				case 4:
					label = "Open Alma and start chatting"
					if a.real() {
						disabled = a.stepRun.Load() && !a.stepDone[flow.StepReady].Load()
						if a.stepRun.Load() && !a.stepDone[flow.StepReady].Load() {
							label = "Running the final check…"
						}
					}
				}
				if a.real() && a.Step >= flow.StepYourMac && a.Step <= flow.StepYourKey {
					disabled = a.stepRun.Load() || !a.stepFinished(a.Step)
				}
				if primaryButton(c, p, label, disabled).Clicked() {
					a.continueStep(c)
				}
			})
	})
}

// Step 1 — Welcome

func (a *App) stepWelcome(c *ui.Context, p *Palette) {
	ui.Text(c, "Welcome to Valma").FontSize(26).FontWeight(700).
		LineHeight(1.22).TextColor(p.Foreground).FillWidth()
	ui.Text(c, "We'll set up your chat app and helper in about 2 minutes. You only need to do one thing: paste your AI key.").
		FontSize(15).LineHeight(23.0 / 15.0).TextColor(p.MutedForeground).
		MaxWidth(620).FillWidth()
	ui.Column(c).Gap(10).Margin(4, 0, 0, 0).Children(func() {
		for _, title := range []string{"Your chat window", "A tiny helper", "Your key, once"} {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "•").FontSize(14).TextColor(p.MutedForeground)
				ui.Text(c, title).FontSize(14).FontWeight(600).
					LineHeight(1.3).TextColor(p.Foreground)
			})
		}
	})
}

// Step 2 — Your Mac

func (a *App) stepYourMac(c *ui.Context, p *Palette) {
	now := time.Now()
	checking := !a.Step2Check(now)
	if a.real() {
		checking = !a.stepFinished(flow.StepYourMac)
	}
	if checking {
		a.scheduleFrame()
	}
	ui.Text(c, "Checking your Mac").FontSize(26).FontWeight(700).
		LineHeight(1.22).TextColor(p.Foreground).FillWidth()

	ui.Row(c).FillWidth().Padding(16, 18).Radius(12).
		Background(p.Muted).Border(1, p.Border).Gap(12).
		AlignItems(ui.Center).Children(func() {
		if checking {
			ui.Box(c).Width(22).Height(22).Radius(11).
				Background(p.Card).Border(1, p.Border).Shrink(0)
			ui.Text(c, "Checking…").FontSize(14).FontWeight(600).
				LineHeight(1.3).TextColor(p.MutedForeground)
		} else {
			checkCircle(c, p, 22)
			version := "0.4.3142"
			if a.real() {
				version = a.almaVersionText()
			}
			ui.Text(c, fmt.Sprintf("Alma found — version %s ✓", version)).FontSize(14).
				FontWeight(600).LineHeight(1.3).TextColor(p.Foreground)
		}
	})
	ui.Text(c, "We checked /Applications and your running apps.").
		FontSize(13).LineHeight(19.0 / 13.0).TextColor(p.MutedForeground)
}

// Step 3 — Helper

func (a *App) stepHelper(c *ui.Context, p *Palette) {
	now := time.Now()
	done := a.Step3Phase(now)
	if a.real() && a.stepFinished(flow.StepHelper) {
		done = 3
	}
	if done < 3 {
		a.scheduleFrame()
	}
	ui.Text(c, "Setting up your tiny helper").FontSize(26).FontWeight(700).
		LineHeight(1.22).TextColor(p.Foreground).FillWidth()

	lines := []string{
		"Downloading helper (63 MB)",
		"Starting it so it runs when your Mac turns on",
		"Checking the connection",
	}
	ui.Column(c).Gap(12).Children(func() {
		for i, line := range lines {
			isDone := i < done
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if isDone {
					checkCircle(c, p, 20)
				} else {
					ui.Box(c).Width(20).Height(20).Radius(10).
						Background(p.Card).Border(1, p.Border).Shrink(0)
				}
				fg := p.MutedForeground
				weight := 500
				if isDone {
					fg = p.Foreground
					weight = 600
				}
				ui.Text(c, line).FontSize(14).FontWeight(weight).
					LineHeight(1.35).TextColor(fg)
			})
		}
	})
	ui.Text(c, "It lives in your menu bar. You can quit this window and the helper keeps working.").
		FontSize(13).LineHeight(19.0 / 13.0).TextColor(p.MutedForeground).
		MaxWidth(560).FillWidth()
}

// Step 4 — Your key

func (a *App) stepYourKey(c *ui.Context, p *Palette) {
	now := time.Now()
	connected := a.Step4Connected(now)
	if a.real() {
		connected = a.stepFinished(flow.StepYourKey)
	}
	if !connected {
		a.scheduleFrame()
	}
	ui.Text(c, "Your key — one time only").FontSize(26).FontWeight(700).
		LineHeight(1.22).TextColor(p.Foreground).FillWidth()

	ui.Row(c).FillWidth().Gap(24).AlignItems(ui.Start).Children(func() {
		// Left: numbered moves.
		ui.Column(c).Grow(1).MinWidth(0).Gap(14).Children(func() {
			numberedStep(c, p, "1.", "Click \"Open the helper window\".")
			numberedStep(c, p, "2.", "In the window: Providers → ＋ Add provider → pick your vendor → paste your key → Save.")
		})
		// Right: mock Magpie helper window.
		a.helperWindowMock(c, p)
	})

	ui.Row(c).AlignItems(ui.Center).Gap(12).Margin(4, 0, 0, 0).Children(func() {
		if connected {
			ui.Text(c, "✓ Model connected").FontSize(13.5).FontWeight(600).
				LineHeight(1.3).TextColor(p.Success)
		} else {
			pulse := 0.45 + 0.55*(0.5+0.5*float32(math.Sin(float64(now.Second())*2*math.Pi/1.4)))
			if a.real() && a.stepRun.Load() {
				pulse = 0.45 + 0.55*(0.5+0.5*float32(math.Sin(float64(time.Since(a.Step4OpenedAt))*4*math.Pi/1.4)))
			}
			ui.Box(c).Width(8).Height(8).Radius(4).Background(p.Primary).
				Opacity(pulse).Shrink(0)
			ui.Text(c, "Waiting for your model…").FontSize(13.5).
				FontWeight(500).LineHeight(1.3).TextColor(p.MutedForeground)
		}
		if outlineButton(c, p, "Open the helper window").Clicked() {
			if a.real() {
				a.openHelperWindow()
			} else if !a.Step4Opened {
				a.Step4Opened = true
				a.Step4OpenedAt = time.Now()
			}
		}
	})
}

func numberedStep(c *ui.Context, p *Palette, num, text string) {
	ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Text(c, num).FontSize(13).FontWeight(700).LineHeight(21.0 / 13.0).
			TextColor(p.MutedForeground).Width(18).Shrink(0)
		ui.Text(c, text).FontSize(14).LineHeight(21.0 / 14.0).
			TextColor(p.Foreground).Grow(1).MinWidth(0)
	})
}

func (a *App) helperWindowMock(c *ui.Context, p *Palette) ui.Element {
	shadow := ui.RGBA(20, 22, 30, 0.12)
	if p.Dark {
		shadow = ui.RGBA(0, 0, 0, 0.45)
	}
	return ui.Column(c).Width(300).Shrink(0).Background(p.Card).
		Border(1, p.Border).Radius(12).Clip().
		Shadow(0, 4, 14, 0, shadow).Children(func() {
		// Title bar.
		ui.Row(c).Height(32).FillWidth().Padding(0, 12).Background(p.Muted).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Magpie").FontSize(12).FontWeight(700).
				LineHeight(1.2).TextColor(p.Foreground)
		})
		// Tabs.
		ui.Row(c).FillWidth().Padding(6, 8).Gap(4).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			AlignItems(ui.Center).Children(func() {
			for i, tab := range []string{"Providers", "Models", "Settings"} {
				if i == 0 {
					ui.Box(c).Padding(4, 8).Radius(6).Background(p.Muted).
						Children(func() {
							ui.Text(c, tab).FontSize(11).FontWeight(600).
								LineHeight(1.2).TextColor(p.Foreground)
						})
				} else {
					ui.Box(c).Padding(4, 8).Children(func() {
						ui.Text(c, tab).FontSize(11).FontWeight(500).
							LineHeight(1.2).TextColor(p.MutedForeground)
					})
				}
			}
		})
		// Panel: model field + masked key.
		ui.Column(c).FillWidth().Padding(12).Gap(8).Children(func() {
			ui.Box(c).FillWidth().Padding(7, 9).Radius(8).
				Background(p.Background).Border(1, p.Border).Children(func() {
				ui.Text(c, "zhipu/glm-5.3-flash").FontSize(11.5).
					LineHeight(1.3).TextColor(p.Foreground)
			})
			ui.TextInput(c, &a.keyInput).Password().ReadOnly(true).
				FontSize(11.5).Padding(7, 9).Radius(8).FillWidth().
				Label("API key")
		})
	})
}

// Step 5 — Ready

func (a *App) stepReady(c *ui.Context, p *Palette) {
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(14).Padding(8, 0, 0, 0).
		Children(func() {
			ui.Box(c).Width(72).Height(72).Radius(36).Background(p.Success).
				Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "✓").FontSize(36).FontWeight(800).LineHeight(1).
					TextColor(p.SuccessForeground)
			})
			ui.Text(c, "You're ready.").FontSize(30).FontWeight(700).
				LineHeight(1.25).TextAlign(ui.Center).TextColor(p.Foreground)
			ui.Text(c, "One test message was answered — Alma, the helper, and your model all talk to each other.").
				FontSize(15).LineHeight(23.0 / 15.0).TextAlign(ui.Center).
				MaxWidth(540).FillWidth().TextColor(p.MutedForeground)

			ui.Row(c).FillWidth().MaxWidth(560).Gap(16).AlignItems(ui.Stretch).
				Margin(4, 0, 0, 0).Children(func() {
				for _, text := range []string{
					"Add another AI model later",
					"For your helper: send valma-setup-log.txt",
				} {
					ui.Column(c).Grow(1).MinWidth(0).Padding(16, 18).Radius(12).
						Background(p.Muted).Gap(4).Children(func() {
						ui.Text(c, text).FontSize(13).FontWeight(500).
							LineHeight(19.0 / 13.0).TextColor(p.Foreground)
					})
				}
			})
			if ghostButton(c, p, "Replay the wizard", 36, 14, 13, false).Clicked() {
				a.startWizard()
			}
		})
}
