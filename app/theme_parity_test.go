package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Theme parity: Valma's palette() must match Alma's design tokens
// token for token, as documented in
// alma/desktop-native/internal/theme/theme.go (Light ~lines 50-74,
// Dark ~lines 76-98). The reference table below is checked in from that
// file; the test fails with an explicit list if app/theme.go ever
// diverges from it.
//
// Provenance: alma/desktop-native/internal/theme/theme.go, read 2026-12-28.
var almaTokenReference = []struct {
	name        string // Alma token
	light, dark string // reference hex, Light() and Dark()
}{
	{"Background", "#f4f4f6", "#1a1a1e"},
	{"Foreground", "#1c1c21", "#ededf1"},
	{"Card", "#ffffff", "#232327"},
	{"CardForeground", "#1c1c21", "#ededf1"},
	{"Secondary", "#f1f1f4", "#2d2d33"},
	{"SecondaryFg", "#4b4b53", "#b9b9c1"},
	{"Muted", "#f1f1f4", "#2d2d33"},
	{"MutedForeground", "#85858d", "#8b8b94"},
	{"Primary", "#45474e", "#c6c8ce"},
	{"PrimaryForeground", "#ffffff", "#17181b"},
	{"Border", "#e3e3e8", "#333339"},
	{"Destructive", "#d64545", "#f28b82"},
}

// appColor returns the color Valma's palette actually ships for a token.
func appColor(name string, p *Palette) ui.Color {
	switch name {
	case "Background":
		return p.Background
	case "Foreground":
		return p.Foreground
	case "Card":
		return p.Card
	case "CardForeground":
		return p.CardForeground
	case "Secondary":
		return p.Secondary
	case "SecondaryFg":
		return p.SecondaryFg
	case "Muted":
		return p.Muted
	case "MutedForeground":
		return p.MutedForeground
	case "Primary":
		return p.Primary
	case "PrimaryForeground":
		return p.PrimaryForeground
	case "Border":
		return p.Border
	case "Destructive":
		return p.Destructive
	}
	panic("unknown token " + name)
}

// hexOf renders a ui.Color as #rrggbb for failure messages.
func hexOf(c ui.Color) string {
	const digits = "0123456789abcdef"
	out := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range []uint8{c.R, c.G, c.B} {
		out[1+i*2] = digits[v>>4]
		out[2+i*2] = digits[v&0xf]
	}
	return string(out)
}

// TestThemeParityWithAlma compares every Valma palette token against the
// checked-in Alma reference table, field by field, for both palettes.
func TestThemeParityWithAlma(t *testing.T) {
	for name, p := range map[string]*Palette{"light": Light(), "dark": Dark()} {
		p := p
		t.Run(name, func(t *testing.T) {
			for _, tok := range almaTokenReference {
				t.Run(tok.name, func(t *testing.T) {
					ref := ui.Hex(tok.light)
					if p.Dark {
						ref = ui.Hex(tok.dark)
					}
					if actual := appColor(tok.name, p); actual != ref {
						t.Errorf("%s: app has %s, Alma reference is %s",
							tok.name, hexOf(actual), hexOf(ref))
					}
				})
			}
			if p.Radius != 10 {
				t.Errorf("Radius: app has %v, Alma reference is 10", p.Radius)
			}
			if p.FontSize != 13 {
				t.Errorf("FontSize: app has %v, Alma reference is 13", p.FontSize)
			}
		})
	}
}
