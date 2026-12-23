package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The screen of `jat template edit`: two templates side by side. The list on
// top holds everything either has; below it is the item under the cursor, a
// file lined up line by line. What the keys do is in templatemodel.go; this
// file decides what they act on, asks before anything is lost, and draws.
//
// It is not the picker with a second column. There → opens a preview and
// letters filter; here ←/→ choose a side and letters are commands, with / to
// filter (settled 2026-12-23, after trying a spike).

type editSnap struct {
	pair tplPair
	what string
}

type editModel struct {
	tplPair
	orig       tplPair
	undo, redo []editSnap

	rows    []tplRow
	cur     int
	lines   []tplLine
	lcur    int
	inLines bool
	focus   int          // the column move, remove and edit act on
	marks   map[int]bool // rows, or lines when inLines
	filter  string

	mode  string // "" list or lines · filter · clash · shared · preview · save · quit · help
	msg   []string
	warn  bool
	offer *templateAction // the step `i` would bring along, and to which side
	offTo int

	ask     *tplClash // the change waiting for an answer
	askOp   tplOp
	askFrom int
	input   textInput

	ptab, pscroll int
	pcache        [2]*Preview
	brings        map[string][]PreviewLine

	w, h        int
	home        string
	profile     string
	cfg         Config
	tbl         map[string]Tool
	sharedDir   string
	savedDirs   []string
	keepsShared bool // the shared folder was chosen here, so save remembers it
}

func newEditModel(l, r tplSide, home string, cfg Config) *editModel {
	m := &editModel{home: home, cfg: cfg, tbl: effectiveTools(cfg), profile: cfg.Profile,
		marks: map[int]bool{}, brings: map[string][]PreviewLine{}, sharedDir: cfg.TemplateShared}
	if m.profile == "" {
		m.profile = detectProfile()
	}
	m.tplPair = tplPair{side: [2]tplSide{l, r}}.clone()
	m.orig = m.tplPair.clone()
	m.refresh()
	return m
}

func (m *editModel) dirty() bool {
	return sideDirty(m.side[0], m.orig.side[0]) || sideDirty(m.side[1], m.orig.side[1])
}

// refresh rebuilds the rows after a change, keeping the cursor on its item.
func (m *editModel) refresh() {
	keep := ""
	if m.cur < len(m.rows) {
		keep = m.rows[m.cur].kind + m.rows[m.cur].key
	}
	m.rows = pairRows(m.tplPair, m.filter)
	for i, r := range m.rows {
		if r.kind+r.key == keep {
			m.cur = i
		}
	}
	m.cur = max(0, min(m.cur, len(m.rows)-1))
	m.marks = map[int]bool{}
	m.pcache = [2]*Preview{}
	m.realign()
	if len(m.lines) == 0 || len(m.rows) == 0 || m.rows[m.cur].kind+m.rows[m.cur].key != keep {
		m.inLines = false
	}
}

func (m *editModel) realign() {
	m.lines = nil
	if len(m.rows) > 0 && m.rows[m.cur].kind == rowFile {
		k := m.rows[m.cur].key
		m.lines = alignLines(m.side[0].files[k].lines(), m.side[1].files[k].lines())
	}
	m.lcur = max(0, min(m.lcur, len(m.lines)-1))
}

func (m *editModel) say(f string, a ...any) { m.msg, m.warn = []string{fmt.Sprintf(f, a...)}, false }
func (m *editModel) refuse(f string, a ...any) {
	m.msg, m.warn = []string{fmt.Sprintf(f, a...)}, true
}

// targets is what the next change acts on: everything ticked, or the cursor.
func (m *editModel) targets() []int {
	if len(m.marks) > 0 {
		var out []int
		for i := range m.marks {
			out = append(out, i)
		}
		slices.Sort(out)
		return out
	}
	if m.inLines {
		return []int{m.lcur}
	}
	return []int{m.cur}
}

func (m *editModel) targetRows() []tplRow {
	var out []tplRow
	for _, i := range m.targets() {
		if i < len(m.rows) {
			out = append(out, m.rows[i])
		}
	}
	return out
}

func (m *editModel) commit(before tplPair, what string) {
	m.undo, m.redo = append(m.undo, editSnap{before, what}), nil
	m.refresh()
}

// act starts a change, asking first when it would replace a different file.
func (m *editModel) act(op tplOp, from int) {
	if len(m.rows) == 0 {
		return
	}
	if m.inLines {
		m.actLines(op, from)
		return
	}
	if err := m.writable(op, from); err != nil {
		m.refuse("%v", err)
		return
	}
	rows := m.targetRows()
	if op == opLink && m.sharedDir == "" && m.needsSharedDir(from, rows) {
		m.mode, m.askFrom = "shared", from
		m.input = newTextInput(tildePath(m.guessShared(), m.home))
		return
	}
	if c := m.clash(op, from, rows); c != nil && slices.ContainsFunc(rows, func(r tplRow) bool { return r.has[from] }) {
		m.mode, m.ask, m.askOp, m.askFrom = "clash", c, op, from
		return
	}
	m.actRows(op, from, rows, false)
}

func (m *editModel) needsSharedDir(from int, rows []tplRow) bool {
	return slices.ContainsFunc(rows, func(r tplRow) bool {
		return r.kind == rowFile && r.has[from] && m.side[from].files[r.key].link == ""
	})
}

// guessShared suggests the folder existing links already use, if they are
// laid out the way sharedPath does it; otherwise one beside the templates.
func (m *editModel) guessShared() string {
	for _, s := range m.side {
		for _, rel := range slices.Sorted(maps(s.files)) {
			if l := s.files[rel].link; l != "" {
				if dir := filepath.Dir(filepath.Dir(l)); sharedPath(dir, rel) == l {
					return dir
				}
			}
		}
	}
	return filepath.Join(userTemplateDir(m.home), "_shared")
}

func (m *editModel) actRows(op tplOp, from int, rows []tplRow, merge bool) {
	before, to := m.tplPair.clone(), 1-from
	n, err := m.apply(op, from, rows, merge, m.sharedDir)
	if err != nil {
		m.refuse("%v", err)
		return
	}
	if n == 0 {
		m.refuse("nothing to %s from %s here", op, m.side[from].name)
		return
	}
	// A base made for another system, or a loop, stops the whole template
	// loading. Better refused now than at save.
	if op != opRemove && slices.ContainsFunc(rows, func(r tplRow) bool { return r.kind == rowExtends }) {
		if err := m.side[to].check(m.home, m.tbl); err != nil && before.side[to].check(m.home, m.tbl) == nil {
			m.tplPair = before
			m.refuse("not copied: %v", err)
			return
		}
	}

	what := rows[0].key
	if n > 1 {
		what = fmt.Sprintf("%d items", n)
	}
	m.commit(before, op.done()+" "+what)
	where := " → " + m.side[to].name
	if op == opRemove {
		where = " from " + m.side[from].name
	}
	verb := op.done()
	if merge {
		verb = "added the missing lines of"
	}
	m.say("%s %s%s · u undoes it", verb, what, where)
	m.advise(op, from, rows)
}

// advise adds a second line when a change probably wants something more.
func (m *editModel) advise(op tplOp, from int, rows []tplRow) {
	if op == opRemove {
		return
	}
	dst := m.side[1-from]
	for _, r := range rows {
		note := ""
		switch r.kind {
		case rowFile:
			if _, both := dst.files[twinName(r.key)]; both {
				note = dst.name + " now has both Ghostty config names; settings in config.ghostty win"
			}
			for _, item := range coveringItems(r.key) {
				w, limited := m.side[from].spec.When[item]
				if _, has := dst.spec.When[item]; limited && !has && note == "" {
					note = "in " + m.side[from].name + ": " + whenText(item, w) + ". That condition did not come with it"
				}
			}
			for i := range m.side {
				l := m.side[i].files[r.key].link
				if op == opLink && note == "" && l != "" && !m.side[i].builtin && repoRoot(filepath.Dir(existing(l))) != repoRoot(existing(m.side[i].dir)) {
					note = "the shared copy is outside " + m.side[i].name + "'s git repo, so the link breaks on another machine"
				}
			}
			if a, ok := m.companionStep(from, r.key); ok && note == "" {
				if stepMisfit(a, dst.spec.Profiles, m.tbl) == "" {
					m.offer, m.offTo = &a, 1-from
					note = "i brings its step too: " + a.id()
				}
			}
		case rowStep:
			if i := findStep(dst, r.key); i >= 0 {
				note = stepMisfit(dst.spec.Actions[i], dst.spec.Profiles, m.tbl)
			}
		}
		if note != "" {
			m.msg = append(m.msg, note)
			return
		}
	}
}

// existing is p, or the nearest folder above it that is there.
func existing(p string) string {
	for {
		if _, err := os.Stat(p); err == nil || p == filepath.Dir(p) {
			return p
		}
		p = filepath.Dir(p)
	}
}

func (m *editModel) actLines(op tplOp, from int) {
	before := m.tplPair.clone()
	var ls []tplLine
	for _, i := range m.targets() {
		ls = append(ls, m.lines[i])
	}
	n, err := m.applyLines(op, from, m.rows[m.cur].key, ls)
	switch {
	case err != nil:
		m.refuse("%v", err)
	case n == 0:
		m.refuse("nothing to %s from %s on this line", op, m.side[from].name)
	default:
		what := fmt.Sprintf("%s %s", op.done(), plural(n, "line"))
		m.commit(before, what)
		where := " → " + m.side[1-from].name
		if op == opRemove {
			where = " from " + m.side[from].name
		}
		m.say("%s%s · u undoes it", what, where)
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func (m *editModel) Init() tea.Cmd { return nil }

// editedMsg is the file coming back from the user's editor.
type editedMsg struct {
	side int
	rel  string
	data []byte
	err  error
}

func (m *editModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case editedMsg:
		// The editor left the alternate screen on its way out: take it back.
		pickerScreenHeld = false
		holdPickerScreen()
		m.edited(msg)
		return m, tea.ClearScreen
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case "":
			return m.keyMain(msg.String())
		case "filter":
			m.keyFilter(msg)
		case "shared":
			m.keyShared(msg)
		case "clash":
			m.keyClash(msg.String())
		case "help":
			m.mode = ""
		case "quit":
			switch msg.String() {
			case "y":
				return m, tea.Quit
			case "s":
				m.mode, m.pscroll, m.ptab = "save", 0, 0
			default:
				m.mode = ""
			}
		default:
			m.keyPreview(msg.String())
		}
	}
	return m, nil
}

func (m *editModel) keyMain(k string) (tea.Model, tea.Cmd) {
	offer := m.offer
	m.msg, m.warn, m.offer = nil, false, nil
	move := func(by int) {
		if m.inLines {
			m.lcur = max(0, min(m.lcur+by, len(m.lines)-1))
			return
		}
		m.cur, m.lcur = max(0, min(m.cur+by, len(m.rows)-1)), 0
		m.realign()
	}
	switch k {
	case "up", "k":
		move(-1)
	case "down", "j":
		move(1)
	case "pgup":
		move(-8)
	case "pgdown":
		move(8)
	case "left":
		m.focus = 0
	case "right":
		m.focus = 1
	case "tab":
		m.focus = 1 - m.focus
	case "enter":
		if m.inLines || len(m.rows) == 0 {
			break
		}
		if len(m.lines) == 0 {
			m.refuse("only text files open into lines")
			break
		}
		m.inLines, m.marks = true, map[int]bool{}
		if i := slices.IndexFunc(m.lines, func(l tplLine) bool { return !l.same }); i >= 0 {
			m.lcur = i
		}
	case "esc", "q":
		switch {
		case len(m.marks) > 0:
			m.marks = map[int]bool{}
		case m.inLines:
			m.inLines = false
		case m.filter != "" && k == "esc":
			m.filter = ""
			m.refresh()
		case m.dirty():
			m.mode = "quit"
		default:
			return m, tea.Quit
		}
	case " ":
		i, n := m.cur, len(m.rows)
		if m.inLines {
			i, n = m.lcur, len(m.lines)
		}
		if n == 0 {
			break
		}
		if m.marks[i] {
			delete(m.marks, i)
		} else {
			m.marks[i] = true
		}
		move(1)
	case "a":
		if m.inLines {
			// Missing lines only. A setting both sides have with different
			// values is usually different on purpose: one at a time.
			for i, l := range m.lines {
				if l.oneSided() {
					m.marks[i] = true
				}
			}
			break
		}
		for i, r := range m.rows {
			if r.state != sideSame && r.state != sideLinked {
				m.marks[i] = true
			}
		}
	case "shift+right", ">":
		m.act(opCopy, 0)
	case "shift+left", "<":
		m.act(opCopy, 1)
	case "c":
		m.act(opCopy, m.focus)
	case "m":
		m.act(opMove, m.focus)
	case "x", "delete":
		m.act(opRemove, m.focus)
	case "l":
		m.act(opLink, m.focus)
	case "o":
		if len(m.rows) == 0 || m.rows[m.cur].kind != rowFile {
			m.refuse("only files are shared")
			break
		}
		before, rel := m.tplPair.clone(), m.rows[m.cur].key
		if err := m.ownCopy(m.focus, rel); err != nil {
			m.refuse("%s: %v", m.side[m.focus].name, err)
			break
		}
		m.commit(before, "separated "+rel)
		m.say("%s now has its own %s; the shared file is unchanged · u undoes it", m.side[m.focus].name, rel)
	case "i":
		if offer == nil {
			break
		}
		before := m.tplPair.clone()
		dst := &m.side[m.offTo]
		dst.spec.Actions = append(dst.spec.Actions, *offer)
		m.commit(before, "copied "+offer.id())
		m.say("copied %s → %s · u undoes it", offer.id(), dst.name)
	case "e":
		return m, m.openEditor()
	case "/":
		if m.inLines {
			m.refuse("the filter is for the list: esc back to it first")
			break
		}
		m.mode = "filter"
	case "u":
		m.step(&m.undo, &m.redo, "nothing to undo", "undid: %s · U puts it back")
	case "U", "ctrl+r":
		m.step(&m.redo, &m.undo, "nothing to redo", "redid: %s")
	case "p":
		m.mode, m.pscroll, m.ptab = "preview", 0, 0
	case "s":
		if !m.dirty() {
			m.refuse("nothing has changed")
			break
		}
		m.mode, m.pscroll, m.ptab = "save", 0, 0
	case "?":
		m.mode = "help"
	}
	return m, nil
}

func (m *editModel) step(from, to *[]editSnap, none, did string) {
	n := len(*from)
	if n == 0 {
		m.refuse("%s", none)
		return
	}
	s := (*from)[n-1]
	*from = (*from)[:n-1]
	*to = append(*to, editSnap{m.tplPair.clone(), s.what})
	m.tplPair = s.pair
	m.refresh()
	m.say(did, s.what)
}

func (m *editModel) keyFilter(msg tea.KeyMsg) {
	switch msg.String() {
	case "enter", "down", "up":
		m.mode = ""
		return
	case "esc":
		m.mode, m.filter = "", ""
	default:
		in := newTextInput(m.filter)
		in.key(msg)
		m.filter = string(in.value)
	}
	m.cur = 0
	m.refresh()
}

func (m *editModel) keyShared(msg tea.KeyMsg) {
	switch msg.String() {
	case "esc":
		m.mode = ""
		m.say("cancelled, nothing changed")
	case "enter":
		dir := m.input.String()
		if dir == "" {
			return
		}
		if rest, ok := strings.CutPrefix(dir, "~/"); ok {
			dir = filepath.Join(m.home, rest)
		}
		if !filepath.IsAbs(dir) {
			m.refuse("give the whole path, starting with / or ~/")
			return
		}
		m.mode, m.msg, m.sharedDir, m.keepsShared = "", nil, filepath.Clean(dir), true
		m.act(opLink, m.askFrom)
	default:
		m.msg = nil
		m.input.key(msg)
	}
}

func (m *editModel) keyClash(k string) {
	c, rows := m.ask, m.targetRows()
	m.mode, m.ask = "", nil
	switch {
	case k == "a" && m.askOp == opCopy:
		m.actRows(m.askOp, m.askFrom, rows, true)
	case k == "r":
		m.actRows(m.askOp, m.askFrom, rows, false)
	case k == "esc" || k == "q":
		m.say("cancelled, nothing changed")
	default: // a stray key is not an answer
		m.mode, m.ask = "clash", c
	}
}

func (m *editModel) keyPreview(k string) {
	page := m.previewRows()
	switch k {
	case "esc", "q", "p":
		m.mode = ""
		return
	case "tab", "left", "right":
		m.ptab, m.pscroll = 1-m.ptab, 0
	case "up", "shift+up", "k":
		m.pscroll--
	case "down", "shift+down", "j":
		m.pscroll++
	case "pgup":
		m.pscroll -= page
	case "pgdown", " ":
		m.pscroll += page
	case "enter":
		if m.mode == "save" {
			m.mode = ""
			m.saveNow()
			return
		}
	}
	m.pscroll = max(0, min(m.pscroll, len(m.preview().Lines)-page))
}

func (m *editModel) saveNow() {
	var dirs []string
	for i := range m.side {
		if !m.side[i].builtin && sideDirty(m.side[i], m.orig.side[i]) {
			dirs = append(dirs, m.side[i].dir)
		}
	}
	if err := m.save(m.orig, m.home, m.tbl); err != nil {
		m.refuse("not saved: %v", err)
		return
	}
	for i := range m.side {
		m.side[i].isNew = false
	}
	m.shared = map[string]tplFile{}
	m.orig = m.tplPair.clone()
	// Undo still works, but what it goes back to is no longer "new".
	for _, st := range [][]editSnap{m.undo, m.redo} {
		for i := range st {
			for s := range st[i].pair.side {
				st[i].pair.side[s].isNew = false
			}
		}
	}
	for _, d := range dirs {
		if !slices.Contains(m.savedDirs, d) {
			m.savedDirs = append(m.savedDirs, d)
		}
	}
	m.pcache = [2]*Preview{}
	m.say("saved · q quits")
	if m.keepsShared {
		// Read again: only this one setting is ours to change.
		cfg, err := loadConfig()
		if err == nil {
			cfg.TemplateShared = m.sharedDir
			err = saveConfig(cfg)
		}
		if err != nil {
			m.msg = append(m.msg, "could not remember the shared folder: "+err.Error())
		}
		m.keepsShared = false
	}
}

// openEditor opens the file on the focused side in $VISUAL or $EDITOR.
func (m *editModel) openEditor() tea.Cmd {
	if len(m.rows) == 0 || m.rows[m.cur].kind != rowFile {
		m.refuse("only files open in your editor")
		return nil
	}
	side, rel := m.focus, m.rows[m.cur].key
	s := m.side[side]
	f, ok := s.files[rel]
	switch {
	case s.builtin:
		m.refuse("%s is built in, so it cannot be changed", s.name)
		return nil
	case !ok:
		m.refuse("%s does not have this file", s.name)
		return nil
	case f.link != "":
		m.refuse("that file is shared with other templates: press o to give this one its own copy, then change it")
		return nil
	case !f.isText():
		m.refuse("not a text file")
		return nil
	}
	dir, err := os.MkdirTemp("", "jat-template-edit-")
	if err != nil {
		m.refuse("%v", err)
		return nil
	}
	p := filepath.Join(dir, filepath.Base(rel)) // its own name, so the editor colours it
	if err := os.WriteFile(p, f.data, 0o600); err != nil {
		os.RemoveAll(dir)
		m.refuse("%v", err)
		return nil
	}
	return tea.ExecProcess(exec.Command("sh", "-c", editor()+` "$1"`, "sh", p), func(err error) tea.Msg {
		defer os.RemoveAll(dir)
		if err != nil {
			return editedMsg{err: err}
		}
		b, err := os.ReadFile(p)
		return editedMsg{side: side, rel: rel, data: b, err: err}
	})
}

func (m *editModel) edited(msg editedMsg) {
	if msg.err != nil {
		m.refuse("the editor did not finish, so nothing changed: %v", msg.err)
		return
	}
	f := m.side[msg.side].files[msg.rel]
	if string(f.data) == string(msg.data) {
		m.say("no changes in the editor")
		return
	}
	before := m.tplPair.clone()
	f.data = msg.data
	m.side[msg.side].files[msg.rel] = f
	m.commit(before, "edited "+msg.rel)
	m.say("edited %s in %s · u undoes it", msg.rel, m.side[msg.side].name)
}

// ---- previews --------------------------------------------------------------------

func (m *editModel) preview() Preview {
	if m.pcache[m.ptab] == nil {
		p := m.previewTemplates()
		if m.ptab == 1 {
			p = m.previewMachine()
		}
		m.pcache[m.ptab] = &p
	}
	return *m.pcache[m.ptab]
}

// specFacts is template.json as sentences. A JSON diff reads a moved comma
// as a step taken out and put back.
func specFacts(sp templateSpec) (out []string) {
	for _, a := range sp.Actions {
		s := "step      " + a.id()
		if a.Do == "mac-default" {
			s += " = " + a.Value
		}
		if a.When != nil {
			s += " (" + strings.TrimPrefix(whenText("", *a.When), " ") + ")"
		}
		out = append(out, s)
	}
	for _, k := range slices.Sorted(maps(sp.When)) {
		out = append(out, "condition "+whenText(k, sp.When[k]))
	}
	for _, e := range sp.Extends {
		out = append(out, "built on  "+e)
	}
	return
}

// previewTemplates is what saving would do to the two templates.
func (m *editModel) previewTemplates() Preview {
	var p Preview
	add := func(l ...PreviewLine) { p.Lines = append(p.Lines, l...) }
	for i, s := range m.side {
		o := m.orig.side[i]
		add(head("■ " + s.name))
		if !sideDirty(s, o) {
			add(dim("  no changes"), dim(""))
			continue
		}
		if s.isNew {
			add(pl('+', "+ new template in "+tildePath(s.dir, m.home)))
		}
		was, now := specFacts(o.spec), specFacts(s.spec)
		n := len(p.Lines)
		for _, x := range was {
			if !slices.Contains(now, x) {
				add(pl('-', "- "+x))
			}
		}
		for _, x := range now {
			if slices.Contains(was, x) {
				continue
			}
			add(pl('+', "+ "+x))
			if name, ok := strings.CutPrefix(x, "built on  "); ok {
				for _, b := range m.bringsShort(name) {
					add(dim("    brings  " + b))
				}
			}
		}
		if len(p.Lines) > n {
			add(dim(""))
		}
		rels := slices.Sorted(maps(s.files))
		for k := range o.files {
			if !slices.Contains(rels, k) {
				rels = append(rels, k)
			}
		}
		slices.Sort(rels)
		for _, rel := range rels {
			nf, is := s.files[rel]
			of, had := o.files[rel]
			if is && had && sameFile(nf, of) {
				continue
			}
			switch {
			case !is:
				add(head(rel + "  taken out of this template"))
				if of.link != "" {
					add(dim("the shared file stays: " + tildePath(of.link, m.home)))
				}
			case nf.link != "" && nf.link != of.link:
				word := "links to the shared"
				if _, creates := m.shared[nf.link]; creates {
					word = "moves to a new shared file, linked from here:"
				}
				add(head(rel), dim(word+" "+tildePath(nf.link, m.home)))
			case !had:
				add(head(rel + "  new here"))
			case of.link != "":
				add(head(rel), dim("becomes this template's own copy; the shared file stays"))
			default:
				add(head(rel))
			}
			if string(nf.data) != string(of.data) {
				add(previewDiff(of.data, nf.data)...)
			}
			add(dim(""))
		}
	}
	return p
}

// previewMachine is what applying each template would then do here. The
// unsaved state goes through the real loader and the real comparison.
func (m *editModel) previewMachine() Preview {
	var p Preview
	add := func(l ...PreviewLine) { p.Lines = append(p.Lines, l...) }
	for _, s := range m.side {
		add(head("■ " + s.name))
		if err := m.machineSide(s, add); err != nil {
			add(pl('!', "  "+err.Error()))
		}
		add(dim(""))
	}
	return p
}

func (m *editModel) machineSide(s tplSide, add func(...PreviewLine)) error {
	tmp, err := os.MkdirTemp("", "jat-template-preview-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir, err := s.materialise(tmp)
	if err != nil {
		return err
	}
	lt, err := loadTemplate(dir, m.home, m.profile, m.tbl)
	if err != nil {
		return err
	}
	bundle := filepath.Join(tmp, "bundle.tar.gz")
	if _, err := writeTemplateBundle(lt, bundle, m.profile, "0000"); err != nil {
		return err
	}
	_, items, err := readBundle(bundle, m.home)
	if err != nil {
		return err
	}
	from := func(names ...string) string {
		var o []string
		for _, n := range names {
			if n != "" && n != s.name && !slices.Contains(o, n) {
				o = append(o, n)
			}
		}
		if len(o) == 0 {
			return ""
		}
		return "   ← from " + strings.Join(o, ", ")
	}
	for _, a := range lt.Actions {
		done, cerr := a.done(m.tbl, m.profile)
		word, kind := "to do", byte(' ')
		switch {
		case cerr != nil:
			word, kind = "cannot run", '!'
		case done:
			word, kind = "done", '.'
		}
		src := a.from
		if findStep(s, a.id()) >= 0 {
			src = s.name // stated here too, so it does not come from the base alone
		}
		line := fmt.Sprintf("  %-10s %s", word, a.id())
		if cerr != nil {
			line += ": " + cerr.Error()
		}
		add(pl(kind, line+from(src)))
	}
	for _, sk := range lt.Skipped {
		add(dim("  skipped    " + sk))
	}
	origin := map[string]string{}
	for _, f := range lt.Files {
		origin[f.Rel] = f.From
	}
	for _, it := range items {
		var srcs []string
		for _, f := range it.Files {
			srcs = append(srcs, origin[f.Rel])
		}
		kind := byte(' ')
		if it.State() == stateIdentical {
			kind = '.'
		}
		add(pl(kind, fmt.Sprintf("  %-10s %s  %s", it.State(), it.Name, describeCounts(it))+from(srcs...)))
	}
	if _, has := origin[".config/ghostty/config"]; has {
		if _, err := os.Stat(filepath.Join(m.home, ".config/ghostty/config.ghostty")); err == nil {
			add(pl('!', "  Ghostty also reads the config.ghostty already here, and its settings win over this one's"))
		}
	}
	for _, it := range items {
		if it.State() != stateIdentical {
			add(dim(""))
			add(receivePreview(bundle, m.home, it, m.cfg.Preview.HideSecretNames).Lines...)
		}
	}
	return nil
}

// bringsLines is everything an `extends` row pulls in: its steps, its files
// and what they say. Without it, one row hides a whole template.
func (m *editModel) bringsLines(name string) []PreviewLine {
	if l, ok := m.brings[name]; ok {
		return l
	}
	s, err := loadSide(name, m.home)
	var out []PreviewLine
	if err != nil {
		out = []PreviewLine{pl('!', err.Error())}
	} else {
		who := "any system"
		if len(s.spec.Profiles) > 0 {
			who = strings.Join(s.spec.Profiles, ", ")
		}
		out = append(out, head(name+" brings all of this with it"), dim("for "+who))
		for _, f := range specFacts(s.spec) {
			out = append(out, pl(' ', f))
		}
		for _, rel := range slices.Sorted(maps(s.files)) {
			f := s.files[rel]
			out = append(out, pl(' ', "file      "+rel))
			for _, l := range previewFile(rel, f.data, int64(len(f.data)), false) {
				l.Text = "  " + l.Text
				if len(l.Spans) > 0 {
					l.Spans = append([]span{{text: "  "}}, l.Spans...)
				}
				out = append(out, l)
			}
		}
	}
	m.brings[name] = out
	return out
}

func (m *editModel) bringsShort(name string) []string {
	s, err := loadSide(name, m.home)
	if err != nil {
		return []string{err.Error()}
	}
	out := specFacts(s.spec)
	for _, rel := range slices.Sorted(maps(s.files)) {
		out = append(out, "file      "+rel)
	}
	return out
}

// ---- drawing -----------------------------------------------------------------------

var (
	editFocus = pickStyle.NewStyle().Foreground(lipgloss.Color("212")).Bold(true)
	editDiff  = pickStyle.NewStyle().Foreground(lipgloss.Color("11"))
)

func tildePath(p, home string) string {
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return p
}

// showText makes a line safe to draw: tabs widened, other control characters
// (a stray \r, an escape sequence in somebody's template) shown as a dot.
func showText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return '·'
		}
		return r
	}, strings.ReplaceAll(s, "\t", "    "))
}

func (m *editModel) View() string {
	if m.w == 0 {
		return ""
	}
	switch m.mode {
	case "help":
		return m.viewHelp()
	case "preview", "save":
		return m.viewPreview()
	}
	// Three columns before the text (cursor, tick, space), a gutter of three
	// between the sides, two spare on the right.
	col := (m.w - 8) / 2
	out := []string{
		"",
		"  " + pickTitle.Render("Templates, side by side"),
		"",
		"   " + padTo(m.sideHead(0, col), col) + "   " + m.sideHead(1, col),
		"   " + m.rule(0, col) + "   " + m.rule(1, col),
	}
	foot := m.footer()

	// The list takes what the open file does not need, never less than half,
	// and gives most of it back while working inside the file.
	avail := max(8, m.h-len(out)-len(foot))
	listH := len(m.rows)
	for i, r := range m.rows {
		if r.header != "" {
			listH++
			if i > 0 {
				listH++
			}
		}
	}
	need := len(m.lines)
	if len(m.rows) > 0 && m.rows[m.cur].kind == rowExtends {
		need = len(m.bringsLines(m.rows[m.cur].key))
	}
	listH = min(max(3, listH), max(avail/2, avail-1-max(3, need)))
	if m.inLines {
		listH = min(listH, max(3, avail/4))
	}
	out = append(out, m.drawList(col, listH)...)
	out = append(out, "  "+pickDim.Render(strings.Repeat("─", max(0, m.w-4))))
	out = append(out, m.drawLines(col, avail-listH-1)...)
	return strings.Join(append(out, foot...), "\n")
}

func (m *editModel) footer() []string {
	fit := func(st lipgloss.Style, s string) string { return "  " + st.Render(truncate(s, m.w-4)) }
	f := m.side[m.focus].name
	switch m.mode {
	case "clash":
		c, to := m.ask, m.side[1-m.askFrom]
		name := c.files[0]
		if len(c.files) > 1 {
			name = plural(len(c.files), "file")
		}
		out := []string{fit(editDiff, fmt.Sprintf("%s already has a different %s. (esc cancels)", to.name, name))}
		if m.askOp == opCopy {
			add := fmt.Sprintf("a  add the %s it lacks, keep everything it has", plural(c.missing, "line"))
			if c.targetLinked {
				add += "; it gets its own copy, the shared file stays"
			}
			out = append(out, fit(editDiff, add))
		}
		loses := "nothing of its own is lost"
		if len(c.lost) > 0 {
			loses = fmt.Sprintf("%s loses %d: %s", to.name, len(c.lost), showText(strings.Join(c.lost, "  |  ")))
		}
		return append(out, fit(editDiff, "r  replace it · "+loses))
	case "shared":
		out := []string{
			fit(editDiff, "Where should files that templates share live? jat remembers the answer. (enter accepts, esc cancels)"),
			"  " + m.input.view(m.w-6),
		}
		if len(m.msg) > 0 {
			return append(out, fit(pickWarn, m.msg[0]))
		}
		return append(out, fit(pickDim, "best inside the same git repo as the templates, so the links work everywhere"))
	case "quit":
		return []string{fit(pickWarn, "Unsaved changes. s save · y quit without saving · any other key stays"), "", ""}
	case "filter":
		return []string{"  " + editDiff.Render("filter: ") + newTextInput(m.filter).view(m.w-14), fit(pickDim, "type to narrow the list · enter keep it · esc clear it"), ""}
	}

	var out []string
	st := pickAdd
	if m.warn {
		st = editDiff
	}
	for i, l := range m.msg {
		if i > 0 {
			st = editDiff
		}
		out = append(out, fit(st, l))
	}
	if len(out) == 0 {
		switch {
		case len(m.marks) > 0:
			out = append(out, fit(pickMark, fmt.Sprintf("%d ticked, nothing changed yet · shift+→ copies to %s · esc unticks", len(m.marks), m.side[1].name)))
		case m.filter != "":
			out = append(out, fit(pickDim, "showing only: "+m.filter+" · esc clears it"))
		default:
			out = append(out, "")
		}
	}
	h1 := "shift+←/→ copy across · m move · x remove (" + f + ") · l share one file · space tick several · a tick all"
	h2 := "↑/↓ item · ←/→ side · enter open lines · e edit · u undo · p preview · s save · ? all keys · q quit"
	if m.inLines {
		h1 = "shift+←/→ copy line across · m move · x remove (" + f + ") · space tick several · a tick all missing"
		h2 = "↑/↓ line · ←/→ side · e edit · u undo · p preview · s save · ? all keys · esc back to the list"
	}
	if m.w < 110 {
		h1 = "shift+←/→ copy · m move · x remove · l share · space tick · a all"
		h2 = "enter lines · u undo · p preview · s save · ? all keys · q quit"
		if m.inLines {
			h1 = "shift+←/→ copy · m move · x remove · space tick · a all missing"
			h2 = "e edit · u undo · p preview · s save · ? all keys · esc back"
		}
	}
	return append(out, fit(pickDim, h1), fit(pickDim, h2))
}

func (m *editModel) sideHead(i, col int) string {
	s := m.side[i]
	tail := ""
	if len(s.spec.Profiles) > 0 {
		tail = "  for " + strings.Join(s.spec.Profiles, ", ")
	}
	switch {
	case s.builtin:
		tail += "  built in, read only"
	case s.isNew:
		tail += "  ● new"
	case sideDirty(s, m.orig.side[i]):
		tail += "  ● changed"
	}
	st := pickOff
	if m.focus == i {
		st = editFocus
	}
	tail = truncate(tail, max(1, col-8))
	return st.Render(truncate(s.name, max(1, col-len([]rune(tail))))) + editDiff.Render(tail)
}

func (m *editModel) rule(i, col int) string {
	if m.focus == i {
		return editFocus.Render(strings.Repeat("━", max(0, col)))
	}
	return pickDim.Render(strings.Repeat("─", max(0, col)))
}

// rowMark gives cursor and tick a column each, so one never hides the other.
func rowMark(cursor, tick bool) string {
	c, t := " ", " "
	if cursor {
		c = pickMark.Render("❯")
	}
	if tick {
		t = pickAdd.Render("✓")
	}
	return c + t + " "
}

func gutter(state string) string {
	switch state {
	case sideSame:
		return pickDim.Render("=")
	case sideDiffers:
		return editDiff.Render("≠")
	case sideLeft:
		return pickAdd.Render("→")
	case sideRight:
		return pickAdd.Render("←")
	case sideLinked:
		return pickHunk.Render("⇄")
	}
	return " "
}

func (m *editModel) drawList(col, h int) []string {
	if len(m.rows) == 0 {
		say := "both templates are empty"
		if m.filter != "" {
			say = "nothing matches"
		}
		return scrollWindow([]string{"   " + pickDim.Render(say)}, 0, h)
	}
	var all []string
	at := 0
	for i, r := range m.rows {
		if r.header != "" {
			if len(all) > 0 {
				all = append(all, "")
			}
			all = append(all, "   "+pickDim.Render(r.header))
		}
		if i == m.cur {
			at = len(all)
		}
		var cells [2]string
		for s := range cells {
			if !r.has[s] {
				cells[s] = pickDim.Render("·")
				continue
			}
			st := pickOff
			switch {
			case i == m.cur && s == m.focus && !m.inLines:
				st = pickOn
			case r.state == sideSame:
				st = pickDim
			}
			label := truncate(showText(r.label[s]), col)
			cells[s] = st.Render(label)
			if l := m.side[s].files[r.key].link; r.kind == rowFile && l != "" {
				if room := col - len([]rune(label)) - 4; room > 3 {
					cells[s] += pickHunk.Render("  ↗ " + tail(tildePath(l, m.home), room))
				}
			}
		}
		all = append(all, rowMark(i == m.cur, !m.inLines && m.marks[i])+padTo(cells[0], col)+" "+gutter(r.state)+" "+cells[1])
	}
	return scrollWindow(all, at, h)
}

// tail keeps the end of a path, which is the part that tells files apart.
func tail(s string, cols int) string {
	r := []rune(s)
	if len(r) <= cols {
		return s
	}
	return "…" + string(r[len(r)-cols+1:])
}

func (m *editModel) drawLines(col, h int) []string {
	if len(m.rows) == 0 {
		return scrollWindow(nil, 0, h)
	}
	r := m.rows[m.cur]
	one := func(s string) []string {
		return scrollWindow([]string{"   " + pickDim.Render(truncate(s, m.w-5))}, 0, h)
	}
	switch {
	case r.kind == rowExtends:
		var all []string
		for _, l := range m.bringsLines(r.key) {
			all = append(all, "   "+renderPreviewLine(l, m.w-5))
		}
		return scrollWindow(all, 0, h)
	case r.kind == rowStep:
		a := templateAction{}
		for _, s := range m.side {
			if i := findStep(s, r.key); i >= 0 {
				a = s.spec.Actions[i]
			}
		}
		out := []string{"   " + pickDim.Render(truncate("runs  "+a.command(), m.w-5))}
		if a.Note != "" {
			out = append(out, "   "+pickDim.Render(truncate("note  "+showText(a.Note), m.w-5)))
		}
		return scrollWindow(out, 0, h)
	case r.kind == rowWhen:
		return one("the " + r.key + " files are left out where this does not hold")
	case len(m.lines) == 0:
		return one("empty, or not a text file: copy, move or share it whole")
	}
	lang := langFor(r.key)
	var all []string
	for i, l := range m.lines {
		state := sideSame
		switch {
		case l.same:
			state = ""
		case l.has[0] && l.has[1]:
			state = sideDiffers
		case l.has[0]:
			state = sideLeft
		default:
			state = sideRight
		}
		var cells [2]string
		for s := range cells {
			text := showText(l.text[s])
			switch {
			case !l.has[s]:
				cells[s] = pickDim.Render(strings.Repeat("╌", max(0, min(col, 6))))
			case l.same:
				cells[s] = pickDim.Render(truncate(text, col))
			case m.inLines && i == m.lcur && s == m.focus:
				cells[s] = pickOn.Render(truncate(text, col))
			default:
				cells[s] = renderPreviewLine(PreviewLine{Kind: ' ', Text: text, Spans: highlightLine(lang, text)}, col)
			}
		}
		all = append(all, rowMark(m.inLines && i == m.lcur, m.inLines && m.marks[i])+padTo(cells[0], col)+" "+gutter(state)+" "+cells[1])
	}
	return scrollWindow(all, m.lcur, h)
}

// scrollWindow cuts lines to exactly h, keeping line `at` in view and saying
// how many are out of it.
func scrollWindow(all []string, at, h int) []string {
	h = max(1, h)
	start := 0
	if len(all) > h {
		start = max(0, min(at-h/2, len(all)-h))
	}
	end := min(len(all), start+h)
	out := slices.Clone(all[start:end])
	if start > 0 && at > start {
		out[0] = pickDim.Render(fmt.Sprintf("    ↑ %d more", start+1))
	}
	if rest := len(all) - end; rest > 0 && at < end-1 {
		out[len(out)-1] = pickDim.Render(fmt.Sprintf("    ↓ %d more", rest+1))
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out
}

func (m *editModel) previewRows() int { return max(1, m.h-8) }

func (m *editModel) viewPreview() string {
	p := m.preview()
	title, keys := "Preview", "tab switch · ↑/↓ or pgup/pgdn scroll · esc back"
	if m.mode == "save" {
		title, keys = "Save these changes?", "enter save · "+keys
	}
	tabs := "  "
	for i, t := range []string{"In the templates", "On this machine, if applied"} {
		if i == m.ptab {
			tabs += editFocus.Render("[ "+t+" ]") + "   "
		} else {
			tabs += pickDim.Render(t) + "   "
		}
	}
	out := []string{"", "  " + pickTitle.Render(title), "", tabs, ""}
	page := m.previewRows()
	end := min(len(p.Lines), m.pscroll+page)
	for _, l := range p.Lines[min(m.pscroll, end):end] {
		if len(l.Spans) == 0 {
			l.Text = showText(l.Text)
		}
		out = append(out, "  "+renderPreviewLine(l, m.w-4))
	}
	for len(out) < 5+page {
		out = append(out, "")
	}
	more := ""
	if n := len(p.Lines) - end; n > 0 {
		more = "↓ " + plural(n, "more line")
	}
	return strings.Join(append(out, "  "+pickDim.Render(more), pickDim.Render("  "+truncate(keys, m.w-4))), "\n")
}

func (m *editModel) viewHelp() string {
	lines := []string{
		"", "  " + pickTitle.Render("Keys"), "",
		"  ↑ ↓          items, or lines in an open file",
		"  ← → tab      which side m, x, l, o and e act on",
		"  enter esc    open a file into lines, back out",
		"  /            filter the list", "",
		"  shift+→ >    copy to the right (shift+← or < to the left)",
		"  c m x        copy across, move across, remove",
		"  l            share: both templates use one file",
		"  o            own copy: stop sharing it here",
		"  e            open the file in your editor",
		"  space a      tick one, tick all; ticking changes",
		"               nothing, the next key acts on them all",
		"  u U          undo, redo",
		"  p s          preview, save (previews first)", "",
		"  = same  ≠ differs  → only left  ← only right",
		"  ⇄ shared by both  ↗ a link to a shared file", "",
		pickDim.Render("  any key goes back"),
	}
	return strings.Join(lines[:min(len(lines), max(1, m.h))], "\n")
}

// ---- the command ---------------------------------------------------------------------

func cmdTemplateEdit(args []string) error {
	if len(args) > 2 || slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-") }) {
		return errors.New("usage: jat template edit [<left>] [<right>]   (names from jat template list, or folders)")
	}
	if !stdinIsTerminal() {
		return errors.New("jat template edit needs a terminal; nothing was changed")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	var sides [2]tplSide
	for i, title := range []string{"Which template on the left?", "And which on the right?"} {
		var ok bool
		if i < len(args) {
			sides[i], err = loadSide(args[i], home)
			ok = true
		} else {
			sides[i], ok, err = chooseSide(title, home, sides[0].name)
		}
		if err != nil {
			return err
		}
		if !ok {
			releasePickerScreen()
			fmt.Fprintln(os.Stderr, "Cancelled — nothing changed.")
			return nil
		}
	}
	if sides[0].name == sides[1].name || (sides[0].dir != "" && sides[0].dir == sides[1].dir) {
		return errors.New("pick two different templates")
	}

	m := newEditModel(sides[0], sides[1], home, cfg)
	holdPickerScreen()
	if _, err := tea.NewProgram(m, tea.WithOutput(os.Stderr)).Run(); err != nil {
		return err
	}
	releasePickerScreen()
	if len(m.savedDirs) == 0 {
		fmt.Println("Nothing saved, nothing changed.")
		return nil
	}
	var repos []string
	for _, d := range m.savedDirs {
		fmt.Printf("saved %s\n", tildePath(d, home))
		if r := repoRoot(d); r != "" && !slices.Contains(repos, r) {
			repos = append(repos, r)
		}
	}
	for _, r := range repos {
		fmt.Printf("  not committed yet: %s is a git repo\n", tildePath(r, home))
	}
	fmt.Println("apply one with: jat migrate receive --template <name>")
	return nil
}

const newTemplateID = "\x00new"

// chooseSide picks a template, or names a new one. not is already taken by
// the other side.
func chooseSide(title, home, not string) (tplSide, bool, error) {
	ts := listTemplates(home)
	shadowed := map[string]bool{}
	for _, t := range ts {
		shadowed[t.Name] = shadowed[t.Name] || t.Shadows
	}
	var mine, builtin []PickRow
	for _, t := range ts {
		switch {
		case t.Name == not || (t.Origin == "built-in" && shadowed[t.Name]):
		case t.Origin == "built-in":
			builtin = append(builtin, PickRow{ID: t.Name, Label: t.Name, Note: "built in, read only · " + t.Description})
		default:
			mine = append(mine, PickRow{ID: t.Name, Label: t.Name, Note: t.Description})
		}
	}
	rows := append(append(mine, PickRow{ID: newTemplateID, Label: "New template…", Note: "starts empty; copy into it"}), builtin...)
	id, ok, err := runPickerOne(title, "nothing is written until you save", rows)
	if err != nil || !ok {
		return tplSide{}, ok, err
	}
	if id != newTemplateID {
		s, err := loadSide(id, home)
		return s, true, err
	}
	name, ok, err := runPrompt("What should it be called?", "letters, digits, dots, dashes; saved in "+tildePath(userTemplateDir(home), home), "", func(s string) error {
		if !templateNameRe.MatchString(s) {
			return errors.New("use letters, digits, . _ - and start with a letter or digit")
		}
		if slices.ContainsFunc(ts, func(t templateInfo) bool { return t.Name == s }) || s == not {
			return fmt.Errorf("there is already a template called %s", s)
		}
		if _, err := os.Lstat(filepath.Join(userTemplateDir(home), s)); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s already exists in that folder", s)
		}
		return nil
	})
	if err != nil || !ok {
		return tplSide{}, ok, err
	}
	sys := []PickRow{{ID: "any", Label: "Any system"}}
	for _, pr := range knownProfiles() {
		sys = append(sys, PickRow{ID: pr, Label: pr})
	}
	which, ok, err := runPickerOne("Which system is "+name+" for?", "a template for one system refuses to load on another", sys)
	if err != nil || !ok {
		return tplSide{}, ok, err
	}
	s := tplSide{name: name, isNew: true, dir: filepath.Join(userTemplateDir(home), name), files: map[string]tplFile{}, spec: templateSpec{Description: name}}
	if which != "any" {
		s.spec.Profiles = []string{which}
	}
	return s, true, nil
}
