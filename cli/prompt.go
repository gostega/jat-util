package cli

import (
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// textInput is one editable line: type, backspace, ctrl+u to clear. Enough
// for a name or a folder, and small enough not to need a library.
type textInput struct{ value []rune }

func newTextInput(s string) textInput { return textInput{[]rune(s)} }

func (t textInput) String() string { return strings.TrimSpace(string(t.value)) }

func (t *textInput) key(msg tea.KeyMsg) {
	switch msg.Type {
	case tea.KeyBackspace:
		if n := len(t.value); n > 0 {
			t.value = t.value[:n-1]
		}
	case tea.KeyCtrlU:
		t.value = nil
	case tea.KeySpace:
		t.value = append(t.value, ' ')
	case tea.KeyRunes:
		for _, r := range msg.Runes { // a paste arrives as many runes at once
			if r >= ' ' && r != 0x7f {
				t.value = append(t.value, r)
			}
		}
	}
}

// view shows the end of the line when it does not fit: that is where typing is.
func (t textInput) view(cols int) string {
	r := t.value
	if cols > 2 && len(r) > cols-1 {
		r = append([]rune("…"), r[len(r)-cols+2:]...)
	}
	return pickOn.Render(string(r)) + pickMark.Render("▏")
}

type promptModel struct {
	title, subtitle string
	in              textInput
	check           func(string) error
	err             error
	ok              bool
	width           int
}

// runPrompt asks for one line of text, full screen like the pickers. check
// says what is wrong with an answer; nil accepts it.
func runPrompt(title, subtitle, initial string, check func(string) error) (string, bool, error) {
	holdPickerScreen()
	out, err := tea.NewProgram(&promptModel{title: title, subtitle: subtitle, in: newTextInput(initial), check: check},
		tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return "", false, err
	}
	m := out.(*promptModel)
	return m.in.String(), m.ok, nil
}

func (m *promptModel) Init() tea.Cmd { return nil }

func (m *promptModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyMsg:
		m.err = nil
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		case "enter":
			if m.err = m.check(m.in.String()); m.err == nil {
				m.ok = true
				return m, tea.Quit
			}
		default:
			m.in.key(msg)
		}
	}
	return m, nil
}

func (m *promptModel) View() string {
	msg := ""
	if m.err != nil {
		msg = pickWarn.Render(truncate(m.err.Error(), m.width-4))
	}
	return "\n  " + pickTitle.Render(m.title) + "\n  " + pickDim.Render(truncate(m.subtitle, m.width-4)) +
		"\n\n  " + m.in.view(m.width-6) + "\n\n  " + msg + "\n" + pickDim.Render("  enter accept · ctrl+u clear · esc cancel") + "\n"
}
