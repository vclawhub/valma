package persist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := State{
		Completed:  true,
		LastProven: time.Date(2026, 12, 24, 10, 30, 0, 0, time.UTC),
		Version:    "0.1.0-test",
	}
	if err := Save(dir, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := Load(dir, func(msg string) { t.Errorf("unexpected warning: %s", msg) })
	if got.Completed != want.Completed || !got.LastProven.Equal(want.LastProven) || got.Version != want.Version {
		t.Fatalf("round trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestMissingFileIsFreshInstall(t *testing.T) {
	got := Load(t.TempDir(), func(msg string) { t.Errorf("missing file must not warn: %s", msg) })
	if got != (State{}) {
		t.Fatalf("zero state expected, got %+v", got)
	}
}

func TestCorruptFileTolerated(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte("{not json at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warned int
	got := Load(dir, func(msg string) { warned++; t.Logf("warn: %s", msg) })
	if got != (State{}) {
		t.Fatalf("corrupt file must yield zero state, got %+v", got)
	}
	if warned == 0 {
		t.Error("corrupt file must warn")
	}
}

func TestSaveCreatesDirs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Application Support", "Valma")
	if err := Save(dir, State{Completed: true, Version: "v"}); err != nil {
		t.Fatalf("Save into missing dirs: %v", err)
	}
	if st := Load(dir, nil); !st.Completed {
		t.Fatalf("state not readable after dir creation: %+v", st)
	}
}

func TestFileAndDirModes(t *testing.T) {
	// Fresh nested dir: MkdirAll must create it user-private (0700).
	dir := filepath.Join(t.TempDir(), "nested", "Valma")
	if err := Save(dir, State{}); err != nil {
		t.Fatal(err)
	}
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := di.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}
	fi, err := os.Stat(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600", got)
	}
}

func TestFileKeysExactly(t *testing.T) {
	// §S1: no secrets — the file carries exactly the three documented keys.
	dir := t.TempDir()
	if err := Save(dir, State{Completed: true, LastProven: time.Now().UTC(), Version: "v"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatalf("saved file is not valid JSON: %v", err)
	}
	want := []string{"completed", "last_proven", "version"}
	if len(keys) != len(want) {
		t.Errorf("file has %d keys (%v), want exactly %v", len(keys), keys, want)
	}
	for _, k := range want {
		if _, ok := keys[k]; !ok {
			t.Errorf("missing key %q in %s", k, raw)
		}
	}
}

func TestSaveLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, State{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, fileName+".tmp")); err == nil {
		t.Error("temp file left behind after Save")
	}
}
