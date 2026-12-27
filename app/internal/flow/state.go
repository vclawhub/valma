// Package flow implements Valma's screen and wizard-step state machine:
// splash → landing (incomplete/completed) → replayable 5-step wizard.
//
// All timing questions take the current time as a parameter (or operate on
// timestamps stored in State), so tests can drive the machine with a fake
// clock and never sleep.
package flow

import "time"

// Screen is one of Valma's top-level screens.
type Screen int

const (
	// Splash is the animated wordmark shown at launch.
	Splash Screen = iota
	// Landing is the home screen; Completed distinguishes its two states.
	Landing
	// Wizard is the 5-step setup wizard.
	Wizard
)

// Step is a wizard step index: 0..StepCount-1.
type Step int

const (
	StepWelcome Step = iota
	StepYourMac
	StepHelper
	StepYourKey
	StepReady
)

// StepCount is the number of wizard steps (5).
const StepCount = 5

// Action is a side effect the caller must perform after Advance.
type Action int

const (
	// ActionNone means the state change is complete in itself.
	ActionNone Action = iota
	// ActionOpenAlma asks the caller to open the Alma app.
	ActionOpenAlma
)

// Simulated delays of the flow, per docs/valma/build-sprints.md §S1.
const (
	// SplashAutoAdvanceAfter is when the splash moves to landing on its own.
	SplashAutoAdvanceAfter = 2000 * time.Millisecond
	// Step2CheckDelay is the simulated "Checking your Mac" duration.
	Step2CheckDelay = 700 * time.Millisecond
	// Step3PhaseDelay is the interval between helper-setup status phases.
	Step3PhaseDelay = 600 * time.Millisecond
	// Step4ConnectedAfter is how long after opening the helper window the
	// model reports connected.
	Step4ConnectedAfter = 1200 * time.Millisecond
)

// State is the complete flow state of the app. All fields are exported so
// callers (and tests) can seed exact states, e.g. for rendering.
type State struct {
	Screen Screen
	Step   Step // 0..StepCount-1 within Wizard
	// Completed records that step 5 (Ready) was ever reached; it survives
	// replay and exiting to landing.
	Completed bool
	// Inventory is the landing "what gets installed?" collapsible.
	Inventory bool

	SplashStart time.Time

	// Transient animation state, reset when a step is (re)entered.
	Step2Start    time.Time // "Checking your Mac" check
	Step3Start    time.Time // helper setup status lines
	Step4Opened   bool      // helper window opened
	Step4OpenedAt time.Time // when it was opened
}

// NewSplash returns a fresh state starting on the splash at now.
func NewSplash(now time.Time) State {
	return State{Screen: Splash, SplashStart: now}
}

// SplashAutoAdvance reports whether the splash has been up long enough to
// move to landing on its own.
func (s *State) SplashAutoAdvance(now time.Time) bool {
	return now.Sub(s.SplashStart) >= SplashAutoAdvanceAfter
}

// SplashSkip leaves the splash for landing immediately (click/Space/Enter/Esc),
// cancelling any pending auto-advance by virtue of leaving the screen.
func (s *State) SplashSkip() {
	s.Screen = Landing
}

// EnterStep moves to wizard step n and resets that step's transient state.
// Entering the last step marks the setup completed, permanently.
func (s *State) EnterStep(n Step, now time.Time) {
	s.Step = n
	switch n {
	case StepYourMac:
		s.Step2Start = now
	case StepHelper:
		s.Step3Start = now
	case StepYourKey:
		s.Step4Opened = false
		s.Step4OpenedAt = time.Time{}
	}
	if n == StepCount-1 {
		s.Completed = true
	}
}

// StartWizard enters the wizard at step 1 with fresh transient state while
// keeping Completed (replay semantics).
func (s *State) StartWizard(now time.Time) {
	s.Screen = Wizard
	s.Step = 0
	s.Step2Start = now
	s.Step3Start = now
	s.Step4Opened = false
	s.Step4OpenedAt = time.Time{}
}

// ExitToLanding leaves the wizard for landing, keeping Completed if step 5
// was reached.
func (s *State) ExitToLanding() {
	s.Screen = Landing
}

// Step2Check reports whether the simulated "Checking your Mac" has finished.
func (s *State) Step2Check(now time.Time) bool {
	return now.Sub(s.Step2Start) >= Step2CheckDelay
}

// Step3Phase returns the current helper-setup phase: 0 (downloading),
// 1 (starting), 2 (checking connection), 3 (all done).
func (s *State) Step3Phase(now time.Time) int {
	elapsed := now.Sub(s.Step3Start)
	switch {
	case elapsed >= 3*Step3PhaseDelay:
		return 3
	case elapsed >= 2*Step3PhaseDelay:
		return 2
	case elapsed >= Step3PhaseDelay:
		return 1
	default:
		return 0
	}
}

// Step4Connected reports whether the helper window has been opened and the
// simulated model wait has elapsed.
func (s *State) Step4Connected(now time.Time) bool {
	return s.Step4Opened && now.Sub(s.Step4OpenedAt) >= Step4ConnectedAfter
}

// CanAdvance reports whether Space/Enter may advance the current wizard step
// (an in-flight step cannot be advanced).
func (s *State) CanAdvance(now time.Time) bool {
	switch s.Step {
	case StepYourMac:
		return s.Step2Check(now)
	case StepHelper:
		return s.Step3Phase(now) == 3
	case StepYourKey:
		return s.Step4Connected(now)
	default:
		return true
	}
}

// Advance moves to the next wizard step. On the last step it performs no
// state change and returns ActionOpenAlma so the caller can open Alma.
func (s *State) Advance(now time.Time) Action {
	if s.Step < StepCount-1 {
		s.EnterStep(s.Step+1, now)
		return ActionNone
	}
	return ActionOpenAlma
}
