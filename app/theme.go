package main

import "github.com/egoist/mygo/ui"

// Palette carries Valma's design tokens, copied from Alma's
// internal/theme/theme.go so the wrapper looks like the chat app it sets up.
type Palette struct {
	Dark bool

	Background, Foreground     ui.Color
	Card, CardForeground       ui.Color
	Secondary, SecondaryFg     ui.Color
	Muted, MutedForeground     ui.Color
	Primary, PrimaryForeground ui.Color
	Border, Destructive        ui.Color
	Success, SuccessForeground ui.Color

	Radius   float32
	FontSize float32
}

// Light is Valma's light palette (Alma's theme.go Light, token for token),
// with a success tone for the setup checks.
func Light() *Palette {
	return &Palette{
		Background: ui.Hex("#f4f4f6"), Foreground: ui.Hex("#1c1c21"),
		Card: ui.Hex("#ffffff"), CardForeground: ui.Hex("#1c1c21"),
		Secondary: ui.Hex("#f1f1f4"), SecondaryFg: ui.Hex("#4b4b53"),
		Muted: ui.Hex("#f1f1f4"), MutedForeground: ui.Hex("#85858d"),
		Primary: ui.Hex("#45474e"), PrimaryForeground: ui.Hex("#ffffff"),
		Border: ui.Hex("#e3e3e8"), Destructive: ui.Hex("#d64545"),
		Success: ui.Hex("#1a7f4b"), SuccessForeground: ui.Hex("#ffffff"),
		Radius: 10, FontSize: 13,
	}
}

// Dark is Valma's dark palette (Alma's theme.go Dark).
func Dark() *Palette {
	return &Palette{
		Dark:       true,
		Background: ui.Hex("#1a1a1e"), Foreground: ui.Hex("#ededf1"),
		Card: ui.Hex("#232327"), CardForeground: ui.Hex("#ededf1"),
		Secondary: ui.Hex("#2d2d33"), SecondaryFg: ui.Hex("#b9b9c1"),
		Muted: ui.Hex("#2d2d33"), MutedForeground: ui.Hex("#8b8b94"),
		Primary: ui.Hex("#c6c8ce"), PrimaryForeground: ui.Hex("#17181b"),
		Border: ui.Hex("#333339"), Destructive: ui.Hex("#f28b82"),
		Success: ui.Hex("#62c37a"), SuccessForeground: ui.Hex("#17181b"),
		Radius: 10, FontSize: 13,
	}
}

func palette(dark bool) *Palette {
	if dark {
		return Dark()
	}
	return Light()
}

// uiTheme maps a palette to MyGo's theme, modeled on Alma's Palette.UI().
func uiTheme(dark bool) *ui.Theme {
	p := palette(dark)
	var t *ui.Theme
	if p.Dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.Background
	t.Surface = p.Card
	t.SurfaceHover = p.Muted
	t.SurfacePressed = p.Secondary
	t.Border = p.Border
	t.Text = p.Foreground
	t.TextMuted = p.MutedForeground
	t.Accent = p.Primary
	t.AccentHover = p.Primary.Mix(p.Foreground, 0.08)
	t.AccentPressed = p.Primary.Mix(p.Foreground, 0.16)
	t.AccentText = p.PrimaryForeground
	t.Danger = p.Destructive
	t.Success = p.Success
	t.Selection = p.Primary.Alpha(0.24)
	t.Focus = p.Primary
	t.Scrollbar = p.MutedForeground
	t.ScrollbarWidth = 4
	t.Radius = 6
	t.Spacing = 4
	t.FontSize = p.FontSize
	return t
}
