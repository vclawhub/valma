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
)

func main() {
	splash := flag.Bool("splash", true, "show the splash screen on start (use -splash=false to skip)")
	screen := flag.String("screen", "", "start screen: splash|landing|wizard")
	doctorFlag := flag.Bool("doctor", false, "run the setup gates headless, print the report and exit (1 if any gate fails)")
	flag.Parse()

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
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
