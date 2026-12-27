package main

import (
	"flag"
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	splash := flag.Bool("splash", true, "show the splash screen on start (use -splash=false to skip)")
	screen := flag.String("screen", "", "start screen: splash|landing|wizard")
	flag.Parse()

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
