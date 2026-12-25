package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newTerminal is a home whose shell starts with nothing jat put on PATH.
func newTerminal(t *testing.T, shell string) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", shell)
	t.Setenv("PATH", "/usr/bin:/bin")
	prevPath, prevLook := startPath, lookPath
	startPath = "/usr/bin:/bin"
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	t.Cleanup(func() { startPath, lookPath = prevPath, prevLook })
	return home
}

func TestStartupLine(t *testing.T) {
	local := "$HOME/.local/bin"
	for _, c := range []struct {
		name, tool, method, profile, shell, rc, have, path, want string
	}{
		{name: "a tool from mise", tool: "pnpm", method: "mise", shell: "bash", rc: ".bashrc", want: `eval "$(` + local + `/mise activate bash)"`},
		{name: "mise itself", tool: "mise", method: "curlscript", shell: "zsh", rc: ".zshrc", want: `eval "$(` + local + `/mise activate zsh)"`},
		{name: "fish", tool: "ruby", method: "mise", shell: "fish", rc: ".config/fish/config.fish", want: local + "/mise activate fish | source"},
		{name: "mise from Homebrew", tool: "mise", method: "brew", profile: "macos", shell: "zsh", rc: ".zshrc", want: `eval "$(mise activate zsh)"`},
		{name: "mise already activated", tool: "pnpm", method: "mise", shell: "bash", rc: ".bashrc", have: `eval "$(~/.local/bin/mise activate bash)"`},
		{name: "mise by its shims", tool: "pnpm", method: "mise", shell: "bash", rc: ".bashrc", path: "/home/u/.local/share/mise/shims:/bin"},
		{name: "pnpm from npm", tool: "pnpm", method: "npm", shell: "bash", rc: ".bashrc"},
		{name: "a binary in ~/.local/bin", tool: "yq", method: "curlscript", shell: "bash", rc: ".bashrc", want: `export PATH="$HOME/.local/bin:$PATH"`},
		{name: "yq from Homebrew", tool: "yq", method: "brew", shell: "bash", rc: ".bashrc"},
		{name: "~/.local/bin already there", tool: "yq", method: "curlscript", shell: "bash", rc: ".bashrc", have: `PATH="$HOME/.local/bin:$PATH"`},
		{name: "an installer that sees to it itself", tool: "uv", method: "curlscript", shell: "bash", rc: ".bashrc"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := newTerminal(t, "/bin/"+c.shell)
			if c.path != "" {
				startPath = c.path
			}
			writeFile(t, filepath.Join(home, c.rc), c.have)
			if c.profile == "" {
				c.profile = "debian"
			}
			rc, line := startupChange(tools, c.tool, c.method, c.profile)
			if line != c.want || c.want != "" && rc != filepath.Join(home, c.rc) {
				t.Errorf("got %q in %q, want %q in %s", line, rc, c.want, c.rc)
			}
		})
	}
}

// Two tools from mise in one run, then the same again later: one line.
func TestStartupLineIsAddedOnce(t *testing.T) {
	home := newTerminal(t, "/bin/bash")
	tbl := map[string]Tool{
		"one":  {Methods: map[string]string{"mise": "true"}},
		"two":  {Methods: map[string]string{"mise": "true"}},
		"mise": {Methods: map[string]string{"curlscript": "true"}},
	}
	for range 2 {
		steps, err := buildPlan(tbl, []string{"one", "two"}, "debian")
		if err != nil {
			t.Fatal(err)
		}
		if err := runPlan(tbl, steps, "debian"); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(home, ".bashrc"))
	if n := strings.Count(string(b), "mise activate"); n != 1 {
		t.Errorf("%d activation lines:\n%s", n, b)
	}
	if !strings.Contains(string(b), "# added by jat install mise\n") {
		t.Errorf("nothing says who added it:\n%s", b)
	}
}

// The field failure: the installer succeeds, and the program cannot run.
func TestAToolThatDoesNotStartIsAFailure(t *testing.T) {
	newTerminal(t, "/bin/bash")
	tbl := map[string]Tool{
		"broken": {Starts: true, Methods: map[string]string{"apt": "true"}},
		"child":  {Needs: []string{"broken"}, Methods: map[string]string{"apt": "exit 9"}},
	}
	prev := starts
	t.Cleanup(func() { starts = prev })
	starts = func(string) error { return errors.New("libatomic.so.1: cannot open shared object file") }

	steps, _ := buildPlan(tbl, []string{"child"}, "debian")
	var err error
	out := captureStdout(t, func() { err = runPlan(tbl, steps, "debian") })
	if err == nil || !strings.Contains(out, "does not start: libatomic.so.1") || !strings.Contains(out, "skipped — broken does not start") {
		t.Errorf("err %v:\n%s", err, out)
	}
	if strings.Contains(out, "✓") {
		t.Errorf("something got a tick:\n%s", out)
	}

	// Found later, it is still not usable, so it is offered again.
	lookPath = func(n string) (string, error) { return "/usr/bin/" + n, nil }
	if installed(tbl, "broken") {
		t.Error("a tool that cannot start counts as installed")
	}
	starts = func(string) error { return nil }
	if !installed(tbl, "broken") {
		t.Error("a tool that starts counts as missing")
	}
}

func TestStartsSaysWhatWentWrong(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "tool")
	writeFile(t, bin, "#!/bin/sh\necho 'libx.so: missing' >&2\necho more >&2\nexit 127\n")
	os.Chmod(bin, 0o755)
	if err := realStarts(bin); err == nil || err.Error() != "libx.so: missing" {
		t.Errorf("got %v", err)
	}
	writeFile(t, bin, "#!/bin/sh\n[ \"$1\" = --version ]\n")
	if err := realStarts(bin); err != nil {
		t.Errorf("a tool that starts: %v", err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = prev }()
	fn()
	b, _ := os.ReadFile(f.Name())
	return string(b)
}
