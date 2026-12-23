package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// script answers the setup screen in order, checking which step it opened at.
type scripted struct {
	at     setupStep
	failed bool
	act    setupAct
}

func script(t *testing.T, want ...scripted) (left func() int) {
	t.Helper()
	runSetupScreen = func(s *vaultSetup) (setupAct, error) {
		if len(want) == 0 {
			t.Fatalf("the screen opened once more than expected, at step %d", s.next())
		}
		w := want[0]
		want = want[1:]
		if s.next() != w.at || (s.failed == w.at) != w.failed {
			t.Errorf("opened at step %d (failed %d), want step %d (failed %v)", s.next(), s.failed, w.at, w.failed)
		}
		return w.act, nil
	}
	t.Cleanup(func() {
		if len(want) > 0 {
			t.Errorf("the screen did not open for %+v", want)
		}
	})
	return func() int { return len(want) }
}

func fakeLogin(t *testing.T, f *fakeBw, answers ...error) (waits *int) {
	t.Helper()
	prevLogin, prevUnlock, prevSession := bwLogin, bwUnlock, bwSession
	t.Cleanup(func() { bwLogin, bwUnlock, bwSession = prevLogin, prevUnlock, prevSession })
	bwSession = ""
	answer := func() ([]byte, error) {
		if len(answers) == 0 {
			t.Fatal("asked to sign in once more than expected")
		}
		err := answers[0]
		answers = answers[1:]
		if err != nil {
			return nil, err
		}
		f.status = "unlocked"
		return []byte("key\n"), nil
	}
	bwLogin, bwUnlock = answer, answer
	waits = new(int)
	waitForKey = func(string) { *waits++ }
	return waits
}

// A new machine, start to finish.
func TestSetupFromNothing(t *testing.T) {
	f := &fakeBw{status: "unauthenticated"}
	f.install(t)
	m := &fakeMachine{onPath: map[string]bool{}}
	m.install(t, true)
	fakeLogin(t, f, nil)
	script(t,
		scripted{at: stepManager, act: setupAct{doManager, "bitwarden"}},
		scripted{at: stepInstall, act: setupAct{do: doInstall}},
		scripted{at: stepSignIn, act: setupAct{do: doSignIn}},
		scripted{at: stepGo, act: setupAct{do: doGo}},
	)
	c, vault, err := configuredVault("", sendGoal(nil))
	if err != nil || c.Name() != "bitwarden" || vault.ID != "u1" {
		t.Fatalf("got %v %+v, %v", c, vault, err)
	}
	if len(m.installs) != 1 || m.installs[0] != "bw" {
		t.Errorf("installed %v", m.installs)
	}
	if cfg, _ := loadConfig(); cfg.Vault == nil || *cfg.Vault != vault {
		t.Errorf("not saved: %+v", cfg.Vault)
	}
}

// James, 2026-12-24: when Bitwarden is only locked, go straight to its prompt.
func TestLockedGoesStraightToThePrompt(t *testing.T) {
	for _, saved := range []bool{true, false} {
		f := &fakeBw{status: "locked"}
		f.install(t)
		m := &fakeMachine{onPath: map[string]bool{"bw": true}}
		m.install(t, true)
		fakeLogin(t, f, nil)
		if saved {
			saveConfig(Config{Profile: "debian", Vault: &VaultRef{Manager: "bitwarden", ID: "u1", Name: "x"}})
		}
		if _, vault, err := configuredVault("", sendGoal(nil)); err != nil || vault.ID != "u1" {
			t.Errorf("saved=%v: %+v, %v", saved, vault, err)
		}
	}
}

func TestAFailedPromptComesBackToTheScreen(t *testing.T) {
	f := &fakeBw{status: "unauthenticated"}
	f.install(t)
	m := &fakeMachine{onPath: map[string]bool{"bw": true}}
	m.install(t, true)
	waits := fakeLogin(t, f, errors.New("wrong password"), errPromptCancelled, nil)
	script(t,
		scripted{at: stepSignIn, act: setupAct{do: doSignIn}},
		scripted{at: stepSignIn, failed: true, act: setupAct{do: doSignIn}},
		scripted{at: stepSignIn, act: setupAct{do: doSignIn}}, // ctrl+c is not a failure
		scripted{at: stepGo, act: setupAct{do: doGo}},
	)
	if _, _, err := configuredVault("", sendGoal(nil)); err != nil {
		t.Fatal(err)
	}
	if *waits != 1 {
		t.Errorf("waited %d times for the message to be read, want once", *waits)
	}
}

// A locked vault that will not unlock is worth a screen; ctrl+c there is not.
func TestAFailedUnlock(t *testing.T) {
	f := &fakeBw{status: "locked"}
	f.install(t)
	m := &fakeMachine{onPath: map[string]bool{"bw": true}}
	m.install(t, true)
	fakeLogin(t, f, errors.New("wrong password"))
	script(t, scripted{at: stepSignIn, failed: true, act: setupAct{do: doStop}})
	_, _, err := configuredVault("", sendGoal(nil))
	if err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("err = %v", err)
	}

	fakeLogin(t, f, errPromptCancelled)
	script(t)
	if _, _, err := configuredVault("", receiveGoal(nil)); err == nil || !strings.Contains(err.Error(), "nothing was received") {
		t.Errorf("err = %v", err)
	}
	if cfg, _ := loadConfig(); cfg.Vault != nil {
		t.Errorf("stopping saved %+v", cfg.Vault)
	}
}

// opWithTwoVaults answers for 1Password: two vaults, one of them shared.
func opWithTwoVaults(t *testing.T, refuse *bool) {
	t.Helper()
	prev := opExec
	t.Cleanup(func() { opExec = prev })
	opExec = func(args ...string) ([]byte, error) {
		if *refuse {
			return nil, errors.New("op vault: authorization prompt dismissed")
		}
		switch {
		case args[1] == "list":
			return []byte(`[{"id":"p","name":"Private"},{"id":"t","name":"Team"}]`), nil
		case args[2] == "p":
			return []byte(`{"id":"p","name":"Private","type":"PERSONAL"}`), nil
		}
		return []byte(`{"id":"t","name":"Team","type":"USER_CREATED"}`), nil
	}
}

func TestOnePasswordSetup(t *testing.T) {
	refuse := true
	opWithTwoVaults(t, &refuse)
	m := &fakeMachine{onPath: map[string]bool{"op": true}}
	m.install(t, true)
	n := 0
	runSetupScreen = func(s *vaultSetup) (setupAct, error) {
		n++
		switch n {
		case 1:
			if s.next() != stepSignIn {
				t.Errorf("opened at %d", s.next())
			}
			return setupAct{do: doSignIn}, nil
		case 2: // what op said reached jat, so the screen can say it
			if v := frame(newSetupModel(s), 120, 40); !strings.Contains(v, "authorization prompt dismissed") {
				t.Errorf("the reason is missing:\n%s", v)
			}
			refuse = false
			return setupAct{do: doSignIn}, nil
		case 3:
			if s.next() != stepVault || len(s.vaults) != 2 {
				t.Errorf("step %d, vaults %v", s.next(), s.vaults)
			}
			return setupAct{doVault, "t"}, nil
		case 4: // shared: refused, and still a choice
			if v := frame(newSetupModel(s), 120, 40); !strings.Contains(v, "not your private vault") || !strings.Contains(v, "Private") {
				t.Errorf("after a refusal:\n%s", v)
			}
			return setupAct{doVault, "p"}, nil
		}
		return setupAct{do: doGo}, nil
	}
	_, vault, err := configuredVault("", sendGoal(nil))
	if err != nil || vault.ID != "p" || n != 5 {
		t.Fatalf("%+v, %v after %d screens", vault, err, n)
	}

	// Next time the vault is known, and 1Password asks in its own app.
	runSetupScreen = func(*vaultSetup) (setupAct, error) { t.Error("screen opened"); return setupAct{}, nil }
	if _, _, err := configuredVault("", sendGoal(nil)); err != nil {
		t.Error(err)
	}
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func frame(m *setupModel, w, h int) string {
	m.width, m.height = w, h
	return ansiRe.ReplaceAllString(m.View(), "")
}

// flat is the narrow screen as one line, so a phrase is found wherever it wraps.
func flat(s *vaultSetup) string {
	return strings.Join(strings.Fields(frame(newSetupModel(s), 80, 40)), " ")
}

// Every state the screen can be in.
func setupStates() map[string]*vaultSetup {
	bw, op := bitwarden{}, onePassword{}
	long := planStep{Name: "bw", Cmd: tools["bw"].Methods["curlscript"]}
	brew := planStep{Name: "homebrew", Cmd: tools["homebrew"].Methods["curlscript"]}
	return map[string]*vaultSetup{
		"nothing":     {goal: sendGoal(nil), failed: -1},
		"install":     {goal: sendGoal(nil), failed: -1, conn: bw, install: []planStep{brew, long}},
		"install apt": {goal: receiveGoal(nil), failed: -1, conn: op, install: []planStep{{Name: "op", Cmd: "sudo apt-get install -y 1password-cli"}}},
		"no install":  {goal: sendGoal(nil), failed: stepInstall, saidAbove: true, conn: bw, install: []planStep{long}},
		"signed out":  {goal: sendGoal(nil), failed: -1, conn: bw, exe: "/usr/local/bin/bw", auth: authSignedOut},
		"locked":      {goal: vaultSetGoal, failed: -1, conn: bw, exe: "/usr/local/bin/bw", auth: authLocked},
		"approve":     {goal: sendGoal(nil), failed: -1, conn: op, exe: "/usr/local/bin/op"},
		"refused":     {goal: sendGoal(nil), failed: stepSignIn, failure: strings.Repeat("a long reason ", 12), conn: op, exe: "/usr/local/bin/op"},
		"wrong pw":    {goal: sendGoal(nil), failed: stepSignIn, saidAbove: true, conn: bw, exe: "/usr/local/bin/bw", auth: authSignedOut},
		"vaults":      {goal: sendGoal(nil), failed: -1, conn: op, exe: "/x/op", auth: authReady, vaults: []VaultRef{{ID: "a", Name: "Private"}, {ID: "b", Name: strings.Repeat("Long name ", 12)}}},
		"ready":       {goal: sendGoal(nil), failed: -1, conn: bw, exe: "/x/bw", auth: authReady, vault: VaultRef{ID: "u", Name: strings.Repeat("sam", 20) + "@example.test"}},
	}
}

func TestSetupScreenFits(t *testing.T) {
	for name, s := range setupStates() {
		for _, size := range [][2]int{{60, 40}, {80, 24}, {100, 24}, {120, 24}, {200, 50}} {
			for _, self := range []bool{false, true} {
				for _, at := range newSetupModel(s).steps() {
					m := newSetupModel(s)
					m.at, m.self = at, self && at == s.next() && len((&setupModel{s: s, at: at}).byHand()) > 0
					v := frame(m, size[0], size[1])
					lines := strings.Split(strings.TrimRight(v, "\n"), "\n")
					for _, l := range lines {
						if w := lipgloss.Width(l); w > size[0] {
							t.Errorf("%s step %d at %v: %d columns: %q", name, at, size, w, l)
						}
					}
					if len(lines) > size[1] {
						t.Errorf("%s step %d at %v self=%v: %d rows\n%s", name, at, size, self, len(lines), v)
					}
				}
			}
		}
	}
}

// James turned this feature down once, taking Bitwarden's prompt for jat's.
// Before that prompt the screen names who is asking, and with which program.
func TestTheSignInScreenSaysWhoIsAsking(t *testing.T) {
	states := setupStates()
	for _, name := range []string{"signed out", "locked"} {
		v := flat(states[name])
		for _, want := range []string{"Bitwarden asks, not jat", "/usr/local/bin/bw", "What you type goes straight to it"} {
			if !strings.Contains(v, want) {
				t.Errorf("%s: %q is missing:\n%s", name, want, v)
			}
		}
	}
	if v := flat(states["install apt"]); !strings.Contains(v, "sudo asking, not jat") {
		t.Errorf("a sudo prompt is not explained:\n%s", v)
	}
}

func TestSetupKeys(t *testing.T) {
	s := setupStates()["signed out"]
	quit := func(m *setupModel, keys ...string) bool {
		var q bool
		for _, k := range keys {
			q = m.key(k) != nil
		}
		return q
	}
	m := newSetupModel(s)
	if quit(m, "down", "enter") || m.at != stepSignIn {
		t.Errorf("enter on another step should only come back; at %d, act %+v", m.at, m.act)
	}
	if !quit(m, "enter") || m.act.do != doSignIn {
		t.Errorf("act %+v", m.act)
	}

	m = newSetupModel(s)
	copied := ""
	prev := copyText
	t.Cleanup(func() { copyText = prev })
	copyText = func(s string) string { copied = s; return "Copied." }
	if quit(m, "c"); copied != "" {
		t.Error("c copied with nothing to copy on screen")
	}
	quit(m, "y", "c")
	if copied != "export BW_SESSION=$(bw login --raw)\njat migrate send --transport vault" {
		t.Errorf("copied %q", copied)
	}

	// A manager already chosen can be changed, and leaving keeps it.
	m = newSetupModel(s)
	if quit(m, "up", "up", "enter") || len(m.options()) != len(connectors) {
		t.Fatal("no way to choose another manager")
	}
	if quit(m, "tab", "shift+tab"); len(m.options()) != 0 {
		t.Error("the choice stayed open after leaving it")
	}
	if !quit(m, "enter", "down", "enter") || m.act != (setupAct{doManager, "1password"}) {
		t.Errorf("act %+v", m.act)
	}
}

func TestVaultCommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "jat migrate send --transport vault"},
		{[]string{"--transport", "bitwarden", "--all"}, "jat migrate send --transport bitwarden --all"},
		{[]string{"--transport=vault"}, "jat migrate send --transport=vault"},
		{[]string{"--note", "it's $HOME"}, `jat migrate send --note 'it'\''s $HOME' --transport vault`},
	} {
		if got := vaultCommand("send", tc.args); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.args, got, tc.want)
		}
	}
}

func TestWrapWords(t *testing.T) {
	got := wrapWords("one *two three* four /a/very/long/path/that/cannot/fit", 12, pickPlain)
	for i, l := range got {
		got[i] = ansiRe.ReplaceAllString(l, "")
	}
	if fmt.Sprint(got) != "[one two three four /a/very/lon…]" || len(got) != 4 && len(got) != 3 {
		t.Errorf("%q", got)
	}
}
