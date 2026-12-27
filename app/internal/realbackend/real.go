// Package realbackend implements flow.Backend against the live helper
// lane: the magpie CLI/daemon (driven through internal/helper Lane) and
// the installed Alma app's CLI. It is the `-live` counterpart of the sim
// backend — `go run .` keeps using sim so tests and previews stay
// hermetic.
//
// Wiring ownership is magpie's (build-sprints §S4): the app calls
// `magpie alma <model>` and reads `alma config get chat.defaultModel`;
// it never writes Alma's API state directly. The one human step is the
// provider key: it is pasted into Magpie's own UI — never into this
// process — and WaitForModel polls the model catalog until it appears.
//
// Bounds follow internal/doctor: every subprocess gets a context bound
// with WaitDelay (5s default) so a CLI that spawns children cannot hold
// a step past its bound. No secrets: the only captured stdout is
// `--version`, `models`, `config get` and thread messages — provider
// keys and Magpie's tokenized URLs are never read or logged.
package realbackend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/vclawhub/valma/app/internal/helper"
	"github.com/vclawhub/valma/app/internal/pin"
)

// Bounds and pacing (doctor parity defaults; all injectable via fields).
const (
	// DefaultExecBound is the per-subprocess bound (doctor's 5s) with
	// WaitDelay grace so spawned children cannot hold a step open.
	DefaultExecBound = 5 * time.Second
	// ioGrace bounds the wait for inherited pipes after a killed
	// process exits.
	ioGrace = 500 * time.Millisecond
	// DefaultPollInterval is the WaitForModel catalog poll cadence.
	DefaultPollInterval = 500 * time.Millisecond
	// DefaultKeyTimeout is how long WaitForModel waits for the human to
	// paste their provider key — THE one human step.
	DefaultKeyTimeout = 180 * time.Second
	// DefaultProveTimeout bounds the whole prove round-trip.
	DefaultProveTimeout = 150 * time.Second
	// threadWaitTimeout is the `alma thread wait --timeout` value.
	threadWaitTimeout = "120"
	// Marker is the exact word the prove round-trip asks Alma to reply
	// with (installer parity: ProveRoundTrip).
	Marker = "ALMA_MAGPIE_OK"
)

// ErrKeyTimeout marks WaitForModel's deadline: the model never appeared in
// magpie's catalog within KeyTimeout. errors.Is lets the UI show the
// key-step fix hint.
var ErrKeyTimeout = errors.New("timed out waiting for the model")

// Real is the live flow.Backend. Zero-value fields fall back to the
// production defaults; tests override them (fake CLIs on PATH, tiny
// bounds).
type Real struct {
	// Lane drives the magpie helper lane (Resolve + EnsureDaemon).
	// nil means a default Lane (production stable paths/ports).
	Lane *helper.Lane
	// Model is the wired model id; empty means pin.Model().
	Model string
	// ExecBound bounds each subprocess; 0 means 5s.
	ExecBound time.Duration
	// KeyTimeout bounds WaitForModel; 0 means 180s.
	KeyTimeout time.Duration
	// ProveTimeout bounds the prove round-trip; 0 means 150s.
	ProveTimeout time.Duration
	// PollInterval is the WaitForModel poll cadence; 0 means 500ms.
	PollInterval time.Duration
	// Now drives the WaitForModel deadline decision (injectable for
	// tests); nil means time.Now. In-flight IO is bounded by contexts,
	// not by the clock.
	Now func() time.Time

	completed bool // set after a successful Prove; persisted in S5

	// AlmaVersion is the --version output of the last successful CheckMac
	// (safe to surface: a version string, never secret).
	AlmaVersion string
}

// CheckMac verifies the alma CLI is installed and answers --version
// (wizard step 2). Errors carry the fix hint.
func (r *Real) CheckMac(ctx context.Context) error {
	bin := almaBin()
	if bin == "" {
		return errors.New("alma CLI not found — install or open Alma (https://alma.now), then try again")
	}
	out, err := r.run(ctx, "alma --version", bin, "--version")
	if err != nil {
		return fmt.Errorf("alma --version failed — reinstall Alma to the pinned build (see pin.json): %v", err)
	}
	r.AlmaVersion = strings.TrimSpace(out)
	return nil
}

// SetupHelper resolves and installs the magpie helper, then waits for its
// gateway (wizard step 3) — all through the lane.
func (r *Real) SetupHelper(ctx context.Context) error {
	if _, err := r.lane().Resolve(); err != nil {
		return err
	}
	return r.lane().EnsureDaemon(ctx)
}

// OpenHelperWindow opens Magpie's web UI in the default browser (wizard
// step 4, first button).
func (r *Real) OpenHelperWindow(ctx context.Context) error {
	if _, err := r.run(ctx, "open "+pin.GatewayWeb(), "open", pin.GatewayWeb()); err != nil {
		return err
	}
	return nil
}

// WaitForModel polls the magpie model catalog for the exact Model token —
// THE one human step: the user pastes their provider key into Magpie's own
// UI. Polls every PollInterval (default 500ms) until KeyTimeout (default
// 180s); deadline → an error wrapping ErrKeyTimeout with the fix hint.
func (r *Real) WaitForModel(ctx context.Context) error {
	bin, err := r.lane().Resolve()
	if err != nil {
		return err
	}
	model := r.model()
	bound := r.keyTimeout()
	deadline := r.now().Add(bound)
	pctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	for {
		out, err := r.run(pctx, "magpie models", bin, "models")
		if err == nil && hasExactToken(out, model) {
			return nil
		}
		if pctx.Err() != nil || !r.now().Before(deadline) {
			return fmt.Errorf("%w: model %s never appeared in magpie's catalog — enter your provider key in Magpie's web page (magpie daemon status prints the page URL)", ErrKeyTimeout, model)
		}
		select {
		case <-pctx.Done():
			return fmt.Errorf("%w: model %s never appeared in magpie's catalog — enter your provider key in Magpie's web page (magpie daemon status prints the page URL)", ErrKeyTimeout, model)
		case <-time.After(r.pollInterval()):
		}
	}
}

// WireAlma points Alma at the helper, staying on magpie's own CLI: runs
// `magpie alma <model>` (30s bound), then verifies
// `alma config get chat.defaultModel` (5s bound) equals magpie:<model> —
// a verification failure is a WireAlma error with the fix hint (wizard.sh
// stage-5 parity). It never writes Alma's API state directly.
func (r *Real) WireAlma(ctx context.Context) error {
	bin, err := r.lane().Resolve()
	if err != nil {
		return err
	}
	model := r.model()
	if _, err := r.run(ctx, "magpie alma "+model, bin, "alma", model); err != nil {
		return fmt.Errorf("magpie alma %s failed: %v", model, err)
	}
	ab := almaBin()
	if ab == "" {
		return errors.New("alma CLI not found — install or open Alma (https://alma.now), then try again")
	}
	out, err := r.run(ctx, "alma config get chat.defaultModel", ab, "config", "get", "chat.defaultModel")
	if err != nil {
		return fmt.Errorf("alma config get chat.defaultModel failed: %v", err)
	}
	want := "magpie:" + model
	if got := strings.TrimSpace(out); got != want {
		return fmt.Errorf("chat.defaultModel = %q, want %q — run: magpie alma %s", got, want, model)
	}
	return nil
}

// Prove sends one real round-trip through Alma → magpied → provider
// (installer ProveRoundTrip parity): spawn an Alma thread asking for the
// exact Marker word, wait for the reply, grep the thread messages. On
// success the completed flag is set (surfaced by Completed). The marker
// is the only content surfaced — never surrounding thread text.
func (r *Real) Prove(ctx context.Context) error {
	ab := almaBin()
	if ab == "" {
		return errors.New("alma CLI not found — install or open Alma (https://alma.now), then try again")
	}
	pctx, cancel := context.WithTimeout(ctx, r.proveTimeout())
	defer cancel()

	out, err := r.run(pctx, "alma thread spawn", ab, "thread", "spawn", "Valma check",
		"Reply with exactly this one word and nothing else: "+Marker)
	if err != nil {
		return fmt.Errorf("alma thread spawn failed: %v", err)
	}
	tid := lastLine(out)
	if tid == "" {
		return errors.New("alma thread spawn printed no thread id")
	}
	// A wait that gives up (model slow) must not abort the proof: read
	// messages anyway, installer parity.
	_, _ = r.run(pctx, "alma thread wait", ab, "thread", "wait", tid, "--timeout", threadWaitTimeout)
	msgs, err := r.run(pctx, "alma thread messages", ab, "thread", "messages", tid, "5")
	if err != nil || !strings.Contains(msgs, Marker) {
		return fmt.Errorf("round-trip did not answer with %s — check the model is wired (magpie alma) and try again: %v", Marker, err)
	}
	r.completed = true
	return nil
}

// OpenAlma launches the Alma app (`open -a Alma`, 5s bound). Errors are
// unavoidable to surface here (no error return in the interface); the
// landing CTA is a best-effort launch.
func (r *Real) OpenAlma() {
	_, _ = r.run(context.Background(), "open -a Alma", "open", "-a", "Alma")
}

// Completed reports whether a previous Prove ever succeeded (in-memory
// for now; persisted in S5).
func (r *Real) Completed() bool { return r.completed }

// MarkCompleted seeds the completed flag (e.g. loaded from persisted
// state in S5).
func (r *Real) MarkCompleted() { r.completed = true }

// ---------------------------------------------------------------------------
// plumbing

// lane returns the injected lane or a default one.
func (r *Real) lane() *helper.Lane {
	if r.Lane != nil {
		return r.Lane
	}
	return &helper.Lane{}
}

func (r *Real) model() string {
	if r.Model != "" {
		return r.Model
	}
	return pin.Model()
}

func (r *Real) execBound() time.Duration {
	if r.ExecBound > 0 {
		return r.ExecBound
	}
	return DefaultExecBound
}

func (r *Real) keyTimeout() time.Duration {
	if r.KeyTimeout > 0 {
		return r.KeyTimeout
	}
	return DefaultKeyTimeout
}

func (r *Real) proveTimeout() time.Duration {
	if r.ProveTimeout > 0 {
		return r.ProveTimeout
	}
	return DefaultProveTimeout
}

func (r *Real) pollInterval() time.Duration {
	if r.PollInterval > 0 {
		return r.PollInterval
	}
	return DefaultPollInterval
}

func (r *Real) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// run executes argv under a context bound with WaitDelay grace (doctor
// parity) and returns stdout. Only safe-to-inspect output reaches here;
// failures render as command name + exit status/timeout, never captured
// output.
func (r *Real) run(ctx context.Context, name string, argv ...string) (string, error) {
	bctx, cancel := context.WithTimeout(ctx, r.execBound())
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(bctx, argv[0], argv[1:]...) //nolint:gosec // argv is our own pinned CLI invocations
	cmd.Stdout = &out
	cmd.WaitDelay = ioGrace
	if err := cmd.Run(); err != nil {
		return "", errors.New(errDetail(bctx, r.execBound(), name, err))
	}
	return out.String(), nil
}

// almaBin resolves the alma CLI (doctor parity): PATH first, then the
// stable ~/.local/bin install location, requiring an executable file.
func almaBin() string {
	if p, err := exec.LookPath("alma"); err == nil {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(home, ".local", "bin", "alma")
	if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
		return p
	}
	return ""
}

// hasExactToken reports whether any whitespace-delimited line of out is
// exactly model (installer modelListed parity).
func hasExactToken(out, model string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == model {
			return true
		}
	}
	return false
}

// lastLine returns the final non-empty trimmed line of s (installer
// parity — the thread id is `thread spawn`'s last output line).
func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// errDetail renders a subprocess failure without captured output (doctor
// parity): command name plus exit status or timeout.
func errDetail(ctx context.Context, bound time.Duration, name string, err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return fmt.Sprintf("%s timed out (%s bound)", name, bound)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return fmt.Sprintf("%s: exit status %d", name, exitErr.ExitCode())
	}
	return fmt.Sprintf("%s: %v", name, err)
}
