package cli

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// Every "jat install X" a connector's error can suggest has to exist.
// `jat install bw` was suggested for months and was not a tool.
func TestEveryPasswordManagerCLIIsInstallable(t *testing.T) {
	for _, c := range connectors {
		for profile := range profileOrder {
			if _, _, err := resolve(tools[cliFor(c)], profile, ""); err != nil {
				t.Errorf("jat install %s on %s: %v", cliFor(c), profile, err)
			}
		}
	}
}

// fakeMachine decides what is on PATH, whether there is a terminal, what the
// person answers, and what installing does.
type fakeMachine struct {
	onPath   map[string]bool
	answer   bool
	asked    []string
	installs []string
}

func (m *fakeMachine) install(t *testing.T, tty bool) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	prevPath, prevTTY, prevAsk, prevInstall := lookPath, stdinIsTerminal, askYesNo, installTool
	t.Cleanup(func() { lookPath, stdinIsTerminal, askYesNo, installTool = prevPath, prevTTY, prevAsk, prevInstall })
	prevScreen, prevWait, prevDirs := runSetupScreen, waitForKey, toolDirs
	t.Cleanup(func() { runSetupScreen, waitForKey, toolDirs = prevScreen, prevWait, prevDirs })
	runSetupScreen = func(s *vaultSetup) (setupAct, error) {
		t.Errorf("the setup screen opened, at step %d", s.next())
		return setupAct{do: doStop}, nil
	}
	waitForKey = func(string) { t.Error("waited for a key") }
	toolDirs = func(string) []string { return nil }
	lookPath = func(bin string) (string, error) {
		if m.onPath[bin] {
			return "/fake/" + bin, nil
		}
		return "", exec.ErrNotFound
	}
	stdinIsTerminal = func() bool { return tty }
	askYesNo = func(q string) (bool, error) { m.asked = append(m.asked, q); return m.answer, nil }
	installTool = func(_ map[string]Tool, name, _ string) error {
		m.installs = append(m.installs, name)
		m.onPath[name] = true
		return nil
	}
}

func TestMissingManagerCLIIsOfferedAndInstalled(t *testing.T) {
	m := &fakeMachine{onPath: map[string]bool{"brew": true}, answer: true}
	m.install(t, true)
	if err := ensureCLI(bitwarden{}); err != nil {
		t.Fatal(err)
	}
	if len(m.asked) != 1 || len(m.installs) != 1 || m.installs[0] != "bw" {
		t.Fatalf("asked %v, installed %v; want one question then bw", m.asked, m.installs)
	}
}

func TestMissingManagerCLIIsNotInstalledWithoutAYes(t *testing.T) {
	for _, tty := range []bool{true, false} {
		m := &fakeMachine{onPath: map[string]bool{}}
		m.install(t, tty)
		err := ensureCLI(bitwarden{})
		if len(m.installs) != 0 {
			t.Errorf("tty=%v: installed %v", tty, m.installs)
		}
		if tty && (err == nil || !strings.Contains(err.Error(), "jat install bw")) {
			t.Errorf("declined: err=%v", err)
		}
		// With no terminal the connector reports the missing CLI itself.
		if !tty && (err != nil || len(m.asked) != 0) {
			t.Errorf("no terminal: err=%v asked=%v", err, m.asked)
		}
	}
}

func TestNoVaultChosenIsSetUpInPlace(t *testing.T) {
	f := &fakeBw{status: "unlocked"}
	f.install(t)
	m := &fakeMachine{onPath: map[string]bool{"bw": true}}
	m.install(t, true)

	c, vault, err := configuredVault("", sendGoal(nil))
	if err != nil || c.Name() != "bitwarden" || vault.ID == "" {
		t.Fatalf("got %v %+v, %v", c, vault, err)
	}
	cfg, err := loadConfig()
	if err != nil || cfg.Vault == nil || *cfg.Vault != vault {
		t.Fatalf("not saved: %+v, %v", cfg.Vault, err)
	}
}

func TestNoVaultChosenWithoutATerminalStillSaysWhatToRun(t *testing.T) {
	m := &fakeMachine{onPath: map[string]bool{"bw": true}}
	m.install(t, false)
	if _, _, err := configuredVault("", sendGoal(nil)); err == nil || !strings.Contains(err.Error(), "jat vault set") {
		t.Fatalf("got %v", err)
	}
}

// Signing in happens in the same run: bw does the asking, jat keeps the key.
func TestBitwardenLogsInOnATerminal(t *testing.T) {
	f := &fakeBw{status: "unauthenticated"}
	f.install(t)
	m := &fakeMachine{onPath: map[string]bool{"bw": true}}
	m.install(t, true)
	prevLogin, prevSession := bwLogin, bwSession
	t.Cleanup(func() { bwLogin, bwSession = prevLogin, prevSession })

	bwLogin = func() ([]byte, error) { f.status = "unlocked"; return []byte("login-key\n"), nil }
	if err := (bitwarden{}).Available(); err != nil || bwSession != "login-key" {
		t.Fatalf("err=%v session=%q", err, bwSession)
	}

	f.status, bwSession = "unauthenticated", ""
	bwLogin = func() ([]byte, error) { return nil, errors.New("wrong password") }
	if err := (bitwarden{}).Available(); err == nil || bwSession != "" {
		t.Fatalf("failed login: err=%v session=%q", err, bwSession)
	}

	stdinIsTerminal = func() bool { return false }
	if err := (bitwarden{}).Available(); err == nil || !strings.Contains(err.Error(), "bw login") {
		t.Fatalf("without a terminal: %v", err)
	}
}
