package main

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func onScreen(lines ...string) *screen { return &screen{lines: lines} }

func TestCirclesSitInTheGapAfterTheirWords(t *testing.T) {
	s := onScreen(
		"name    old    | other column",
		"héllo wörld",
	)
	pins, err := place(s, scene{name: "x", cols: 40, notes: []note{
		{"name old", ""},    // spacing on the screen is layout, not wording
		{"héllo wörld", ""}, // columns are characters, not bytes
	}})
	if err != nil {
		t.Fatal(err)
	}
	if pins[0] != (pin{0, 12}) || pins[1] != (pin{1, 12}) {
		t.Errorf("got %v", pins)
	}
}

func TestTwoCirclesNeverShareASpot(t *testing.T) {
	pins, err := place(onScreen("save  now"), scene{cols: 40, notes: []note{{"save", ""}, {"now", ""}}})
	if err != nil || pins[0] == pins[1] {
		t.Errorf("pins %v, err %v", pins, err)
	}
}

// The point of the whole builder: a page cannot go on describing a screen
// that has changed, or point at the wrong one of two.
func TestMissingOrRepeatedWordsFail(t *testing.T) {
	for words, want := range map[string]string{"gone": "0 times", "installed": "2 times"} {
		_, err := place(onScreen("What should be installed?", "bash  installed"), scene{name: "menu", cols: 40, notes: []note{{words, ""}}})
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "menu") {
			t.Errorf("%q: got %v, want %q and the scene's name", words, err, want)
		}
	}
}

func TestSceneMistakesAreNamed(t *testing.T) {
	for body, want := range map[string]string{
		"size: 80x20":               "nothing to run",
		"run: jat\nsize: wide":      "size",
		"run: jat\nkees: a":         "unknown line",
		"run: jat\n@ words no note": "has no",
	} {
		if _, err := parseScene("s", body); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", body, err, want)
		}
	}
}

func TestRowsAreEscapedAndLinedUp(t *testing.T) {
	var row []uv.Cell
	for _, r := range "<b>─ " {
		row = append(row, uv.Cell{Content: string(r), Width: 1})
	}
	if got := drawRow(row); got != `&lt;b&gt;<i style="width:1ch">─</i>` {
		t.Errorf("got %s", got)
	}
}

func TestOutputNamingThisMachineFails(t *testing.T) {
	u, err := user.Current()
	if err != nil || len(u.Username) < 4 || u.Username == "root" {
		t.Skip("this account's name is too ordinary to look for")
	}
	if leaks("saved by "+u.Username) == nil {
		t.Error("this machine's user name got through")
	}
	if err := leaks("saved by sam"); err != nil {
		t.Error(err)
	}
}

// The real site, built the way CI and the deploy build it.
func TestTheSiteBuilds(t *testing.T) {
	out := t.TempDir()
	if err := build(".", out, "https://example.test/run/1"); err != nil {
		t.Fatal(err)
	}
	href := regexp.MustCompile(`href="([^"#:]*)(#[^"]*)?"`)
	for _, p := range pages {
		b, err := os.ReadFile(filepath.Join(out, p.file+".html"))
		if err != nil {
			t.Fatal(err)
		}
		page := string(b)
		for _, m := range href.FindAllStringSubmatch(page, -1) {
			if m[1] != "" {
				if _, err := os.Stat(filepath.Join(out, m[1])); err != nil {
					t.Errorf("%s links to %s, which is not in the site", p.file, m[1])
				}
			} else if !strings.Contains(page, `id="`+m[2][1:]+`"`) {
				t.Errorf("%s links to %s, which is not on the page", p.file, m[2])
			}
		}
		// A code block's padding on a recorded screen moves every row off
		// its circle.
		if i := strings.Index(page, `class="term"`); i >= 0 && !regexp.MustCompile(`class="term"[^>]*><pre>`).MatchString(page) {
			t.Errorf("%s: a recorded screen has a styled <pre>", p.file)
		}
		if regexp.MustCompile(`/tmp/[0-9a-f]{4}`).MatchString(page) {
			t.Errorf("%s shows a sandbox path", p.file)
		}
	}
	files, _ := filepath.Glob("pages/*.md")
	if len(files) != len(pages) {
		t.Errorf("%d files in pages/, %d in the menu", len(files), len(pages))
	}
	var st stamp
	b, _ := os.ReadFile(filepath.Join(out, "version.json"))
	if err := json.Unmarshal(b, &st); err != nil || len(st.Commit) != 40 || st.Run == nil {
		t.Errorf("version.json: %s", b)
	}
}
