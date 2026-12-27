// valma-installer — the thin UI shell. All install logic lives in
// internal/steps so a later SwiftUI/wails .app can swap this out without a
// rewrite. v0.1 UI: big-type terminal lines + a macOS GUI dialog for the
// result, exactly per docs/installer-spec-v0.1.md.
//
// Scope note (operator constraint, spec §"Scope"): Alma is installed as the
// PRISTINE upstream artifact — this installer fetches, hash-verifies, mounts
// and copies it; it never rebuilds, re-signs, or rebrands Alma. Only magpie
// is Valma-built/packaged per release CI (v0.1 fetches upstream magpie at the
// recorded pin).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vclawhub/valma/installer/internal/pin"
	"github.com/vclawhub/valma/installer/internal/steps"
)

// Exit codes mirror the wizard's convention: 0 ok, 2 key-timeout,
// 3 verification, 4 unexpected.
const (
	exitKeyTimeout = 2
	exitVerify     = 3
)

type ui struct {
	logPath string
	lf      *os.File
}

func stamp() string { return time.Now().Format("15:04:05") }

func (u *ui) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	fmt.Println("  " + line)
	fmt.Fprintf(u.lf, "%s %s\n", stamp(), line)
}

func (u *ui) lograw(chunk string) {
	for _, line := range strings.Split(strings.TrimRight(chunk, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fmt.Fprintf(u.lf, "%s     | %s\n", stamp(), line)
	}
}

func (u *ui) banner(p pin.Manifest, dry bool) {
	bar := strings.Repeat("═", 64)
	fmt.Println()
	fmt.Printf("  %s\n", bar)
	fmt.Printf("   VALMA SETUP — Alma + magpie + your first model, one go\n")
	fmt.Printf("   valma v%s · alma pin %s · magpie pin %s\n", p.ValmaVersion, p.Alma.Version, p.Magpie.Version)
	if dry {
		fmt.Printf("   DRY-RUN: fetch + verify + inspect only, installs nothing\n")
	}
	fmt.Printf("  %s\n", bar)
	fmt.Printf("   Your key: typed by YOU in Magpie's own window. It never\n   touches this installer, a chat, or a terminal.\n\n")
	fmt.Fprintf(u.lf, "%s ===== valma-installer v%s (dry-run=%v) =====\n", stamp(), p.ValmaVersion, dry)
}

type step struct {
	name string
	run  func() error
}

func runAll(u *ui, r *steps.Runner, p pin.Manifest, dry bool) error {
	dmgDest := filepath.Join(os.TempDir(), fmt.Sprintf("alma-%s-mac-arm64.dmg", p.Alma.Version))
	stepsList := []step{
		{"Fetch pinned Alma dmg (sha256 verified before opening)", func() error { return r.FetchDMG(dmgDest) }},
		{"Verify mounted app matches the pin", func() error { return r.VerifyDMGApp(dmgDest) }},
		{"Install pristine Alma into /Applications", func() error { return r.InstallAppFrom(dmgDest) }},
		{"Install magpie at its pin", r.InstallMagpie},
		{"Install magpie daemon (launchd, survives reboot)", r.StartDaemon},
		{"Launch Alma + wait for local API", r.LaunchAlmaAndWait},
		{"Wire pinned model into Alma", r.WireModel},
		{"YOUR key step (Magpie window) + wait for catalog", r.WaitForModelKey},
		{"Prove the chain (live ALMA_MAGPIE_OK round-trip)", func() error {
			ok, err := r.ProveRoundTrip()
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("chain not proven")
			}
			return nil
		}},
		// (dry-run returns ok=true from ProveRoundTrip — a dry run proves
		// nothing, and must never raise the failure dialog.)
	}
	for i, st := range stepsList {
		u.logf("")
		u.logf("▸ Stage %d/%d · %s", i+1, len(stepsList), st.name)
		fmt.Fprintf(u.lf, "%s stage %d/%d: %s\n", stamp(), i+1, len(stepsList), st.name)
		if err := st.run(); err != nil {
			return fmt.Errorf("%s: %w", st.name, err)
		}
	}
	return nil
}

func classify(err error) int {
	switch {
	case strings.Contains(err.Error(), "never appeared in"):
		return exitKeyTimeout
	default:
		return exitVerify
	}
}

func main() {
	dry := flag.Bool("dry-run", false, "fetch + verify + inspect only; installs nothing")
	flag.Parse()

	p, err := pin.V()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: broken embedded manifest: %v\n", err)
		os.Exit(exitVerify)
	}

	u := &ui{logPath: "valma-setup-log.txt"}
	lf, err := os.OpenFile(u.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: cannot open %s: %v\n", u.logPath, err)
		os.Exit(exitVerify)
	}
	// The log can carry secrets (paths, keys echoed by tools): force 0600 even
	// when the file already existed with wider permissions (O_CREATE keeps them).
	if err := lf.Chmod(0o600); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: cannot chmod %s to 0600: %v\n", u.logPath, err)
		os.Exit(exitVerify)
	}
	u.lf = lf
	defer lf.Close()

	u.banner(p, *dry)
	r := &steps.Runner{Pin: p, Logf: u.logf, LogRaw: u.lograw, DryRun: *dry, Stdin: os.Stdin}

	if err := runAll(u, r, p, *dry); err != nil {
		u.logf("✗ FAILED: %v", err)
		r.Alert(false, err.Error())
		fmt.Fprintf(u.lf, "%s ===== FAILED: %v =====\n", stamp(), err)
		lf.Sync()
		os.Exit(classify(err))
	}
	u.logf("✅ all gates green — Valma is ready. Start chatting in Alma.")
	r.Alert(true, "")
	fmt.Fprintf(u.lf, "%s ===== SUCCESS =====\n", stamp())
	lf.Sync()
}
