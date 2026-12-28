package doctor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vclawhub/valma/app/internal/pin"
)

// Fake CLIs. They only use sh builtins (case/echo/printf/sleep) so they run
// with an empty PATH; MODEL/ALMA_PIN arrive via the environment doctor
// exports, mirroring the gates.json contract.

const fakeMagpieGreen = `#!/bin/sh
case "$1" in
	daemon) exit 0 ;;
	models) printf 'catalog:\n- %s\n' "$MODEL" ;;
	*) exit 64 ;;
esac
`

const fakeAlmaGreen = `#!/bin/sh
case "$1" in
	config) echo "magpie:$MODEL" ;;
	--version) echo "alma version $ALMA_PIN (build 42)" ;;
	*) exit 64 ;;
esac
`

// writeBin writes an executable fake CLI into dir.
func writeBin(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// isolate points HOME at a temp home with a .local/bin dir and PATH at a
// fresh empty dir, so bin resolution can only find the fakes the test
// creates (and nothing from this workstation leaks into a verdict).
func isolate(t *testing.T) (home, bin string) {
	t.Helper()
	home = t.TempDir()
	bin = filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", bin, err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir()) // fresh empty dir: LookPath finds nothing
	return home, bin
}

// okSet returns the set of gate IDs that passed.
func okSet(rep Report) map[string]bool {
	m := make(map[string]bool, len(rep.Gates))
	for _, g := range rep.Gates {
		m[g.ID] = g.OK
	}
	return m
}

func gateResult(rep Report, id string) GateResult {
	for _, g := range rep.Gates {
		if g.ID == id {
			return g
		}
	}
	return GateResult{}
}

// TestRunAllGreen drives all seven gates green end to end: loopback
// httptest servers for the two URL gates, fake magpie/alma CLIs for the
// rest. No sleep, no non-loopback network.
func TestRunAllGreen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	_, bin := isolate(t)
	writeBin(t, bin, "magpie", fakeMagpieGreen)
	writeBin(t, bin, "alma", fakeAlmaGreen)

	rep := Run(context.Background(), Options{
		AlmaAPIURL: srv.URL + "/api/settings",
		GatewayURL: srv.URL + "/v1/models",
	})

	gates, err := pin.Gates()
	if err != nil {
		t.Fatalf("pin.Gates: %v", err)
	}
	if len(rep.Gates) != len(gates) {
		t.Fatalf("report has %d gates, want %d", len(rep.Gates), len(gates))
	}
	env := newProbeEnv()
	for i, g := range gates {
		r := rep.Gates[i]
		if r.ID != g.ID {
			t.Errorf("results[%d].ID = %q, want %q (file order)", i, r.ID, g.ID)
		}
		if r.FixHint != env.expand(g.FixHint) {
			t.Errorf("%s FixHint = %q, want expanded gates.json hint %q", r.ID, r.FixHint, env.expand(g.FixHint))
		}
		if !r.OK {
			t.Errorf("%s not OK: %s", r.ID, r.Detail)
		}
		if strings.Contains(r.Title, "$MODEL") || strings.Contains(r.Title, "$ALMA_PIN") {
			t.Errorf("%s title not expanded: %q", r.ID, r.Title)
		}
	}
	if got := gateResult(rep, "magpie-cli").Detail; got != filepath.Join(bin, "magpie") {
		t.Errorf("magpie-cli detail = %q, want resolved stable path", got)
	}
	if !strings.Contains(rep.PlainText(), "7/7 checks passed") {
		t.Errorf("PlainText missing all-pass summary:\n%s", rep.PlainText())
	}
}

// TestRunBrokenHelper runs with a magpie that answers but is broken (daemon
// status fails, model not in catalog), no alma CLI, and 500-ing URLs: only
// magpie-cli may pass.
func TestRunBrokenHelper(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, bin := isolate(t)
	writeBin(t, bin, "magpie", `#!/bin/sh
case "$1" in
	daemon) exit 3 ;;
	models) echo "openai/o4-mini" ;;
	*) exit 64 ;;
esac
`)

	rep := Run(context.Background(), Options{
		AlmaAPIURL: srv.URL + "/api/settings",
		GatewayURL: srv.URL + "/v1/models",
	})

	want := map[string]bool{
		"alma-api":      false,
		"magpie-cli":    true,
		"magpie-daemon": false,
		"gateway-up":    false,
		"model-catalog": false,
		"default-model": false,
		"alma-pin":      false,
	}
	if got := okSet(rep); !equalBoolMaps(got, want) {
		t.Fatalf("ok set = %v, want %v", got, want)
	}
	for id, wantSub := range map[string]string{
		"alma-api":      "HTTP 500",
		"gateway-up":    "HTTP 500",
		"magpie-daemon": "exit status 3",
		"model-catalog": "not listed",
		"default-model": "alma CLI not found",
		"alma-pin":      "alma CLI not found",
	} {
		if d := gateResult(rep, id).Detail; !strings.Contains(d, wantSub) {
			t.Errorf("%s detail = %q, want it to contain %q", id, d, wantSub)
		}
	}
	if rep.AllOK() {
		t.Fatal("AllOK = true on a broken helper")
	}
}

// TestRunAllDown runs with no CLIs and dead URLs: every gate must fail fast
// with a readable detail and 0/7 in the text report.
func TestRunAllDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	url := srv.URL
	srv.Close() // hand the loopback ports back: connections now refused

	isolate(t) // empty HOME, empty PATH

	rep := Run(context.Background(), Options{AlmaAPIURL: url, GatewayURL: url})
	if len(rep.Gates) != 7 {
		t.Fatalf("report has %d gates, want 7", len(rep.Gates))
	}
	for _, g := range rep.Gates {
		if g.OK {
			t.Errorf("%s unexpectedly OK", g.ID)
		}
		if g.Detail == "" {
			t.Errorf("%s has empty detail", g.ID)
		}
	}
	text := rep.PlainText()
	if !strings.Contains(text, "0/7 checks passed") {
		t.Errorf("PlainText missing 0/7 summary:\n%s", text)
	}
}

// TestExecTimeoutBounded proves the subprocess bound: a magpie whose every
// answer sleeps past the per-gate bound must fail with a timeout detail in
// ~one bound, not hang. The wait is context-driven (no time.Sleep).
func TestExecTimeoutBounded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	url := srv.URL
	srv.Close()

	_, bin := isolate(t)
	writeBin(t, bin, "magpie", `#!/bin/sh
/bin/sleep 30
`)

	start := time.Now()
	rep := Run(context.Background(), Options{
		AlmaAPIURL: url,
		GatewayURL: url,
		Timeout:    150 * time.Millisecond,
	})
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("run took %s; per-gate bound leaked", elapsed)
	}
	for _, id := range []string{"magpie-daemon", "model-catalog"} {
		d := gateResult(rep, id).Detail
		if gateResult(rep, id).OK || !strings.Contains(d, "timed out") {
			t.Errorf("%s = ok=%v detail=%q, want timeout failure", id, gateResult(rep, id).OK, d)
		}
	}
}

// TestResolveBinStablePath covers the ~/.local/bin fallback: with an empty
// PATH, resolution must find the executable installed at the stable path —
// and reject a non-executable file there.
func TestResolveBinStablePath(t *testing.T) {
	home, _ := isolate(t) // PATH is an empty dir
	stable := filepath.Join(home, ".local", "bin")

	writeBin(t, stable, "magpie", fakeMagpieGreen)
	if got := resolveBin("magpie"); got != filepath.Join(stable, "magpie") {
		t.Fatalf("resolveBin = %q, want %q", got, filepath.Join(stable, "magpie"))
	}
	if got := resolveBin("missing-cli"); got != "" {
		t.Errorf("resolveBin(missing-cli) = %q, want empty", got)
	}
	if err := os.WriteFile(filepath.Join(stable, "alma"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("write non-exec alma: %v", err)
	}
	if got := resolveBin("alma"); got != "" {
		t.Errorf("resolveBin on non-executable file = %q, want empty", got)
	}
}

// TestProbeShellFallback pins the unknown-gate-id path: a future gates.json
// entry is evaluated read-only via bash -c with MODEL exported, and its
// verdict — ok or failed — is honest either way.
func TestProbeShellFallback(t *testing.T) {
	env := newProbeEnv()
	opts := Options{Timeout: time.Second}
	ctx := context.Background()

	res := probe(ctx, pin.Gate{ID: "future-gate", Title: "Future $MODEL", Check: `[[ -n "$MODEL" ]]`}, opts, env)
	if !res.OK {
		t.Errorf("future-gate OK = false (detail %q), want true", res.Detail)
	}
	if res.Title != "Future "+env.model {
		t.Errorf("future-gate title = %q, want $MODEL expanded", res.Title)
	}
	res = probe(ctx, pin.Gate{ID: "future-gate", Check: `[[ "$MODEL" == "definitely-not-the-model" ]]`}, opts, env)
	if res.OK || res.Detail == "" {
		t.Errorf("future-gate failing fragment: ok=%v detail=%q, want failed with detail", res.OK, res.Detail)
	}
}

// TestPlainTextFormat pins the aligned text report the log/copy-report
// path ships: ✓/✗ marks, aligned titles, detail and fix lines, summary.
func TestPlainTextFormat(t *testing.T) {
	rep := Report{Gates: []GateResult{
		{ID: "a", Title: "First gate", OK: true},
		{ID: "b", Title: "Second", OK: false, Detail: "down", FixHint: "turn it on"},
	}}
	want := "Valma setup check\n" +
		"  ✓ First gate\n" +
		"  ✗ Second     — down\n" +
		"      fix: turn it on\n" +
		"\n1/2 checks passed\n"
	if got := rep.PlainText(); got != want {
		t.Errorf("PlainText =\n%q\nwant\n%q", got, want)
	}
	if rep.AllOK() {
		t.Error("AllOK = true with a failed gate")
	}
}

// TestAllOKEmpty is vacuous but pins the semantics used by callers.
func TestAllOKEmpty(t *testing.T) {
	if !(Report{}.AllOK()) {
		t.Error("empty report AllOK = false, want true")
	}
}

func equalBoolMaps(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// fakeAlmaVersion is an alma fake whose `--version` prints a fixed string,
// so the alma-pin tests are independent of the embedded pin (0.4.3142).
func fakeAlmaVersion(version string) string {
	return "#!/bin/sh\ncase \"$1\" in\n\tconfig) echo \"magpie:$MODEL\" ;;\n\t--version) echo \"alma version " + version + " (build 7)\" ;;\n\t*) exit 64 ;;\nesac\n"
}

// runAlmaPin runs the report with the given fake alma (none when "") and
// returns the alma-pin result; the two URL gates point at a dead loopback
// port so nothing here needs a server.
func runAlmaPin(t *testing.T, alma string) GateResult {
	t.Helper()
	_, bin := isolate(t)
	writeBin(t, bin, "magpie", fakeMagpieGreen)
	if alma != "" {
		writeBin(t, bin, "alma", alma)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close() // loopback ports handed back: connections now refused
	rep := Run(context.Background(), Options{AlmaAPIURL: url, GatewayURL: url})
	return gateResult(rep, "alma-pin")
}

// TestAlmaPinNewerBuild: Alma self-updates, so a build newer than the
// embedded pin (0.4.3142) must pass.
func TestAlmaPinNewerBuild(t *testing.T) {
	r := runAlmaPin(t, fakeAlmaVersion("0.4.3143"))
	if !r.OK {
		t.Errorf("alma-pin not OK for 0.4.3143: %q", r.Detail)
	}
}

// TestAlmaPinOlderBuild: a build older than the pin fails and names it.
func TestAlmaPinOlderBuild(t *testing.T) {
	r := runAlmaPin(t, fakeAlmaVersion("0.4.3141"))
	if r.OK {
		t.Fatal("alma-pin OK for 0.4.3141, want older-than-pin failure")
	}
	for _, want := range []string{"older", "0.4.3141", "0.4.3142"} {
		if !strings.Contains(r.Detail, want) {
			t.Errorf("alma-pin detail = %q, want it to contain %q", r.Detail, want)
		}
	}
}

// TestAlmaPinUnreadableVersion: no MAJOR.MINOR.PATCH triple in the output
// fails with the could-not-read detail, not a crash or a pass.
func TestAlmaPinUnreadableVersion(t *testing.T) {
	r := runAlmaPin(t, fakeAlmaVersion("dev-build"))
	if r.OK {
		t.Fatal("alma-pin OK for dev-build, want unreadable-version failure")
	}
	if !strings.Contains(r.Detail, "could not read Alma version") {
		t.Errorf("alma-pin detail = %q, want the could-not-read detail", r.Detail)
	}
}

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		found, pin string
		want       bool
	}{
		{"0.4.3142", "0.4.3142", true},
		{"0.4.3143", "0.4.3142", true},
		{"0.5.0", "0.4.3142", true},
		{"1.0.0", "0.4.3142", true},
		{"0.4.3141", "0.4.3142", false},
		{"0.3.9999", "0.4.3142", false},
		{"0.4.3142", "1.0.0", false},
		{"", "0.4.3142", false},
		{"garbage", "0.4.3142", false},
		{"alma", "0.4.3142", false},
		{"0.4.3142", "", false},
	}
	for _, c := range cases {
		if got := versionAtLeast(c.found, c.pin); got != c.want {
			t.Errorf("versionAtLeast(%q, %q) = %v, want %v", c.found, c.pin, got, c.want)
		}
	}
}

func TestParseVersion(t *testing.T) {
	if v := firstVersion("alma version 0.4.3143-beta (build 7)"); v != "0.4.3143" {
		t.Errorf("firstVersion(0.4.3143-beta) = %q, want 0.4.3143", v)
	}
	if v := firstVersion("alma 0.4.3143"); v != "0.4.3143" {
		t.Errorf("firstVersion(prefixed) = %q, want 0.4.3143", v)
	}
	if v := firstVersion("dev-build"); v != "" {
		t.Errorf("firstVersion(dev-build) = %q, want empty", v)
	}
}
