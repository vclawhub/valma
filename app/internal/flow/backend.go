package flow

import "context"

// Backend performs the real work behind each wizard step. The wizard UI is
// driven purely by the flow state machine; a Backend (initially the sim
// package) provides the step outcomes. Contexts carry cancellation: a
// cancelled context aborts the step with its error.
type Backend interface {
	// CheckMac verifies Alma.app is installed and the Mac is supported
	// (wizard step 2, "Checking your Mac").
	CheckMac(ctx context.Context) error
	// SetupHelper downloads and installs the helper and starts it
	// (wizard step 3).
	SetupHelper(ctx context.Context) error
	// OpenHelperWindow opens the helper's provider-settings window so the
	// user can paste their key (wizard step 4).
	OpenHelperWindow(ctx context.Context) error
	// WaitForModel blocks until the configured provider answers a probe,
	// i.e. the model is connected (wizard step 4, after OpenHelperWindow).
	WaitForModel(ctx context.Context) error
	// WireAlma points the installed Alma app at the running helper.
	WireAlma(ctx context.Context) error
	// Prove runs a final end-to-end check that setup works.
	Prove(ctx context.Context) error
	// OpenAlma launches the Alma app ("Open Alma and start chatting").
	OpenAlma()
	// Completed reports whether a previous setup ever finished (drives the
	// landing screen's completed state).
	Completed() bool
}
