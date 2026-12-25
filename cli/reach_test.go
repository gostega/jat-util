package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var realToolDirs, realStarts = toolDirs, starts

// GitHub's runners have Homebrew installed off PATH, so a test that calls a
// machine bare has to mean it.
func TestMain(m *testing.M) {
	toolDirs = func(string) []string { return nil }
	starts = func(string) error { return nil }
	os.Exit(m.Run())
}

// A fresh machine in miniature: "manager" installs itself into a directory
// that is not on PATH, as fnm does, and "runtime" needs it to be found.
func freshMachine(t *testing.T) (tbl map[string]Tool, ran string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "manager-dir")
	ran = filepath.Join(home, "ran")
	t.Setenv("PATH", "/usr/bin:/bin")
	prev := toolDirs
	t.Cleanup(func() { toolDirs = prev })
	toolDirs = func(name string) []string {
		if name == "jat-test-manager" {
			return []string{filepath.Join(home, "elsewhere"), dir}
		}
		return nil
	}
	script := `printf '#!/bin/sh\necho "$@" >> ` + ran + `\n' > ` + dir + `/jat-test-manager`
	return map[string]Tool{
		"jat-test-manager": {Methods: map[string]string{
			"curlscript": "echo manager >> " + ran + " && mkdir -p " + dir + " && " + script + " && chmod +x " + dir + "/jat-test-manager",
		}},
		"jat-test-runtime": {
			Needs:   []string{"jat-test-manager"},
			Methods: map[string]string{"apt": "jat-test-manager runtime", "manual": ""},
		},
	}, ran
}

// The run that failed in the field: the first step's tool was not on the PATH
// the second step was given.
func TestAToolInstalledEarlierInTheRunIsFound(t *testing.T) {
	tbl, ran := freshMachine(t)
	steps, err := buildPlan(tbl, []string{"jat-test-runtime"}, "debian")
	if err != nil {
		t.Fatal(err)
	}
	if err := runPlan(tbl, steps, "debian"); err != nil {
		t.Fatalf("runPlan: %v", err)
	}
	if b, _ := os.ReadFile(ran); string(b) != "manager\nruntime\n" {
		t.Errorf("ran %q", b)
	}
}

// The same terminal, later: it still has the old PATH, and the manager must
// be used rather than installed a second time.
func TestAToolOffPathIsInstalledAndUsed(t *testing.T) {
	tbl, ran := freshMachine(t)
	steps, _ := buildPlan(tbl, []string{"jat-test-manager"}, "debian")
	if err := runPlan(tbl, steps, "debian"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/usr/bin:/bin")

	if !installed(tbl, "jat-test-manager") {
		t.Fatal("a manager in its own directory counts as missing")
	}
	steps, missing, err := buildNamedPlan(tbl, "jat-test-runtime", "debian")
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing %+v, err %v", missing, err)
	}
	if err := runPlan(tbl, steps, "debian"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ran); string(b) != "manager\nruntime\n" {
		t.Errorf("ran %q", b)
	}
}

func TestReachLeavesPathAloneWhenItCan(t *testing.T) {
	tbl, _ := freshMachine(t)
	reach(tbl, "jat-test-manager") // not installed anywhere
	reach(tbl, "jat-test-runtime") // no directory of its own
	if got := os.Getenv("PATH"); got != "/usr/bin:/bin" {
		t.Errorf("PATH = %q", got)
	}
}

func TestNamedPlan(t *testing.T) {
	prev := lookPath
	t.Cleanup(func() { lookPath = prev })
	prevDirs := toolDirs
	t.Cleanup(func() { toolDirs = prevDirs })
	toolDirs = func(string) []string { return nil }
	here := []string{}
	lookPath = func(bin string) (string, error) {
		if slices.Contains(here, bin) {
			return "/bin/" + bin, nil
		}
		return "", errors.New("not found")
	}
	names := func(steps []planStep) string {
		var out []string
		for _, s := range steps {
			out = append(out, s.Name)
		}
		return strings.Join(out, " ")
	}
	for _, tc := range []struct {
		tool, profile, method string
		here                  []string
		steps, missing        string
	}{
		{"node", "debian", "", nil, "fnm node", "fnm"},
		{"node", "debian", "", []string{"fnm"}, "fnm node", ""},
		{"node", "debian", "", []string{"node"}, "fnm node", "fnm"}, // named, so it runs again
		{"node", "macos", "", nil, "homebrew fnm node", "homebrew fnm"},
		{"node", "macos", "brew", nil, "homebrew node", "homebrew"}, // no fnm for Homebrew's node
		{"backlog.md", "debian", "", nil, "fnm node backlog.md", "fnm node"},
		{"gnupg", "debian", "", nil, "gnupg", ""},
	} {
		here = tc.here
		steps, missing, err := buildNamedPlan(withMethod(tools, tc.tool, tc.method), tc.tool, tc.profile)
		if err != nil {
			t.Errorf("%+v: %v", tc, err)
			continue
		}
		if names(steps) != tc.steps || names(missing) != tc.missing {
			t.Errorf("%s on %s %s: steps %q missing %q, want %q and %q", tc.tool, tc.profile, tc.method, names(steps), names(missing), tc.steps, tc.missing)
		}
		if last := steps[len(steps)-1]; last.Skip != "" {
			t.Errorf("%s: the named tool would be skipped: %s", tc.tool, last.Skip)
		}
	}
	if tools["node"].Prefer != "" {
		t.Error("a forced method leaked into the shared table")
	}
}

// What needs a tool a person has to fetch cannot run before they have.
func TestAManualNeedBlocksWhatNeedsIt(t *testing.T) {
	tbl, ran := freshMachine(t)
	m := tbl["jat-test-manager"]
	m.Methods = map[string]string{"manual": ""}
	tbl["jat-test-manager"] = m
	steps, _ := buildPlan(tbl, []string{"jat-test-runtime"}, "debian")
	if err := runPlan(tbl, steps, "debian"); err == nil {
		t.Error("no error")
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the tool ran without what it needs")
	}
}

// The real directories, against a home that has each layout.
func TestToolDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("FNM_DIR", "")
	t.Setenv("PATH", "/nowhere")
	t.Setenv("HOMEBREW_PREFIX", filepath.Join(home, "brew"))
	toolDirs = realToolDirs
	t.Cleanup(func() { toolDirs = func(string) []string { return nil } })
	for name, rel := range map[string]string{
		"fnm":      ".local/share/fnm/fnm",
		"mise":     ".local/bin/mise",
		"homebrew": "brew/bin/brew",
		"node":     ".local/share/fnm/aliases/default/bin/node",
	} {
		p := filepath.Join(home, rel)
		if installed(tools, name) {
			t.Errorf("%s counts as installed in an empty home", name)
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("#!/bin/sh\n"), 0o644)
		if offPath(tools, name) != "" {
			t.Errorf("%s: a file that cannot run counts", name)
		}
		os.Chmod(p, 0o755)
		if got := offPath(tools, name); got != filepath.Dir(p) {
			t.Errorf("%s: offPath = %q, want %q", name, got, filepath.Dir(p))
		}
	}
}
