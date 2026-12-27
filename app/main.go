package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/vclawhub/valma/app/internal/doctor"
	"github.com/vclawhub/valma/app/internal/helper"
	"github.com/vclawhub/valma/app/internal/menubar"
	"github.com/vclawhub/valma/app/internal/persist"
	"github.com/vclawhub/valma/app/internal/realbackend"
	"github.com/vclawhub/valma/app/internal/uninstall"
)

// version and almaPin are the Valma app version and the pinned upstream
// Alma build it wraps, set at build time via -ldflags "-X main.version=...".
var (
	version = "0.0.0-dev"
	almaPin = "unknown"
)

func main() {
	versionFlag := flag.Bool("version", false, "print the app version and exit")
	splash := flag.Bool("splash", true, "show the splash screen on start (use -splash=false to skip)")
	screen := flag.String("screen", "", "start screen: splash|landing|wizard")
	doctorFlag := flag.Bool("doctor", false, "run the setup gates headless, print the report and exit (1 if any gate fails)")
	helperStatus := flag.Bool("helper-status", false, "print magpie helper status lines and exit (0 if installed and gateway up)")
	live := flag.Bool("live", false, "drive the wizard with the real helper lane (default: the hermetic simulator)")
	uninstallDry := flag.Bool("uninstall-dry", false, "print the uninstall plan (Valma-owned pieces only) and exit without executing")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("valma %s (alma pin %s)\n", version, almaPin)
		os.Exit(0)
	}

	if *doctorFlag {
		// Headless doctor (S2b/S5): same executor as the landing strip,
		// printed for CI pre-tag gates and remote helpers. Per-gate bounds
		// keep the whole run well under 15s even when everything is down.
		rep := doctor.Run(context.Background(), doctor.Options{})
		fmt.Print(rep.PlainText())
		if rep.AllOK() {
			os.Exit(0)
		}
		os.Exit(1)
	}
	if *helperStatus {
		// S3a headless helper snapshot: the same lane the wizard steps will
		// call, printed deterministically for CI and remote helpers. Exit
		// gates on the wired minimum (daemon installed && gateway up).
		st := (&helper.Lane{}).Status(context.Background())
		fmt.Printf("installed: %v\n", st.Installed)
		fmt.Printf("gateway-up: %v\n", st.GatewayUp)
		fmt.Printf("web-up: %v\n", st.WebUp)
		fmt.Printf("version: %s\n", st.Version)
		if st.OK() {
			os.Exit(0)
		}
		os.Exit(1)
	}

	if *uninstallDry {
		// S5b/S6 headless plan preview: what the uninstall lane would do,
		// printed and exit 0 — never executed from the CLI. Valma-owned
		// pieces only; Alma is never touched (skip-notes list what stays).
		plan := uninstall.Plan(uninstall.Options{})
		fmt.Print(uninstall.PlainText(plan))
		os.Exit(0)
	}

	startScreen := *screen
	if startScreen == "" {
		startScreen = os.Getenv("VALMA_START_SCREEN")
	}
	if startScreen == "" && !*splash {
		startScreen = screenLanding
	}

	opts := Options{
		StartScreen: startScreen,
		SkipSplash:  !*splash && startScreen == "",
		PersistDir:  persist.DefaultDir(),
		Version:     version,
	}
	if *live {
		// Real helper lane for the wizard steps; the default stays sim so
		// `go run .` and the tests stay hermetic.
		opts.Backend = &realbackend.Real{Lane: &helper.Lane{}}
	}
	if startScreen != "" && startScreen != screenSplash {
		opts.SkipSplash = true
	}

	mygo.App.WhenReady(func() {
		a := New(opts)
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                "Valma",
			Width:                1120,
			Height:               760,
			MinWidth:             960,
			MinHeight:            640,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 19, Y: 21},
			BackgroundColor:      "light-dark(#f4f4f6, #1a1a1e)",
			Content:              ui.View(a.View),
		})
		a.SetWindow(win)
		// Menu-bar status item (S5): live doctor gates + Re-run wizard and
		// Open Alma. Only the real window app reaches WhenReady — the
		// -version/-doctor/-helper-status paths exited above. The item
		// lives until the process exits.
		menubar.Start(func() doctor.Report {
			return doctor.Run(context.Background(), doctor.Options{})
		}, menubar.Actions{
			ReplayWizard: a.replayWizardMenu,
			OpenAlma:     a.openAlmaFromMenu,
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
