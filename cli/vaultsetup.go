package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Setting up a password manager, step by step: choose it, install its
// command-line tool, sign in, choose the vault. What is done is read from the
// machine each time round, never remembered, so a step finished in another
// window or on an earlier run is not asked for again. vaultsetupscreen.go
// draws it; this file decides what is true, what is next, and does it.
//
// The screen closes completely while anything else has the terminal. A
// password prompt inside a jat screen looks like jat asking (James,
// 2026-12-23, who turned the feature down for that reason).

type setupStep int

const (
	stepManager setupStep = iota
	stepInstall
	stepSignIn
	stepVault
	stepGo // on with what the person was doing
)

// authState is how far a manager's own sign-in has got.
type authState int

const (
	authUnknown   authState = iota // only asking would tell, and asking prompts
	authSignedOut                  // needs the account
	authLocked                     // needs only unlocking
	authReady
)

// setupGuide is a manager's half of what the screen says. The other half is
// the same for all of them.
type setupGuide struct {
	Needs string // one line under its name when choosing
	// AsksHere says its prompt runs in this terminal, so what went wrong was
	// told to the person and not to jat.
	AsksHere bool
	SignIn   string // the step's name
	Asks     map[authState]signInGuide
	Stored   string // what a migration is in this manager
	SignedIn string // the note beside the finished step
}

type signInGuide struct {
	Title string
	Body  []string
	Facts [][2]string
	Enter string // what enter does, for the footer
	// Self is the command for doing it by hand; empty when there is none.
	Self   string
	Failed string // the title when it did not work
	State  string // the note beside the step when it did not work
}

// setupGoal is what the person was doing when setup turned out to be needed.
type setupGoal struct {
	Cmd  string // to start again with, when they do a step by hand
	Last string // the last step's name; empty when setup is the whole job
	Next string // what happens after it, for the ready screen
	Then string // the command for the other machine, if any
	Else string // how to do it with no password manager
	Not  string // what did not happen if they stop: "nothing was sent"
}

func sendGoal(args []string) setupGoal {
	return setupGoal{
		Cmd: vaultCommand("send", args), Last: "Choose what to send",
		Next: "Next, choose what to send. It goes into %s.",
		Then: "jat migrate receive --transport vault",
		Else: "jat migrate send --transport file", Not: "nothing was sent",
	}
}

func receiveGoal(args []string) setupGoal {
	return setupGoal{
		Cmd: vaultCommand("receive", args), Last: "Choose what to receive",
		Next: "Next, jat looks for what you sent. Each migration is %s.",
		Else: "jat migrate receive <file>", Not: "nothing was received",
	}
}

var vaultSetGoal = setupGoal{Cmd: "jat vault set", Not: "no vault was saved"}

// vaultCommand is the command to come back with. The person may have picked
// the password manager from a menu, so --transport is added when missing.
func vaultCommand(verb string, args []string) string {
	words := []string{"jat", "migrate", verb}
	named := false
	for _, a := range args {
		named = named || a == "--transport" || a == "-transport" || strings.HasPrefix(strings.TrimLeft(a, "-"), "transport=")
		words = append(words, shellWord(a))
	}
	if !named {
		words = append(words, "--transport", "vault")
	}
	return strings.Join(words, " ")
}

func shellWord(s string) string {
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=:,@%+", r)
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool { return !plain(r) }) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// errSetupStopped is what stopping the setup returns.
var errSetupStopped = errors.New("stopped")

// errPromptCancelled is ctrl+c at a manager's own prompt.
var errPromptCancelled = errors.New("cancelled at the prompt")

// vaultSetup is one run of it.
type vaultSetup struct {
	goal setupGoal
	want string // a vault named on the command line

	saved VaultRef // chosen on an earlier run

	conn   Connector
	exe    string // the tool's path, once it is here
	auth   authState
	vaults []VaultRef // to choose from, when there is more than one
	vault  VaultRef   // chosen and checked

	install   []planStep // what the install step would run
	failed    setupStep  // the step that did not work, or -1
	failure   string     // why, when jat knows; the manager may have said it instead
	saidAbove bool       // the reason was printed for the person, not told to jat
}

func (s *vaultSetup) next() setupStep {
	switch {
	case s.conn == nil:
		return stepManager
	case s.exe == "":
		return stepInstall
	case s.auth != authReady:
		return stepSignIn
	case s.vault.ID == "":
		return stepVault
	}
	return stepGo
}

func (s *vaultSetup) fail(at setupStep, err error, saidAbove bool) {
	s.failed, s.failure, s.saidAbove = at, "", saidAbove
	if err != nil {
		s.failure = err.Error()
	}
}

// look reads what is true now. It never prompts and never changes anything.
func (s *vaultSetup) look() error {
	s.exe, s.install = "", nil
	if s.conn == nil {
		// One tool already here is as good as an answer; the screen offers
		// the other one.
		if here := installedConnectors(); len(here) == 1 {
			s.conn = here[0]
		}
	}
	if s.conn == nil {
		return nil
	}
	exe := cliFor(s.conn)
	if !haveCLI(s.conn) {
		s.auth, s.vaults = authUnknown, nil
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		s.install, err = buildPlan(effectiveTools(cfg), []string{exe}, cfg.Profile)
		return err
	}
	s.exe, _ = lookPath(exe)
	auth, err := s.conn.State()
	if err != nil {
		s.auth = authUnknown
		s.fail(stepSignIn, err, false)
		return nil
	}
	if auth != authUnknown || s.auth != authReady { // approved earlier in this run
		s.auth = auth
	}
	if s.auth != authReady || s.vault.ID != "" {
		return nil
	}
	return s.lookForVault()
}

// lookForVault fills the vault in when there is nothing to choose.
func (s *vaultSetup) lookForVault() error {
	if s.want != "" {
		ref, err := s.conn.Validate(s.want)
		s.want = "" // asked for once; after a refusal the person picks
		if err == nil {
			s.vault = ref
			return nil
		}
		s.fail(stepVault, err, false)
	}
	if s.vaults == nil {
		vaults, err := s.conn.Vaults()
		if err != nil {
			s.fail(stepVault, err, false)
			return nil
		}
		s.vaults = vaults
	}
	if len(s.vaults) == 1 {
		s.chooseVault(s.vaults[0].ID)
	}
	return nil
}

func (s *vaultSetup) chooseVault(id string) {
	ref, err := s.conn.Validate(id)
	if err != nil {
		s.fail(stepVault, err, false)
		return
	}
	s.vault = ref
}

// signIn hands the terminal to the manager's own prompt, and puts a failure
// where the screen will show it. The error returned is only ever the person
// cancelling at that prompt.
func (s *vaultSetup) signIn() error {
	releasePickerScreen()
	err := s.conn.SignIn(s.auth)
	switch {
	case err == nil:
		s.auth = authReady
	case errors.Is(err, errPromptCancelled):
		return err
	default:
		here := s.conn.Guide().AsksHere
		s.fail(stepSignIn, err, here)
		if here {
			waitForKey(s.conn.Label() + " did not let jat in.")
		}
	}
	return nil
}

// straightIn says the only thing left is one the manager asks for itself, so
// a screen in front of it would be one more thing to press enter on: an
// unlock, or 1Password's approval for a vault jat has used before.
func (s *vaultSetup) straightIn() bool {
	return s.next() == stepSignIn && s.failed < 0 &&
		(s.auth == authLocked || s.auth == authUnknown && s.saved.ID != "")
}

// run goes round until everything is ready or the person stops. The screen
// opens only when there is something to ask them, so on a machine where all
// of it is done nothing appears.
func (s *vaultSetup) run() error {
	s.failed, s.vault = -1, s.saved
	shown := false
	for {
		if shown {
			holdPickerScreen()
			fmt.Fprint(os.Stderr, "\r\n  "+pickDim.Render("Checking…"))
		}
		if err := s.look(); err != nil {
			return err
		}
		if s.next() == stepGo && (!shown || s.goal.Last == "") {
			return nil
		}
		if !shown && s.straightIn() {
			if err := s.signIn(); err != nil {
				return err // the text above the prompt says ctrl+c leaves
			}
			continue
		}
		shown = true
		act, err := runSetupScreen(s)
		if err != nil {
			return err
		}
		s.failed = -1
		switch act.do {
		case doStop:
			return errSetupStopped
		case doGo:
			return nil
		case doLook: // the person did this one themselves
		case doManager:
			c, err := connectorNamed(act.id)
			if err != nil {
				return err
			}
			if s.conn == nil || s.conn.Name() != c.Name() {
				s.conn, s.auth, s.vaults, s.vault = c, authUnknown, nil, VaultRef{}
			}
		case doInstall:
			releasePickerScreen()
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if err := installTool(effectiveTools(cfg), cliFor(s.conn), cfg.Profile); err != nil || !haveCLI(s.conn) {
				s.fail(stepInstall, nil, true)
				waitForKey(cliFor(s.conn) + " did not install.")
			}
		case doSignIn:
			// It may have changed in another window since the screen was
			// drawn, and which prompt comes next follows from it.
			if err := s.look(); err != nil {
				return err
			}
			if s.next() == stepSignIn && s.failed < 0 {
				s.signIn() // cancelled: back to the screen, nothing lost
			}
		case doVault:
			s.chooseVault(act.id)
		}
	}
}

// haveCLI reports whether a manager's tool is here, and makes one that was
// installed off this terminal's PATH usable.
func haveCLI(c Connector) bool {
	exe := cliFor(c)
	reach(tools, exe)
	_, err := lookPath(exe)
	return err == nil
}

// cliVersion is for showing only; "" when the tool will not say. It is not a
// vault call, so it is not on any allowlist, and a variable so tests never
// run what the machine has.
var cliVersion = func(exe string) string {
	out, err := exec.Command(exe, "--version").Output()
	if err != nil {
		return ""
	}
	v, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return v
}

// setUpVault does everything between "no vault" and a usable one, asking on
// the setup screen where it has to. saved is a vault chosen before, when only
// the rest may need doing.
func setUpVault(goal setupGoal, manager, want string, saved VaultRef) (Connector, VaultRef, error) {
	if !stdinIsTerminal() {
		return setUpVaultQuietly(manager, want)
	}
	s := &vaultSetup{goal: goal, want: want, saved: saved}
	if manager != "" {
		c, err := connectorNamed(manager)
		if err != nil {
			return nil, VaultRef{}, err
		}
		s.conn = c
	}
	err := s.run()
	releasePickerScreen()
	if errors.Is(err, errSetupStopped) || errors.Is(err, errPromptCancelled) {
		msg := "stopped: " + goal.Not + ". Run it again to carry on from here"
		if goal.Else != "" {
			msg += ", or do without a password manager: " + goal.Else
		}
		err = errors.New(msg)
	}
	if err != nil {
		return nil, VaultRef{}, err
	}
	if s.vault != saved {
		err = saveVault(s.conn, s.vault)
	}
	return s.conn, s.vault, err
}

func setUpVaultQuietly(manager, want string) (Connector, VaultRef, error) {
	var c Connector
	var err error
	if manager != "" {
		c, err = connectorNamed(manager)
	} else {
		switch here := installedConnectors(); len(here) {
		case 0:
			err = errors.New("no password manager CLI found — install one (jat install op, jat install bw) or pass --manager")
		case 1:
			c = here[0]
		default:
			err = fmt.Errorf("several password managers installed — pass --manager %s", strings.Join(connectorNames(), "|"))
		}
	}
	if err != nil {
		return nil, VaultRef{}, err
	}
	if err := c.Available(); err != nil {
		return nil, VaultRef{}, err
	}
	if want == "" {
		vaults, err := c.Vaults()
		if err != nil {
			return nil, VaultRef{}, err
		}
		if len(vaults) != 1 {
			var names []string
			for _, v := range vaults {
				names = append(names, v.Name)
			}
			slices.Sort(names)
			return nil, VaultRef{}, fmt.Errorf("which vault is yours alone? run: jat vault set <name> (%s)", strings.Join(names, ", "))
		}
		want = vaults[0].ID
	}
	ref, err := c.Validate(want)
	if err != nil {
		return nil, VaultRef{}, err
	}
	return c, ref, saveVault(c, ref)
}

func saveVault(c Connector, ref VaultRef) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	cfg.Vault = &ref
	if err := saveConfig(cfg); err != nil {
		return err
	}
	fmt.Printf("%s vault %q (%s) saved to %s\n", c.Label(), ref.Name, ref.ID, configPath())
	return nil
}

// waitForKey keeps what another program printed on screen until it has been
// read: the setup screen would cover it. A variable so tests need no terminal.
var waitForKey = func(what string) {
	fmt.Fprintf(os.Stderr, "\n%s\n", what)
	tea.NewProgram(keyWait{}, tea.WithOutput(os.Stderr)).Run()
}

type keyWait struct{ done bool }

func (keyWait) Init() tea.Cmd { return nil }
func (k keyWait) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyMsg); ok {
		k.done = true
		return k, tea.Quit
	}
	return k, nil
}
func (k keyWait) View() string {
	if k.done {
		return ""
	}
	return pickDim.Render("The reason is above. Press any key to go back to jat.")
}
