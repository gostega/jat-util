package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const ghosttyRel = ".config/ghostty/config"

// loadPair opens two templates written with writeTpl.
func loadPair(t *testing.T, home, l, r string) (tplPair, tplPair) {
	t.Helper()
	var p tplPair
	for i, n := range []string{l, r} {
		s, err := loadSide(n, home)
		if err != nil {
			t.Fatal(err)
		}
		p.side[i] = s
	}
	p = p.clone()
	return p, p.clone()
}

func rowFor(t *testing.T, p tplPair, key string) tplRow {
	t.Helper()
	for _, r := range pairRows(p, "") {
		if r.key == key {
			return r
		}
	}
	t.Fatalf("no row %q", key)
	return tplRow{}
}

func must(t *testing.T, n int, err error) {
	t.Helper()
	if err != nil || n == 0 {
		t.Fatalf("changed %d, err %v", n, err)
	}
}

func twoGhostty(t *testing.T) (string, tplPair, tplPair) {
	home := t.TempDir()
	writeTpl(t, home, "mac", `{"description":"m","profiles":["macos"],"actions":[{"do":"install","tool":"ghostty"},{"do":"mac-dock-clean"}]}`,
		map[string]string{ghosttyRel: "font-size = 14\ncopy-on-select = clipboard\n", ".gitconfig": "[user]\n"})
	writeTpl(t, home, "deb", `{"description":"d","profiles":["debian"],"actions":[]}`,
		map[string]string{ghosttyRel: "gtk-titlebar = false\nfont-size = 11\n"})
	p, o := loadPair(t, home, "mac", "deb")
	return home, p, o
}

func TestAlignLinesPairsOnlyTheSameSetting(t *testing.T) {
	a := []string{"font-size = 14", "keybind = cmd+left=x", "theme = a"}
	b := []string{"gtk = 1", "font-size = 11", "keybind = cmd+right=y", "theme = a"}
	var got []string
	for _, l := range alignLines(a, b) {
		got = append(got, l.text[0]+"|"+l.text[1])
	}
	want := []string{"|gtk = 1", "font-size = 14|font-size = 11", "keybind = cmd+left=x|", "|keybind = cmd+right=y", "theme = a|theme = a"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// Whatever is lined up, each side must still read back as its own file, and
// idx must name the line it claims to.
func TestAlignLinesLosesNothing(t *testing.T) {
	alphabet := []string{"a = 1", "a = 2", "b = 1", "b = 2", "", "# c", "plain"}
	seed := uint32(7)
	next := func(n int) int { seed = seed*1664525 + 1013904223; return int(seed>>16) % n }
	for range 3000 {
		var in [2][]string
		for s := range in {
			for range next(7) {
				in[s] = append(in[s], alphabet[next(len(alphabet))])
			}
		}
		var got [2][]string
		for _, l := range alignLines(in[0], in[1]) {
			for s := range got {
				if l.idx[s] != len(got[s]) {
					t.Fatalf("%q: idx %v, want %d", in, l.idx, len(got[s]))
				}
				if l.has[s] {
					got[s] = append(got[s], l.text[s])
				}
			}
		}
		if !slices.Equal(got[0], in[0]) || !slices.Equal(got[1], in[1]) {
			t.Fatalf("in %q\ngot %q", in, got)
		}
	}
}

func TestSpecJSONKeepsHandStyle(t *testing.T) {
	const hand = `{
  "description": "a, b: \"c\" <d>",
  "profiles": ["macos", "debian"],
  "extends": ["base"],
  "when": {"iterm2": {"app": "iTerm"}},
  "actions": [
    {"do": "install", "tool": "ghostty"},
    {"do": "mac-dock-clean"}
  ]
}
`
	home := t.TempDir()
	writeTpl(t, home, "x", hand, nil)
	s, err := loadSide("x", home)
	if err != nil {
		t.Fatal(err)
	}
	if got := specJSON(s.spec); got != hand {
		t.Errorf("got\n%s", got)
	}
}

func TestReplacingADifferentFileIsAClash(t *testing.T) {
	_, p, _ := twoGhostty(t)
	c := p.clash(opCopy, 0, []tplRow{rowFor(t, p, ghosttyRel)})
	if c == nil || c.missing != 1 || !slices.Equal(c.lost, []string{"gtk-titlebar = false", "font-size = 11"}) {
		t.Errorf("clash = %+v", c)
	}
	if c := p.clash(opCopy, 0, []tplRow{rowFor(t, p, ".gitconfig")}); c != nil {
		t.Errorf("a new file is no clash: %+v", c)
	}
}

func TestMergeAddsMissingLinesAndKeepsItsOwn(t *testing.T) {
	_, p, _ := twoGhostty(t)
	n, err := p.apply(opCopy, 0, []tplRow{rowFor(t, p, ghosttyRel)}, true, "")
	must(t, n, err)
	if got := string(p.side[1].files[ghosttyRel].data); got != "gtk-titlebar = false\nfont-size = 11\ncopy-on-select = clipboard\n" {
		t.Errorf("got %q", got)
	}
}

func TestLineChanges(t *testing.T) {
	_, p, _ := twoGhostty(t)
	lines := func() []tplLine {
		return alignLines(p.side[0].files[ghosttyRel].lines(), p.side[1].files[ghosttyRel].lines())
	}
	n, err := p.applyLines(opMove, 0, ghosttyRel, lines())
	must(t, n, err)
	if got := string(p.side[1].files[ghosttyRel].data); got != "gtk-titlebar = false\nfont-size = 14\ncopy-on-select = clipboard\n" {
		t.Errorf("right = %q", got)
	}
	if _, there := p.side[0].files[ghosttyRel]; there {
		t.Error("a file with every line moved out should be gone")
	}
	n, err = p.applyLines(opRemove, 1, ghosttyRel, lines()[:1])
	must(t, n, err)
	if got := string(p.side[1].files[ghosttyRel].data); got != "font-size = 14\ncopy-on-select = clipboard\n" {
		t.Errorf("after remove = %q", got)
	}
}

func TestBuiltInsAreReadOnly(t *testing.T) {
	home := t.TempDir()
	writeTpl(t, home, "mine", `{"description":"m"}`, map[string]string{".gitconfig": "x\n"})
	p, _ := loadPair(t, home, "ohmybash", "mine")
	profile := rowFor(t, p, ".bash_profile")
	for _, op := range []tplOp{opMove, opRemove, opLink} {
		if _, err := p.apply(op, 0, []tplRow{profile}, false, home); err == nil {
			t.Errorf("%s out of a built-in was allowed", op)
		}
	}
	if _, err := p.apply(opCopy, 1, []tplRow{rowFor(t, p, ".gitconfig")}, false, ""); err == nil {
		t.Error("copy into a built-in was allowed")
	}
	n, err := p.apply(opCopy, 0, []tplRow{profile}, false, "")
	must(t, n, err)
}

func TestApplyIsAllOrNothing(t *testing.T) {
	home, p, _ := twoGhostty(t)
	before := p.clone()
	rows := []tplRow{rowFor(t, p, ".gitconfig"), rowFor(t, p, "dock-clean")} // a step cannot be shared
	if _, err := p.apply(opLink, 0, rows, false, filepath.Join(home, "shared")); err == nil {
		t.Fatal("sharing a step was allowed")
	}
	if !reflect.DeepEqual(p, before) {
		t.Error("a refused change left something behind")
	}
}

func TestShareSaveAndSeparate(t *testing.T) {
	home, p, orig := twoGhostty(t)
	shared := filepath.Join(home, "shared")
	n, err := p.apply(opLink, 0, []tplRow{rowFor(t, p, ".gitconfig")}, false, shared)
	must(t, n, err)
	if err := p.save(orig, home, tools); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(shared, "git", "gitconfig")
	for _, n := range []string{"mac", "deb"} {
		l := filepath.Join(userTemplateDir(home), n, "home", ".gitconfig")
		dest, err := os.Readlink(l)
		if err != nil || filepath.IsAbs(dest) {
			t.Errorf("%s: link %q, %v; want a relative link", n, dest, err)
		}
		if b, _ := os.ReadFile(l); string(b) != "[user]\n" {
			t.Errorf("%s reads %q", n, b)
		}
	}

	p, orig = loadPair(t, home, "mac", "deb")
	if r := rowFor(t, p, ".gitconfig"); r.state != sideLinked {
		t.Errorf("state = %s", r.state)
	}
	l := alignLines(p.side[0].files[".gitconfig"].lines(), nil)
	if _, err := p.applyLines(opRemove, 0, ".gitconfig", l); err == nil {
		t.Error("changed a line of a shared file")
	}
	if err := p.ownCopy(0, ".gitconfig"); err != nil {
		t.Fatal(err)
	}
	n, err = p.applyLines(opRemove, 0, ".gitconfig", l)
	must(t, n, err)
	if err := p.save(orig, home, tools); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "[user]\n" {
		t.Errorf("the shared file changed to %q", b)
	}
}

func TestSharingWillNotReplaceADifferentSharedFile(t *testing.T) {
	home, p, _ := twoGhostty(t)
	shared := filepath.Join(home, "shared")
	os.MkdirAll(filepath.Join(shared, "git"), 0o755)
	os.WriteFile(filepath.Join(shared, "git", "gitconfig"), []byte("someone else's\n"), 0o644)
	if _, err := p.apply(opLink, 0, []tplRow{rowFor(t, p, ".gitconfig")}, false, shared); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("err = %v", err)
	}
}

func TestSaveMovesAndLeavesTheRestAlone(t *testing.T) {
	home, p, orig := twoGhostty(t)
	n, err := p.apply(opMove, 0, []tplRow{rowFor(t, p, ".gitconfig"), rowFor(t, p, "install ghostty")}, false, "")
	must(t, n, err)
	if err := p.save(orig, home, tools); err != nil {
		t.Fatal(err)
	}
	p2, _ := loadPair(t, home, "mac", "deb")
	for i := range p.side {
		if sideDirty(p2.side[i], p.side[i]) {
			t.Errorf("%s reads back differently", p.side[i].name)
		}
	}
	if _, err := os.Stat(filepath.Join(userTemplateDir(home), "mac", "home", ".gitconfig")); err == nil {
		t.Error("the moved file is still there")
	}
}

func TestSaveRefusesAStaleOrBrokenTemplate(t *testing.T) {
	home, p, orig := twoGhostty(t)
	n, err := p.apply(opCopy, 0, []tplRow{rowFor(t, p, ".gitconfig")}, false, "")
	must(t, n, err)
	f := filepath.Join(userTemplateDir(home), "deb", "home", ghosttyRel)
	os.WriteFile(f, []byte("changed meanwhile\n"), 0o644)
	if err := p.save(orig, home, tools); err == nil || !strings.Contains(err.Error(), "changed by something else") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(userTemplateDir(home), "deb", "home", ".gitconfig")); err == nil {
		t.Error("a refused save wrote a file")
	}

	home, p, orig = twoGhostty(t)
	p.side[1].spec.Extends = []string{"mac"} // for macOS, under a debian template
	if err := p.save(orig, home, tools); err == nil {
		t.Error("saved a template that cannot load")
	}
}

func TestEditorRefusesSecretsInATemplate(t *testing.T) {
	home := t.TempDir()
	writeTpl(t, home, "leaky", `{"description":"l"}`, map[string]string{".ssh/id_ed25519": "not a key\n"})
	if _, err := loadSide("leaky", home); err == nil || !strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v", err)
	}
}

func TestStepMisfitAndCompanion(t *testing.T) {
	_, p, _ := twoGhostty(t)
	if a, ok := p.companionStep(0, ghosttyRel); !ok || a.id() != "install ghostty" {
		t.Errorf("companion = %v %v", a.id(), ok)
	}
	if stepMisfit(templateAction{Do: "mac-dock-clean"}, []string{"debian"}, tools) == "" {
		t.Error("a Mac step in a debian template passed without a word")
	}
	if s := stepMisfit(templateAction{Do: "mac-dock-clean"}, nil, tools); s != "" {
		t.Errorf("a template for any system: %s", s)
	}
}

// A step inherited two levels down is credited to the one template that
// states it, not to every template in between.
func TestLoadTemplateRecordsWhereAStepComesFrom(t *testing.T) {
	home := t.TempDir()
	noApps(t)
	writeTpl(t, home, "a", `{"description":"a","actions":[{"do":"install","tool":"tree"}]}`, nil)
	writeTpl(t, home, "b", `{"description":"b","extends":["a"],"actions":[{"do":"install","tool":"bash"}]}`, nil)
	writeTpl(t, home, "c", `{"description":"c","extends":["b"]}`, nil)
	lt, err := loadTemplate("c", home, "macos", tools)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range lt.Actions {
		got[a.id()] = a.from
	}
	if got["install tree"] != "a" || got["install bash"] != "b" {
		t.Errorf("got %v", got)
	}
}

func TestTemplateDirsAreSearchedInOrder(t *testing.T) {
	home := t.TempDir()
	extra := filepath.Join(home, "dots")
	for _, n := range []string{"mine", "both"} {
		os.MkdirAll(filepath.Join(extra, n), 0o755)
		os.WriteFile(filepath.Join(extra, n, "template.json"), []byte(`{"description":"extra"}`), 0o644)
	}
	writeTpl(t, home, "both", `{"description":"home"}`, nil)
	os.WriteFile(filepath.Join(home, ".jat", "config.json"), []byte(`{"templateDirs":["`+extra+`"]}`), 0o644)
	if src, err := findTemplate("mine", home); err != nil || src.Origin != filepath.Join(extra, "mine") {
		t.Errorf("mine: %v %v", src.Origin, err)
	}
	n := 0
	for _, ti := range listTemplates(home) {
		if ti.Name == "both" {
			n++
			if ti.Description != "home" {
				t.Errorf("both = %s, but the name finds the one in ~/.jat/templates", ti.Description)
			}
		}
	}
	if n != 1 {
		t.Errorf("both listed %d times", n)
	}
}
