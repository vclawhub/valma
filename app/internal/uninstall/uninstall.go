// Package uninstall plans and executes Valma's S5b uninstall lane: it
// removes ONLY what Valma owns and never touches Alma. Ownership follows
// docs/valma/build-sprints.md §0.1 (ownership table) and the S6 uninstall
// row, pulled forward here as a library; the GUI menu comes later.
//
// What Valma may remove:
//
//   - ~/Library/Application Support/Valma/ — Valma's own stable dir
//     (stable bin copy, state.json, logs), removed recursively with
//     symlink-escape refusal.
//   - the magpie daemon — ONLY when its installed binary resolves under
//     Valma's stable dir (the helper lane installed it there); probed by
//     `magpie daemon status` and the launchd plist's program path. A
//     daemon installed from anywhere else (~/.local/bin, brew,
//     /usr/local) is left alone and reported via a skip-note.
//
// What is NEVER touched (each listed as an explicit skip-note so the plan
// is self-documenting): /Applications/Alma.app, Alma's own support dirs
// (~/Library/Application Support/Alma and the com.yetone.alma dirs), the
// Alma CLI at ~/.local/bin/alma, and Alma's provider rows/settings —
// unwiring the model lane happens only via `magpie alma disconnect`, the
// magpie-owned reversal (alma/internal/agent/alma.go) that deletes only
// magpie's own row.
//
// Bounds follow internal/doctor: every executed action gets a 10s context
// bound with WaitDelay so a subprocess that spawns children cannot hold
// the lane past its bound. No captured output: magpie may print tokenized
// URLs. Plan is read-only (one bounded `daemon status` probe); Execute is
// idempotent — already-removed pieces report skip-notes, never errors.
//
// Safety: every removal path is prefix-checked against the RESOLVED
// (symlink-followed) Valma dir; a symlink inside the dir that points
// outside it is unlinked as a link (its target is never deleted) and
// reported, never followed.
package uninstall

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ExecBound is the per-action subprocess/removal bound (10s, per S6).
const ExecBound = 10 * time.Second

// Kind classifies one planned action.
type Kind string

const (
	RemoveDir  Kind = "remove-dir"
	RemoveFile Kind = "remove-file"
	RunCmd     Kind = "run-cmd"
	SkipNote   Kind = "skip-note"
)

// Action is one planned uninstall step. Skip-note actions carry Note and
// a nil Run; executed actions carry Run and a printable Detail (the
// command line or the path), never captured output.
type Action struct {
	Desc   string
	Kind   Kind
	Detail string // printable: command to run or path to remove
	Note   string // skip-note reason
	Run    func(ctx context.Context) error
}

// Options configures the plan. Empty fields fall back to production
// defaults; tests override them (t.TempDir homes, fake magpie scripts).
type Options struct {
	// StableDir is Valma's stable install dir (default $HOME/Library/
	// Application Support/Valma).
	StableDir string
	// MagpieBin overrides magpie resolution (tests); empty means the
	// stable-dir copy, then PATH.
	MagpieBin string
	// ExecBound bounds each executed action; 0 means 10s.
	ExecBound time.Duration
}

// Outcome is one executed (or dry-run, or skipped) action.
type Outcome struct {
	Desc   string
	Kind   Kind
	Detail string
	Note   string
	Err    error
}

// Result is the ordered record of a run.
type Result struct {
	Outcomes []Outcome
}

// OK reports whether every executed action succeeded (skip-notes and
// dry-runs are not failures).
func (r Result) OK() bool {
	for _, o := range r.Outcomes {
		if o.Err != nil {
			return false
		}
	}
	return true
}

// PlainText renders a plan or a result for CLI printing.
func PlainText(as []Action) string {
	var b strings.Builder
	for _, a := range as {
		switch a.Kind {
		case SkipNote:
			fmt.Fprintf(&b, "[skip] %s — %s\n", a.Desc, a.Note)
		default:
			if a.Detail != "" {
				fmt.Fprintf(&b, "[%s] %s: %s\n", a.Kind, a.Desc, a.Detail)
			} else {
				fmt.Fprintf(&b, "[%s] %s\n", a.Kind, a.Desc)
			}
		}
	}
	return b.String()
}

// Plan builds the uninstall plan, read-only: one bounded `magpie daemon
// status` probe is the only subprocess. Unresolvable or foreign pieces
// become skip-notes, never errors — the plan must stay printable and
// runnable even on a machine where nothing Valma owns exists.
func Plan(opts Options) []Action {
	bound := opts.ExecBound
	if bound <= 0 {
		bound = ExecBound
	}
	stableDir, err := stableDirAbs(opts.StableDir)
	var acts []Action
	if err != nil {
		return []Action{note("Resolve the Valma stable dir", "cannot resolve: "+err.Error())}
	}

	// Resolve magpie: explicit override, then the stable-dir copy, then
	// PATH (installer-managed dev workstations).
	bin := opts.MagpieBin
	if bin == "" {
		bin = stableMagpie(stableDir)
	}
	if bin == "" {
		if p, err := exec.LookPath("magpie"); err == nil {
			bin = p
		}
	}

	// Probe the daemon and decide ownership: its binary must resolve
	// under Valma's stable dir.
	installed, daemonBin := probeDaemon(context.Background(), bin)
	owned := installed && daemonBin != "" && underDir(stableDir, daemonBin)

	switch {
	case bin == "":
		acts = append(acts, note("Disconnect the model lane (`magpie alma disconnect`)",
			"magpie CLI not found — nothing to disconnect"))
	case !installed:
		acts = append(acts, note("Disconnect the model lane (`magpie alma disconnect`)",
			"magpie daemon not installed — no model lane wired"))
	case !owned:
		acts = append(acts, note("Disconnect the model lane (`magpie alma disconnect`)",
			fmt.Sprintf("magpie daemon was installed from %s, not Valma's stable dir — left alone", daemonBin)))
	default:
		acts = append(acts, runCmd("Disconnect the model lane (`magpie alma disconnect`)",
			bin+" alma disconnect", func(ctx context.Context) error {
				return runMagpie(ctx, bound, bin, "alma", "disconnect")
			}))
	}

	switch {
	case bin == "":
		acts = append(acts, note("Uninstall the magpie daemon (`magpie daemon uninstall`)",
			"magpie CLI not found — nothing to uninstall"))
	case !installed:
		acts = append(acts, note("Uninstall the magpie daemon (`magpie daemon uninstall`)",
			"magpie daemon not installed"))
	case !owned:
		acts = append(acts, note("Uninstall the magpie daemon (`magpie daemon uninstall`)",
			fmt.Sprintf("daemon binary %s is outside Valma's stable dir (%s) — not installed by Valma, left alone", daemonBin, stableDir)))
	default:
		acts = append(acts, runCmd("Uninstall the magpie daemon (`magpie daemon uninstall`)",
			bin+" daemon uninstall", func(ctx context.Context) error {
				return runMagpie(ctx, bound, bin, "daemon", "uninstall")
			}))
	}

	// Valma's own stable dir, recursively, symlink-safe. Idempotent: when
	// the dir is already gone the plan carries the skip-note instead of
	// the removal, so a second run reports notes only.
	if _, err := os.Lstat(stableDir); err != nil && errors.Is(err, fs.ErrNotExist) {
		acts = append(acts, note("Remove "+stableDir+" (Valma's stable dir: bin, state, logs)", "already removed"))
	} else {
		acts = append(acts, Action{
			Desc:   "Remove " + stableDir + " (Valma's stable dir: bin, state, logs)",
			Kind:   RemoveDir,
			Detail: stableDir,
			Run: func(ctx context.Context) error {
				return removeTree(ctx, bound, stableDir)
			},
		})
	}

	// Explicit notes for everything this lane intentionally leaves.
	acts = append(acts,
		note("Leave /Applications/Alma.app", "Alma owns its app bundle — never removed"),
		note("Leave ~/Library/Application Support/Alma (and com.yetone.alma dirs)",
			"Alma owns its support dirs and settings — never removed"),
		note("Leave ~/.local/bin/alma", "Alma owns its CLI — never removed"),
	)
	if installed && !owned {
		acts = append(acts, note("Leave the foreign magpie daemon",
			fmt.Sprintf("installed from %s, not by Valma — left in place", daemonBin)))
	}
	return acts
}

// Execute runs the plan under per-action bounds. With dryRun every action
// is reported but nothing executes — the filesystem is untouched.
func Execute(ctx context.Context, plan []Action, dryRun bool) Result {
	var res Result
	for _, a := range plan {
		if a.Kind == SkipNote || a.Run == nil {
			res.Outcomes = append(res.Outcomes, Outcome{Desc: a.Desc, Kind: a.Kind, Detail: a.Detail, Note: a.Note})
			continue
		}
		if dryRun {
			res.Outcomes = append(res.Outcomes, Outcome{Desc: a.Desc, Kind: a.Kind, Detail: a.Detail,
				Note: "dry-run: not executed"})
			continue
		}
		bctx, cancel := context.WithTimeout(ctx, ExecBound)
		err := a.Run(bctx)
		cancel()
		res.Outcomes = append(res.Outcomes, Outcome{Desc: a.Desc, Kind: a.Kind, Detail: a.Detail, Err: err})
	}
	return res
}

// stableDirAbs resolves the Valma stable dir to a clean absolute path,
// following any symlinks already present on it so every later prefix
// check compares like against like.
func stableDirAbs(dir string) (string, error) {
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, "Library", "Application Support", "Valma")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if res, err := filepath.EvalSymlinks(abs); err == nil {
		return res, nil
	}
	// Not present yet (or a dangling tail): resolve the deepest existing
	// ancestor so the prefix check still compares resolved paths.
	parent := filepath.Dir(abs)
	if res, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(res, filepath.Base(abs)), nil
	}
	return abs, nil
}

// stableMagpie returns the stable-dir magpie copy when it is an
// executable file (read-only: no version exec, no bundled install — this
// lane must never write before it removes).
func stableMagpie(stableDir string) string {
	p := filepath.Join(stableDir, "bin", "magpie")
	if execFile(p) {
		return p
	}
	return ""
}

// probeDaemon runs one bounded `magpie daemon status` (empty bin: not
// installed) and extracts the daemon's binary path: the `file <plist>`
// line's launchd plist Program/ProgramArguments[0]. Status output is
// otherwise discarded (it prints the tokenized web-UI URL).
func probeDaemon(ctx context.Context, bin string) (installed bool, daemonBin string) {
	if bin == "" {
		return false, ""
	}
	var out bytes.Buffer
	bctx, cancel := context.WithTimeout(ctx, ExecBound)
	defer cancel()
	cmd := exec.CommandContext(bctx, bin, "daemon", "status")
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 500 * time.Millisecond
	if err := cmd.Run(); err != nil {
		return false, ""
	}
	if p := daemonProgram(strings.TrimSpace(out.String())); p != "" {
		return true, p
	}
	// No parseable plist line: assume the daemon is the CLI itself.
	return true, bin
}

// daemonProgram parses the `file <plist>` line and returns the launchd
// program path: Program, or ProgramArguments' first string.
func daemonProgram(status string) string {
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, "file ")
		if !ok {
			continue
		}
		if p := plistProgram(strings.TrimSpace(rest)); p != "" {
			return p
		}
	}
	return ""
}

// plistProgram extracts the program path from a launchd plist: Program,
// or ProgramArguments' first string, via a token walk. A mis-parse can
// only over-report a skip-note, never an uninstall: the extracted path is
// still prefix-checked against Valma's dir before it gates any action.
func plistProgram(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var lastKey, prog string
	var depth int // >0 while inside ProgramArguments' array
	for prog == "" {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "key":
				lastKey = chardata(dec)
			case "array":
				if lastKey == "ProgramArguments" {
					depth = 1
				}
			case "string":
				s := chardata(dec)
				if depth > 0 && s != "" {
					return s // ProgramArguments[0]
				}
				if lastKey == "Program" && s != "" {
					prog = s
				}
			}
		case xml.EndElement:
			if t.Name.Local == "array" {
				depth = 0
			}
		}
	}
	return prog
}

// chardata reads the trimmed text following an open tag.
func chardata(dec *xml.Decoder) string {
	t, err := dec.Token()
	if err != nil {
		return ""
	}
	cd, ok := t.(xml.CharData)
	if !ok {
		return ""
	}
	return strings.TrimSpace(string(cd))
}

// removeTree deletes root recursively with symlink-escape refusal:
// symlinks inside the tree are unlinked as links after their resolved
// target is prefix-checked against the resolved Valma dir — a link that
// points outside is removed WITHOUT following it (its target survives)
// and reported; the tree itself is only ever removed under the resolved
// root. Idempotent: an absent root is a skip, not an error.
func removeTree(ctx context.Context, bound time.Duration, root string) error {
	done := make(chan error, 1)
	go func() { done <- removeTreeSync(root) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("remove %s: %s bound exceeded", root, bound)
	}
}

func removeTreeSync(root string) error {
	if _, err := os.Lstat(root); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // already removed: idempotent skip
		}
		return fmt.Errorf("stat %s: %w", root, err)
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", root, err)
	}
	var firstErr error
	err = filepath.WalkDir(resolved, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == resolved {
			return nil // root handled by RemoveAll below
		}
		if d.Type()&fs.ModeSymlink == 0 {
			return nil // regular entries fall through to the RemoveAll below
		}
		// Symlink: resolve the target and refuse to follow an escape.
		target, terr := filepath.EvalSymlinks(path)
		if terr != nil {
			target = path // dangling link: nothing to follow
		}
		if !underDir(resolved, target) {
			fmt.Fprintf(os.Stderr, "uninstall: refusing to follow symlink %s -> %s (outside %s); removing the link only\n",
				path, target, resolved)
		}
		if rmErr := os.Remove(path); rmErr != nil && firstErr == nil {
			firstErr = rmErr
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk %s: %w", resolved, err)
	}
	if firstErr != nil {
		return fmt.Errorf("remove entries under %s: %w", resolved, firstErr)
	}
	// RemoveAll for the remaining tree: Go's RemoveAll never follows
	// symlinks (it unlinks them), so every link already screened above —
	// and any it missed — cannot have its target deleted.
	if err := os.RemoveAll(resolved); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", resolved, err)
	}
	return nil
}

// underDir reports whether path (or its nearest existing ancestor, for
// not-yet-created paths) resolves inside dir — the prefix check that
// fences every removal decision.
func underDir(dir, path string) bool {
	if dir == "" || path == "" {
		return false
	}
	resolved := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		resolved = r
	} else {
		// Walk up to the deepest existing ancestor.
		p := filepath.Dir(filepath.Clean(path))
		for {
			if r, err := filepath.EvalSymlinks(p); err == nil {
				resolved = filepath.Join(r, filepath.Base(filepath.Clean(path)))
				break
			}
			parent := filepath.Dir(p)
			if parent == p {
				return false
			}
			p = parent
		}
	}
	rel, err := filepath.Rel(dir, resolved)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// runMagpie executes one magpie subcommand under the bound; output is
// discarded (tokenized URLs), the exit status is the verdict.
func runMagpie(ctx context.Context, bound time.Duration, bin string, args ...string) error {
	bctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	cmd := exec.CommandContext(bctx, bin, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 500 * time.Millisecond
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("magpie %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func execFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

func note(desc, why string) Action {
	return Action{Desc: desc, Kind: SkipNote, Note: why}
}

func runCmd(desc, detail string, run func(ctx context.Context) error) Action {
	return Action{Desc: desc, Kind: RunCmd, Detail: detail, Run: run}
}
