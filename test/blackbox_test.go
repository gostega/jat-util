// Package test drives the built jat binary the way a person does: real
// arguments, real files in a scratch $HOME, and — for the menus — a real
// pseudo-terminal. Unit tests of the package internals live beside the code
// in ../cli; these are the checks that only mean something end to end.
package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var jat string // path to the binary built by TestMain

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "jat-blackbox-")
	if err != nil {
		panic(err)
	}
	jat = filepath.Join(dir, "jat")
	build := exec.Command("go", "build", "-o", jat, "..")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic("build failed: " + err.Error())
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// noBrew keeps a Homebrew the machine has off PATH, as GitHub's runners do,
// from counting as installed.
const noBrew = "HOMEBREW_PREFIX=/nonexistent"

// run executes jat with HOME pointed at home and stdin closed (no terminal),
// returning combined output. Extra env entries are appended.
func run(t *testing.T, home string, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(jat, args...)
	cmd.Env = append([]string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "TERM=dumb", noBrew}, env...)
	cmd.Stdin = nil
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, _ := os.ReadFile(p)
	return string(b)
}

// oldHome is a machine with a few known config files on it.
func oldHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	writeFiles(t, home, map[string]string{
		".gitconfig":             "[user]\n  name = James\n  email = old@example.test\n",
		".gitconfig-personal":    "[user]\n  email = me@example.test\n",
		".zshrc":                 "export A=1\n",
		".config/ghostty/config": "font-family = JetBrains Mono\n",
	})
	return home
}

func TestFileTransportRoundTrip(t *testing.T) {
	old, new := oldHome(t), t.TempDir()
	writeFiles(t, new, map[string]string{".gitconfig": "local edit\n", ".zshrc": "export A=1\n"})
	bundle := filepath.Join(t.TempDir(), "b.tar.gz")

	out, err := run(t, old, nil, "migrate", "send", "--transport", "file", "--all", "--out", bundle)
	if err != nil {
		t.Fatalf("send: %v\n%s", err, out)
	}

	out, err = run(t, new, nil, "migrate", "receive", bundle, "--show")
	if err != nil {
		t.Fatalf("receive --show: %v\n%s", err, out)
	}
	for _, want := range []string{"differs    git", "absent     ghostty", "identical  zsh", "would write", "(overwrites; keeps .gitconfig.pre-jat-"} {
		if !strings.Contains(out, want) {
			t.Errorf("--show output missing %q:\n%s", want, out)
		}
	}
	if readFile(t, filepath.Join(new, ".gitconfig")) != "local edit\n" {
		t.Fatal("--show changed a file")
	}

	out, err = run(t, new, nil, "migrate", "receive", bundle, "--all")
	if err != nil {
		t.Fatalf("receive --all: %v\n%s", err, out)
	}
	if readFile(t, filepath.Join(new, ".gitconfig")) != readFile(t, filepath.Join(old, ".gitconfig")) {
		t.Error(".gitconfig not replaced")
	}
	if readFile(t, filepath.Join(new, ".gitconfig.pre-jat-"+keyFrom(out))) != "local edit\n" {
		t.Error("backup of the overwritten file missing or wrong")
	}
	if readFile(t, filepath.Join(new, ".config/ghostty/config")) == "" {
		t.Error("new directory item not written")
	}

	out, _ = run(t, new, nil, "migrate", "receive", bundle, "--all")
	if !strings.Contains(out, "nothing to write") {
		t.Errorf("second receive should find everything identical:\n%s", out)
	}

	out, err = run(t, new, nil, "migrate", "inspect", bundle, "--files")
	if err != nil || !strings.Contains(out, ".gitconfig-personal") || strings.Contains(out, "me@example.test") {
		t.Errorf("inspect --files should list paths and never contents: %v\n%s", err, out)
	}
}

// keyFrom pulls the migration key out of receive's "pre-jat-<key>" hint.
func keyFrom(out string) string {
	i := strings.Index(out, "pre-jat-")
	if i < 0 {
		return ""
	}
	return out[i+8 : i+12]
}

func TestHostileBundleIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	old := oldHome(t)
	bundle := filepath.Join(t.TempDir(), "b.tar.gz")
	if out, err := run(t, old, nil, "migrate", "send", "--transport", "file", "--all", "--out", bundle); err != nil {
		t.Fatal(out)
	}
	// Splice a traversing entry into the bundle with tar itself.
	dir := t.TempDir()
	if out, err := exec.Command("sh", "-c", "cd "+dir+" && tar xzf "+bundle+" && mkdir -p home/.. && printf evil > evil && tar czf "+bundle+" home/../evil home manifest.json").CombinedOutput(); err != nil {
		t.Skipf("could not build a hostile bundle with this tar: %v %s", err, out)
	}
	root := t.TempDir()
	new := filepath.Join(root, "home")
	os.MkdirAll(new, 0o755)
	out, err := run(t, new, nil, "migrate", "receive", bundle, "--all")
	if err == nil || !strings.Contains(out, "refusing bundle") {
		t.Errorf("hostile bundle accepted: %v\n%s", err, out)
	}
	if entries, _ := os.ReadDir(new); len(entries) != 0 {
		t.Errorf("files written despite refusal: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(root, "evil")); err == nil {
		t.Error("traversal escaped $HOME")
	}
}

func TestVaultTransportThroughStandInOp(t *testing.T) {
	store := t.TempDir()
	testdata, _ := filepath.Abs("testdata")
	env := []string{"PATH=" + testdata + ":" + os.Getenv("PATH"), "FAKE_OP_STORE=" + store}
	old, new := oldHome(t), t.TempDir()

	if out, err := run(t, old, env, "vault", "set", "--manager", "1password", "Shared"); err == nil || !strings.Contains(out, "not your private vault") {
		t.Fatalf("a shared vault was accepted: %v\n%s", err, out)
	}
	if out, err := run(t, old, env, "vault", "set", "--manager", "1password", "Private"); err != nil {
		t.Fatalf("vault set: %v\n%s", err, out)
	}
	out, err := run(t, old, env, "migrate", "send", "--transport", "vault", "--all")
	if err != nil || !strings.Contains(out, "filed jat/migrate/") {
		t.Fatalf("send: %v\n%s", err, out)
	}
	title := strings.TrimSpace(readFile(t, filepath.Join(store, "title")))
	if !strings.HasPrefix(title, "jat/migrate/") || readFile(t, filepath.Join(store, "tags")) == "" {
		t.Errorf("document filed without jat's marks: %q", title)
	}

	// The receiving machine has the same vault configured.
	writeFiles(t, new, map[string]string{".jat/config.json": readFile(t, filepath.Join(old, ".jat/config.json"))})
	out, err = run(t, new, env, "migrate", "receive", "--transport", "vault", "--all")
	if err != nil {
		t.Fatalf("receive: %v\n%s", err, out)
	}
	if readFile(t, filepath.Join(new, ".zshrc")) != "export A=1\n" {
		t.Error("bundle did not arrive intact through the vault")
	}
	if matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "jat-receive-*")); len(matches) != 0 {
		t.Errorf("temp bundle left behind: %v", matches)
	}

	// cleanup <key> --show lists the vault copy and deletes nothing.
	key := strings.Split(strings.TrimPrefix(title, "jat/migrate/"), "/")[0]
	out, err = run(t, new, env, "migrate", "cleanup", key, "--show")
	if err != nil || !strings.Contains(out, "would delete") || !strings.Contains(out, title) {
		t.Errorf("cleanup --show: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(store, "doc")); err != nil {
		t.Fatal("cleanup --show deleted the vault document")
	}
	if out, err := run(t, new, env, "migrate", "cleanup", key, "--yes"); err != nil {
		t.Fatalf("cleanup --yes: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(store, "doc")); err == nil {
		t.Error("cleanup --yes left the vault document")
	}
}

func TestNoTerminalNeverPrompts(t *testing.T) {
	old := oldHome(t)
	bundle := filepath.Join(t.TempDir(), "b.tar.gz")
	run(t, old, nil, "migrate", "send", "--transport", "file", "--all", "--out", bundle)
	for _, args := range [][]string{
		{"migrate"},
		{"migrate", "send"},
		{"migrate", "receive", bundle},
		{"migrate", "cleanup", "0000"},
	} {
		out, err := run(t, t.TempDir(), nil, args...)
		if err == nil && !strings.Contains(out, "nothing") {
			t.Errorf("%v succeeded without a terminal:\n%s", args, out)
		}
		if strings.Contains(out, "\x1b[?1049h") {
			t.Errorf("%v took the alternate screen without a terminal", args)
		}
	}
}

// A fresh download installs itself: onto a PATH dir if one is writable,
// else ~/.local/bin with the PATH line added to the shell rc, then removes
// the download and runs init.
func TestInstallSelf(t *testing.T) {
	home := t.TempDir()
	dl := filepath.Join(t.TempDir(), "jat")
	if err := exec.Command("cp", jat, dl).Run(); err != nil {
		t.Fatal(err)
	}
	// Nothing on PATH is writable-and-ours, so ~/.local/bin is chosen.
	env := []string{"SHELL=/bin/zsh"}
	cmd := exec.Command(dl, "install", "--self", "--show")
	cmd.Env = append([]string{"HOME=" + home, "PATH=/usr/bin:/bin"}, env...)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "would add to "+filepath.Join(home, ".zshrc")) {
		t.Fatalf("--show: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(home, ".local/bin/jat")); err == nil {
		t.Fatal("--show installed something")
	}

	cmd = exec.Command("./jat", "install", "--self", "--yes")
	cmd.Dir = filepath.Dir(dl)
	cmd.Env = append([]string{"HOME=" + home, "PATH=/usr/bin:/bin"}, env...)
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install --self: %v\n%s", err, out)
	}
	installed := filepath.Join(home, ".local/bin/jat")
	if info, err := os.Stat(installed); err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("binary not installed executable: %v", err)
	}
	if !strings.Contains(readFile(t, filepath.Join(home, ".zshrc")), `export PATH="$HOME/.local/bin:$PATH"`) {
		t.Error("PATH line not added to .zshrc")
	}
	if _, err := os.Stat(dl); err == nil {
		t.Error("the download was left behind")
	}
	if _, err := os.Stat(filepath.Join(home, ".jat/config.json")); err != nil {
		t.Error("init did not run")
	}
	// Running the installed copy again is a no-op.
	cmd = exec.Command(installed, "install", "jat")
	cmd.Env = []string{"HOME=" + home, "PATH=" + filepath.Join(home, ".local/bin") + ":/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "already installed") {
		t.Errorf("second install: %v\n%s", err, out)
	}
	// A binary that is not ./jat is never removed, wherever it lives.
	if _, err := os.Stat(jat); err != nil {
		t.Fatal("self-install removed a binary that was not the ./jat download")
	}
}

// The issue's own example: a user installer for Claude Code's native script
// becomes what `jat install claude` runs, --show prints exactly that, and a
// per-invocation --<method> still overrides it.
func TestUserInstallerBecomesTheDefault(t *testing.T) {
	home := t.TempDir()
	if out, err := run(t, home, nil, "init", "--profile", "macos", "--host", "test"); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	script := "curl -fsSL https://claude.ai/install.sh | bash"
	if out, err := run(t, home, nil, "install", "add-installer", "claude-native", "--method", "curlscript", "--command", script); err != nil {
		t.Fatalf("add-installer: %v\n%s", err, out)
	}
	if out, err := run(t, home, nil, "install", "set-default", "claude", "claude-native"); err != nil {
		t.Fatalf("set-default: %v\n%s", err, out)
	}

	out, err := run(t, home, nil, "install", "claude", "--show")
	if err != nil || !strings.Contains(out, "method:  curlscript") || !strings.Contains(out, "command: "+script) {
		t.Fatalf("install claude --show: %v\n%s", err, out)
	}
	// The plan behind --all and the menu reads the same table.
	out, err = run(t, home, []string{"PATH=/usr/bin:/bin"}, "install", "--all", "--dry-run")
	if err != nil || !strings.Contains(out, "claude         curlscript "+script) {
		t.Errorf("install --all --dry-run ignores the user's default for claude: %v\n%s", err, out)
	}
	out, err = run(t, home, nil, "install", "claude", "--manual", "--show")
	if err != nil || !strings.Contains(out, "method:  manual") {
		t.Fatalf("install claude --manual --show: %v\n%s", err, out)
	}
	out, _ = run(t, home, nil, "list")
	if !strings.Contains(out, "curlscript (claude-native)") {
		t.Errorf("list does not show the user's installer:\n%s", out)
	}

	// An installer in use cannot be removed out from under its tool.
	if out, err := run(t, home, nil, "install", "remove-installer", "claude-native"); err == nil {
		t.Errorf("remove-installer of a default succeeded:\n%s", out)
	}
	if out, err := run(t, home, nil, "install", "unset-default", "claude"); err != nil {
		t.Fatalf("unset-default: %v\n%s", err, out)
	}
	out, _ = run(t, home, nil, "install", "claude", "--show")
	if !strings.Contains(out, "method:  manual") {
		t.Errorf("after unset-default, claude is not back to built-in:\n%s", out)
	}
}

func TestInstallAllDryRunIsAPlanOnly(t *testing.T) {
	home := t.TempDir()
	writeFiles(t, home, map[string]string{".jat/config.json": `{"profile":"macos","host":"test-mac"}`})
	for _, flag := range []string{"--dry-run", "--preview", "--show"} {
		out, err := run(t, home, []string{"PATH=/usr/bin:/bin"}, "install", "--all", flag)
		if err != nil {
			t.Fatalf("%s: %v\n%s", flag, err, out)
		}
		for _, want := range []string{"in dependency order", "→   homebrew", "→   mise", "·   docker"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s plan missing %q:\n%s", flag, want, out)
			}
		}
		// Any cask will do: which apps are already installed (and so dropped
		// from the plan) depends on the machine running the test.
		if cask := strings.Index(out, " cask "); cask >= 0 && strings.Index(out, "homebrew") > cask {
			t.Errorf("%s: homebrew should come before the casks that need it", flag)
		}
	}
	// Without a terminal and without --all, bare install explains itself.
	out, err := run(t, home, nil, "install")
	if err == nil || !strings.Contains(out, "--all") {
		t.Errorf("bare install without a terminal: %v\n%s", err, out)
	}
}

// A bundle straight from a Bitwarden Send. bw is a stand-in: "receive" copies
// the file named by FAKE_SEND to --output, and anything else fails, since
// this path must need no sign-in.
func TestReceiveFromASendLink(t *testing.T) {
	const link = "https://send.bitwarden.com/#abc123/s3cretkey"
	from := oldHome(t)
	b := filepath.Join(t.TempDir(), "b.tar.gz")
	if out, err := run(t, from, nil, "migrate", "send", "--transport", "file", "--out", b, "--all"); err != nil {
		t.Fatalf("send: %v\n%s", err, out)
	}
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "bw"), []byte(`#!/bin/sh
[ "$1 $2 $4" = "receive --output `+link+`" ] || { echo "unexpected: $1" >&2; exit 1; }
[ -n "$FAKE_SEND" ] || { printf 'Not found.' >&2; exit 1; }
cp "$FAKE_SEND" "$3"
`), 0o755)
	path := "PATH=" + bin + ":" + os.Getenv("PATH")

	home := t.TempDir()
	out, err := run(t, home, []string{path, "FAKE_SEND=" + b}, "migrate", "receive", link, "--all")
	if err != nil {
		t.Fatalf("receive: %v\n%s", err, out)
	}
	if readFile(t, filepath.Join(home, ".zshrc")) != readFile(t, filepath.Join(from, ".zshrc")) {
		t.Error(".zshrc did not arrive")
	}
	if strings.Contains(out, "s3cretkey") {
		t.Errorf("the link was printed:\n%s", out)
	}

	junk := filepath.Join(t.TempDir(), "junk")
	os.WriteFile(junk, []byte("not a bundle"), 0o644)
	for name, c := range map[string]struct {
		env  []string
		args []string
		want string
	}{
		"gone":            {[]string{path}, []string{link}, "could not download"},
		"not a bundle":    {[]string{path, "FAKE_SEND=" + junk}, []string{link}, "does not hold a jat bundle"},
		"two sources":     {[]string{path}, []string{link, "--key", "7f3a"}, "its own source"},
		"no bw installed": {[]string{"PATH=" + t.TempDir()}, []string{link}, "jat install bw"},
	} {
		h := t.TempDir()
		out, err := run(t, h, c.env, append([]string{"migrate", "receive", "--all"}, c.args...)...)
		if err == nil || !strings.Contains(out, c.want) || strings.Contains(out, "s3cretkey") {
			t.Errorf("%s: err %v, want %q\n%s", name, err, c.want, out)
		}
		if e, _ := os.ReadDir(h); len(e) != 0 {
			t.Errorf("%s: something was written", name)
		}
	}
}

// The README in order: install jat, then bring the old machine's settings.
// jat still has to be found afterwards, and one file can be taken alone.
func TestReceiveKeepsJatsPathLineAndCanTakeOneFile(t *testing.T) {
	old := t.TempDir()
	writeFiles(t, old, map[string]string{".bashrc": "export OLD=1\n", ".bash_aliases": "alias ll='ls -l'\n", ".jat/config.json": `{"profile":"debian","host":"old"}`})
	bundle := filepath.Join(t.TempDir(), "b.tar.gz")
	if out, err := run(t, old, nil, "migrate", "send", "--transport", "file", "--all", "--out", bundle); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	added := "# added by jat install --self\nexport PATH=\"$HOME/.local/bin:$PATH\"\n"
	mine := "export NEW=1\n\n" + added

	home := t.TempDir()
	writeFiles(t, home, map[string]string{".bashrc": mine, ".jat/config.json": `{"profile":"debian","host":"new"}`})
	for _, show := range []bool{true, false} {
		args := []string{"migrate", "receive", bundle, "--only", ".bash_aliases"}
		if show {
			args = append(args, "--show")
		}
		if out, err := run(t, home, nil, args...); err != nil || strings.Contains(out, ".bashrc") {
			t.Fatalf("--only: %v\n%s", err, out)
		}
		if fileExists(filepath.Join(home, ".bash_aliases")) == show {
			t.Errorf("--show %v wrote the wrong thing", show)
		}
	}
	if readFile(t, filepath.Join(home, ".bashrc")) != mine {
		t.Error("--only .bash_aliases changed .bashrc")
	}

	out, err := run(t, home, nil, "migrate", "receive", bundle, "--all")
	if err != nil || !strings.Contains(out, "keeps the line from `jat install --self`") {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := readFile(t, filepath.Join(home, ".bashrc")); got != "export OLD=1\n\n"+added {
		t.Errorf(".bashrc:\n%s", got)
	}
	if out, _ := run(t, home, nil, "migrate", "receive", bundle, "--all"); !strings.Contains(out, "already identical") {
		t.Errorf("a second receive found something to do:\n%s", out)
	}
}

// Screen Cam's settings and presets move; the file it writes while saving does
// not.
func TestMigrateCarriesScreenCam(t *testing.T) {
	const dir = ".config/screen-cam/"
	config, presets := `{"fps": 15}`+"\n", `[{"name": "Label", "width": 640, "height": 480}]`+"\n"
	old, home := t.TempDir(), t.TempDir()
	writeFiles(t, old, map[string]string{dir + "config.json": config, dir + "presets.json": presets, dir + "config.json.tmp": "{"})
	writeFiles(t, home, map[string]string{dir + "presets.json": "[]\n"})
	bundle := filepath.Join(t.TempDir(), "b.tar.gz")
	if out, err := run(t, old, nil, "migrate", "send", "--transport", "file", "--all", "--out", bundle); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := run(t, home, nil, "migrate", "receive", bundle, "--all"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for name, want := range map[string]string{"config.json": config, "presets.json": presets} {
		if got := readFile(t, filepath.Join(home, dir, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if fileExists(filepath.Join(home, dir, "config.json.tmp")) {
		t.Error("the half-written file came along")
	}
}
