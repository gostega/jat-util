package test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

// A terminal session against the binary. Keys are written raw; frames are
// whatever the program has drawn since the last key. A goroutine pumps the
// pty into a channel: read deadlines on a blocking pty master are a no-op,
// so a plain Read would wait forever on a quiet program.
type tui struct {
	t   *testing.T
	f   *os.File
	cmd *exec.Cmd
	all bytes.Buffer
	in  chan []byte
}

// noPty skips a test that needs a terminal where there is none to be had. CI
// has one, so there it is a failure: a skip would hide that nothing ran.
func noPty(t *testing.T, err error) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatalf("no pty available: %v", err)
	}
	t.Skipf("no pty available: %v", err)
}

func startTUI(t *testing.T, home string, cols, rows int, args ...string) *tui {
	t.Helper()
	return startTUIPath(t, home, os.Getenv("PATH"), cols, rows, args...)
}

// startTUIPath runs the TUI with an explicit PATH. Anything that reports
// "installed" must get one the test controls, never the machine's: macOS
// ships /usr/bin/ruby, so the real PATH made ruby un-tickable on a Mac.
func startTUIPath(t *testing.T, home, path string, cols, rows int, args ...string) *tui {
	t.Helper()
	cmd := exec.Command(jat, args...)
	cmd.Env = []string{"HOME=" + home, "PATH=" + path, "TERM=xterm-256color", noBrew}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})
	if err != nil {
		noPty(t, err)
	}
	s := &tui{t: t, f: f, cmd: cmd, in: make(chan []byte, 64)}
	go func() {
		buf := make([]byte, 65536)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				s.in <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				close(s.in)
				return
			}
		}
	}()
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait(); f.Close() })
	s.settle(1500 * time.Millisecond)
	return s
}

// settle collects output until the program has been quiet for a while,
// answering the terminal queries Bubble Tea sends on startup so it does not
// wait on them. d is the longest it waits for the first byte.
func (s *tui) settle(d time.Duration) string {
	var got bytes.Buffer
	wait := d
	for {
		select {
		case chunk, ok := <-s.in:
			if !ok {
				return got.String()
			}
			got.Write(chunk)
			s.all.Write(chunk)
			if bytes.Contains(chunk, []byte("\x1b]11;?")) {
				s.f.Write([]byte("\x1b]11;rgb:0000/0000/0000\x1b\\"))
			}
			if bytes.Contains(chunk, []byte("\x1b[6n")) {
				s.f.Write([]byte("\x1b[1;1R"))
			}
			wait = 400 * time.Millisecond
		case <-time.After(wait):
			return got.String()
		}
	}
}

func (s *tui) key(k string) string {
	s.f.Write([]byte(k))
	return s.settle(800 * time.Millisecond)
}

var ansi = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b\[[0-9;?]*[a-zA-Z]|\x1b[=>]`)

// plain strips escape codes and blank lines from a frame.
func plain(frame string) string {
	var lines []string
	for _, l := range strings.Split(ansi.ReplaceAllString(frame, ""), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, strings.TrimRight(l, " "))
		}
	}
	return strings.Join(lines, "\n")
}

const (
	up, down, left, right = "\x1b[A", "\x1b[B", "\x1b[D", "\x1b[C"
	enter, esc            = "\r", "\x1b"
)

func receiveScenario(t *testing.T) (home, bundle string) {
	old := oldHome(t)
	bundle = filepath.Join(t.TempDir(), "b.tar.gz")
	if out, err := run(t, old, nil, "migrate", "send", "--transport", "file", "--all", "--out", bundle); err != nil {
		t.Fatal(out)
	}
	home = t.TempDir()
	writeFiles(t, home, map[string]string{".gitconfig": "[user]\n  name = James\n  email = local@example.test\n", ".zshrc": "export A=1\n"})
	return home, bundle
}

// The menus are full screen, and the alternate screen is entered once for
// the whole run — toggling it per menu is what flickered (James, 2026-09-23).
func TestMenusTakeTheAlternateScreenOnce(t *testing.T) {
	home, bundle := receiveScenario(t)
	os.MkdirAll(filepath.Join(home, "Downloads"), 0o755)
	os.Rename(bundle, filepath.Join(home, "Downloads", "jat-migrate-7f3a.tar.gz")) // where the bundle chooser looks
	s := startTUI(t, home, 120, 30, "migrate")
	s.key(down) // Receive
	s.key(enter)
	s.key(enter) // File
	s.key(enter) // the one bundle
	frame := s.settle(500 * time.Millisecond)
	if got := bytes.Count(s.all.Bytes(), []byte("\x1b[?1049h")); got != 1 {
		t.Errorf("alternate screen entered %d times across four menus, want 1", got)
	}
	if !strings.Contains(plain(s.all.String()+frame), "What should land on this machine?") {
		t.Errorf("did not reach the picker:\n%s", plain(s.all.String()))
	}
	s.key(esc)
	if got := bytes.Count(s.all.Bytes(), []byte("\x1b[?1049l")); got != 1 {
		t.Errorf("alternate screen left %d times, want 1", got)
	}
	if !strings.Contains(plain(s.all.String()), "Cancelled") {
		t.Error("the cancel message did not survive leaving the alternate screen")
	}
}

func TestPreviewPaneWideAndNarrow(t *testing.T) {
	home, bundle := receiveScenario(t)

	// Wide: side pane with a real diff, list column still intact.
	s := startTUI(t, home, 120, 30, "migrate", "receive", bundle)
	s.key(down) // git
	frame := plain(s.key(right))
	for _, want := range []string{"what would change here", ".gitconfig  differs", "-   email = local@example.test", "+   email = old@example.test", "│"} {
		if !strings.Contains(frame, want) {
			t.Errorf("wide pane missing %q:\n%s", want, frame)
		}
	}
	for _, line := range strings.Split(frame, "\n") {
		if n := len([]rune(line)); n > 120 {
			t.Errorf("line wider than the terminal (%d): %q", n, line)
		}
	}
	if !strings.Contains(plain(s.key(left)), "→ preview") {
		t.Error("← did not close the pane")
	}

	// Narrow: full screen, list hidden, q returns.
	s = startTUI(t, home, 80, 24, "migrate", "receive", bundle)
	s.key(down)
	frame = plain(s.key(right))
	if !strings.Contains(frame, "what would change here") || strings.Contains(frame, "ghostty") {
		t.Errorf("80 columns should preview full screen with the list hidden:\n%s", frame)
	}
	if !strings.Contains(frame, "q or esc back to the list") {
		t.Error("full-screen help line missing")
	}
	frame = plain(s.key("q"))
	if !strings.Contains(frame, "ghostty") {
		t.Errorf("q did not return to the list:\n%s", frame)
	}
}

func TestSecretItemsNeverRenderContentsInTheTerminal(t *testing.T) {
	const secret = "BEGIN OPENSSH PRIVATE KEY"
	old := oldHome(t)
	writeFiles(t, old, map[string]string{".ssh/id_test": "-----" + secret + "-----\nAAAA\n"})
	bundle := filepath.Join(t.TempDir(), "b.tar.gz")
	if out, err := run(t, old, nil, "migrate", "send", "--transport", "file", "--all", "--include-secrets", "--out", bundle); err != nil {
		t.Fatal(out)
	}
	home := t.TempDir()
	s := startTUI(t, home, 120, 30, "migrate", "receive", bundle)
	// Walk every row with the pane open.
	s.key(right)
	for range 6 {
		s.key(down)
	}
	all := s.all.String()
	if strings.Contains(all, secret) || strings.Contains(all, "AAAA") {
		t.Fatal("secret file contents reached the terminal")
	}
	if !strings.Contains(plain(all), "hidden — this item holds credentials") {
		t.Error("secret item was never shown as hidden; did the walk reach it?")
	}
}

// Bare `jat install`: group tabs, the dependency tree, installed rows
// dimmed, and ticking a leaf ticks what it needs.
func TestInstallMenu(t *testing.T) {
	home := t.TempDir()
	writeFiles(t, home, map[string]string{".jat/config.json": `{"profile":"macos","host":"test-mac"}`})
	s := startTUIPath(t, home, t.TempDir(), 130, 45, "install")
	frame := plain(s.settle(300*time.Millisecond) + s.all.String())
	for _, want := range []string{"[ All", "Apps", "Package managers", "Runtimes", "homebrew", "├─ mise", "tab/shift+tab group", "ctrl+t invert"} {
		if !strings.Contains(frame, want) {
			t.Errorf("menu missing %q:\n%s", want, frame)
		}
	}
	// ruby hangs off mise which hangs off homebrew.
	if !regexp.MustCompile(`│\s+[├└]─ ruby`).MatchString(frame) {
		t.Errorf("ruby not drawn under mise:\n%s", frame)
	}

	// Runtimes tab, then tick ruby: mise and homebrew come along, explained.
	s.key("\t")
	s.key("\t")
	s.key("\t")
	frame = plain(s.key("\t"))
	if !strings.Contains(frame, "[ Runtimes") {
		t.Fatalf("four tabs did not reach Runtimes:\n%s", frame)
	}
	// Filter to ruby: the tree keeps its ancestors above it (homebrew, mise),
	// so the cursor reaches ruby with two downs. Frames are partial redraws,
	// so nothing here counts rows in a frame.
	s.key("r")
	s.key("u")
	s.key("b")
	s.key("y")
	s.key(down)
	s.key(down)
	frame = plain(s.key(" "))
	if !strings.Contains(frame, "3 of") {
		t.Errorf("ticking ruby should tick mise and homebrew too (3 selected):\n%s", frame)
	}
	if !strings.Contains(frame, "needed by a ticked row") {
		t.Errorf("auto-ticked rows not explained:\n%s", frame)
	}
	frame = plain(s.key(right))
	if !strings.Contains(frame, "mise use -g ruby") || !strings.Contains(frame, "needs") {
		t.Errorf("preview for ruby missing command or needs:\n%s", frame)
	}
	s.key(esc)
	s.key(esc)
	if !strings.Contains(plain(s.all.String()), "Nothing chosen") {
		t.Error("cancel message missing")
	}
}

// The template picker: action rows above file rows, each with its state, and
// esc changes nothing. PATH is empty, so "install tree" is honestly to do.
func TestTemplatePickerShowsActionsAndFiles(t *testing.T) {
	home := t.TempDir()
	writeFiles(t, home, map[string]string{
		".jat/config.json":                  `{"profile":"macos","host":"test-mac"}`,
		".jat/templates/demo/template.json": `{"description":"demo","actions":[{"do":"install","tool":"tree","note":"a small tool"}]}`,
		".jat/templates/demo/home/.zshrc":   "export DEMO=1\n",
	})
	s := startTUIPath(t, home, t.TempDir(), 120, 30, "migrate", "receive", "--template", "demo")
	frame := plain(s.settle(300*time.Millisecond) + s.all.String())
	for _, want := range []string{"Apply template demo?", "install tree", "to do", "zsh", "absent"} {
		if !strings.Contains(frame, want) {
			t.Errorf("picker missing %q:\n%s", want, frame)
		}
	}
	s.key(esc)
	s.settle(200 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err == nil {
		t.Error("esc still wrote .zshrc")
	}
}

// The whole journey: open two templates, bring a file and its install step
// across, look at the preview, save, and find it on disk.
func TestTemplateEditJourney(t *testing.T) {
	home := t.TempDir()
	tpl := filepath.Join(home, ".jat", "templates")
	writeFiles(t, tpl, map[string]string{
		"left/template.json":               `{"description": "l", "actions": [{"do": "install", "tool": "ghostty"}]}`,
		"left/home/.config/ghostty/config": "copy-on-select = clipboard\n",
		"right/template.json":              `{"description": "r"}`,
	})
	s := startTUI(t, home, 100, 30, "template", "edit", "left", "right")
	if v := plain(s.all.String()); !strings.Contains(v, "side by side") {
		t.Fatalf("no editor:\n%s", v)
	}
	s.key("\x1b[1;2C") // shift+right
	s.key("i")
	s.key("s")
	if _, err := os.Stat(filepath.Join(tpl, "right", "home")); err == nil {
		t.Fatal("written before the save was confirmed")
	}
	s.key(enter)
	s.key("q")
	if got := readFile(t, filepath.Join(tpl, "right/home/.config/ghostty/config")); got != "copy-on-select = clipboard\n" {
		t.Errorf("file = %q", got)
	}
	if got := readFile(t, filepath.Join(tpl, "right/template.json")); !strings.Contains(got, `{"do": "install", "tool": "ghostty"}`) {
		t.Errorf("template.json = %s", got)
	}
}

// The link can be pasted instead of typed as an argument, which keeps it out
// of shell history. A paste arrives as one burst.
func TestReceivePastedSendLink(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(bin, "bw"), []byte("#!/bin/sh\necho \"$4\" > \"$HOME/asked\"\nexit 1\n"), 0o755)
	s := startTUIPath(t, home, bin+":"+os.Getenv("PATH"), 100, 30, "migrate", "receive")
	s.key(down)
	s.key(down)
	if v := plain(s.key(enter)); !strings.Contains(v, "Paste the Send link") {
		t.Fatalf("no prompt:\n%s", v)
	}
	s.key("https://send.bitwarden.com/#abc/key")
	s.key(enter)
	if got := readFile(t, filepath.Join(home, "asked")); got != "https://send.bitwarden.com/#abc/key\n" {
		t.Errorf("bw was given %q", got)
	}
}

// bw's own prompt says only "Master password:". Someone who takes it for jat's
// will rightly refuse, so jat has to say whose it is before it appears, and
// say so again when it has the terminal back.
func TestBitwardenPromptIsLabelledAsBitwardens(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	bw := `#!/bin/sh
case "$1" in
status) s=locked
  case "$*" in *--session*) s=unlocked;; esac
  echo '{"userEmail":"sam@example.test","userId":"u1","status":"'$s'"}';;
unlock) printf '? Master password: ' >&2; read -r _; echo KEY-abc123;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "bw"), []byte(bw), 0o755); err != nil {
		t.Fatal(err)
	}
	s := startTUIPath(t, home, bin+":/usr/bin:/bin", 100, 30, "vault", "set", "--manager", "bitwarden")
	s.key("hunter2" + enter)
	out := plain(s.all.String())
	last := -1
	for _, want := range []string{"Bitwarden asks next, not jat.", filepath.Join(bin, "bw"), "── Bitwarden: bw unlock", "Master password:", "── back in jat", "saved to"} {
		i := strings.Index(out, want)
		if i <= last {
			t.Fatalf("%q is missing or out of order:\n%s", want, out)
		}
		last = i
	}
	if strings.Contains(out, "KEY-abc123") {
		t.Errorf("the session key was printed:\n%s", out)
	}
}

// Setting Bitwarden up from signed out, through a wrong password. The setup
// screen must be gone before Bitwarden's prompt appears: inside a jat screen
// it looks like jat asking.
func TestVaultSetupWizard(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	bw := `#!/bin/sh
case "$1" in
--version) echo 2026.9.0;;
status) s=unauthenticated
  case "$*" in *--session*) s=unlocked;; esac
  echo '{"userEmail":"sam@example.test","userId":"u1","status":"'$s'"}';;
login) printf '? Master password: ' >&2; read -r p
  [ "$p" = leave ] && exit 0 # what the real one does on ctrl+c
  [ "$p" = right ] || { echo 'Username or password is incorrect.' >&2; exit 1; }
  echo KEY-abc123;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "bw"), []byte(bw), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, home, map[string]string{".zshrc": "export A=1\n"})
	has := func(frame string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(plain(frame), w) {
				t.Fatalf("%q is missing:\n%s", w, plain(frame))
			}
		}
	}
	const enterScreen, leaveScreen = "\x1b[?1049h", "\x1b[?1049l"

	s := startTUIPath(t, home, bin+":/usr/bin:/bin", 120, 30, "migrate", "send", "--transport", "bitwarden")
	has(s.all.String(), "Set up a password manager", "bw 2026.9.0", "Bitwarden will ask for your email and master password", filepath.Join(bin, "bw"))

	s.key(enter)
	f := s.key("leave" + enter)
	has(f, "Bitwarden will ask for your email and master password")
	if strings.Contains(plain(f), "Press any key") {
		t.Error("leaving the prompt was treated as a failure")
	}

	f = s.key(enter)
	has(f, "Bitwarden asks next, not jat.", "Master password:")
	if i, j := strings.Index(f, leaveScreen), strings.Index(f, "Master password:"); i < 0 || i > j || strings.Contains(f[i:j], enterScreen) {
		t.Fatalf("Bitwarden's prompt came up inside the jat screen:\n%q", f)
	}

	f = s.key("wrong" + enter)
	has(f, "Username or password is incorrect.", "back in jat", "Press any key")
	if strings.Contains(f, enterScreen) {
		t.Fatal("the screen came back over a message nobody had read")
	}
	has(s.key(" "), "Bitwarden did not let jat in", "✗ Sign in", "enter try again")

	has(s.key("y"), "export BW_SESSION=$(bw login --raw)", "jat migrate send --transport bitwarden")
	s.key("y")
	s.key(enter)
	has(s.key("right"+enter), "Bitwarden is ready", "sam@example.test", "jat migrate receive --transport vault")
	has(s.key(enter), "What should leave this machine?")
	if out := s.all.String(); strings.Contains(out, "KEY-abc123") {
		t.Error("the session key was printed")
	}
	if got := readFile(t, filepath.Join(home, ".jat", "config.json")); !strings.Contains(got, `"u1"`) || strings.Contains(got, "KEY-abc123") {
		t.Errorf("config: %s", got)
	}
}
