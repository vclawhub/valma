package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestRenderStates renders each Valma screen and wizard step in memory at
// 1120x760 @2x and writes PNGs to testdata/render/ as the visual proof.
func TestRenderStates(t *testing.T) {
	const width, height = 1120, 760
	const scale = 2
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
			a := New(Options{StartScreen: screenWizard})
			return a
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

	outDir := filepath.Join("testdata", "render")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	for _, st := range states {
		st := st
		t.Run(st.name, func(t *testing.T) {
			app := st.build()
			img := ui.Render(app.View, width, height, scale)
			if img == nil {
				t.Fatalf("ui.Render returned nil")
			}
			if got := img.Bounds().Dx(); got != width*scale {
				t.Fatalf("render width = %d, want %d", got, width*scale)
			}
			if got := img.Bounds().Dy(); got != height*scale {
				t.Fatalf("render height = %d, want %d", got, height*scale)
			}

			path := filepath.Join(outDir, st.name+".png")
			f, err := os.Create(path)
			if err != nil {
				t.Fatalf("create %s: %v", path, err)
			}
			if err := png.Encode(f, img); err != nil {
				f.Close()
				t.Fatalf("encode %s: %v", path, err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("close %s: %v", path, err)
			}
			fi, err := os.Stat(path)
			if err != nil {
				t.Fatalf("stat %s: %v", path, err)
			}
			if fi.Size() == 0 {
				t.Fatalf("%s is empty", path)
			}
		})
	}
}
