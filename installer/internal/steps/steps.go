// Package steps implements the Valma installer: fetch pinned Alma, install,
// install magpie at its pin, configure the model lane, wait for the one human
// step (the API key, entered in Magpie's own UI only), and prove the chain
// with one live round-trip. Every step logs to stdout AND valma-setup-log.txt
// for remote-helper handoff. Provider keys never enter this package: they are
// typed by the human into Magpie's own UI.
package steps

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vclawhub/valma/installer/internal/pin"
)

// Runner carries one installer run's state.
type Runner struct {
	Pin    pin.Manifest
	Logf   func(format string, args ...any) // step logger: stdout + log file
	LogRaw func(line string)                // raw command output → log file only
	DryRun bool
	Stdin  io.Reader // for "press Enter" prompts; nil = never prompt

	mount  string // live hdiutil mount point (empty = none)
	srcApp string // verified .app inside the mount
}

// runOut executes a command, returns trimmed combined stdout+stderr.
func runOut(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// runLog executes a command and tees its combined output into the run log.
func (r *Runner) runLog(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	r.LogRaw(string(out))
	return strings.TrimSpace(string(out)), err
}

// sha256File streams a file and returns its hex digest.
func sha256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// httpToFile downloads url into dest (streaming). No auth, no cookies.
func httpToFile(url, dest string) (int64, error) {
	resp, err := http.Get(url) //nolint:gosec — pinned, scheme-checked URLs from the embedded manifest
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("http %s", resp.Status)
	}
	f, err := os.Create(dest + ".part")
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dest + ".part")
		return 0, err
	}
	if err := os.Rename(dest+".part", dest); err != nil {
		return 0, err
	}
	return n, nil
}

// fetchDMG returns a local dmg whose sha256 matches the pin, downloading and
// re-verifying on every leg (primary URL, then mirror prefix).
func (r *Runner) fetchDMG(dest string) (string, error) {
	a := r.Pin.Alma
	if existing, n, err := sha256File(dest); err == nil && n == a.Size && existing == a.SHA256 {
		r.Logf("✓ pinned dmg already present and hash-verified (%s)", dest)
		return dest, nil
	}
	urls := []string{a.DmgURL}
	if a.DmgURLFallback != "" {
		urls = append(urls, strings.TrimSuffix(a.DmgURLFallback, "/")+"/"+a.DmgURL)
	}
	var lastErr error
	for i, u := range urls {
		leg := "primary"
		if i > 0 {
			leg = "mirror fallback"
		}
		r.Logf("… downloading (%s): %s", leg, u)
		_, err := httpToFile(u, dest)
		if err != nil {
			lastErr = fmt.Errorf("%s leg: %w", leg, err)
			r.Logf("  ✗ %v", lastErr)
			continue
		}
		got, size, err := sha256File(dest)
		if err != nil {
			lastErr = err
			continue
		}
		if size != a.Size || got != a.SHA256 {
			lastErr = fmt.Errorf("hash mismatch (%s leg): got %s/%dB want %s/%dB", leg, got, size, a.SHA256, a.Size)
			r.Logf("  ✗ %v", lastErr)
			os.Remove(dest)
			continue
		}
		r.Logf("✓ pinned dmg fetched + sha256 verified (%d bytes)", size)
		return dest, nil
	}
	return "", fmt.Errorf("could not fetch pinned dmg: %w", lastErr)
}

// mountPoint attaches dmg at an explicit, locale-proof mount point.
func (r *Runner) mountPoint(dmg string) (string, error) {
	mp := filepath.Join(os.TempDir(), fmt.Sprintf("valma-mount-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(mp, 0o755); err != nil {
		return "", err
	}
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-readonly",
		"-noautoopen", "-mountpoint", mp, dmg).CombinedOutput(); err != nil {
		return "", fmt.Errorf("hdiutil attach: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return mp, nil
}

// inspectApp verifies the mounted app matches the pin (bundle id + version)
// and returns the path to the .app bundle inside the mount.
func (r *Runner) inspectApp(mount string) (string, error) {
	app := filepath.Join(mount, r.Pin.Alma.AppName+".app")
	if _, err := os.Stat(app); err != nil {
		return "", fmt.Errorf("no %s.app in mount: %w", r.Pin.Alma.AppName, err)
	}
	plist := filepath.Join(app, "Contents", "Info.plist")
	get := func(key string) (string, error) {
		out, err := runOut("/usr/libexec/PlistBuddy", "-c", "Print :"+key, plist)
		if err != nil {
			return "", err
		}
		return out, nil
	}
	id, err := get("CFBundleIdentifier")
	if err != nil || id != r.Pin.Alma.BundleID {
		return "", fmt.Errorf("bundle id %q ≠ pin %q", id, r.Pin.Alma.BundleID)
	}
	ver, err := get("CFBundleShortVersionString")
	if err != nil {
		return "", err
	}
	if ver != r.Pin.Alma.Version {
		return "", fmt.Errorf("upstream version %s ≠ pin %s", ver, r.Pin.Alma.Version)
	}
	r.Logf("✓ mounted app matches pin: %s %s (%s)", r.Pin.Alma.AppName, ver, id)
	return app, nil
}

// installApp copies srcApp to /Applications via a staging dir, escalating to
// an administrator-privilege dialog only if a direct write is denied. The
// estate pitfall (install /dev/stdin → 0-byte) is avoided: real files, ditto,
// then a post-copy verification.
func (r *Runner) installApp(srcApp string) error {
	dst := "/Applications/" + filepath.Base(srcApp)
	stage, err := os.MkdirTemp("", "valma-stage-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	staged := filepath.Join(stage, filepath.Base(srcApp))
	r.Logf("… staging %s → %s", srcApp, staged)
	if out, err := exec.Command("ditto", srcApp, staged).CombinedOutput(); err != nil {
		return fmt.Errorf("ditto stage: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if r.DryRun {
		r.Logf("[dry-run] would install %s → %s", staged, dst)
		return nil
	}
	r.Logf("… installing into %s", dst)
	_, directErr := os.Stat(filepath.Dir(dst))
	_ = directErr
	// Try a direct write; fall back to the admin dialog.
	script := fmt.Sprintf(`rm -rf %q && /usr/bin/ditto %q %q`, dst, staged, dst)
	if _, err := runOut("/usr/bin/ditto", staged, dst); err != nil {
		r.Logf("… direct write denied, asking for administrator permission")
		esc := strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace
		osa := fmt.Sprintf(`do shell script %q with administrator privileges`, esc(script))
		if out, err := runOut("osascript", "-e", osa); err != nil {
			return fmt.Errorf("admin install: %v: %s", err, strings.TrimSpace(out))
		}
	}
	// Post-copy verification: the pitfall detector (2026-11-29, 0-byte installs).
	bin := filepath.Join(dst, "Contents", "MacOS", r.Pin.Alma.AppName)
	st, err := os.Stat(bin)
	if err != nil {
		return fmt.Errorf("installed binary missing: %w", err)
	}
	if st.Size() < 1<<20 {
		return fmt.Errorf("installed binary suspiciously small (%d B) — refusing to continue", st.Size())
	}
	if out, err := runOut("/usr/libexec/PlistBuddy", "-c", "Print :CFBundleShortVersionString",
		filepath.Join(dst, "Contents", "Info.plist")); err != nil || out != r.Pin.Alma.Version {
		return fmt.Errorf("installed version %q ≠ pin (err %v)", out, err)
	}
	r.Logf("✓ installed %s %s (%d MB binary verified)", r.Pin.Alma.AppName, r.Pin.Alma.Version, st.Size()>>20)
	return nil
}

// FetchDMG ensures the pinned dmg is present at dest, hash-verified.
func (r *Runner) FetchDMG(dest string) error {
	_, err := r.fetchDMG(dest)
	return err
}

// VerifyDMGApp mounts the dmg and checks the app against the pin. The mount
// stays attached for InstallAppFrom (or until finishMount in dry-run).
func (r *Runner) VerifyDMGApp(dest string) error {
	mp, err := r.mountPoint(dest)
	if err != nil {
		return err
	}
	r.mount = mp
	app, err := r.inspectApp(mp)
	if err != nil {
		r.finishMount()
		return err
	}
	r.srcApp = app
	return nil
}

// InstallAppFrom stages + installs the verified app into /Applications.
func (r *Runner) InstallAppFrom(dest string) error {
	if r.srcApp == "" {
		if err := r.VerifyDMGApp(dest); err != nil {
			return err
		}
	}
	err := r.installApp(r.srcApp)
	r.finishMount()
	return err
}

func (r *Runner) finishMount() {
	if r.mount == "" {
		return
	}
	_, _ = runOut("hdiutil", "detach", r.mount)
	r.mount, r.srcApp = "", ""
}

// magpieBin locates the magpie CLI.
func magpieBin() string {
	for _, p := range []string{
		filepath.Join(os.Getenv("HOME"), ".local", "bin", "magpie"),
		"/usr/local/bin/magpie", "/opt/homebrew/bin/magpie",
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	if p, err := exec.LookPath("magpie"); err == nil {
		return p
	}
	return ""
}

// semverAtLeast compares dotted numeric versions: got >= want.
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
	for i := 0; i < len(w); i++ {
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

// InstallMagpie runs the official installer script (it self-falls-back from
// the R2 host to github.com — measured 2026-12-28), then verifies the
// resulting CLI version against the pin. The script is downloaded to a real
// file first (no stdin installs).
func (r *Runner) InstallMagpie() error {
	if r.DryRun {
		r.Logf("[dry-run] would run installer from %s, then verify version ≥ %s", r.Pin.Magpie.InstallerURL, r.Pin.Magpie.Version)
		return nil
	}
	if bin := magpieBin(); bin != "" {
		if out, err := runOut(bin, "--version"); err == nil && semverAtLeast(out, r.Pin.Magpie.Version) {
			r.Logf("✓ magpie %s already installed (≥ pin %s) — skipping installer", out, r.Pin.Magpie.Version)
			return nil
		}
	}
	tmp, err := os.CreateTemp("", "valma-magpie-install-*.sh")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	resp, err := http.Get(r.Pin.Magpie.InstallerURL) //nolint:gosec — pinned installer URL
	if err != nil {
		return fmt.Errorf("fetch magpie installer: %w", err)
	}
	n, _ := io.Copy(tmp, resp.Body)
	resp.Body.Close()
	tmp.Close()
	if n < 200 {
		return fmt.Errorf("magpie installer suspiciously small (%d B)", n)
	}
	r.Logf("… running magpie installer (%d KB script)", n>>10)
	if out, err := r.runLog("sh", tmp.Name()); err != nil {
		r.Logf("  installer said: %s", lastLines(out, 5))
		return fmt.Errorf("magpie installer failed: %w", err)
	}
	bin := magpieBin()
	if bin == "" {
		return fmt.Errorf("magpie CLI not on PATH after install (open a fresh terminal and re-run)")
	}
	ver, err := runOut(bin, "--version")
	if err != nil {
		return fmt.Errorf("magpie --version: %w", err)
	}
	if !semverAtLeast(ver, r.Pin.Magpie.Version) {
		return fmt.Errorf("magpie %s < pinned %s", ver, r.Pin.Magpie.Version)
	}
	r.Logf("✓ magpie %s installed (%s)", ver, bin)
	return nil
}

// StartDaemon installs the launchd service and waits for the gateway.
func (r *Runner) StartDaemon() error {
	if r.DryRun {
		r.Logf("[dry-run] would install magpie daemon (--web) and wait for %s", r.Pin.Gateway.Models)
		return nil
	}
	bin := magpieBin()
	if out, err := runOut(bin, "daemon", "status"); err == nil && strings.Contains(out, "running") {
		r.Logf("✓ magpie daemon already running")
	} else {
		r.Logf("… installing magpie daemon (launchd, survives reboot)")
		if out, err := r.runLog(bin, "daemon", "install", "--web"); err != nil {
			return fmt.Errorf("daemon install: %v: %s", err, lastLines(out, 5))
		}
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(r.Pin.Gateway.Models) //nolint:gosec — loopback, pinned
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				r.Logf("✓ gateway answering on %s", r.Pin.Gateway.Base)
				return nil
			}
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("gateway %s did not answer within 60s", r.Pin.Gateway.Models)
}

// LaunchAlma opens the app and waits for its local API.
func (r *Runner) LaunchAlmaAndWait() error {
	if r.DryRun {
		r.Logf("[dry-run] would launch %s and wait for %s", r.Pin.Alma.AppName, r.Pin.AlmaAPI)
		return nil
	}
	if resp, err := http.Get(r.Pin.AlmaAPI + "/api/settings"); err == nil { //nolint:gosec
		resp.Body.Close()
		r.Logf("✓ %s already running (local API up)", r.Pin.Alma.AppName)
		return nil
	}
	r.Logf("… launching %s", r.Pin.Alma.AppName)
	if out, err := runOut("open", "-a", r.Pin.Alma.AppName); err != nil {
		return fmt.Errorf("open -a %s: %v: %s", r.Pin.Alma.AppName, err, out)
	}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(r.Pin.AlmaAPI + "/api/settings") //nolint:gosec
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				r.Logf("✓ %s local API answering on %s", r.Pin.Alma.AppName, r.Pin.AlmaAPI)
				return nil
			}
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("%s local API did not answer within 90s", r.Pin.Alma.AppName)
}

// almaBin locates the alma CLI.
func almaBin() string {
	for _, p := range []string{filepath.Join(os.Getenv("HOME"), ".local", "bin", "alma"), "/usr/local/bin/alma"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	if p, err := exec.LookPath("alma"); err == nil {
		return p
	}
	return ""
}

// WireModel shells out to `magpie alma <pinned model>` — the upstream CLI
// implements the /api/providers + /api/settings dance, and staying on it
// keeps us out of Alma's internals. Then verifies chat.defaultModel.
func (r *Runner) WireModel() error {
	if r.DryRun {
		r.Logf("[dry-run] would run: magpie alma %s (then verify chat.defaultModel)", r.Pin.Magpie.Model)
		return nil
	}
	bin := magpieBin()
	if out, err := r.runLog(bin, "alma", r.Pin.Magpie.Model); err != nil {
		return fmt.Errorf("magpie alma: %v: %s", err, lastLines(out, 5))
	}
	ab := almaBin()
	if ab == "" {
		return fmt.Errorf("alma CLI not found after install")
	}
	got, err := runOut(ab, "config", "get", "chat.defaultModel")
	if err != nil {
		return fmt.Errorf("alma config get: %w", err)
	}
	want := "magpie:" + r.Pin.Magpie.Model
	if strings.TrimSpace(got) != want {
		return fmt.Errorf("chat.defaultModel = %q, want %q", got, want)
	}
	r.Logf("✓ Alma default model wired to %s", want)
	return nil
}

// modelListed reports whether the pinned model is in magpie's catalog.
func (r *Runner) modelListed() bool {
	out, err := runOut(magpieBin(), "models")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == r.Pin.Magpie.Model {
			return true
		}
	}
	return false
}

// WaitForModelKey is THE one human step: the human pastes the provider API
// key into Magpie's own UI (never into this process). We open the Magpie UI,
// then poll until the pinned model appears in the catalog.
func (r *Runner) WaitForModelKey() error {
	if r.DryRun {
		r.Logf("[dry-run] would open Magpie's UI and wait for %s to appear in its catalog (human enters the key there)", r.Pin.Magpie.Model)
		return nil
	}
	if r.modelListed() {
		r.Logf("✓ model %s already served — key step skipped", r.Pin.Magpie.Model)
		return nil
	}
	_ = exec.Command("open", "-a", "magpie").Run()
	r.Logf("")
	r.Logf("┌─────────────────────────────────────────────────────────────┐")
	r.Logf("│  YOUR ONE MANUAL STEP                                       │")
	r.Logf("│  In the Magpie window that just opened:                     │")
	r.Logf("│    Providers → + Add provider → pick your vendor tile →     │")
	r.Logf("│    paste YOUR API KEY → Save.                               │")
	r.Logf("│  (The key lives only in Magpie. Never in a chat/terminal.)  │")
	r.Logf("└─────────────────────────────────────────────────────────────┘")
	r.Logf("")
	deadline := time.Now().Add(15 * time.Minute)
	for time.Now().Before(deadline) {
		if r.modelListed() {
			r.Logf("✓ model %s is now served by the gateway", r.Pin.Magpie.Model)
			return nil
		}
		r.Logf("… waiting for %s in magpie's catalog (re-checking every 20s, %d min left) — press Enter to re-check now",
			r.Pin.Magpie.Model, int(time.Until(deadline).Minutes()))
		r.promptEnter()
		time.Sleep(20 * time.Second)
	}
	return fmt.Errorf("model %s never appeared in magpie's catalog (15 min) — did the key save?", r.Pin.Magpie.Model)
}

func (r *Runner) promptEnter() {
	if r.Stdin == nil {
		return
	}
	go func() {
		b := bufio.NewReader(r.Stdin)
		_, _ = b.ReadString('\n')
	}()
}

// ProveRoundTrip sends one real prompt through Alma → magpied → provider.
// Dry-run reports (true, nil): a dry run PROVES NOTHING BY DESIGN, and the
// caller treats the dry case as green so no failure dialog is raised.
func (r *Runner) ProveRoundTrip() (bool, error) {
	if r.DryRun {
		r.Logf("[dry-run] would send the ALMA_MAGPIE_OK round-trip through Alma")
		return true, nil
	}
	ab := almaBin()
	mark := "ALMA_MAGPIE_OK"
	out, err := runOut(ab, "thread", "spawn", "valma setup check",
		"Reply with exactly this one word and nothing else: "+mark)
	if err != nil {
		return false, fmt.Errorf("thread spawn: %v: %s", err, lastLines(out, 3))
	}
	tid := lastLine(out)
	if _, err := runOut(ab, "thread", "wait", tid, "--timeout", "120"); err != nil {
		r.Logf("  (thread wait: %v — reading messages anyway)", err)
	}
	msgs, err := runOut(ab, "thread", "messages", tid, "5")
	if err != nil {
		return false, fmt.Errorf("thread messages: %w", err)
	}
	r.LogRaw(msgs)
	if strings.Contains(msgs, mark) {
		r.Logf("✓ live round-trip answered with %s — the chain works", mark)
		return true, nil
	}
	return false, fmt.Errorf("round-trip did not answer with %s", mark)
}

// Alert surfaces the result as a GUI dialog (a dummy must SEE it).
// Dry-run NEVER pops dialogs: tests run over ssh against real people's Macs.
func (r *Runner) Alert(ok bool, detail string) {
	if r.DryRun {
		r.Logf("[dry-run] would show %s dialog (%s)", map[bool]string{true: "success", false: "failure"}[ok], firstLine(detail))
		return
	}
	title, body := "Valma", ""
	if ok {
		body = "✅ Setup complete.\n\nAlma is ready — start chatting."
	} else {
		body = "⚠️ Setup did not finish.\n\n" + detail + "\n\nSee valma-setup-log.txt (send it to your helper)."
	}
	esc := strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace
	script := fmt.Sprintf(`display dialog %q with title %q buttons {"OK"} default button 1 with icon note`,
		esc(body), esc(title))
	_ = exec.Command("osascript", "-e", script).Run()
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	return lines[len(lines)-1]
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}
