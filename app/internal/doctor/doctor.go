// Package doctor executes Valma's doctor gates — the embedded copy of
// docs/gates.json served by internal/pin.Gates() — and reports one result
// per gate. Gates are read-only: they observe the system but never install,
// restart, write, or capture secret material.
//
// Probe strategy: every current gate is evaluated NATIVELY (no shell, no
// fragment parsing), per gate:
//
//	alma-api       net/http GET on the Alma API URL (gates.json's
//	               `curl -m 3 -sf` parity: 3s bound, ok iff 2xx).
//	magpie-cli     MAGPIE_BIN resolution only — exec.LookPath("magpie"),
//	               then the stable ~/.local/bin/magpie install location,
//	               with an executable-file check. Mirrors `[[ -n $MAGPIE_BIN ]]`.
//	magpie-daemon  exec of the resolved magpie bin: `daemon status`,
//	               ok iff exit 0. Output is discarded: `daemon status`
//	               prints the tokenized web-UI URL, which must never reach
//	               the report or the log.
//	gateway-up     net/http GET on the gateway /v1/models URL (3s bound, 2xx).
//	model-catalog  exec `magpie models`, ok iff stdout contains MODEL
//	               (the shell gate's `grep -q "$MODEL"` parity). Only
//	               stdout is captured — model listings are not secret.
//	default-model  exec `alma config get chat.defaultModel`, ok iff the
//	               trimmed stdout equals "magpie:"+MODEL.
//	alma-pin       ALMA_BIN non-empty and the first MAJOR.MINOR.PATCH triple
//	               in `alma --version` stdout is the pinned build OR
//	               NEWER (Alma self-updates; see versionAtLeast).
//
// If a future gates.json entry cannot be probed natively, the unknown-ID
// fallback shells out via `bash -c` with MAGPIE_BIN/ALMA_BIN/MODEL/ALMA_PIN
// exported — the exact environment the wizard.sh doctor fragments document —
// so new gates are evaluated rather than silently passing. No current gate
// uses the fallback.
//
// Bounds: HTTP probes get 3s (curl -m 3 parity), subprocess probes 5s.
// Gates run concurrently and report in file order, so a full run finishes
// in ~5s worst case even when every probe hangs — well under the 15s
// no-hang budget for `valma -doctor`.
//
// No secrets: gate results carry only ok/detail — status codes, exit
// statuses, resolved paths, model ids — never captured command output
// beyond those three safe probes, and never provider keys or Magpie's
// tokenized URLs.
package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vclawhub/valma/app/internal/pin"
)

// Probe bounds. httpTimeout matches gates.json's `curl -m 3`; execTimeout
// is the per-subprocess bound (5s) from the S2b acceptance budget; ioGrace
// bounds the wait for inherited pipes after a killed process exits (a CLI
// that spawned its own children must not hold the gate past its bound).
const (
	httpTimeout = 3 * time.Second
	execTimeout = 5 * time.Second
	ioGrace     = 500 * time.Millisecond
)

// Default probe URLs, overridable via Options for tests (httptest on
// loopback only).
const (
	DefaultAlmaAPIURL = "http://127.0.0.1:23001/api/settings"
	DefaultGatewayURL = "http://127.0.0.1:3425/v1/models"
)

// Options configures a doctor run. Empty fields fall back to the
// production defaults; AlmaAPIURL/GatewayURL exist so tests can inject an
// httptest.Server URL instead of probing the real local ports.
type Options struct {
	// AlmaAPIURL overrides the alma-api probe URL
	// (default http://127.0.0.1:23001/api/settings).
	AlmaAPIURL string
	// GatewayURL overrides the gateway-up probe URL
	// (default http://127.0.0.1:3425/v1/models).
	GatewayURL string
	// Timeout bounds each subprocess probe; 0 means 5s.
	Timeout time.Duration
}

// GateResult is the outcome of one doctor gate.
type GateResult struct {
	ID      string // gates.json id, e.g. "gateway-up"
	Title   string // gates.json title, with $MODEL/$ALMA_PIN expanded
	OK      bool
	Detail  string // ok: path/status; failed: cause. Never secret material.
	FixHint string // gates.json fix_hint, verbatim
}

// Report is a full doctor run: one GateResult per gates.json gate, in file
// order.
type Report struct {
	Gates []GateResult
}

// AllOK reports whether every gate passed.
func (r Report) AllOK() bool {
	for _, g := range r.Gates {
		if !g.OK {
			return false
		}
	}
	return true
}

// PlainText renders the aligned text report used by `valma -doctor` and
// the "Copy report for my helper" support channel. It contains only gate
// outcomes — no keys, no tokens.
func (r Report) PlainText() string {
	w := 0
	pass := 0
	for _, g := range r.Gates {
		if len(g.Title) > w {
			w = len(g.Title)
		}
		if g.OK {
			pass++
		}
	}
	var b strings.Builder
	b.WriteString("Valma setup check\n")
	for _, g := range r.Gates {
		mark := "✗"
		if g.OK {
			mark = "✓"
		}
		fmt.Fprintf(&b, "  %s %-*s", mark, w, g.Title)
		if g.Detail != "" {
			fmt.Fprintf(&b, " — %s", g.Detail)
		}
		b.WriteString("\n")
		if !g.OK && g.FixHint != "" {
			fmt.Fprintf(&b, "      fix: %s\n", g.FixHint)
		}
	}
	fmt.Fprintf(&b, "\n%d/%d checks passed\n", pass, len(r.Gates))
	return b.String()
}

// probeEnv carries the once-per-run bin resolution and the subprocess
// environment (MAGPIE_BIN/ALMA_BIN/MODEL/ALMA_PIN, the variables gates.json
// documents).
type probeEnv struct {
	magpieBin string
	almaBin   string
	model     string
	almaPin   string
	environ   []string
}

func newProbeEnv() probeEnv {
	e := probeEnv{
		magpieBin: resolveBin("magpie"),
		almaBin:   resolveBin("alma"),
		model:     pin.Model(),
		almaPin:   pin.AlmaVersion(),
	}
	e.environ = append(os.Environ(),
		"MAGPIE_BIN="+e.magpieBin,
		"ALMA_BIN="+e.almaBin,
		"MODEL="+e.model,
		"ALMA_PIN="+e.almaPin,
	)
	return e
}

// expand substitutes the gates.json shell variables a title may carry
// ("model in catalog: $MODEL") with their resolved values.
func (e probeEnv) expand(s string) string {
	s = strings.ReplaceAll(s, "$MODEL", e.model)
	s = strings.ReplaceAll(s, "$ALMA_PIN", e.almaPin)
	return s
}

// resolveBin mirrors wizard.sh's resolution: PATH first, then the stable
// ~/.local/bin install location, requiring an executable regular file.
// Returns "" when the CLI is absent.
func resolveBin(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(home, ".local", "bin", name)
	if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
		return p
	}
	return ""
}

// Run executes every gate from pin.Gates() (embedded docs/gates.json) in
// file order. Gates probe concurrently; results come back in file order.
// The returned report is always complete: a gate that cannot run fails
// with a Detail, it never hangs (per-gate bounds above).
func Run(ctx context.Context, opts Options) Report {
	if opts.AlmaAPIURL == "" {
		opts.AlmaAPIURL = DefaultAlmaAPIURL
	}
	if opts.GatewayURL == "" {
		opts.GatewayURL = DefaultGatewayURL
	}
	if opts.Timeout <= 0 {
		opts.Timeout = execTimeout
	}

	gates, err := pin.Gates()
	if err != nil {
		// The gate list is embedded; a parse failure is a build/packaging
		// bug, surfaced as one failed gate rather than a panic.
		return Report{Gates: []GateResult{{
			ID: "gates", Title: "doctor gate list", Detail: err.Error(),
		}}}
	}

	env := newProbeEnv()
	results := make([]GateResult, len(gates))
	var wg sync.WaitGroup
	wg.Add(len(gates))
	for i := range gates {
		go func(i int) {
			defer wg.Done()
			results[i] = probe(ctx, gates[i], opts, env)
		}(i)
	}
	wg.Wait()
	return Report{Gates: results}
}

// probe evaluates one gate by ID. Each branch documents why the native
// probe is equivalent to the gates.json shell fragment.
func probe(ctx context.Context, g pin.Gate, opts Options, env probeEnv) GateResult {
	res := GateResult{ID: g.ID, Title: env.expand(g.Title), FixHint: env.expand(g.FixHint)}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	switch g.ID {
	case "alma-api":
		res.OK, res.Detail = probeURL(ctx, opts.AlmaAPIURL)
	case "gateway-up":
		res.OK, res.Detail = probeURL(ctx, opts.GatewayURL)
	case "magpie-cli":
		if env.magpieBin == "" {
			res.Detail = "magpie not found on PATH or in ~/.local/bin"
		} else {
			res.OK, res.Detail = true, env.magpieBin
		}
	case "magpie-daemon":
		res.OK, res.Detail = runStatus(ctx, env, opts.Timeout, env.magpieBin, "daemon", "status")
	case "model-catalog":
		if env.magpieBin == "" {
			res.Detail = "magpie not found on PATH or in ~/.local/bin"
			break
		}
		out, err := runCapture(ctx, env, env.magpieBin, "models")
		switch {
		case err != nil:
			res.Detail = runErrDetail(ctx, opts.Timeout, "magpie models", err)
		case strings.Contains(out, env.model):
			res.OK = true
		default:
			res.Detail = fmt.Sprintf("%s not listed in magpie models output", env.model)
		}
	case "default-model":
		if env.almaBin == "" {
			res.Detail = "alma CLI not found"
			break
		}
		out, err := runCapture(ctx, env, env.almaBin, "config", "get", "chat.defaultModel")
		want := "magpie:" + env.model
		switch {
		case err != nil:
			res.Detail = runErrDetail(ctx, opts.Timeout, "alma config get chat.defaultModel", err)
		case strings.TrimSpace(out) == want:
			res.OK = true
		default:
			res.Detail = fmt.Sprintf("chat.defaultModel = %q, want %q",
				strings.TrimSpace(out), want)
		}
	case "alma-pin":
		if env.almaBin == "" {
			res.Detail = "alma CLI not found"
			break
		}
		out, err := runCapture(ctx, env, env.almaBin, "--version")
		switch {
		case err != nil:
			res.Detail = runErrDetail(ctx, opts.Timeout, "alma --version", err)
		default:
			// Only the parsed triple reaches Detail, never raw stdout.
			switch found := firstVersion(out); {
			case found == "":
				res.Detail = "could not read Alma version from `alma --version`"
			case versionAtLeast(found, env.almaPin):
				res.OK = true
			default:
				res.Detail = fmt.Sprintf("Alma %s is older than the pinned %s", found, env.almaPin)
			}
		}
	default:
		// Unknown gate id: evaluate the shell fragment read-only so a
		// future gates.json gate still gets a real verdict (see package
		// comment). MAGPIE_BIN/ALMA_BIN/MODEL/ALMA_PIN are exported.
		res.OK, res.Detail = runShell(ctx, opts.Timeout, g.Check, env.environ)
	}
	return res
}

// probeURL is the native equivalent of `curl -m 3 -sf URL`: GET, 3s bound,
// ok iff 2xx. Response bodies are drained and discarded.
func probeURL(ctx context.Context, rawURL string) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false, err.Error()
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err // "connection refused" not the wrapped request line
		}
		return false, err.Error()
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, ""
	}
	return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

// runStatus runs a subprocess and judges it on exit status alone; all
// output is discarded (daemon status prints the tokenized web URL).
func runStatus(ctx context.Context, env probeEnv, bound time.Duration, bin string, args ...string) (bool, string) {
	if bin == "" {
		return false, "magpie not found on PATH or in ~/.local/bin"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env.environ
	cmd.WaitDelay = ioGrace
	if err := cmd.Run(); err != nil {
		return false, runErrDetail(ctx, bound, strings.Join(args, " "), err)
	}
	return true, ""
}

// runCapture runs a subprocess and returns its stdout (stderr discarded).
// Only used for the three probes whose stdout is safe to inspect.
func runCapture(ctx context.Context, env probeEnv, bin string, args ...string) (string, error) {
	if bin == "" {
		return "", errors.New("CLI not found")
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env.environ
	cmd.Stdout = &out
	cmd.WaitDelay = ioGrace
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return out.String(), nil
}

// runErrDetail renders a subprocess failure without captured output: the
// command name, the exit status or the timeout — never stdout/stderr.
func runErrDetail(ctx context.Context, bound time.Duration, name string, err error) string {
	// A bound-exceeded subprocess comes back as an ExitError ("signal:
	// killed"), not a wrapped context error — judge by the ctx state.
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return fmt.Sprintf("%s timed out (%s bound)", name, bound)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return fmt.Sprintf("%s: exit status %d", name, exitErr.ExitCode())
	}
	return fmt.Sprintf("%s: %v", name, err)
}

// runShell is the fallback for gate ids this package has no native probe
// for: the fragment is evaluated read-only via bash -c with the documented
// environment. Output is discarded; only the exit status is reported.
func runShell(ctx context.Context, bound time.Duration, check string, environ []string) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", check)
	cmd.Env = environ
	if err := cmd.Run(); err != nil {
		return false, runErrDetail(ctx, bound, check, err)
	}
	return true, ""
}
