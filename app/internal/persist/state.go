// Package persist stores Valma's small cross-launch state: whether setup
// ever completed, when it was last proven, and the app version that wrote
// the file. The JSON carries exactly those three keys and no secrets, and
// the file is mode 0600 in a user-private dir (build-sprints §S1:
// ~/Library/Application Support/Valma/state.json).
package persist

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	// fileName is the single state file inside Dir.
	fileName = "state.json"
	// dirPerm keeps the state dir private to the user (§S1 parity with
	// the helper bin dir).
	dirPerm = 0o700
	// filePerm is state.json's mode; no group or other access.
	filePerm = 0o600
)

// State is the persisted completion record.
type State struct {
	// Completed records that setup finished at least once.
	Completed bool `json:"completed"`
	// LastProven is when a proof last succeeded (UTC, RFC3339).
	LastProven time.Time `json:"last_proven"`
	// Version is the app version that last wrote the file.
	Version string `json:"version"`
}

// Warn receives one human-readable line about a problem that must not
// stop the app, e.g. a corrupt state file. nil is allowed.
type Warn func(msg string)

func warnf(w Warn, format string, args ...any) {
	if w != nil {
		w(fmt.Sprintf(format, args...))
	}
}

// DefaultDir returns $HOME/Library/Application Support/Valma. If the home
// dir cannot be resolved it falls back to a relative dir, where Save then
// fails loudly rather than writing somewhere unexpected.
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "valma-state"
	}
	return filepath.Join(home, "Library", "Application Support", "Valma")
}

// Load reads state.json from dir. A missing file is a fresh install and
// returns the zero State without warning. A corrupt or unreadable file
// also returns the zero State — never a crash, never partial data — and
// warns.
func Load(dir string, warn Warn) State {
	raw, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			warnf(warn, "read state: %v", err)
		}
		return State{}
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		warnf(warn, "parse state (%d bytes): %v — ignoring", len(raw), err)
		return State{}
	}
	return st
}

// Save writes state.json into dir, creating dir (0700) if needed and
// keeping the file at 0600. The write goes through a temp file + rename,
// so a crash mid-write cannot leave a torn state file behind.
func Save(dir string, st State) error {
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	tmp := filepath.Join(dir, fileName+".tmp")
	if err := os.WriteFile(tmp, raw, filePerm); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, fileName)); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}
