// Package menubar owns Valma's menu-bar status item (build-sprints §S5):
// a live doctor-gate summary plus the quick actions (Re-run wizard,
// Open Alma). The idioms (mygo.NewTray + SetMenu rebuild + refresh
// ticker) are copied from Alma's internal/app/menus_tray.go, which MyGo's
// vendored API supports; Alma's package is internal and cannot be
// imported directly.
//
// What cannot be unit-tested here: the native tray itself (needs a
// running MyGo app on the main thread), the ticker cadence and the
// click-to-open path. The row builders below are pure and tested; Start
// only wires them to a real tray. Verify natively with `go run .` and a
// click on the "Valma" item in the menu bar.
package menubar

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/vclawhub/valma/app/internal/doctor"
)

// refreshEvery bounds how stale the gate rows can be: gates re-run at
// least this often (and on every click), so a fix outside the window is
// reflected without restarting Valma.
const refreshEvery = time.Minute

// Gates returns a fresh doctor report. It must be bounded — doctor.Run is
// (5s exec / 3s HTTP per gate, concurrent) — because it runs on a
// goroutine while the app keeps rendering.
type Gates func() doctor.Report

// Actions are the menu's commands, injected by main.
type Actions struct {
	// ReplayWizard replays the setup wizard from step 1.
	ReplayWizard func()
	// OpenAlma launches the Alma app.
	OpenAlma func()
}

// Menu is Valma's menu-bar status item. Create with Start from
// mygo.App.WhenReady (mygo.NewTray needs the app ready); it lives until
// the process exits or Stop is called.
type Menu struct {
	gates   Gates
	actions Actions

	tray     *mygo.Tray // written once in Start before any goroutine reads it
	checking atomic.Bool
	report   atomic.Pointer[doctor.Report]

	stop     chan struct{}
	stopOnce sync.Once
}

// Start creates the menu-bar item, installs the initial menu and starts
// the gate refresh loop. Gates probes run off the main thread; SetMenu
// hops to it. On failure (headless CI, unsupported platform) it logs and
// returns a Menu without a tray: refresh then does nothing and nothing
// panics.
func Start(gates Gates, actions Actions) *Menu {
	m := &Menu{gates: gates, actions: actions, stop: make(chan struct{})}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "valma",
		Title:   "Valma",
		ToolTip: "Valma — setup status",
	})
	if err != nil {
		log.Printf("menubar: %v", err)
		return m
	}
	m.tray = tray
	m.install()
	tray.OnClick(m.refresh) // fires alongside the menu where the backend reports clicks
	tray.OnRightClick(m.refresh)
	m.refresh()
	go m.loop()
	return m
}

// Stop ends the refresh loop and removes the icon. Safe to call twice.
func (m *Menu) Stop() {
	m.stopOnce.Do(func() { close(m.stop) })
	if m.tray != nil {
		m.tray.Destroy() // no-op once the native side is gone
	}
}

// loop re-runs the gates every refreshEvery until Stop.
func (m *Menu) loop() {
	t := time.NewTicker(refreshEvery)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
			m.refresh()
		}
	}
}

// refresh probes the gates off the main thread and rebuilds the menu with
// the result. Requests coalesce into the in-flight probe.
func (m *Menu) refresh() {
	if m.tray == nil || !m.checking.CompareAndSwap(false, true) {
		return
	}
	m.install() // flip the first row to "Checking…" while the probe runs
	go func() {
		rep := m.gates()
		m.report.Store(&rep)
		m.checking.Store(false)
		m.install()
	}()
}

// install rebuilds the tray menu from the current report snapshot.
// NewMenu is pure Go; Tray.SetMenu hops to the main thread itself.
func (m *Menu) install() {
	if m.tray == nil {
		return
	}
	m.tray.SetMenu(mygo.NewMenu(m.items(m.checking.Load(), m.report.Load())))
}

// items builds the menu template: the status summary first, then one
// disabled row per gate, a separator, and the actions. Pure, so the row
// text and wiring are unit-testable without a native tray.
func (m *Menu) items(checking bool, rep *doctor.Report) []*mygo.MenuItem {
	rows := []*mygo.MenuItem{{Label: SummaryText(checking, rep), Disabled: true}}
	if rep != nil {
		for _, g := range rep.Gates {
			rows = append(rows, &mygo.MenuItem{Label: GateLabel(g), Disabled: true})
		}
	}
	return append(rows,
		mygo.Separator(),
		&mygo.MenuItem{Label: "Re-run wizard", Click: func(*mygo.MenuItem, *mygo.Window) {
			if m.actions.ReplayWizard != nil {
				m.actions.ReplayWizard()
			}
		}},
		&mygo.MenuItem{Label: "Open Alma", Click: func(*mygo.MenuItem, *mygo.Window) {
			if m.actions.OpenAlma != nil {
				m.actions.OpenAlma()
			}
		}},
	)
}

// SummaryText renders the menu's first row: the gate score at a glance.
// While a probe runs, or before the first one finishes, it says checking.
func SummaryText(checking bool, rep *doctor.Report) string {
	if checking || rep == nil {
		return "Checking…"
	}
	pass := 0
	for _, g := range rep.Gates {
		if g.OK {
			pass++
		}
	}
	return fmt.Sprintf("%d/%d gates green", pass, len(rep.Gates))
}

// GateLabel renders one gate's row: ✓ green or ✗ red, then the title —
// detail lives in `valma -doctor` and the landing strip, not the menu.
func GateLabel(g doctor.GateResult) string {
	mark := "✗"
	if g.OK {
		mark = "✓"
	}
	return mark + " " + g.Title
}
