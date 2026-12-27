package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vclawhub/valma/app/internal/doctor"
)

// doctorReportFixture seeds a landing setup-check report with one failed
// gate, exercising the strip's ✗/fix-hint lines.
func doctorReportFixture() *doctor.Report {
	return &doctor.Report{Gates: []doctor.GateResult{
		{ID: "alma-api", Title: "Alma local API on 23001", OK: true},
		{ID: "magpie-cli", Title: "magpie CLI installed",
			FixHint: "install magpie: curl -fsSL https://usemagpie.ai/install.sh | sh"},
		{ID: "gateway-up", Title: "gateway answers on 3425", OK: true},
	}}
}

// TestRenderStatesMinSize renders the same nine states as TestRenderStates
// at Valma's minimum window size, 960x640 @1x, and asserts each layout
// still renders non-nil without panicking.
func TestRenderStatesMinSize(t *testing.T) {
	const width, height = 960, 640
	const scale = 1
	now := time.Now()

	type state struct {
		name  string
		build func() *App
	}
	states := []state{
		{"splash", func() *App {
			a := New(Options{StartScreen: screenSplash})
			a.SplashStart = now.Add(-400 * time.Millisecond)
			return a
		}},
		{"landing", func() *App {
			return New(Options{SkipSplash: true})
		}},
		{"landing-done", func() *App {
			a := New(Options{SkipSplash: true})
			a.Completed = true
			return a
		}},
		{"landing-doctor", func() *App {
			a := New(Options{SkipSplash: true})
			a.doctorReport.Store(doctorReportFixture())
			return a
		}},
		{"wizard-1", func() *App {
			return New(Options{StartScreen: screenWizard})
		}},
		{"wizard-2", func() *App {
			a := New(Options{StartScreen: screenWizard})
			a.enterStep(1)
			a.Step2Start = now.Add(-1 * time.Second)
			return a
		}},
		{"wizard-3", func() *App {
			a := New(Options{StartScreen: screenWizard})
			a.enterStep(2)
			a.Step3Start = now.Add(-3 * time.Second)
			return a
		}},
		{"wizard-4", func() *App {
			a := New(Options{StartScreen: screenWizard})
			a.enterStep(3)
			a.Step4Opened = true
			a.Step4OpenedAt = now.Add(-2 * time.Second)
			return a
		}},
		{"wizard-5", func() *App {
			a := New(Options{StartScreen: screenWizard})
			a.enterStep(4)
			return a
		}},
	}

	for _, st := range states {
		st := st
		t.Run(st.name, func(t *testing.T) {
			app := st.build()
			img := ui.Render(app.View, width, height, scale)
			if img == nil {
				t.Fatalf("ui.Render returned nil at %dx%d", width, height)
			}
			if got := img.Bounds().Dx(); got != width*scale {
				t.Fatalf("render width = %d, want %d", got, width*scale)
			}
			if got := img.Bounds().Dy(); got != height*scale {
				t.Fatalf("render height = %d, want %d", got, height*scale)
			}
		})
	}
}
