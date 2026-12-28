package cli

import (
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/muesli/termenv"
)

var sgrRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestPaintingNotesOnlyAddsColour(t *testing.T) {
	section := "## v0.2.0 — 2026-12-25\n\n### Added\n\n- A `widget`,\twith a tab.\n  and a second line\n\n### Odd\n\n- x\n\n" +
		gapMarker + " fold them:\n  - run `a`\n  - run b\n\nUpgrade: run `c`\n"
	p := newPainter(io.Discard)
	was := lightBackground
	defer func() { lightBackground = was }()
	lightBackground = func() bool { return false } // not what this terminal is

	p.r.SetColorProfile(termenv.Ascii)
	if got := p.notes(section); got != section {
		t.Errorf("without colour the text changed:\n%q", got)
	}
	if got := p.warning("x") + p.block("y") + p.bold("a\nbcd"); got != "warning: xya\nbcd" {
		t.Errorf("without colour: %q", got)
	}

	p.r.SetColorProfile(termenv.ANSI256)
	got := p.notes(section)
	if plain := sgrRe.ReplaceAllString(got, ""); plain != section {
		t.Errorf("painting changed the text:\n%q\nwant:\n%q", plain, section)
	}
	// Yellow is for what still needs someone: the whole gap, and an upgrade
	// step, but not "nothing to do".
	for _, l := range strings.Split(got, "\n") {
		plain := sgrRe.ReplaceAllString(l, "")
		yellow := strings.Contains(l, "\x1b[1;93m")
		if want := strings.Contains(plain, "fold them") || strings.Contains(plain, "- run") || strings.HasPrefix(plain, "Upgrade:"); yellow != want {
			t.Errorf("yellow is %v, want %v: %q", yellow, want, l)
		}
	}
	lightBackground = func() bool { return true }
	if s := p.warning("x"); strings.Contains(s, "\x1b[1;93m") || !strings.Contains(s, "38;5;130m") {
		t.Errorf("bright yellow text on a light background: %q", s)
	}
	lightBackground = func() bool { return false }
	if s := p.notes("Upgrade: nothing to do\n"); strings.Contains(s, "93m") {
		t.Errorf("nothing to do is marked as a warning: %q", s)
	}
}
