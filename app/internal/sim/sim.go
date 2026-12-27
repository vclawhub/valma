// Package sim provides a simulated flow.Backend for development previews
// and tests. It reproduces the UI spec's simulated delays (step 2 ~700 ms
// "Checking…" → result; step 4 ~1.2 s wait after the button → "✓ Model
// connected") without doing any real work: the Sim never executes
// subprocesses, touches the filesystem, or opens networks.
//
// Sim is non-blocking: each step records the time its result becomes ready
// (now + delay, via the injectable Now clock); callers poll Ready. With the
// real clock this yields the spec's wall-clock delays; with a fake clock it
// is fully deterministic and sleep-free.
package sim

import (
	"context"
	"time"
)

// Default simulated delays per docs/valma/build-sprints.md §S1.
const (
	DefaultDelayCheckMac     = 700 * time.Millisecond
	DefaultDelayWaitForModel = 1200 * time.Millisecond
	DefaultDelayOpenHelper   = 200 * time.Millisecond
	DefaultDelaySetupHelper  = 2400 * time.Millisecond
	DefaultDelayWireAlma     = 400 * time.Millisecond
	DefaultDelayProve        = 600 * time.Millisecond
)

// Step names used with Ready.
const (
	CheckMac      = "CheckMac"
	SetupHelper   = "SetupHelper"
	OpenHelperWin = "OpenHelperWindow"
	WaitModel     = "WaitForModel"
	WireAlma      = "WireAlma"
	Prove         = "Prove"
)

// Sim is an in-memory flow.Backend. Failures toggle the failure-card path.
type Sim struct {
	// Now returns the current time. nil means time.Now.
	Now func() time.Time

	DelayCheckMac     time.Duration // default DefaultDelayCheckMac (700 ms)
	DelaySetupHelper  time.Duration // default DefaultDelaySetupHelper
	DelayOpenHelper   time.Duration // default DefaultDelayOpenHelper
	DelayWaitForModel time.Duration // default DefaultDelayWaitForModel (1.2 s)
	DelayWireAlma     time.Duration // default DefaultDelayWireAlma
	DelayProve        time.Duration // default DefaultDelayProve

	// Failure toggles for the failure-card path.
	FailCheckMac     bool
	FailSetupHelper  bool
	FailOpenHelper   bool
	FailWaitForModel bool
	FailWireAlma     bool
	FailProve        bool

	readyAt    map[string]time.Time
	errs       map[string]error
	completed  bool
	almaOpened bool
}

func (s *Sim) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Sim) delay(d, def time.Duration) time.Duration {
	if d != 0 {
		return d
	}
	return def
}

// run records that the named step finishes at now+delay with err.
func (s *Sim) run(name string, d, def time.Duration, err error, now time.Time) error {
	if s.readyAt == nil {
		s.readyAt = make(map[string]time.Time)
		s.errs = make(map[string]error)
	}
	s.readyAt[name] = now.Add(s.delay(d, def))
	s.errs[name] = err
	return err
}

// Ready reports whether the named step's simulated delay has elapsed.
func (s *Sim) Ready(name string, now time.Time) bool {
	at, ok := s.readyAt[name]
	return ok && !now.Before(at)
}

// Err returns the recorded error for a finished step (nil if none or if it
// has not finished yet).
func (s *Sim) Err(name string, now time.Time) error {
	if !s.Ready(name, now) {
		return nil
	}
	return s.errs[name]
}

// CheckMac implements flow.Backend.
func (s *Sim) CheckMac(ctx context.Context) error {
	return s.run(CheckMac, s.DelayCheckMac, DefaultDelayCheckMac, errIf(s.FailCheckMac), s.now())
}

// SetupHelper implements flow.Backend.
func (s *Sim) SetupHelper(ctx context.Context) error {
	return s.run(SetupHelper, s.DelaySetupHelper, DefaultDelaySetupHelper, errIf(s.FailSetupHelper), s.now())
}

// OpenHelperWindow implements flow.Backend.
func (s *Sim) OpenHelperWindow(ctx context.Context) error {
	return s.run(OpenHelperWin, s.DelayOpenHelper, DefaultDelayOpenHelper, errIf(s.FailOpenHelper), s.now())
}

// WaitForModel implements flow.Backend.
func (s *Sim) WaitForModel(ctx context.Context) error {
	return s.run(WaitModel, s.DelayWaitForModel, DefaultDelayWaitForModel, errIf(s.FailWaitForModel), s.now())
}

// WireAlma implements flow.Backend.
func (s *Sim) WireAlma(ctx context.Context) error {
	return s.run(WireAlma, s.DelayWireAlma, DefaultDelayWireAlma, errIf(s.FailWireAlma), s.now())
}

// Prove implements flow.Backend. A successful Prove marks setup completed.
func (s *Sim) Prove(ctx context.Context) error {
	err := s.run(Prove, s.DelayProve, DefaultDelayProve, errIf(s.FailProve), s.now())
	if err == nil {
		s.completed = true
	}
	return err
}

// OpenAlma implements flow.Backend: it only records that Alma was opened.
func (s *Sim) OpenAlma() {
	s.almaOpened = true
}

// AlmaOpened reports whether OpenAlma was called (test aid; no side effects).
func (s *Sim) AlmaOpened() bool { return s.almaOpened }

// Completed implements flow.Backend.
func (s *Sim) Completed() bool { return s.completed }

// MarkCompleted seeds the completed flag (e.g. loaded from persisted state).
func (s *Sim) MarkCompleted() { s.completed = true }

func errIf(b bool) error {
	if b {
		return errSimulated
	}
	return nil
}

type simError string

func (e simError) Error() string { return string(e) }

const errSimulated = simError("simulated failure")
