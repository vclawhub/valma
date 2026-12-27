// Package helper drives Valma's magpie helper lane (S3a): resolving the
// pinned CLI, installing the daemon, and snapshotting its status. It ports
// the installer's reference semantics (installer/internal/steps: magpieBin,
// InstallMagpie's skip-if >= pin, StartDaemon's install + gateway poll)
// into structured, bounded methods the wizard steps can call per gate row
// (magpie-cli / magpie-daemon / gateway-up).
//
// Distribution rule — bundled-or-existing, never fetched: the app ships the
// pinned headless magpie CLI inside the bundle (Contents/Helpers/magpie,
// build-sprints §0.1 ownership table) and installs from that bundled copy;
// the installer — not the app — may fetch upstream at its pin. So the
// runtime lane has no unpinned curl|sh path by construction: it reuses what
// is already on disk (stable path, app bundle) and falls back to PATH only
// for dev workstations where the installer already manages magpie.
//
// Bounds and secrets follow internal/doctor: subprocess probes get 5s with
// WaitDelay so a CLI that spawns children cannot hold the lane past its
// bound; URL probes get 3s (`curl -m 3` parity). `daemon status` output is
// discarded — it prints the tokenized web-UI URL. The only captured stdout
// is `--version` (a version string, never secret).
package helper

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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vclawhub/valma/app/internal/pin"
)

// Probe bounds (doctor parity) and lane pacing.
const (
	execBound  = 5 * time.Second        // per-subprocess bound
	httpBound  = 3 * time.Second        // per-URL probe bound (`curl -m 3` parity)
	ioGrace    = 500 * time.Millisecond // pipe grace after a killed process exits
	pollPeriod = 500 * time.Millisecond // gateway poll cadence
	waitBound  = 20 * time.Second       // EnsureDaemon gateway wait
)

// DaemonStatus is one bounded snapshot of the helper lane, one field per
// doctor gate row this lane owns (magpie-daemon, gateway-up, web UI).
type DaemonStatus struct {
	Installed bool   // `magpie daemon status` exits 0
	GatewayUp bool   // GET <GatewayURL>/v1/models answers 2xx
	WebUp     bool   // the web server answers at WebURL (any response)
	Version   string // `magpie --version`, trimmed
}

// OK reports the minimal wired state: daemon installed and gateway
// answering. `valma -helper-status` exits on it.
func (s DaemonStatus) OK() bool { return s.Installed && s.GatewayUp }

// Lane configures the magpie helper lane. Zero fields fall back to the
// production defaults; tests override them (httptest loopback URLs, temp
// paths, tiny bounds).
type Lane struct {
	// GatewayURL is the magpied gateway base URL (default
	// pin.GatewayBase(), http://127.0.0.1:3425); /v1/models is appended
	// for probes.
	GatewayURL string
	// WebURL is the magpie web UI base URL (default pin.GatewayWeb(),
	// http://127.0.0.1:3430).
	WebURL string
	// StablePath is the stable install location (default $HOME/Library/
	// Application Support/Valma/bin/magpie).
	StablePath string
	// BundledPath is the pinned helper shipped inside the app bundle
	// (default auto-detect: <exe dir>/Resources/magpie, then
	// ./Resources/magpie for dev runs).
	BundledPath string
	// Now drives deadline decisions in pollGateway (injectable for
	// tests); nil means time.Now. In-flight IO is bounded by contexts,
	// not by the clock.
	Now func() time.Time
	// ExecBound bounds each magpie subprocess; 0 means 5s.
	ExecBound time.Duration
	// HTTPBound bounds each URL probe; 0 means 3s.
	HTTPBound time.Duration
	// PollInterval is the gateway poll cadence; 0 means 500ms.
	PollInterval time.Duration
	// WaitBound bounds the EnsureDaemon gateway wait; 0 means 20s.
	WaitBound time.Duration
}

// Resolve locates — and when the app bundle ships the helper, installs —
// the magpie CLI, in installer order (steps.go magpieBin + InstallMagpie
// skip logic):
//
//  1. StablePath when it already holds an executable magpie at the pinned
//     version or newer (`--version`, semverAtLeast parity).
//  2. BundledPath — the pinned copy shipped in the app bundle — copied to
//     StablePath (binary 0755; Valma root 0700, bin dir 0755) and returned.
//     The bundle is built from the pinned submodule, so its copy is trusted
//     without a version check; copying also heals a stale StablePath.
//  3. exec.LookPath fallback (installer-managed magpie on dev machines).
//
// Resolve never touches the network (see package comment): a distributed
// Valma installs its helper offline from the bundle. Returns an error when
// no candidate qualifies.
func (l *Lane) Resolve() (string, error) {
	bin, source := l.locate()
	if bin == "" {
		return "", errors.New("magpie CLI not found: nothing usable at the stable path, in the app bundle, or on PATH")
	}
	if source == "bundled" {
		stable := l.stablePath()
		if stable == "" {
			return bin, nil // no stable location to install into; drive the bundle in place
		}
		if err := installBundled(bin, stable); err != nil {
			return "", err
		}
		return stable, nil
	}
	return bin, nil
}

// locate finds the lane's magpie WITHOUT side effects: fresh stable, then
// bundled copy, then PATH — Resolve's order minus the install copy. Status
// uses it so a read-only snapshot never writes.
func (l *Lane) locate() (bin, source string) {
	if stable := l.stablePath(); stable != "" && execFile(stable) {
		if ver, err := l.versionOf(stable); err == nil && semverAtLeast(ver, pin.MagpieVersion()) {
			return stable, "stable"
		}
	}
	if b := l.bundledPath(); b != "" {
		return b, "bundled"
	}
	if p, err := exec.LookPath("magpie"); err == nil {
		return p, "path"
	}
	return "", ""
}

// EnsureDaemon brings the daemon up, mirroring the installer's StartDaemon:
// `daemon status` (judged on exit status, output discarded — it prints the
// tokenized web URL); when that fails, `daemon install --web` (launchd,
// survives reboot); then poll the gateway /v1/models until it answers 2xx
// (500ms cadence, 20s bound, ctx-bounded).
func (l *Lane) EnsureDaemon(ctx context.Context) error {
	bin, err := l.Resolve()
	if err != nil {
		return err
	}
	if l.run(ctx, bin, "daemon", "status") == nil {
		return nil // already running
	}
	// Error text is already precise ("magpie daemon install --web: exit
	// status 1" / "… timed out (5s bound)").
	if err := l.run(ctx, bin, "daemon", "install", "--web"); err != nil {
		return err
	}
	return l.pollGateway(ctx)
}

// Status snapshots the lane. Probes run concurrently under doctor-grade
// bounds, so the whole snapshot finishes in one exec bound (~5s) worst
// case — never a hang — and never writes: resolution goes through locate.
func (l *Lane) Status(ctx context.Context) DaemonStatus {
	var s DaemonStatus
	bin, _ := l.locate()
	if bin == "" {
		return s // no helper anywhere; every probe would fail the same way
	}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); s.Installed = l.run(ctx, bin, "daemon", "status") == nil }()
	go func() { defer wg.Done(); s.Version, _ = l.versionOf(bin) }()
	go func() { defer wg.Done(); s.GatewayUp, _ = probeURL(ctx, l.gatewayModelsURL(), l.httpBound()) }()
	go func() { defer wg.Done(); s.WebUp, _ = webUp(ctx, l.webURL(), l.httpBound()) }()
	wg.Wait()
	return s
}

// pollGateway GETs <GatewayURL>/v1/models until it answers 2xx, the wait
// bound (default 20s) expires, or ctx is done. now() drives the deadline
// decision (injectable for tests); the wait context bounds in-flight
// probes so a silent gateway cannot stretch one request past the bound.
func (l *Lane) pollGateway(ctx context.Context) error {
	models := l.gatewayModelsURL()
	bound := l.waitBound()
	deadline := l.now().Add(bound)
	wctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	var last string
	for {
		ok, detail := probeURL(wctx, models, l.httpBound())
		if ok {
			return nil
		}
		last = detail
		if wctx.Err() != nil || !l.now().Before(deadline) {
			return fmt.Errorf("gateway %s did not answer within %s: %s", models, bound, last)
		}
		select {
		case <-wctx.Done():
			return fmt.Errorf("gateway %s did not answer within %s: %s", models, bound, last)
		case <-time.After(l.pollInterval()):
		}
	}
}

// run executes a magpie subprocess under the exec bound and judges it on
// exit status alone; all output is discarded (daemon status prints the
// tokenized web-UI URL — never captured, doctor parity).
func (l *Lane) run(ctx context.Context, bin string, args ...string) error {
	bctx, cancel := context.WithTimeout(ctx, l.execBound())
	defer cancel()
	cmd := exec.CommandContext(bctx, bin, args...)
	cmd.WaitDelay = ioGrace
	if err := cmd.Run(); err != nil {
		return errors.New(errDetail(bctx, l.execBound(), "magpie "+strings.Join(args, " "), err))
	}
	return nil
}

// versionOf returns `magpie --version` stdout, trimmed. Version strings are
// safe to capture (doctor's alma-pin parity); everything else magpie prints
// (tokenized URLs) stays discarded.
func (l *Lane) versionOf(bin string) (string, error) {
	vctx, cancel := context.WithTimeout(context.Background(), l.execBound())
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(vctx, bin, "--version")
	cmd.Stdout = &out
	cmd.WaitDelay = ioGrace
	if err := cmd.Run(); err != nil {
		return "", errors.New(errDetail(vctx, l.execBound(), "magpie --version", err))
	}
	return strings.TrimSpace(out.String()), nil
}

// installBundled copies the bundled pinned helper to the stable install
// location with the app layout's permissions — Valma root private to the
// user (0700), bin dir traversable (0755), binary executable (0755).
func installBundled(bundled, stable string) error {
	valmaDir := filepath.Dir(filepath.Dir(stable)) // …/Valma
	if err := os.MkdirAll(valmaDir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", valmaDir, err)
	}
	binDir := filepath.Dir(stable) // …/Valma/bin
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", binDir, err)
	}
	src, err := os.Open(bundled)
	if err != nil {
		return fmt.Errorf("open bundled magpie %s: %w", bundled, err)
	}
	defer src.Close()
	dst, err := os.OpenFile(stable, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("write %s: %w", stable, err)
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("copy %s to %s: %w", bundled, stable, err)
	}
	return nil
}

// execFile reports whether path is an executable regular file (doctor's
// resolveBin file test).
func execFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

// bundledPath resolves the bundled-helper location: the override when it is
// a usable file, else auto-detect.
func (l *Lane) bundledPath() string {
	if l.BundledPath != "" {
		if execFile(l.BundledPath) {
			return l.BundledPath
		}
		return ""
	}
	for _, p := range defaultBundledPaths() {
		if execFile(p) {
			return p
		}
	}
	return ""
}

// defaultBundledPaths auto-detects the app bundle's shipped helper:
// Contents/Resources/magpie relative to the running executable (packaged
// layout: Valma.app/Contents/MacOS/valma → ../Resources/magpie), then
// ./Resources/magpie for `go run .` dev runs from app/.
func defaultBundledPaths() []string {
	var ps []string
	if exe, err := os.Executable(); err == nil {
		ps = append(ps, filepath.Join(filepath.Dir(exe), "Resources", "magpie"))
	}
	return append(ps, filepath.Join("Resources", "magpie"))
}

func (l *Lane) gatewayURL() string {
	if l.GatewayURL != "" {
		return l.GatewayURL
	}
	return pin.GatewayBase()
}

func (l *Lane) gatewayModelsURL() string {
	return strings.TrimRight(l.gatewayURL(), "/") + "/v1/models"
}

func (l *Lane) webURL() string {
	if l.WebURL != "" {
		return l.WebURL
	}
	return pin.GatewayWeb()
}

func (l *Lane) stablePath() string {
	if l.StablePath != "" {
		return l.StablePath
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Application Support", "Valma", "bin", "magpie")
}

func (l *Lane) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func (l *Lane) execBound() time.Duration {
	if l.ExecBound > 0 {
		return l.ExecBound
	}
	return execBound
}

func (l *Lane) httpBound() time.Duration {
	if l.HTTPBound > 0 {
		return l.HTTPBound
	}
	return httpBound
}

func (l *Lane) pollInterval() time.Duration {
	if l.PollInterval > 0 {
		return l.PollInterval
	}
	return pollPeriod
}

func (l *Lane) waitBound() time.Duration {
	if l.WaitBound > 0 {
		return l.WaitBound
	}
	return waitBound
}

// probeURL is doctor's probeURL with a lane-configurable bound: GET,
// bound-limited, ok iff 2xx. Response bodies are drained and discarded.
func probeURL(ctx context.Context, rawURL string, bound time.Duration) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false, err.Error()
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err // "connection refused", not the wrapped request line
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

// webUp probes the web UI base: ok iff the server answers at all — any
// HTTP status. The tokenized UI (http://127.0.0.1:3430/?k=…) redirects or
// 401s a bare request, so a response — not a 2xx — is the up-signal.
// Response bodies are drained and discarded.
func webUp(ctx context.Context, rawURL string, bound time.Duration) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false, err.Error()
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return false, err.Error()
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return true, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

// errDetail renders a subprocess failure without captured output: the
// command name, the exit status or the timeout — never stdout/stderr
// (doctor parity).
func errDetail(ctx context.Context, bound time.Duration, name string, err error) string {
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

// semverAtLeast compares dotted numeric versions: got >= want (installer
// steps.go parity).
func semverAtLeast(got, want string) bool {
	parse := func(s string) []int {
		var out []int
		for _, p := range strings.Split(strings.TrimPrefix(s, "v"), ".") {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil {
				return append(out, 0)
			}
			out = append(out, n)
		}
		return out
	}
	g, w := parse(got), parse(want)
	for i := range w {
		gi := 0
		if i < len(g) {
			gi = g[i]
		}
		if gi != w[i] {
			return gi > w[i]
		}
	}
	return true
}
