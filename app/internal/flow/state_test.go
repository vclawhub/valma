package flow

import (
	"testing"
	"time"
)

// fakeClock is a deterministic clock: tests advance it explicitly and never
// sleep.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func (c *fakeClock) advance(d time.Duration) time.Time {
	c.t = c.t.Add(d)
	return c.t
}

func newClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)}
}

func TestSplashAutoAdvance(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())

	if s.SplashAutoAdvance(c.advance(1999 * time.Millisecond)) {
		t.Fatal("splash auto-advanced before 2000ms")
	}
	c.advance(1 * time.Millisecond)
	if !s.SplashAutoAdvance(c.now()) {
		t.Fatal("splash did not auto-advance at 2000ms")
	}

	// Keyboard/click equivalent: skip before the timer.
	c = newClock()
	s = NewSplash(c.now())
	c.advance(100 * time.Millisecond)
	s.SplashSkip()
	if s.Screen != Landing {
		t.Fatalf("after skip screen = %v, want Landing", s.Screen)
	}
	c.advance(SplashAutoAdvanceAfter)
	if s.Screen != Landing {
		t.Fatal("skipped splash timer fired after skip")
	}
}

func TestStep2CheckBoundary(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())
	c.advance(100 * time.Millisecond)
	s.StartWizard(c.now())
	s.EnterStep(StepYourMac, c.now())

	c.advance(699 * time.Millisecond)
	if s.Step2Check(c.now()) {
		t.Fatal("step2 checked before 700ms")
	}
	c.advance(1 * time.Millisecond)
	if !s.Step2Check(c.now()) {
		t.Fatal("step2 not checked at 700ms")
	}
	if !s.CanAdvance(c.now()) {
		t.Fatal("cannot advance at the 700ms boundary")
	}
	c.advance(-1 * time.Millisecond)
	if s.CanAdvance(c.now()) {
		t.Fatal("in-flight step was advanceable")
	}
}

func TestStep3Phases(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())
	s.StartWizard(c.now())
	s.EnterStep(StepHelper, c.now())

	cases := []struct {
		elapsed time.Duration
		want    int
	}{
		{599 * time.Millisecond, 0},
		{600 * time.Millisecond, 1},
		{1199 * time.Millisecond, 1},
		{1200 * time.Millisecond, 2},
		{1799 * time.Millisecond, 2},
		{1800 * time.Millisecond, 3},
	}
	for _, tc := range cases {
		at := s.Step3Start.Add(tc.elapsed)
		if got := s.Step3Phase(at); got != tc.want {
			t.Fatalf("phase at %v = %d, want %d", tc.elapsed, got, tc.want)
		}
	}
	if s.CanAdvance(s.Step3Start.Add(1799 * time.Millisecond)) {
		t.Fatal("step3 advanceable before phase 3")
	}
	if !s.CanAdvance(s.Step3Start.Add(1800 * time.Millisecond)) {
		t.Fatal("step3 not advanceable at phase 3")
	}
}

func TestStep4Connected(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())
	s.StartWizard(c.now())
	s.EnterStep(StepYourKey, c.now())

	if s.Step4Connected(c.advance(5 * time.Second)) {
		t.Fatal("connected before the helper window was opened")
	}
	if s.CanAdvance(c.now()) {
		t.Fatal("step4 advanceable without opening the helper window")
	}

	s.Step4Opened = true
	s.Step4OpenedAt = c.now()
	if s.Step4Connected(c.advance(1199 * time.Millisecond)) {
		t.Fatal("connected before 1200ms after open")
	}
	if s.CanAdvance(c.now()) {
		t.Fatal("step4 advanceable before 1200ms after open")
	}
	c.advance(1 * time.Millisecond)
	if !s.Step4Connected(c.now()) {
		t.Fatal("not connected at 1200ms after open")
	}
	if !s.CanAdvance(c.now()) {
		t.Fatal("step4 not advanceable once connected")
	}

	// Re-entering the step resets the transient state.
	s.EnterStep(StepYourKey, c.now())
	if s.Step4Opened || !s.Step4OpenedAt.IsZero() {
		t.Fatal("re-entering step 4 did not reset transient state")
	}
	if s.Step4Connected(c.now()) {
		t.Fatal("still connected after reset")
	}
}

func TestEnterReadySetsCompleted(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())
	s.StartWizard(c.now())

	for step := StepWelcome; step <= StepReady; step++ {
		s.EnterStep(step, c.now())
	}
	if !s.Completed {
		t.Fatal("entering step 5 did not set completed")
	}
}

func TestAdvanceLastStepSignalsOpenAlma(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())
	s.StartWizard(c.now())

	if act := s.Advance(c.now()); act != ActionNone || s.Step != StepYourMac {
		t.Fatalf("advance from step 1: action=%v step=%v", act, s.Step)
	}
	s.EnterStep(StepReady, c.now())
	screenBefore, stepBefore := s.Screen, s.Step
	if act := s.Advance(c.now()); act != ActionOpenAlma {
		t.Fatalf("advance at last step: action=%v, want ActionOpenAlma", act)
	}
	if s.Screen != screenBefore || s.Step != stepBefore {
		t.Fatal("advance at last step mutated state")
	}
}

func TestReplayResetsTransientKeepsCompleted(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())
	s.StartWizard(c.now())
	for step := StepWelcome; step <= StepReady; step++ {
		s.EnterStep(step, c.now())
	}
	s.Step4Opened = true
	s.Step4OpenedAt = c.now()

	c.advance(10 * time.Second)
	s.StartWizard(c.now())
	if s.Screen != Wizard || s.Step != StepWelcome {
		t.Fatalf("replay at %v step %v", s.Screen, s.Step)
	}
	if !s.Completed {
		t.Fatal("replay lost completed")
	}
	if s.Step4Opened || !s.Step4OpenedAt.IsZero() {
		t.Fatal("replay did not reset step4 transient state")
	}
	if s.Step2Check(c.now()) {
		t.Fatal("replay did not reset step2 timer")
	}
	if s.Step3Phase(c.now()) != 0 {
		t.Fatal("replay did not reset step3 timer")
	}
}

func TestExitToLandingKeepsCompleted(t *testing.T) {
	c := newClock()
	s := NewSplash(c.now())
	s.StartWizard(c.now())
	for step := StepWelcome; step <= StepReady; step++ {
		s.EnterStep(step, c.now())
	}

	s.ExitToLanding()
	if s.Screen != Landing || !s.Completed {
		t.Fatalf("exit: screen=%v completed=%v", s.Screen, s.Completed)
	}

	// Exiting before step 5 keeps incomplete.
	s.StartWizard(c.now())
	s.Completed = false
	s.ExitToLanding()
	if s.Completed {
		t.Fatal("exit marked setup completed")
	}
}
