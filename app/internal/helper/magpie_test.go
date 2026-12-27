package helper

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vclawhub/valma/app/internal/pin"
)

// fakeMagpie is a tiny sh stand-in for the real CLI: only builtins
// (case/printf/[/:) so it runs with an empty PATH. STATE (a temp file)
// toggles the daemon: `daemon status` exits 0 iff it exists, `daemon
// install --web` creates it. VERSION answers `--version`. Setting
// FAIL_INSTALL=1 in the environment makes install fail with exit 1.
const fakeMagpie = `#!/bin/sh
STATE=%q
VERSION=%q
case "$1" in
	--version) printf '%%s\n' "$VERSION" ;;
	daemon)
		case "$2" in
			status) [ -f "$STATE" ] ;;
			install)
				if [ "${FAIL_INSTALL:-}" = 1 ]; then exit 1; fi
				: > "$STATE"
				;;
			*) exit 64 ;;
		esac
		;;
	*) exit 64 ;;
esac
`

// writeFake writes the fake magpie into dir (as dir/magpie, so dropping dir
// on PATH or pointing BundledPath/StablePath at it both work).
func writeFake(t *testing.T, dir, stateFile, version string) string {
	t.Helper()
	path := filepath.Join(dir, "magpie")
	if err := os.WriteFile(path, []byte(fmt.Sprintf(fakeMagpie, stateFile, version)), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// isolate points HOME at a temp home (so the default StablePath lands in an
// empty Valma tree) and PATH at a fresh empty dir, so resolution can only
// find the fakes a test creates — nothing from this workstation leaks into
// a verdict.
func isolate(t *testing.T) (home, pathDir string) {
	t.Helper()
	home = t.TempDir()
	pathDir = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", pathDir)
	return home, pathDir
}

// stableIn returns the default StablePath under a temp home.
func stableIn(home string) string {
	return filepath.Join(home, "Library", "Application Support", "Valma", "bin", "magpie")
}

// okLane is a fast test lane: tiny exec bounds (the fakes answer instantly)
// and a 5ms poll cadence, so no test sleeps its way anywhere.
func okLane() Lane {
	return Lane{ExecBound: 2 * time.Second, HTTPBound: time.Second, PollInterval: 5 * time.Millisecond, WaitBound: 2 * time.Second}
}

// statusHandler serves HTTP 200 after the first hit when first503 is set.
func statusHandler(first503 bool, hits *atomic.Int64) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if first503 && hits.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

// TestResolveStableWhenAtLeastPin covers branch 1: an existing StablePath is
// preferred when its version equals or exceeds the pin — even when a newer
// bundled copy and a PATH magpie are available. A stale StablePath does NOT
// qualify.
func TestResolveStableWhenAtLeastPin(t *testing.T) {
	for name, ver := range map[string]string{
		"equal pin": pin.MagpieVersion(),
		"newer":     "9.0.0",
	} {
		t.Run(name, func(t *testing.T) {
			home, pathDir := isolate(t)
			stable := stableIn(home)
			if err := os.MkdirAll(filepath.Dir(stable), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFake(t, filepath.Dir(stable), filepath.Join(t.TempDir(), "state"), ver)
			// A bundled copy and a PATH magpie exist; stable must still win.
			writeFake(t, t.TempDir(), filepath.Join(t.TempDir(), "state"), "1.2.3")
			writeFake(t, pathDir, filepath.Join(t.TempDir(), "state"), "1.2.3")
			lane := okLane()
			lane.BundledPath = filepath.Join(t.TempDir(), "absent-magpie")
			bin, err := lane.Resolve()
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if bin != stable {
				t.Fatalf("Resolve = %s, want stable %s", bin, stable)
			}
		})
	}
}

// TestResolveCopiesBundled covers branch 2: with StablePath missing, the
// bundled pinned copy is installed at the stable location with the layout's
// permissions; a stale StablePath is healed (overwritten) the same way.
func TestResolveCopiesBundled(t *testing.T) {
	t.Run("stable missing", func(t *testing.T) {
		home, _ := isolate(t)
		stable := stableIn(home)
		bundled := writeFake(t, t.TempDir(), filepath.Join(t.TempDir(), "state"), pin.MagpieVersion())
		lane := okLane()
		lane.BundledPath = bundled
		bin, err := lane.Resolve()
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		if bin != stable {
			t.Fatalf("Resolve = %s, want stable %s", bin, stable)
		}
		if !execFile(stable) {
			t.Fatalf("stable copy %s not an executable file", stable)
		}
		if ver, err := lane.versionOf(stable); err != nil || ver != pin.MagpieVersion() {
			t.Fatalf("stable copy --version = %q, %v; want pin %s", ver, err, pin.MagpieVersion())
		}
		for path, want := range map[string]os.FileMode{
			stable:                             0o755,
			filepath.Dir(stable):               0o755, // …/Valma/bin
			filepath.Dir(filepath.Dir(stable)): 0o700, // …/Valma
		} {
			st, err := os.Stat(path)
			if err != nil {
				t.Fatalf("stat %s: %v", path, err)
			}
			if got := st.Mode().Perm(); got != want {
				t.Errorf("%s perms = %o, want %o", path, got, want)
			}
		}
	})

	t.Run("stale stable healed", func(t *testing.T) {
		home, _ := isolate(t)
		stable := stableIn(home)
		if err := os.MkdirAll(filepath.Dir(stable), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFake(t, filepath.Dir(stable), filepath.Join(t.TempDir(), "state"), "0.0.1")
		bundled := writeFake(t, t.TempDir(), filepath.Join(t.TempDir(), "state"), pin.MagpieVersion())
		lane := okLane()
		lane.BundledPath = bundled
		bin, err := lane.Resolve()
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		if bin != stable {
			t.Fatalf("Resolve = %s, want stable %s", bin, stable)
		}
		if ver, _ := lane.versionOf(stable); ver != pin.MagpieVersion() {
			t.Fatalf("stable copy --version = %q, want healed to pin %s", ver, pin.MagpieVersion())
		}
	})
}

// TestResolveLookPathFallback covers branch 3: with no stable path and no
// bundle, resolution falls back to PATH (installer-managed dev machines).
func TestResolveLookPathFallback(t *testing.T) {
	home, pathDir := isolate(t)
	want := writeFake(t, pathDir, filepath.Join(t.TempDir(), "state"), pin.MagpieVersion())
	lane := okLane()
	bin, err := lane.Resolve()
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if bin != want {
		t.Fatalf("Resolve = %s, want PATH magpie %s (stable %s untouched)", bin, want, stableIn(home))
	}
}

// TestResolveNone pins the failure: no stable, no bundle, empty PATH → a
// readable error, never a panic or a hang.
func TestResolveNone(t *testing.T) {
	_, _ = isolate(t)
	lane := okLane()
	bin, err := lane.Resolve()
	if err == nil {
		t.Fatalf("Resolve = %q, want error", bin)
	}
	if bin != "" {
		t.Fatalf("Resolve = %q alongside error", bin)
	}
}

// TestEnsureDaemonInstallsAndPolls drives the full installer semantics:
// status says not-installed → `daemon install --web` runs (flipping the
// fake's state file) → the gateway is polled past one 503 until 200.
func TestEnsureDaemonInstallsAndPolls(t *testing.T) {
	_, pathDir := isolate(t)
	state := filepath.Join(t.TempDir(), "state")
	writeFake(t, pathDir, state, pin.MagpieVersion())
	var hits atomic.Int64
	srv := httptest.NewServer(statusHandler(true, &hits))
	defer srv.Close()

	lane := okLane()
	lane.GatewayURL = srv.URL
	if err := lane.EnsureDaemon(context.Background()); err != nil {
		t.Fatalf("EnsureDaemon: %v", err)
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatalf("daemon install did not run (state %s missing): %v", state, err)
	}
	if got := hits.Load(); got < 2 {
		t.Fatalf("gateway hits = %d, want ≥ 2 (one 503 then the 200)", got)
	}
}

// TestEnsureDaemonAlreadyRunning pins the skip: status ok → nil with no
// install and no gateway polling at all.
func TestEnsureDaemonAlreadyRunning(t *testing.T) {
	_, pathDir := isolate(t)
	state := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(state, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	writeFake(t, pathDir, state, pin.MagpieVersion())
	var hits atomic.Int64
	srv := httptest.NewServer(statusHandler(false, &hits))
	defer srv.Close()

	lane := okLane()
	lane.GatewayURL = srv.URL
	if err := lane.EnsureDaemon(context.Background()); err != nil {
		t.Fatalf("EnsureDaemon: %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("gateway polled %d times; already-running must return before polling", got)
	}
}

// TestEnsureDaemonInstallFails: a magpie whose install exits 1 must surface
// the failure — and the gateway must never be polled.
func TestEnsureDaemonInstallFails(t *testing.T) {
	t.Setenv("FAIL_INSTALL", "1")
	_, pathDir := isolate(t)
	state := filepath.Join(t.TempDir(), "state")
	writeFake(t, pathDir, state, pin.MagpieVersion())
	var hits atomic.Int64
	srv := httptest.NewServer(statusHandler(false, &hits))
	defer srv.Close()

	lane := okLane()
	lane.GatewayURL = srv.URL
	err := lane.EnsureDaemon(context.Background())
	if err == nil {
		t.Fatal("EnsureDaemon = nil, want install failure")
	}
	if !strings.Contains(err.Error(), "exit status 1") {
		t.Fatalf("error %q does not name the exit status", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("gateway polled %d times after failed install; want 0", got)
	}
	if _, serr := os.Stat(state); serr == nil {
		t.Fatal("state file exists though install failed")
	}
}

// TestEnsureDaemonGatewayNeverAnswers proves the wait bound: a gateway that
// accepts connections but never answers must fail within WaitBound — well
// inside seconds, not the production 20s (300ms bound override here).
func TestEnsureDaemonGatewayNeverAnswers(t *testing.T) {
	// No state file: `daemon status` fails, `daemon install --web` runs, and
	// the gateway wait that follows is what the bound must cap.
	_, pathDir := isolate(t)
	state := filepath.Join(t.TempDir(), "state")
	writeFake(t, pathDir, state, pin.MagpieVersion())
	// Accepts connections, never responds; the probe gives up on its bound.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	lane := okLane()
	lane.GatewayURL = srv.URL
	lane.WaitBound = 300 * time.Millisecond
	start := time.Now()
	err := lane.EnsureDaemon(context.Background())
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("EnsureDaemon = nil, want gateway timeout")
	}
	if elapsed >= 5*time.Second {
		t.Fatalf("EnsureDaemon took %s; the 300ms bound must cap it well below 5s", elapsed)
	}
	if !strings.Contains(err.Error(), "did not answer within 300ms") {
		t.Fatalf("error %q does not name the bound", err)
	}
}

// TestEnsureDaemonRequiresMagpie: no CLI anywhere → a resolution error, no
// gateway probing.
func TestEnsureDaemonRequiresMagpie(t *testing.T) {
	_, _ = isolate(t)
	srv := httptest.NewServer(statusHandler(false, &atomic.Int64{}))
	srv.Close() // closed: any probe would fail loudly
	lane := okLane()
	lane.GatewayURL = srv.URL
	if err := lane.EnsureDaemon(context.Background()); err == nil {
		t.Fatal("EnsureDaemon = nil, want resolution error")
	}
}

// TestStatusReflectsToggles drives the snapshot against the fake's state
// file and httptest servers: Installed tracks `daemon status`, Version
// comes from `--version`, GatewayUp tracks the gateway verdict, WebUp counts
// ANY response as up (the tokenized UI 401s bare requests).
func TestStatusReflectsToggles(t *testing.T) {
	_, pathDir := isolate(t)
	state := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(state, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	writeFake(t, pathDir, state, pin.MagpieVersion())
	gw := httptest.NewServer(statusHandler(false, &atomic.Int64{}))
	defer gw.Close()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized) // tokenized UI answers a bare hit with 401
	}))
	defer web.Close()

	lane := okLane()
	lane.GatewayURL = gw.URL
	lane.WebURL = web.URL
	st := lane.Status(context.Background())
	if !st.Installed || !st.GatewayUp || !st.WebUp {
		t.Fatalf("Status = %+v, want all up (401 counts as web up)", st)
	}
	if st.Version != pin.MagpieVersion() {
		t.Fatalf("Status.Version = %q, want fake version %s", st.Version, pin.MagpieVersion())
	}
	if !st.OK() {
		t.Fatalf("OK() false on Installed && GatewayUp")
	}

	// Daemon down → only the daemon flag flips.
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	if st := lane.Status(context.Background()); st.Installed {
		t.Fatalf("Status.Installed = true after state removal; GatewayUp=%v WebUp=%v", st.GatewayUp, st.WebUp)
	}
}

// TestStatusGatewayDown: a 500-ing gateway must show GatewayUp false while
// the daemon stays Installed.
func TestStatusGatewayDown(t *testing.T) {
	_, pathDir := isolate(t)
	state := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(state, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	writeFake(t, pathDir, state, pin.MagpieVersion())
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer gw.Close()

	lane := okLane()
	lane.GatewayURL = gw.URL
	lane.WebURL = gw.URL // any response counts
	st := lane.Status(context.Background())
	if st.GatewayUp {
		t.Fatal("GatewayUp = true against a 500 gateway")
	}
	if !st.Installed {
		t.Fatal("Installed = false though daemon status exits 0")
	}
	if st.OK() {
		t.Fatal("OK() true without the gateway")
	}
}

// TestStatusZeroWithoutMagpie: nothing installed anywhere → the zero
// snapshot (dead loopback URLs so no workstation service can leak in).
func TestStatusZeroWithoutMagpie(t *testing.T) {
	_, _ = isolate(t)
	dead := httptest.NewServer(statusHandler(false, &atomic.Int64{}))
	dead.Close()
	lane := okLane()
	lane.GatewayURL = dead.URL
	lane.WebURL = dead.URL
	if st := lane.Status(context.Background()); st != (DaemonStatus{}) {
		t.Fatalf("Status = %+v, want zero without any magpie", st)
	}
}
