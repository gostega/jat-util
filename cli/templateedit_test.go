package cli

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func editFixture(t *testing.T, w, h int) *editModel {
	home, p, _ := twoGhostty(t)
	m := newEditModel(p.side[0], p.side[1], home, Config{Profile: "debian"})
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

var editKeys = map[string]tea.KeyMsg{
	"shift+right": {Type: tea.KeyShiftRight}, "down": {Type: tea.KeyDown}, "enter": {Type: tea.KeyEnter},
	"esc": {Type: tea.KeyEsc}, "space": {Type: tea.KeySpace, Runes: []rune(" ")}, "tab": {Type: tea.KeyTab}, "right": {Type: tea.KeyRight},
}

func press(m *editModel, keys ...string) {
	for _, k := range keys {
		msg, ok := editKeys[k]
		if !ok {
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m.Update(msg)
	}
}

func onRow(t *testing.T, m *editModel, key string) {
	t.Helper()
	for i, r := range m.rows {
		if r.key == key {
			m.cur = i
			m.realign()
			return
		}
	}
	t.Fatalf("no row %s", key)
}

// The cursor stays visible on a ticked row: the first thing noticed in the spike.
func TestEditCursorShowsOnATickedRow(t *testing.T) {
	m := editFixture(t, 120, 36)
	press(m, "space")
	m.cur = 0
	if !strings.Contains(m.View(), "❯") || !strings.Contains(m.View(), "✓") {
		t.Error("cursor and tick should both show")
	}
	if m.dirty() {
		t.Error("ticking changed something")
	}
}

func TestEditAsksBeforeReplacing(t *testing.T) {
	m := editFixture(t, 120, 36)
	onRow(t, m, ghosttyRel)
	press(m, "shift+right")
	if m.mode != "clash" || m.dirty() {
		t.Fatalf("mode %q, dirty %v", m.mode, m.dirty())
	}
	if v := m.View(); !strings.Contains(v, "gtk-titlebar = false") {
		t.Error("the question should name what is lost")
	}
	press(m, "z", "esc")
	if m.dirty() || m.mode != "" {
		t.Error("esc should change nothing")
	}
	press(m, "shift+right", "a")
	if !strings.Contains(string(m.side[1].files[ghosttyRel].data), "gtk-titlebar") {
		t.Error("add missing lines lost one")
	}
	if m.offer == nil {
		t.Error("should offer install ghostty")
	}
	press(m, "i")
	if findStep(m.side[1], "install ghostty") < 0 {
		t.Error("i did not bring the step")
	}
	press(m, "u", "u")
	if m.dirty() {
		t.Error("two undos should be back at the start")
	}
	press(m, "U", "U")
	if findStep(m.side[1], "install ghostty") < 0 {
		t.Error("redo did not put it back")
	}
}

func TestEditTickAllLinesSkipsDifferentValues(t *testing.T) {
	m := editFixture(t, 120, 36)
	onRow(t, m, ghosttyRel)
	press(m, "enter", "a", "shift+right")
	if got := string(m.side[1].files[ghosttyRel].data); !strings.Contains(got, "font-size = 11") || !strings.Contains(got, "copy-on-select") {
		t.Errorf("got %q", got)
	}
}

func TestEditPreviewsUnsavedStateAndWarnsAboutMacSteps(t *testing.T) {
	m := editFixture(t, 120, 36)
	onRow(t, m, "dock-clean")
	press(m, "shift+right")
	if !strings.Contains(strings.Join(m.msg, " "), "only works on macOS") {
		t.Errorf("msg %q", m.msg)
	}
	press(m, "p")
	if !strings.Contains(m.View(), "+ step      dock-clean") {
		t.Errorf("preview:\n%s", m.View())
	}
}

func TestEditQuitAsksOnlyWithChanges(t *testing.T) {
	m := editFixture(t, 120, 36)
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd == nil {
		t.Error("nothing changed: q should quit")
	}
	onRow(t, m, ".gitconfig")
	press(m, "shift+right", "q")
	if m.mode != "quit" {
		t.Error("q with changes should ask")
	}
}

// Every screen fits every size, down to 80x24, in every mode.
func TestEditViewFits(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {200, 60}} {
		m := editFixture(t, size[0], size[1])
		check := func(what string) {
			t.Helper()
			lines := strings.Split(m.View(), "\n")
			if len(lines) > size[1] {
				t.Errorf("%v %s: %d rows", size, what, len(lines))
			}
			for _, l := range lines {
				if w := lipgloss.Width(l); w > size[0] {
					t.Errorf("%v %s: %d columns: %q", size, what, w, l)
				}
			}
		}
		check("list")
		onRow(t, m, ghosttyRel)
		press(m, "shift+right")
		check("clash")
		press(m, "a")
		check("two messages")
		press(m, "enter")
		check("lines")
		press(m, "esc", "p")
		check("preview")
		press(m, "tab")
		check("machine preview")
		press(m, "esc", "?")
		check("help")
		press(m, "x", "/", "g", "i")
		check("filter")
		press(m, "enter")
		onRow(t, m, ".gitconfig")
		press(m, "l")
		if m.mode != "shared" {
			t.Fatalf("mode %q", m.mode)
		}
		check("shared folder")
	}
}

// ohmybash's .bash_profile is for Homebrew on a Mac. Copied on its own it
// loses the condition that says so.
func TestEditSaysWhenAConditionStaysBehind(t *testing.T) {
	home := t.TempDir()
	writeTpl(t, home, "deb", `{"description":"d","profiles":["debian"]}`, nil)
	p, _ := loadPair(t, home, "ohmybash", "deb")
	m := newEditModel(p.side[0], p.side[1], home, Config{Profile: "debian"})
	onRow(t, m, ".bash_profile")
	press(m, "shift+right")
	if got := strings.Join(m.msg, "\n"); !strings.Contains(got, "bash only on macos") {
		t.Errorf("msg %q", got)
	}
}
