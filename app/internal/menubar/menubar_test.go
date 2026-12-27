package menubar

import (
	"testing"

	"github.com/egoist/mygo"

	"github.com/vclawhub/valma/app/internal/doctor"
)

func TestSummaryText(t *testing.T) {
	rep := &doctor.Report{Gates: []doctor.GateResult{
		{ID: "alma-app", Title: "Alma app", OK: true},
		{ID: "gateway-up", Title: "Gateway up", OK: false},
		{ID: "magpie-cli", Title: "Magpie CLI", OK: true},
	}}
	for _, tc := range []struct {
		name     string
		checking bool
		rep      *doctor.Report
		want     string
	}{
		{"probe in flight", true, rep, "Checking…"},
		{"no probe yet", false, nil, "Checking…"},
		{"score", false, rep, "2/3 gates green"},
	} {
		if got := SummaryText(tc.checking, tc.rep); got != tc.want {
			t.Errorf("%s: SummaryText = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestGateLabel(t *testing.T) {
	if got := GateLabel(doctor.GateResult{Title: "Alma app", OK: true}); got != "✓ Alma app" {
		t.Errorf("green row = %q, want ✓ prefix", got)
	}
	if got := GateLabel(doctor.GateResult{Title: "Gateway up", OK: false}); got != "✗ Gateway up" {
		t.Errorf("red row = %q, want ✗ prefix", got)
	}
}

// TestItems exercises the full template assembly: status row, one
// disabled row per gate, separator, then the two actions — including that
// clicks dispatch the injected actions and are nil-safe.
func TestItems(t *testing.T) {
	rep := &doctor.Report{Gates: []doctor.GateResult{
		{ID: "alma-app", Title: "Alma app", OK: true},
		{ID: "gateway-up", Title: "Gateway up", OK: false},
	}}
	var replayed, opened bool
	m := &Menu{actions: Actions{
		ReplayWizard: func() { replayed = true },
		OpenAlma:     func() { opened = true },
	}}
	rows := m.items(false, rep)

	if len(rows) != 1+2+1+2 {
		t.Fatalf("got %d rows, want 1 summary + 2 gates + separator + 2 actions", len(rows))
	}
	if rows[0].Label != "1/2 gates green" || !rows[0].Disabled {
		t.Errorf("summary row = %q disabled=%v, want %q disabled", rows[0].Label, rows[0].Disabled, "1/2 gates green")
	}
	if rows[1].Label != "✓ Alma app" || !rows[1].Disabled || rows[2].Label != "✗ Gateway up" || !rows[2].Disabled {
		t.Errorf("gate rows = %q/%q, want disabled ✓/✗ rows", rows[1].Label, rows[2].Label)
	}
	if rows[3].Type != mygo.MenuItemSeparator {
		t.Errorf("row 4 = %+v, want separator", rows[3])
	}
	if rows[4].Label != "Re-run wizard" || rows[4].Click == nil {
		t.Errorf("replay row = %q, want clickable %q", rows[4].Label, "Re-run wizard")
	}
	if rows[5].Label != "Open Alma" || rows[5].Click == nil {
		t.Errorf("open row = %q, want clickable %q", rows[5].Label, "Open Alma")
	}

	rows[4].Click(rows[4], nil)
	rows[5].Click(rows[5], nil)
	if !replayed || !opened {
		t.Errorf("clicks did not dispatch actions: replayed=%v opened=%v", replayed, opened)
	}
}

func TestItemsWithoutReport(t *testing.T) {
	// Before the first probe lands the menu is still usable: summary only,
	// then the actions.
	m := &Menu{}
	rows := m.items(false, nil)
	if rows[0].Label != "Checking…" {
		t.Errorf("first row = %q, want %q", rows[0].Label, "Checking…")
	}
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want summary + separator + 2 actions", len(rows))
	}
}

func TestNilActionsSafe(t *testing.T) {
	// A half-wired menu must not panic when clicked.
	m := &Menu{}
	rows := m.items(false, &doctor.Report{})
	rows[2].Click(rows[2], nil)
	rows[3].Click(rows[3], nil)
}

// Not testable here (needs a running MyGo app on the main thread):
// Start/NewTray, the 60s ticker, click-to-refresh, and the real
// SetMenu installs. Covered by launching `go run .` and using the item.
