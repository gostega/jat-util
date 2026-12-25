package test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A machine's config saved as a template, then applied to a fresh one: the
// same classify / back up / write path as a bundle, with no bundle file.
func TestTemplateRoundTrip(t *testing.T) {
	from := oldHome(t)
	tpl := filepath.Join(t.TempDir(), "my-mac")

	out, err := run(t, from, nil, "migrate", "send", "--to-template", tpl, "--all", "--show")
	if err != nil {
		t.Fatalf("send --show: %v\n%s", err, out)
	}
	if _, err := os.Stat(tpl); err == nil {
		t.Fatal("--show wrote the template")
	}
	out, err = run(t, from, nil, "migrate", "send", "--to-template", tpl, "--all")
	if err != nil {
		t.Fatalf("send --to-template: %v\n%s", err, out)
	}
	if readFile(t, filepath.Join(tpl, "home", ".zshrc")) != "export A=1\n" {
		t.Fatalf("template lacks .zshrc:\n%s", out)
	}
	if !strings.Contains(readFile(t, filepath.Join(tpl, "template.json")), `"description"`) {
		t.Error("no template.json written for a new template")
	}

	to := t.TempDir()
	writeFiles(t, to, map[string]string{".zshrc": "export LOCAL=1\n"})

	out, err = run(t, to, nil, "migrate", "receive", "--template", tpl, "--all", "--show")
	if err != nil {
		t.Fatalf("receive --show: %v\n%s", err, out)
	}
	if readFile(t, filepath.Join(to, ".zshrc")) != "export LOCAL=1\n" || fileExists(filepath.Join(to, ".gitconfig")) {
		t.Fatal("--show changed files")
	}

	out, err = run(t, to, nil, "migrate", "receive", "--template", tpl, "--all")
	if err != nil {
		t.Fatalf("receive --template: %v\n%s", err, out)
	}
	if readFile(t, filepath.Join(to, ".zshrc")) != "export A=1\n" {
		t.Errorf(".zshrc not applied:\n%s", out)
	}
	if !strings.Contains(readFile(t, filepath.Join(to, ".config/ghostty/config")), "JetBrains") {
		t.Errorf("ghostty config not applied:\n%s", out)
	}
	m := regexp.MustCompile(`\.pre-jat-([0-9a-f]{4})`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no backup suffix in output:\n%s", out)
	}
	if readFile(t, filepath.Join(to, ".zshrc.pre-jat-"+m[1])) != "export LOCAL=1\n" {
		t.Error("the overwritten .zshrc was not kept")
	}

	out, err = run(t, to, nil, "migrate", "receive", "--template", tpl, "--all")
	if err != nil || strings.Contains(out, "write  ") || !strings.Contains(out, "identical") {
		t.Errorf("a second apply should write nothing: %v\n%s", err, out)
	}
}

func TestInitAppliesATemplate(t *testing.T) {
	home := t.TempDir()
	tpl := filepath.Join(t.TempDir(), "base")
	writeFiles(t, tpl, map[string]string{
		"template.json":   `{"description":"test base"}`,
		"home/.gitconfig": "[init]\n  defaultBranch = main\n",
	})
	out, err := run(t, home, nil, "init", "--profile", "macos", "--host", "t", "--template", tpl, "--all")
	if err != nil {
		t.Fatalf("init --template: %v\n%s", err, out)
	}
	if !strings.Contains(readFile(t, filepath.Join(home, ".jat/config.json")), `"host": "t"`) {
		t.Error("init did not save its config")
	}
	if !strings.Contains(readFile(t, filepath.Join(home, ".gitconfig")), "defaultBranch") {
		t.Errorf("template not applied:\n%s", out)
	}

	// A bare init, with no terminal, applies nothing and asks nothing.
	bare := t.TempDir()
	if out, err := run(t, bare, nil, "init", "--profile", "macos"); err != nil || fileExists(filepath.Join(bare, ".gitconfig")) {
		t.Errorf("bare init should only save config: %v\n%s", err, out)
	}
}

func TestTemplatesNeverCarrySecrets(t *testing.T) {
	home := oldHome(t)
	writeFiles(t, home, map[string]string{".ssh/id_ed25519": "PRIVATE"})
	tpl := filepath.Join(t.TempDir(), "t")
	if out, err := run(t, home, nil, "migrate", "send", "--to-template", tpl, "--all", "--include-secrets"); err == nil {
		t.Errorf("--include-secrets with --to-template must refuse:\n%s", out)
	}
	if _, err := run(t, home, nil, "migrate", "send", "--to-template", tpl, "--all"); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(tpl, "home", ".ssh", "id_ed25519")) {
		t.Fatal("a private key reached a template")
	}

	// And a hand-made template holding one is refused before anything lands.
	writeFiles(t, tpl, map[string]string{"home/.ssh/id_ed25519": "PRIVATE"})
	to := t.TempDir()
	out, err := run(t, to, nil, "migrate", "receive", "--template", tpl, "--all")
	if err == nil || !strings.Contains(out, "never carry secrets") {
		t.Errorf("template with a key must be refused: %v\n%s", err, out)
	}
	if entries, _ := os.ReadDir(to); len(entries) != 0 {
		t.Errorf("refused template still wrote: %v", entries)
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestTemplateEditNeedsATerminal(t *testing.T) {
	out, err := run(t, t.TempDir(), nil, "template", "edit", "ohmybash", "iterm2-natural-text")
	if err == nil || !strings.Contains(out, "needs a terminal") {
		t.Errorf("err %v, out %s", err, out)
	}
}

func TestTemplateAddDir(t *testing.T) {
	home := t.TempDir()
	writeFiles(t, home, map[string]string{"dots/one/template.json": `{"description": "from dots"}`})
	dir := filepath.Join(home, "dots")
	for _, c := range []struct {
		verb string
		want bool
	}{{"add-dir", true}, {"remove-dir", false}} {
		if out, err := run(t, home, nil, "template", c.verb, dir); err != nil {
			t.Fatalf("%s: %v\n%s", c.verb, err, out)
		}
		out, _ := run(t, home, nil, "template", "list")
		if strings.Contains(out, "from dots") != c.want {
			t.Errorf("after %s:\n%s", c.verb, out)
		}
	}
}

// Saved to a shared folder by one account, applied by another: every file has
// to be readable there, and private ones private again where they land.
func TestSharedTemplateIsReadableAndLandsPrivate(t *testing.T) {
	from := t.TempDir()
	writeFiles(t, from, map[string]string{".ssh/config": "Host x\n", ".zshrc": "export A=1\n", ".jat/config.json": `{"profile":"debian","host":"a"}`})
	os.Chmod(filepath.Join(from, ".ssh", "config"), 0o600)
	perm := func(p string) os.FileMode {
		t.Helper()
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return st.Mode().Perm()
	}

	shared := filepath.Join(t.TempDir(), "tpl")
	for range 2 { // the second replaces the first
		if out, err := run(t, from, nil, "migrate", "send", "--to-template", shared, "--all"); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if m := perm(filepath.Join(shared, "home/.ssh/config")); m&0o044 != 0o044 {
			t.Errorf("others cannot read the shared copy: %o", m)
		}
		os.Chmod(filepath.Join(shared, "home/.ssh/config"), 0o600)
	}
	os.Chmod(filepath.Join(shared, "home/.ssh/config"), 0o644)
	// One in your own home is not shared, so nothing about it is opened up.
	if out, err := run(t, from, nil, "migrate", "send", "--to-template", "mine", "--all"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if m := perm(filepath.Join(from, ".jat/templates/mine/home/.ssh/config")); m != 0o600 {
		t.Errorf("a private file was opened up in ~/.jat: %o", m)
	}

	to := t.TempDir()
	writeFiles(t, to, map[string]string{".jat/config.json": `{"profile":"debian","host":"b"}`})
	if out, err := run(t, to, nil, "migrate", "receive", "--template", shared, "--all"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if f, d := perm(filepath.Join(to, ".ssh/config")), perm(filepath.Join(to, ".ssh")); f != 0o600 || d != 0o700 {
		t.Errorf("landed as %o in %o, want 600 in 700", f, d)
	}

	// One saved by an older jat still cannot be read; say what would fix it.
	os.Chmod(filepath.Join(shared, "home/.ssh/config"), 0)
	if os.Getuid() != 0 {
		out, err := run(t, to, nil, "migrate", "receive", "--template", shared, "--all")
		if err == nil || !strings.Contains(out, "chmod a+r "+filepath.Join(shared, "home/.ssh/config")) {
			t.Errorf("want the way out: %v\n%s", err, out)
		}
	}
}

func TestTemplateCanLeaveYourIdentityOut(t *testing.T) {
	from := t.TempDir()
	writeFiles(t, from, map[string]string{
		".gitconfig":       "[user]\n\tname = A Person\n\temail = a@example.com\n[pull]\n\trebase = true\n",
		".jat/config.json": `{"profile":"debian","host":"a"}`,
	})
	tpl := filepath.Join(t.TempDir(), "tpl")
	saved := filepath.Join(tpl, "home/.gitconfig")

	for _, args := range [][]string{{"--show"}, nil} {
		out, err := run(t, from, nil, append([]string{"migrate", "send", "--to-template", tpl, "--all"}, args...)...)
		if err != nil || !strings.Contains(out, "note: .gitconfig has your git name and email") || !strings.Contains(out, "--no-identity") {
			t.Errorf("%v: no note: %v\n%s", args, err, out)
		}
		if strings.Contains(out, "A Person") || strings.Contains(out, "a@example.com") {
			t.Errorf("the name itself was printed:\n%s", out)
		}
	}
	if !strings.Contains(readFile(t, saved), "A Person") {
		t.Error("left out without being asked to")
	}

	out, err := run(t, from, nil, "migrate", "send", "--to-template", tpl, "--all", "--no-identity")
	if err != nil || !strings.Contains(out, "were left out of .gitconfig") {
		t.Errorf("%v\n%s", err, out)
	}
	if got := readFile(t, saved); got != "[pull]\n\trebase = true\n" {
		t.Errorf("saved %q", got)
	}
	if !strings.Contains(readFile(t, filepath.Join(from, ".gitconfig")), "A Person") {
		t.Error("this machine's own .gitconfig was changed")
	}
	if out, err := run(t, from, nil, "migrate", "send", "--no-identity", "--all"); err == nil {
		t.Errorf("--no-identity on a bundle:\n%s", out)
	}
}
