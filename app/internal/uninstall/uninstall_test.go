package uninstall

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeMagpie builds a shell script that records every invocation to
// $MAGPIE_RECORD and answers `daemon status` with a launchd plist whose
// program path is daemonBin — but only while $MAGPIE_DAEMON_MARKER
// exists, so `daemon uninstall` (which removes the marker) makes a later
// Plan see the daemon as gone. It returns the script path and sets the
// env vars the script reads.
func fakeMagpie(t *testing.T, daemonBin string) string {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "record.log")
	marker := filepath.Join(t.TempDir(), "daemon-marker")
	plist := filepath.Join(t.TempDir(), "serve.plist")
	plistBody := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>com.yetone.magpie.serve</string>
  <key>ProgramArguments</key>
  <array><string>%s</string><string>serve</string></array>
</dict></plist>
`, daemonBin)
	if err := os.WriteFile(plist, []byte(plistBody), 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "magpie")
	body := fmt.Sprintf(`#!/bin/sh
echo "$*" >> "%s"
case " $* " in
  *" --version "*) echo "magpie 9.9.9"; exit 0 ;;
esac
if [ "$1" = "daemon" ] && [ "$2" = "status" ]; then
  if [ -f "%s" ]; then echo "file %s"; exit 0; fi
  exit 1
fi
if [ "$1" = "daemon" ] && [ "$2" = "uninstall" ]; then
  rm -f "%s"
  exit 0
fi
exit 0
`, rec, marker, plist, marker)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAGPIE_RECORD", rec)
	t.Setenv("MAGPIE_DAEMON_MARKER", marker)
	// Simulate a live daemon unless the case starts from one uninstalled.
	t.Cleanup(func() { os.Remove(marker) })
	if err := os.WriteFile(marker, []byte("pid"), 0o644); err != nil {
		t.Fatal(err)
	}
	return script
}

func record(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(os.Getenv("MAGPIE_RECORD"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	return strings.Fields(string(raw))
}

// plantValmaDir lays out Valma's stable dir: bin/magpie, state.json, logs.
func plantValmaDir(t *testing.T, home string) string {
	t.Helper()
	stable := filepath.Join(home, "Library", "Application Support", "Valma")
	for _, f := range []string{"bin/magpie", "state.json", "logs/valma.log"} {
		p := filepath.Join(stable, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return stable
}

func optsFor(home, magpieBin string) Options {
	return Options{
		StableDir: filepath.Join(home, "Library", "Application Support", "Valma"),
		MagpieBin: magpieBin,
	}
}

func kinds(plan []Action) map[Kind]int {
	m := map[Kind]int{}
	for _, a := range plan {
		m[a.Kind]++
	}
	return m
}

func foreignMagpie(t *testing.T, home string) string {
	t.Helper()
	p := filepath.Join(home, ".local", "bin", "magpie")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestPlanStableRemovesValmaDirAndDaemon: daemon binary under Valma's
// stable dir → disconnect + daemon uninstall run-cmds, Valma dir removal,
// and the never-touch notes.
func TestPlanStableRemovesValmaDirAndDaemon(t *testing.T) {
	home := t.TempDir()
	stable := plantValmaDir(t, home)
	foreignMagpie(t, home) // PATH foreign copy must not win over MagpieBin
	bin := fakeMagpie(t, filepath.Join(stable, "bin", "magpied"))
	plan := Plan(optsFor(home, bin))
	k := kinds(plan)
	if k[RunCmd] != 2 || k[RemoveDir] != 1 {
		t.Fatalf("plan kinds = %v, want 2 run-cmds + 1 remove-dir", k)
	}
	if k[SkipNote] < 3 {
		t.Fatalf("plan kinds = %v, want the never-touch skip-notes", k)
	}
	for _, a := range plan {
		if a.Kind == SkipNote && !strings.Contains(a.Note, "left alone") &&
			!strings.Contains(a.Note, "never removed") && !strings.Contains(a.Note, "left in place") {
			t.Fatalf("unexpected skip-note %q — %q", a.Desc, a.Note)
		}
	}
}

// TestExecuteStableRunsAndRemoves: executing the stable plan runs both
// magpie commands and removes the Valma dir, nothing else.
func TestExecuteStableRunsAndRemoves(t *testing.T) {
	home := t.TempDir()
	stable := plantValmaDir(t, home)
	foreign := foreignMagpie(t, home)
	bin := fakeMagpie(t, filepath.Join(stable, "bin", "magpied"))
	plan := Plan(optsFor(home, bin))
	res := Execute(context.Background(), plan, false)
	if !res.OK() {
		t.Fatalf("execute failed: %+v", res.Outcomes)
	}
	if _, err := os.Stat(stable); !os.IsNotExist(err) {
		t.Fatalf("stable dir still present: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("foreign magpie must survive: %v", err)
	}
	got := record(t)
	for _, want := range []string{"alma", "disconnect", "daemon", "uninstall"} {
		if !contains(got, want) {
			t.Fatalf("invocations %v missing %q", got, want)
		}
	}
	// Second run: everything already gone → all skip-notes, no errors.
	plan2 := Plan(optsFor(home, bin))
	res2 := Execute(context.Background(), plan2, false)
	if !res2.OK() {
		t.Fatalf("second run failed: %+v", res2.Outcomes)
	}
	for _, o := range res2.Outcomes {
		if o.Kind != SkipNote {
			t.Fatalf("second run outcome %+v should be a skip-note", o)
		}
	}
	for _, a := range plan2 {
		if a.Kind != SkipNote {
			t.Fatalf("second plan action %+v should be a skip-note", a)
		}
	}
	n := 0
	for _, v := range record(t) {
		if v == "uninstall" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("daemon uninstall ran %d times (want 1): %v", n, record(t))
	}
}

func contains(ss []string, s string) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}

// TestForeignDaemonLeftAlone: daemon binary under ~/.local/bin → both
// magpie actions become skip-notes with the reason, Valma dir still goes.
func TestForeignDaemonLeftAlone(t *testing.T) {
	home := t.TempDir()
	stable := plantValmaDir(t, home)
	foreignDaemon := foreignMagpie(t, home)
	bin := fakeMagpie(t, foreignDaemon)
	plan := Plan(optsFor(home, bin))
	if k := kinds(plan); k[RunCmd] != 0 || k[RemoveDir] != 1 {
		t.Fatalf("plan kinds = %v, want only the remove-dir", k)
	}
	var notes []string
	for _, a := range plan {
		if a.Kind == SkipNote && strings.Contains(a.Note, foreignDaemon) {
			notes = append(notes, a.Note)
		}
	}
	if len(notes) < 2 {
		t.Fatalf("want foreign-daemon skip-notes naming %s, got %v", foreignDaemon, plan)
	}
	res := Execute(context.Background(), plan, false)
	if !res.OK() {
		t.Fatalf("execute failed: %+v", res.Outcomes)
	}
	if got := record(t); contains(got, "disconnect") || contains(got, "uninstall") {
		t.Fatalf("foreign daemon case must not run magpie commands, ran %v", got)
	}
	if _, err := os.Stat(stable); !os.IsNotExist(err) {
		t.Fatalf("stable dir still present: %v", err)
	}
}

// TestAlmaPathsNeverTargeted: no executed action's target (command or
// removal path) may reference any Alma-owned path.
func TestAlmaPathsNeverTargeted(t *testing.T) {
	home := t.TempDir()
	stable := plantValmaDir(t, home)
	bin := fakeMagpie(t, filepath.Join(stable, "bin", "magpied"))
	for _, tc := range []struct {
		name string
		bin  string
	}{{"stable", bin}, {"foreign", fakeMagpie(t, filepath.Join(home, ".local", "bin", "magpie"))}} {
		t.Run(tc.name, func(t *testing.T) {
			plan := Plan(optsFor(home, tc.bin))
			for _, a := range plan {
				if a.Kind == SkipNote {
					continue // notes must mention Alma; that is the point
				}
				if strings.Contains(a.Detail, "Alma.app") ||
					strings.Contains(a.Detail, "Application Support/Alma") ||
					strings.Contains(a.Detail, "com.yetone.alma") ||
					strings.Contains(a.Detail, filepath.Join(home, ".local", "bin", "alma")) {
					t.Fatalf("action %+v targets an Alma-owned path", a)
				}
			}
			res := Execute(context.Background(), plan, false)
			if !res.OK() {
				t.Fatalf("execute failed: %+v", res.Outcomes)
			}
		})
	}
}

// TestDryRunTouchesNothing: a dry-run reports every action and leaves the
// filesystem byte-identical.
func TestDryRunTouchesNothing(t *testing.T) {
	home := t.TempDir()
	stable := plantValmaDir(t, home)
	bin := fakeMagpie(t, filepath.Join(stable, "bin", "magpied"))
	before := treeHash(t, home)
	plan := Plan(optsFor(home, bin))
	res := Execute(context.Background(), plan, true)
	if !res.OK() {
		t.Fatalf("dry run failed: %+v", res.Outcomes)
	}
	if len(res.Outcomes) != len(plan) {
		t.Fatalf("dry run outcomes %d != plan %d", len(res.Outcomes), len(plan))
	}
	for _, o := range res.Outcomes {
		if o.Kind != SkipNote && !strings.Contains(o.Note, "dry-run") {
			t.Fatalf("outcome %+v missing dry-run note", o)
		}
	}
	if after := treeHash(t, home); before != after {
		t.Fatalf("dry run changed the filesystem:\nbefore %s\nafter  %s", before, after)
	}
	if got := record(t); contains(got, "disconnect") || contains(got, "uninstall") {
		t.Fatalf("dry run invoked magpie commands: %v", got)
	}
}

// TestSymlinkEscapeRefused: a symlink inside the Valma dir pointing
// outside is removed as a link; its target survives untouched.
func TestSymlinkEscapeRefused(t *testing.T) {
	home := t.TempDir()
	stable := plantValmaDir(t, home)
	outside := filepath.Join(home, "outside", "secret.txt")
	if err := os.MkdirAll(filepath.Dir(outside), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(stable, "state.json")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	bin := fakeMagpie(t, filepath.Join(stable, "bin", "magpied"))
	res := Execute(context.Background(), Plan(optsFor(home, bin)), false)
	if !res.OK() {
		t.Fatalf("execute failed: %+v", res.Outcomes)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("symlink target outside the Valma dir was deleted: %v", err)
	}
	raw, err := os.ReadFile(outside)
	if err != nil || string(raw) != "keep me" {
		t.Fatalf("target content changed: %v %q", err, raw)
	}
	if _, err := os.Lstat(stable); !os.IsNotExist(err) {
		t.Fatalf("stable dir still present: %v", err)
	}
}

// TestStableDirSymlinkRefused: if the whole Valma path resolves elsewhere,
// removal stays fenced inside the resolved root — the resolved target is
// what gets removed, and the fence is computed on it.
func TestStableDirSymlinkRefused(t *testing.T) {
	home := t.TempDir()
	real := filepath.Join(home, "real-valma")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "state.json"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkTo := filepath.Join(home, "Library", "Application Support", "Valma")
	if err := os.MkdirAll(filepath.Dir(linkTo), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, linkTo); err != nil {
		t.Fatal(err)
	}
	bin := fakeMagpie(t, filepath.Join(real, "bin", "magpied"))
	res := Execute(context.Background(), Plan(optsFor(home, bin)), false)
	if !res.OK() {
		t.Fatalf("execute failed: %+v", res.Outcomes)
	}
	if _, err := os.Lstat(real); !os.IsNotExist(err) {
		t.Fatalf("resolved Valma dir not removed: %v", err)
	}
}

func treeHash(t *testing.T, root string) string {
	t.Helper()
	var b bytes.Buffer
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s %v\n", path, d.Type())
		if d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%x\n", raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestPlanBounded: with a magpie that hangs on `daemon status`, Plan still
// returns inside the exec bound (the probe is context-bounded).
func TestPlanBounded(t *testing.T) {
	home := t.TempDir()
	hang := filepath.Join(t.TempDir(), "magpie-hang")
	if err := os.WriteFile(hang, []byte("#!/bin/sh\nsleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	done := make(chan []Action, 1)
	go func() { done <- Plan(optsFor(home, hang)) }()
	select {
	case plan := <-done:
		if k := kinds(plan); k[RunCmd] != 0 {
			t.Fatalf("hung status must yield skip-notes, got %v", plan)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Plan did not return within 15s against a hanging magpie")
	}
}
