package cli

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The setup screen: steps on the left, the highlighted one explained on the
// right. It only shows and asks. Whatever it is told to do happens after it
// has closed, in vaultSetup.run.

type setupDo int

const (
	doStop setupDo = iota
	doGo
	doLook
	doManager
	doInstall
	doSignIn
	doVault
)

type setupAct struct {
	do setupDo
	id string // the manager or vault chosen
}

type setupModel struct {
	s        *vaultSetup
	at       setupStep
	pick     int
	choosing bool // picking a manager again, after one was settled
	self     bool // showing how to do the step by hand
	copied   string
	version  string
	width    int
	height   int
	act      setupAct
}

type versionMsg string

func newSetupModel(s *vaultSetup) *setupModel {
	return &setupModel{s: s, at: s.next()}
}

// A variable so the loop can be tested without a terminal.
var runSetupScreen = func(s *vaultSetup) (setupAct, error) {
	holdPickerScreen()
	out, err := tea.NewProgram(newSetupModel(s), tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return setupAct{}, err
	}
	return out.(*setupModel).act, nil
}

func (m *setupModel) Init() tea.Cmd {
	if m.s.exe == "" {
		return nil
	}
	exe := m.s.exe
	return func() tea.Msg { return versionMsg(cliVersion(exe)) }
}

func (m *setupModel) steps() []setupStep {
	all := []setupStep{stepManager, stepInstall, stepSignIn, stepVault}
	if m.s.goal.Last != "" {
		all = append(all, stepGo)
	}
	return all
}

// options are the rows ↑/↓ choose between, when the step is a choice.
func (m *setupModel) options() []PickRow {
	var rows []PickRow
	switch {
	case m.at == stepManager && (m.s.next() == stepManager || m.choosing):
		for _, c := range connectors {
			rows = append(rows, PickRow{ID: c.Name(), Label: c.Label(), Note: c.Guide().Needs})
		}
	case m.at == stepVault && m.s.next() == stepVault:
		for _, v := range m.s.vaults {
			rows = append(rows, PickRow{ID: v.ID, Label: v.Name})
		}
	}
	return rows
}

// ask is what the manager says about its own prompt; ok is false before one
// is chosen.
func (m *setupModel) ask() (g signInGuide, ok bool) {
	if m.s.conn == nil {
		return g, false
	}
	asks := m.s.conn.Guide().Asks
	if g, ok = asks[m.s.auth]; !ok {
		g, ok = asks[authUnknown]
	}
	return g, ok
}

// byHand is the lines that do the step without jat; nil when there are none.
func (m *setupModel) byHand() []string {
	if m.at != m.s.next() {
		return nil
	}
	switch m.at {
	case stepInstall:
		var lines []string
		for _, st := range m.s.install {
			if st.Skip == "" && st.Cmd != "" {
				lines = append(lines, st.Cmd)
			}
		}
		return lines
	case stepSignIn:
		if g, ok := m.ask(); ok && g.Self != "" {
			return []string{g.Self, m.s.goal.Cmd}
		}
	}
	return nil
}

func (m *setupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case versionMsg:
		m.version = string(msg)
	case tea.KeyMsg:
		return m, m.key(msg.String())
	}
	return m, nil
}

func (m *setupModel) key(k string) tea.Cmd {
	steps := m.steps()
	move := func(d int, wrap bool) {
		i := slices.Index(steps, m.at) + d
		if wrap {
			i = (i + len(steps)) % len(steps)
		}
		m.at = steps[max(0, min(len(steps)-1, i))]
		m.self, m.choosing, m.pick, m.copied = false, false, 0, ""
	}
	finish := func(do setupDo, id string) tea.Cmd {
		m.act = setupAct{do, id}
		return tea.Quit
	}
	opts := m.options()
	switch k {
	case "ctrl+c", "esc":
		return finish(doStop, "")
	case "tab":
		move(1, true)
	case "shift+tab":
		move(-1, true)
	case "up", "down":
		d := 1
		if k == "up" {
			d = -1
		}
		if len(opts) > 0 {
			m.pick = max(0, min(len(opts)-1, m.pick+d))
		} else {
			move(d, false)
		}
	case "y":
		if m.self || len(m.byHand()) > 0 {
			m.self, m.copied = !m.self, ""
		}
	case "c":
		if m.self {
			m.copied = copyText(strings.Join(m.byHand(), "\n"))
		}
	case "enter":
		next := m.s.next()
		switch {
		case m.at == stepManager && len(opts) > 0:
			return finish(doManager, opts[m.pick].ID)
		case m.at == stepManager:
			m.choosing = true
			m.pick = max(0, slices.IndexFunc(connectors, func(c Connector) bool { return c.Name() == m.s.conn.Name() }))
		case m.at != next:
			// Nothing starts while its explanation is off the screen.
			m.at, m.self = next, false
		case next == stepInstall && (m.self || len(m.byHand()) == 0):
			return finish(doLook, "")
		case next == stepInstall:
			return finish(doInstall, "")
		case next == stepSignIn:
			return finish(doSignIn, "")
		case next == stepVault && len(opts) > 0:
			return finish(doVault, opts[m.pick].ID)
		case next == stepVault:
			return finish(doLook, "")
		default:
			return finish(doGo, "")
		}
	}
	return nil
}

func (m *setupModel) done(st setupStep) bool {
	switch st {
	case stepManager:
		return m.s.conn != nil
	case stepInstall:
		return m.s.exe != ""
	case stepSignIn:
		return m.s.exe != "" && m.s.auth == authReady
	case stepVault:
		return m.s.vault.ID != ""
	}
	return false
}

// step is a step's name and the note beside it.
func (m *setupModel) step(st setupStep) (label, note string) {
	c := m.s.conn
	switch st {
	case stepManager:
		label = "Choose a manager"
		if c != nil {
			note = c.Label()
		}
	case stepInstall:
		label = "Install its tool"
		if m.s.exe != "" {
			note = strings.TrimSpace(cliFor(c) + " " + m.version)
		}
	case stepSignIn:
		label = "Sign in"
		if c != nil {
			label = c.Guide().SignIn
			if m.done(st) {
				note = c.Guide().SignedIn
			}
		}
	case stepVault:
		label, note = "Choose the vault", m.s.vault.Name
	case stepGo:
		label = m.s.goal.Last
	}
	if st == m.s.failed {
		note = map[setupStep]string{stepInstall: "not installed", stepVault: "not usable"}[st]
		if g, ok := m.ask(); ok && st == stepSignIn {
			note = g.State
		}
	} else if st == m.s.next() {
		note = "next"
	}
	return label, note
}

const (
	setupWide  = 100 // at or above it the two halves sit side by side
	setupLeft  = 50
	setupLabel = 23
)

func (m *setupModel) View() string {
	if m.width == 0 || m.act.do != doStop {
		return ""
	}
	wide := m.width >= setupWide
	paneCols := m.width - 4
	if wide {
		paneCols = min(m.width-setupLeft-6, 76)
	}
	left, pane := m.stepLines(wide && m.height >= 18), m.pane(paneCols)
	foot := wrapWords(m.footer(), m.width-4, pickDim)
	rows := max(len(left), len(pane))
	if !wide {
		rows = len(left) + 1 + len(pane)
	}
	if rows+len(foot)+5 > m.height { // short of rows, the gaps go before any words
		pane = slices.DeleteFunc(pane, func(l string) bool { return l == "" })
	}

	var b strings.Builder
	b.WriteString("\n  " + pickTitle.Render("Set up a password manager") + "\n  " + pickDim.Render(truncate(m.subtitle(), m.width-4)) + "\n\n")
	if wide {
		for i := range max(len(left), len(pane)) {
			l, p := "", ""
			if i < len(left) {
				l = left[i]
			}
			if i < len(pane) {
				p = pane[i]
			}
			b.WriteString("  " + l + strings.Repeat(" ", max(1, setupLeft-lipgloss.Width(l))) + pickDim.Render("│") + " " + p + "\n")
		}
	} else {
		for _, l := range left {
			b.WriteString("  " + l + "\n")
		}
		b.WriteString("\n")
		for _, p := range pane {
			b.WriteString("  " + p + "\n")
		}
	}
	b.WriteString("\n")
	for _, l := range foot {
		b.WriteString("  " + l + "\n")
	}
	return b.String()
}

func (m *setupModel) subtitle() string {
	words := strings.Fields(m.s.goal.Cmd)
	sub := strings.Join(words[:min(3, len(words))], " ") + " · "
	switch {
	case m.s.next() == stepGo:
		return sub + "everything is ready"
	case m.s.conn == nil:
		return sub + "no password manager is set up on this machine yet"
	}
	return sub + m.s.conn.Label() + " is not ready on this machine yet"
}

func (m *setupModel) stepLines(arrows bool) []string {
	var out []string
	steps := m.steps()
	for i, st := range steps {
		label, note := m.step(st)
		mark, style := pickDim.Render("○"), pickDim
		switch {
		case st == m.s.failed:
			mark, style = pickDel.Render("✗"), pickOff
		case m.done(st):
			mark, style = pickAdd.Render("✓"), pickAdd
		case st == m.s.next():
			mark, style = editDiff.Render("●"), pickOff
		}
		cursor := "  "
		if st == m.at {
			cursor, style = pickMark.Render("❯ "), pickOn
		}
		out = append(out, cursor+mark+" "+style.Render(padTo(label, setupLabel))+
			pickDim.Render(truncate(note, setupLeft-setupLabel-6)))
		if arrows && i < len(steps)-1 {
			style := pickDim
			if m.done(st) {
				style = pickAdd
			}
			out = append(out, "  "+style.Render("↓"))
		}
	}
	return out
}

// pane explains the highlighted step, every line within cols.
func (m *setupModel) pane(cols int) []string {
	var out []string
	para := func(style lipgloss.Style, text string) {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, wrapWords(text, cols, style)...)
	}
	title := func(s string) { para(pickTitle, s) }
	text := func(s string) { para(pickPlain, s) }
	command := func(s string) {
		for _, l := range strings.Split(s, "\n") {
			for _, w := range hardWrap(l, cols-2) {
				out = append(out, "  "+pickPlain.Render(w))
			}
		}
	}
	facts := func(rows [][2]string) {
		out = append(out, "")
		for _, r := range rows {
			v := r[1]
			if r[0] == "program" {
				v = m.s.exe
				if v == "" {
					v = cliFor(m.s.conn)
				}
			}
			out = append(out, pickDim.Render(padTo(r[0], 10))+pickPlain.Render(truncate(v, cols-10)))
		}
	}
	options := func() {
		out = append(out, "")
		for i, o := range m.options() {
			if i > 0 && o.Note != "" {
				out = append(out, "")
			}
			row := "  " + pickOff.Render(truncate(o.Label, cols-2))
			if i == m.pick {
				row = pickMark.Render("❯ ") + pickOn.Render(truncate(o.Label, cols-2))
			}
			out = append(out, row)
			if o.Note != "" {
				for _, l := range wrapWords(o.Note, cols-2, pickDim) {
					out = append(out, "  "+l)
				}
			}
		}
	}

	c, next := m.s.conn, m.s.next()
	failed := m.at == m.s.failed
	why := func() {
		switch {
		case m.s.failure != "" && !m.s.saidAbove:
			text(strings.ReplaceAll(m.s.failure, "*", "")) // not markup
		case m.at == stepInstall:
			text("The reason was in the output you just read.")
		default:
			text("The reason was in the message you just read. " + c.Label() + " shows it to you, not to jat.")
		}
	}

	switch m.at {
	case stepManager:
		if len(m.options()) == 0 {
			title("Using " + c.Label())
			text("Press enter to use a different one.")
			break
		}
		title("Which password manager do you use?")
		options()
		if m.s.goal.Else != "" {
			para(pickDim, "No Premium? You can move the file yourself instead. Press esc.")
		}

	case stepInstall:
		switch {
		case c == nil:
			title("Your password manager's own tool")
			text("jat works through the manager's own command-line tool. If it isn't here, jat shows the command that installs it and asks first.")
		case m.done(m.at):
			title(cliFor(c) + " is installed")
			facts([][2]string{{"program", ""}, {"version", m.version}})
		default:
			lines := m.byHand()
			switch {
			case failed && !m.self:
				para(pickWarn, cliFor(c)+" did not install")
				why()
			case len(lines) == 0:
				title(c.Label() + "'s tool, " + cliFor(c) + ", is not here")
				text("jat can't install it on this system. Install it yourself, then press enter:")
			case m.self:
				title("Install it yourself")
				text("Run this in another window, then press enter here:")
			default:
				title("Install " + c.Label() + "'s own tool, " + cliFor(c))
				text("jat works through it. Press enter to run:")
			}
			out = append(out, "")
			if len(lines) == 0 {
				command(orUnknown(tools[cliFor(c)].Docs))
			}
			for _, l := range lines {
				command(l)
			}
			if slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "sudo ") }) {
				text("This may ask for this computer's password. That is *sudo asking, not jat*.")
			}
		}

	case stepSignIn:
		g, ok := m.ask()
		switch {
		case !ok:
			title("Signing in")
			text("Your password manager asks for this itself. jat never sees your password.")
		case m.done(m.at):
			title(c.Label() + " has let jat in")
			text("This lasts until jat exits. jat saves none of it.")
		case m.self:
			title("Do it yourself")
			text("jat can't pick up a key from another window, so it has to be started again afterwards. Run these two lines:")
			out = append(out, "")
			for _, l := range m.byHand() {
				command(l)
			}
			text("jat checks every step again, so it carries on from here.")
		case failed:
			para(pickWarn, g.Failed)
			why()
			text("The steps you finished still count.")
			text("Press enter to try again.")
		default:
			title(g.Title)
			for _, p := range g.Body {
				text(p)
			}
			facts(g.Facts)
			text("Then you come back here.")
		}

	case stepVault:
		switch {
		case m.done(m.at):
			title("Using " + m.s.vault.Name)
			text("To change it later: jat vault set")
		case next == stepVault:
			if failed {
				para(pickWarn, "jat can't use that vault")
				why()
			}
			if len(m.options()) > 0 {
				title("Which vault is yours alone?")
				text("Usually Private, Personal or Employee. jat refuses anything shared.")
				options()
			} else {
				text("Press enter to look again.")
			}
		default:
			title("A vault that is yours alone")
			text("If you have only one, jat picks it. It refuses anything shared.")
		}

	case stepGo:
		if next != stepGo {
			title(m.s.goal.Last)
			text("After the steps above. Nothing has been sent or changed yet.")
			break
		}
		title(c.Label() + " is ready")
		text(fmt.Sprintf(m.s.goal.Next, c.Guide().Stored))
		text("jat opens only what it made itself. It can't look up your passwords.")
		if m.s.goal.Then != "" {
			text("On the other machine, run:")
			command(m.s.goal.Then)
		}
	}
	if m.copied != "" {
		para(pickAdd, m.copied)
	}
	return out
}

func (m *setupModel) footer() string {
	next := m.s.next()
	keys := []string{"↑/↓ read about a step"}
	if len(m.options()) > 0 {
		keys = []string{"↑/↓ choose", "enter use this one", "tab read about the other steps"}
		return strings.Join(append(keys, "esc stop here"), " · ")
	}
	enter := ""
	switch {
	case m.at == stepManager:
		enter = "use a different one"
	case m.at != next:
		enter = "back to the next step"
	case next == stepInstall && (m.self || len(m.byHand()) == 0):
		enter = "check again"
	case next == stepInstall && m.s.failed == next, next == stepSignIn && m.s.failed == next && !m.self:
		enter = "try again"
	case next == stepInstall:
		enter = "install it"
	case next == stepSignIn && m.self:
		return "c copy the lines · enter let jat start it instead · esc close jat"
	case next == stepSignIn:
		g, _ := m.ask()
		enter = g.Enter
	case next == stepVault:
		enter = "look again"
	default:
		enter = strings.ToLower(m.s.goal.Last[:1]) + m.s.goal.Last[1:]
	}
	if m.self {
		return "c copy · enter " + enter + " · y let jat do it · esc stop here"
	}
	keys = append(keys, "enter "+enter)
	if len(m.byHand()) > 0 {
		keys = append(keys, "y do it myself")
	}
	return strings.Join(append(keys, "esc stop here"), " · ")
}

var pickPlain = pickStyle.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#111111", Dark: "#dddddd"})

// wrapWords breaks text into lines of at most cols, styling each word on its
// own so no colour runs past the end of a line into the next column. *Words
// between stars* are bold.
func wrapWords(text string, cols int, style lipgloss.Style) []string {
	cols = max(cols, 10)
	var lines []string
	line, used, strong := "", 0, false
	flush := func() {
		lines = append(lines, line)
		line, used = "", 0
	}
	for _, word := range strings.Fields(text) {
		var parts []string // the word, cut where the stars are
		shown := strings.ReplaceAll(word, "*", "")
		for i, p := range strings.Split(word, "*") {
			if i > 0 {
				strong = !strong
			}
			if p == "" {
				continue
			}
			st := style
			if strong {
				st = st.Bold(true)
			}
			parts = append(parts, st.Render(p))
		}
		w := lipgloss.Width(shown)
		if w > cols { // a path or an address: cut it rather than overflow
			parts, w = []string{style.Render(truncate(shown, cols))}, cols
		}
		if used > 0 && used+1+w > cols {
			flush()
		}
		if used > 0 {
			line += style.Render(" ")
			used++
		}
		line += strings.Join(parts, "")
		used += w
	}
	if used > 0 {
		flush()
	}
	return lines
}

// hardWrap cuts a command at exactly cols: a break at a space would look like
// two commands.
func hardWrap(s string, cols int) []string {
	r := []rune(s)
	cols = max(cols, 10)
	var out []string
	for len(r) > cols {
		out = append(out, string(r[:cols]))
		r = r[cols:]
	}
	return append(out, string(r))
}

// copyText puts text on the clipboard with whatever is here, else through the
// terminal itself, which also works over ssh but cannot be confirmed. A
// variable so tests leave the clipboard alone.
var copyText = func(text string) string {
	for _, argv := range [][]string{{"pbcopy"}, {"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "-ib"}} {
		if _, err := exec.LookPath(argv[0]); err != nil {
			continue
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if cmd.Run() == nil {
			return "Copied."
		}
	}
	fmt.Fprint(os.Stderr, "\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(text))+"\x07")
	return "Sent to your terminal's clipboard. If paste is empty, select the lines instead."
}
