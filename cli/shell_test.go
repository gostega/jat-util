package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Where /bin is a link to /usr/bin, an account on /bin/bash already has the
// bash PATH finds at /usr/bin/bash: nothing to do, in a template or by hand.
// A different bash, or the same binary under another name, is a change.
func TestSameShellThroughALinkedBin(t *testing.T) {
	prevQ, prevR, prevL, prevC, prevD := shellQuery, shellRun, lookPath, runCheck, jatDir
	t.Cleanup(func() { shellQuery, shellRun, lookPath, runCheck, jatDir = prevQ, prevR, prevL, prevC, prevD })
	root := t.TempDir()
	write := func(p string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("#!"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "usr/bin/bash"))
	write(filepath.Join(root, "brew/bin/bash"))
	if err := os.Symlink("usr/bin", filepath.Join(root, "bin")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if err := os.Link(filepath.Join(root, "usr/bin/bash"), filepath.Join(root, "usr/bin/zsh")); err != nil {
		t.Skip("no hard links here:", err)
	}

	login := ""
	shellQuery = func(name string, _ ...string) ([]byte, error) {
		if name == "getent" {
			return []byte("u:x:1:1::/h:" + login + "\n"), nil
		}
		return []byte("UserShell: " + login + "\n"), nil
	}
	var ran []string
	shellRun = func(name string, args ...string) error { ran = append(ran, name); return nil }
	runCheck = func([]string) bool { return true }
	jatDir = func() string { return "/usr/bin" }
	lookPath = func(b string) (string, error) { return filepath.Join(root, "usr/bin", b), nil }

	for _, c := range []struct {
		login string
		done  bool
	}{
		{"bin/bash", true}, {"usr/bin/bash", true}, {"brew/bin/bash", false}, {"usr/bin/zsh", false}, {"gone/bash", false},
	} {
		login, ran = filepath.Join(root, c.login), nil
		done, err := templateAction{Do: "login-shell", Tool: "bash"}.done(tools, "debian")
		if err != nil || done != c.done {
			t.Errorf("login shell %s: done = %v (%v), want %v", c.login, done, err, c.done)
		}
		if err := setLoginShell(tools, "bash", false); err != nil {
			t.Fatal(err)
		}
		if (len(ran) == 0) != c.done {
			t.Errorf("login shell %s: ran %q", c.login, ran)
		}
	}
}
