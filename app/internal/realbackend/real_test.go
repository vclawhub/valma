package realbackend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vclawhub/valma/app/internal/helper"
	"github.com/vclawhub/valma/app/internal/pin"
)

// The fakes are tiny sh scripts (builtins only, so they run with an empty
// PATH): state lives in temp files a test creates or deletes — the same
// technique as internal/helper's tests. No sleeps in the tests anywhere:
// the Real under test gets tiny injected bounds and poll cadences.
const testModel = "test/model-x"

const fakeMagpie = `#!/bin/sh
DAEMON=%q   # exists → daemon installed
KEY=%q      # exists → model in catalog (human pasted a key)
DEFAULT=%q  # 'alma <model>' writes the default-model here
CALLS=%q    # append every invocation line
printf '%%s\n' "$*" >> "$CALLS"
case "$1" in
	--version) printf '9.9.9\n' ;;
	daemon)
		case "$2" in
			status) [ -f "$DAEMON" ] ;;
			install) : > "$DAEMON" ;;
			*) exit 64 ;;
		esac
		;;
	models)
		[ -f "$KEY" ] && printf 'other/model\ntest/model-x\n'
		;;
	alma)
		[ -f "$DAEMON" ] || exit 1
		printf 'magpie:%%s\n' "$2" > "$DEFAULT"
		;;
	*) exit 64 ;;
esac
`

const fakeAlma = `#!/bin/sh
DEFAULT=%q  # config store, written by fake magpie's 'alma'
THREADS=%q  # thread directory
REPLY=%q    # exists → the thread was answered (marker inside)
CALLS=%q
printf '%%s\n' "$*" >> "$CALLS"
case "$1" in
	--version) printf 'alma 1.2.3\n' ;;
	config)
		if [ "$3" = "chat.defaultModel" ]; then
			if [ -f "$DEFAULT" ]; then while IFS= read -r l; do printf '%%s\n' "$l"; done < "$DEFAULT"; else exit 1; fi
		else
			exit 64
		fi
		;;
	thread)
		case "$2" in
			spawn) printf 't1\n' > "$THREADS/current"; printf 't1\n' ;;
			wait) [ -f "$REPLY" ] ;;
			messages)
				if [ -f "$REPLY" ]; then printf 'assistant: '; while IFS= read -r l; do printf '%%s\n' "$l"; done < "$REPLY"; else exit 1; fi
				;;
			*) exit 64 ;;
		esac
		;;
	*) exit 64 ;;
esac
`

// fakeAlmaHang is fakeAlma with a thread wait that outlives any test
// bound (proves Prove's bounding: the wait is killed, never hangs).
const fakeAlmaHang = `#!/bin/sh
DEFAULT=%q
THREADS=%q
REPLY=%q
CALLS=%q
case "$1" in
	thread)
		case "$2" in
			spawn) printf 't1\n' > "$THREADS/current"; printf 't1\n' ;;
			wait) while true; do :; done ;;
			messages) exit 1 ;;
			*) exit 64 ;;
		esac
		;;
	*) exit 64 ;;
esac
`

const fakeOpen = `#!/bin/sh
CALLS=%q
printf '%%s\n' "$*" >> "$CALLS"
`

// writeFake drops one of the fake scripts into dir under name.
func writeFake(t *testing.T, dir, name, script string, args ...any) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(fmt.Sprintf(script, args...)), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// isolate points HOME and PATH at temp dirs so resolution can only find
// the fakes a test created — nothing from this workstation leaks into a
// verdict.
func isolate(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	return dir
}

// fakes builds the full fake estate in dir.
func fakes(t *testing.T, dir string) {
	t.Helper()
	writeFake(t, dir, "magpie", fakeMagpie,
		filepath.Join(dir, "daemon-state"),
		filepath.Join(dir, "key-state"),
		filepath.Join(dir, "default-model"),
		filepath.Join(dir, "calls"))
	writeFake(t, dir, "alma", fakeAlma,
		filepath.Join(dir, "default-model"),
		filepath.Join(dir, "threads"),
		filepath.Join(dir, "reply"),
		filepath.Join(dir, "calls"))
	if err := os.Mkdir(filepath.Join(dir, "threads"), 0o755); err != nil && !os.IsExist(err) {
		t.Fatal(err)
	}
	writeFake(t, dir, "open", fakeOpen, filepath.Join(dir, "open-calls"))
}

// fastReal is a Real wired to the fake estate with tiny bounds so every
// test finishes well under a second and none of them sleep.
func fastReal(lane *helper.Lane) *Real {
	return &Real{
		Lane:         lane,
		Model:        testModel,
		ExecBound:    2 * time.Second,
		KeyTimeout:   2 * time.Second,
		ProveTimeout: 2 * time.Second,
		PollInterval: time.Millisecond,
	}
}

func fastLane(dir string) *helper.Lane {
	return &helper.Lane{
		StablePath:   filepath.Join(dir, "magpie"),
		ExecBound:    2 * time.Second,
		HTTPBound:    time.Second,
		PollInterval: time.Millisecond,
		WaitBound:    2 * time.Second,
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func TestCheckMac(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir) // fake alma on PATH

	r := fastReal(nil)
	if err := r.CheckMac(context.Background()); err != nil {
		t.Fatalf("CheckMac with fake alma: %v", err)
	}

	// No alma anywhere → the error names the fix.
	if err := os.Remove(filepath.Join(dir, "alma")); err != nil {
		t.Fatal(err)
	}
	err := r.CheckMac(context.Background())
	if err == nil || !strings.Contains(err.Error(), "alma.now") {
		t.Fatalf("CheckMac without alma = %v, want a fix hint mentioning alma.now", err)
	}
}

func TestSetupHelper(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir)

	// Gateway answers as soon as asked (fake magpied on a loopback port).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	lane := fastLane(dir)
	lane.GatewayURL = srv.URL
	lane.WebURL = srv.URL

	r := fastReal(lane)
	if err := r.SetupHelper(context.Background()); err != nil {
		t.Fatalf("SetupHelper: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "daemon-state")); err != nil {
		t.Fatalf("fake daemon install never ran: %v", err)
	}
}

func TestOpenHelperWindow(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir)

	r := fastReal(nil)
	if err := r.OpenHelperWindow(context.Background()); err != nil {
		t.Fatalf("OpenHelperWindow: %v", err)
	}
	calls := readFile(t, filepath.Join(dir, "open-calls"))
	if !strings.Contains(calls, pin.GatewayWeb()) {
		t.Fatalf("open calls = %q, want %s opened", calls, pin.GatewayWeb())
	}
}

func TestWaitForModel(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir)
	lane := fastLane(dir)
	r := fastReal(lane)

	// No key yet → poll runs until KeyTimeout and the error classifies as
	// key-timeout (bounded: KeyTimeout 2s, poll 1ms; no fixed sleeps).
	start := time.Now()
	err := r.WaitForModel(context.Background())
	if !errors.Is(err, ErrKeyTimeout) {
		t.Fatalf("WaitForModel without key = %v, want ErrKeyTimeout", err)
	}
	if !strings.Contains(err.Error(), "provider key") {
		t.Fatalf("key-timeout error lacks the fix hint: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("WaitForModel took %s, bounds not injected", elapsed)
	}

	// Human pastes the key (state flip) → poll finds the model.
	if err := os.WriteFile(filepath.Join(dir, "key-state"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r = fastReal(lane)
	if err := r.WaitForModel(context.Background()); err != nil {
		t.Fatalf("WaitForModel after key flip: %v", err)
	}
}

func TestWireAlma(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir)
	lane := fastLane(dir)
	r := fastReal(lane)

	// Unwired alma → fix hint naming magpie alma.
	err := r.WireAlma(context.Background())
	if err == nil || !strings.Contains(err.Error(), "magpie alma") {
		t.Fatalf("WireAlma unwired = %v, want the magpie alma fix hint", err)
	}

	// The gateway is up (daemon installed) — `magpie alma` succeeds and
	// writes the default; the verification passes.
	if err := os.WriteFile(filepath.Join(dir, "daemon-state"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.WireAlma(context.Background()); err != nil {
		t.Fatalf("WireAlma with gateway: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "default-model"), []byte("magpie:"+testModel), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.WireAlma(context.Background()); err != nil {
		t.Fatalf("WireAlma wired: %v", err)
	}
	calls := readFile(t, filepath.Join(dir, "calls"))
	if !strings.Contains(calls, "alma "+testModel) {
		t.Fatalf("calls = %q, want a 'magpie alma %s' invocation", calls, testModel)
	}
}

func TestProve(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir)
	r := fastReal(nil)

	// No answer → the marker error, and Completed stays false.
	err := r.Prove(context.Background())
	if err == nil || !strings.Contains(err.Error(), Marker) {
		t.Fatalf("Prove unanswered = %v, want a marker error", err)
	}
	if r.Completed() {
		t.Fatal("Completed true after failed Prove")
	}

	// Answer arrives → round-trip proves and marks completed.
	if err := os.WriteFile(filepath.Join(dir, "reply"), []byte(Marker+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Prove(context.Background()); err != nil {
		t.Fatalf("Prove with reply: %v", err)
	}
	if !r.Completed() {
		t.Fatal("Completed false after successful Prove")
	}
	// Spawn asked for the exact marker.
	calls := readFile(t, filepath.Join(dir, "calls"))
	if !strings.Contains(calls, "Reply with exactly this one word and nothing else: "+Marker) {
		t.Fatalf("spawn prompt missing from calls: %q", calls)
	}
}

func TestProveBounded(t *testing.T) {
	dir := isolate(t)
	// A thread wait that hangs past the exec bound: the wait is killed
	// (WaitDelay grace) and Prove completes bounded — never hangs.
	writeFake(t, dir, "alma", fakeAlmaHang,
		filepath.Join(dir, "default-model"),
		filepath.Join(dir, "threads"),
		filepath.Join(dir, "reply"),
		filepath.Join(dir, "calls"))
	if err := os.Mkdir(filepath.Join(dir, "threads"), 0o755); err != nil && !os.IsExist(err) {
		t.Fatal(err)
	}

	r := fastReal(nil)
	r.ExecBound = 100 * time.Millisecond
	start := time.Now()
	err := r.Prove(context.Background())
	if err == nil {
		t.Fatal("Prove with hanging wait answered, want the marker error")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("Prove took %s with a 100ms exec bound — not bounded", elapsed)
	}
}

func TestOpenAlma(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir)
	r := fastReal(nil)
	r.OpenAlma()
	calls := readFile(t, filepath.Join(dir, "open-calls"))
	if !strings.Contains(calls, "-a Alma") {
		t.Fatalf("open calls = %q, want 'open -a Alma'", calls)
	}
}

func TestModelDefault(t *testing.T) {
	dir := isolate(t)
	fakes(t, dir)
	lane := fastLane(dir)
	// The fake catalog only lists test/model-x; pin.Model() differs, so an
	// unset Model must time out — proving the default resolves to
	// pin.Model(), not to some other token.
	r := &Real{Lane: lane, KeyTimeout: 100 * time.Millisecond, PollInterval: time.Millisecond, ExecBound: 2 * time.Second}
	if err := os.WriteFile(filepath.Join(dir, "key-state"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.WaitForModel(context.Background()); !errors.Is(err, ErrKeyTimeout) {
		t.Fatalf("default-model WaitForModel = %v, want ErrKeyTimeout", err)
	}
}
