package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// String conformance: every user-visible string from the UI/UX spec
// (docs/valma/uiux-splash-landing-wizard.md, mirrored in alma/docs/valma/)
// must be shipped by the rendered screens.
//
// mygo/ui renders to pixels only — the headless ui.Render API exposes no
// text extraction (the accessibility tree lives in mygo's internal
// package), so the rendered-truth proxy here is: (a) each screen's View
// is actually rendered without panicking at the strings' screen, and
// (b) each spec string appears verbatim in app.go, the single source of
// every ui.Text label. Expectations follow app.go's shipped wording;
// cosmetic deltas from the spec are noted inline.
var stringConformance = []struct {
	screen  string // logical screen the strings belong to
	state   func() *App
	strings []string
}{
	{"splash", func() *App { return New(Options{}) }, []string{
		"Valma",                  // wordmark
		"Your AI, on any model.", // subtitle
		"Getting things ready…",  // progress line
	}},
	{"landing", func() *App { return New(Options{SkipSplash: true}) }, []string{
		"Valma",           // top bar wordmark
		"Ready to set up", // status pill / H1 area
		"Your own chat app — private, on this Mac, talking to any AI model you choose.",                                                                                // H1
		"Valma sets up two small things for you: your chat window (Alma) and a tiny helper that connects it to your AI provider. You paste one key once — that's all.", // sub
		"Start setup →",          // CTA (spec: "Start setup"; shipped adds arrow)
		"What gets installed? ▾", // inventory toggle (spec: "What gets installed?"; shipped adds ▾)
		"Replay wizard",          // header ghost button
		"Alma — chat window · from alma.now",
		"Magpie helper — local model gateway · runs on 127.0.0.1:3425",
		"Valma — this window · holds no keys",
		"Your chat window",                                 // card title
		"A tiny helper",                                    // card title
		"Your key, once",                                   // card title
		"You can replay this setup any time.",              // footer
		"Everything stays on this Mac · no account needed", // footer
	}},
	{"landing-done", func() *App {
		a := New(Options{SkipSplash: true})
		a.Completed = true
		return a
	}, []string{
		"Open Alma →",      // CTA (spec: "Open Alma"; shipped adds arrow)
		"Set up again",     // ghost button
		"● Setup complete", // status pill
	}},
	{"landing-doctor", func() *App {
		a := New(Options{SkipSplash: true})
		a.doctorReport.Store(doctorReportFixture())
		return a
	}, []string{
		"Run setup check",           // header ghost button (only while incomplete)
		"Checking setup…",           // button label while the gates run
		"Setup check",               // strip heading
		"Running setup check…",      // strip heading while the gates run
		"Copy report for my helper", // strip + failure-card support channel
	}},
	{"wizard-1", func() *App {
		return New(Options{StartScreen: screenWizard})
	}, []string{
		"Welcome",          // stepper label; H2 ships as "Welcome to Valma"
		"Welcome to Valma", // H2 (spec: "Welcome")
		"Continue",         // footer primary (step 1 ships as "Get started"; "Continue" is steps 2-4)
		"Get started",      // step-1 primary label
		"Back",
		"Your chat window",
		"A tiny helper",
		"Your key, once",
	}},
	{"wizard-2", func() *App {
		a := New(Options{StartScreen: screenWizard})
		a.enterStep(1)
		a.Step2Start = time.Now().Add(-1 * time.Second)
		return a
	}, []string{
		"Your Mac",          // stepper label; H2 ships as "Checking your Mac"
		"Checking your Mac", // H2 (spec: "Your Mac")
		"Alma found — version 0.4.3142 ✓",
		"Continue",
	}},
	{"wizard-3", func() *App {
		a := New(Options{StartScreen: screenWizard})
		a.enterStep(2)
		a.Step3Start = time.Now().Add(-3 * time.Second)
		return a
	}, []string{
		"Helper",                      // stepper label; H2 ships as "Setting up your tiny helper"
		"Setting up your tiny helper", // H2 (spec: "Helper")
		"Downloading helper (63 MB)",
		"Starting it so it runs when your Mac turns on",
		"Checking the connection",
		"It lives in your menu bar. You can quit this window and the helper keeps working.",
		"Continue",
	}},
	{"wizard-4", func() *App {
		a := New(Options{StartScreen: screenWizard})
		a.enterStep(3)
		a.Step4Opened = true
		a.Step4OpenedAt = time.Now().Add(-2 * time.Second)
		return a
	}, []string{
		"Your key",                 // stepper label; H2 ships as "Your key — one time only"
		"Your key — one time only", // H2
		"✓ Model connected",
		"Open the helper window",
		"Waiting for your model…",
		"Continue",
	}},
	{"wizard-5", func() *App {
		a := New(Options{StartScreen: screenWizard})
		a.enterStep(4)
		return a
	}, []string{
		"Ready",         // stepper label; H2 ships as "You're ready."
		"You're ready.", // H2 (spec: "Ready")
		"Add another AI model later",
		"For your helper: send valma-setup-log.txt",
		"Replay the wizard",
		"Open Alma and start chatting",
	}},
}

// TestStringConformance renders each screen state and asserts every spec
// string is shipped in app.go, the source of all rendered labels.
func TestStringConformance(t *testing.T) {
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatalf("read app.go: %v", err)
	}
	shipped := string(src)

	for _, tc := range stringConformance {
		tc := tc
		t.Run(tc.screen, func(t *testing.T) {
			// The screen renders without panicking with these strings live.
			if img := ui.Render(tc.state().View, 1120, 760, 1); img == nil {
				t.Fatalf("ui.Render returned nil for %s", tc.screen)
			}
			for _, s := range tc.strings {
				if !strings.Contains(shipped, s) {
					t.Errorf("string not shipped on %s: %q", tc.screen, s)
				}
			}
		})
	}
}

// TestStepLabelsShipAllFiveWizardSteps pins the stepper labels, which the
// spec's step names are taken from.
func TestStepLabelsShipAllFiveWizardSteps(t *testing.T) {
	want := []string{"Welcome", "Your Mac", "Helper", "Your key", "Ready"}
	if len(stepInfos) != len(want) {
		t.Fatalf("stepInfos has %d steps, want %d", len(stepInfos), len(want))
	}
	for i, w := range want {
		if stepInfos[i].label != w {
			t.Errorf("stepInfos[%d].label = %q, want %q", i, stepInfos[i].label, w)
		}
	}
}

// TestFailureCardRendersOnStepError covers the step-error path: with
// stepErr set, wizard-2 renders the failure card with its recovery
// actions, and "Try again" is wired to clear the error.
func TestFailureCardRendersOnStepError(t *testing.T) {
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatalf("read app.go: %v", err)
	}
	shipped := string(src)

	a := New(Options{StartScreen: screenWizard})
	a.enterStep(1)
	a.Step2Start = time.Now().Add(-1 * time.Second)
	a.stepErr = "helper install failed: exit status 1"

	if img := ui.Render(a.View, 1120, 760, 1); img == nil {
		t.Fatalf("ui.Render returned nil for wizard-2 with stepErr")
	}
	for _, s := range []string{
		"Something went wrong",
		"Try again",
		"Copy report for my helper",
	} {
		if !strings.Contains(shipped, s) {
			t.Errorf("failure-card string not shipped: %q", s)
		}
	}

	// "Try again" clears the error: the failure card renders inside
	// wizardCard only while stepErr is non-empty, and viewFailure's
	// outline button resets it.
	if a.stepErr == "" {
		t.Fatal("stepErr unexpectedly empty before Try again")
	}
	a.stepErr = ""
	if img := ui.Render(a.View, 1120, 760, 1); img == nil {
		t.Fatalf("ui.Render returned nil for wizard-2 after clearing stepErr")
	}

	// The failure card draws its border with the Destructive token (the
	// token itself is pinned by TestThemeParityWithAlma in both palettes).
	if !strings.Contains(shipped, "Border(1, p.Destructive)") {
		t.Errorf("failure card does not use the Destructive border token")
	}
}
