package cli

import (
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-isatty"
	"github.com/muesli/termenv"
)

// Colour for what `jat changelog` and `jat release` print. It is only ever
// added on the way to a terminal: the section that is edited, committed and
// tagged is never painted, and piped output has the same bytes as before.
// Yellow is kept for warnings, so that it means something.

// painter colours text for one stream. stdout and stderr have one each,
// because either can be a pipe while the other is a terminal.
type painter struct{ r *lipgloss.Renderer }

func newPainter(w io.Writer) painter {
	r := lipgloss.NewRenderer(w)
	r.SetHasDarkBackground(true) // never ask the terminal; see pickStyle
	// Settled here, because CLICOLOR_FORCE makes lipgloss colour a pipe too,
	// and these notes get piped into files.
	if f, ok := w.(*os.File); !ok || !isatty.IsTerminal(f.Fd()) && !isatty.IsCygwinTerminal(f.Fd()) {
		r.SetColorProfile(termenv.Ascii)
	}
	return painter{r}
}

var (
	paintOut = newPainter(os.Stdout)
	paintErr = newPainter(os.Stderr)
)

// plain is a stream that gets no colour: a pipe, a file, or NO_COLOR.
func (p painter) plain() bool { return p.r.ColorProfile() == termenv.Ascii }

// paint styles each line by itself. lipgloss pads the lines of a block to one
// width and turns tabs into spaces, which would change the text.
func (p painter) paint(s string, style func(lipgloss.Style) lipgloss.Style) string {
	if p.plain() {
		return s
	}
	st := style(p.r.NewStyle()).TabWidth(lipgloss.NoTabConversion)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = st.Render(l)
		}
	}
	return strings.Join(lines, "\n")
}

func (p painter) bold(s string) string {
	return p.paint(s, func(st lipgloss.Style) lipgloss.Style { return st.Bold(true) })
}

// onLight are the darker versions of the palette, for a light background,
// where bright yellow and cyan text can hardly be read.
var onLight = map[string]string{"9": "1", "10": "2", "11": "130", "12": "4", "13": "5", "14": "6"}

// lightBackground is what the terminal said at startup. Bubble Tea's package
// init asks, before main runs, whatever the command; lipgloss keeps the answer
// and never asks twice, so nothing is read from the terminal here. No answer
// counts as dark. (Bubble Tea v2 stops asking: find another way then.)
var lightBackground = func() bool { return !lipgloss.HasDarkBackground() }

func textColour(c string) lipgloss.Color {
	if d, ok := onLight[c]; ok && lightBackground() {
		c = d
	}
	return lipgloss.Color(c)
}

func (p painter) colour(s, c string) string {
	return p.paint(s, func(st lipgloss.Style) lipgloss.Style { return st.Foreground(textColour(c)) })
}

func (p painter) boldColour(s, c string) string {
	return p.paint(s, func(st lipgloss.Style) lipgloss.Style { return st.Bold(true).Foreground(textColour(c)) })
}

func (p painter) dim(s string) string     { return p.colour(s, "246") }
func (p painter) version(s string) string { return p.boldColour(s, "14") }
func (p painter) command(s string) string { return p.colour(s, "14") }
func (p painter) good(s string) string    { return p.boldColour(s, "10") }
func (p painter) caution(s string) string { return p.boldColour(s, "11") }

// block is black on yellow: for the one thing that must not be missed.
func (p painter) block(s string) string {
	if p.plain() {
		return s
	}
	return p.paint(" "+s+" ", func(st lipgloss.Style) lipgloss.Style {
		return st.Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("11"))
	})
}

// warning is msg with a label in front that shows with or without colour.
func (p painter) warning(msg string) string {
	if p.plain() {
		return "warning: " + msg
	}
	return p.block("WARNING") + " " + p.caution(msg)
}

// sectionColours tell a release's headings apart. Any other heading is bold.
var sectionColours = map[string]string{"Added": "10", "Changed": "14", "Fixed": "12", "Removed": "9", "Security": "13"}

var codeSpanRe = regexp.MustCompile("`[^`]+`")

func (p painter) code(s string) string {
	return codeSpanRe.ReplaceAllStringFunc(s, p.command)
}

// notes is a CHANGELOG section, coloured. Its Markdown stays, so what is
// copied off the screen is what the file has.
func (p painter) notes(section string) string {
	if p.plain() {
		return section
	}
	lines := strings.Split(section, "\n")
	inGap := false // a gap can run over several lines, up to a blank one
	for i, l := range lines {
		text := strings.TrimLeft(l, " ")
		indent := l[:len(l)-len(text)]
		inGap = text != "" && (inGap || strings.HasPrefix(text, gapMarker))
		switch {
		case text == "":
		case inGap:
			text = p.caution(text)
		case strings.HasPrefix(text, "## "):
			text = p.version(text)
		case strings.HasPrefix(text, "### "):
			if c, ok := sectionColours[strings.TrimSpace(text[4:])]; ok {
				text = p.boldColour(text, c)
			} else {
				text = p.bold(text)
			}
		case strings.HasPrefix(text, "- "):
			text = p.dim("-") + " " + p.code(text[2:])
		case strings.HasPrefix(text, "Upgrade:"):
			what := strings.TrimPrefix(text, "Upgrade:")
			label := p.bold("Upgrade:")
			if !nothingToDo(what) {
				label = p.caution("Upgrade:")
			}
			text = label + p.code(what)
		default:
			text = p.code(text)
		}
		lines[i] = indent + text
	}
	return strings.Join(lines, "\n")
}
