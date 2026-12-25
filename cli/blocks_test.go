package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const fnmLines = "# fnm\nFNM_PATH=\"/home/new/.local/share/fnm\"\nif [ -d \"$FNM_PATH\" ]; then\n  export PATH=\"$FNM_PATH:$PATH\"\n  eval \"`fnm env`\"\nfi\n"

func TestKeepLocal(t *testing.T) {
	jatLine := "# added by jat install --self\nexport PATH=\"$HOME/.local/bin:$PATH\"\n"
	company := "# >>> standard build >>>\nexport PROXY=1\numask 027\n# <<< standard build <<<\n"
	for _, c := range []struct {
		name, rel, incoming, local, want string
		kept                             int
	}{
		{"jat's own line", ".bashrc", "alias a=b\n", "# mine\n\n" + jatLine, "alias a=b\n\n" + jatLine, 1},
		{"a marked block", ".zshrc", "alias a=b\n", "old\n" + company + "more\n", "alias a=b\n\n" + company, 1},
		{"markers with no arrows at the end", ".bashrc", "x\n", "# >>> corp\ny\n# <<< corp\n", "x\n\n# >>> corp\ny\n# <<< corp\n", 1},
		{"fnm", ".bashrc", "x\n", fnmLines, "x\n\n" + fnmLines, 1},
		{"fnm for another home", ".bashrc", strings.ReplaceAll(fnmLines, "/home/new", "/home/old"), fnmLines, strings.ReplaceAll(fnmLines, "/home/new", "/home/old") + "\n" + fnmLines, 1},
		{"all of them, in order", ".bashrc", "x", jatLine + company, "x\n\n" + jatLine + "\n" + company, 2},
		{"already in what arrives", ".bashrc", "x\n" + jatLine, jatLine, "x\n" + jatLine, 0},
		{"the arriving version of a block wins", ".bashrc", "# >>> standard build >>>\nnew\n# <<< standard build <<<\n", company, "# >>> standard build >>>\nnew\n# <<< standard build <<<\n", 0},
		{"no end marker", ".bashrc", "x\n", "# >>> open >>>\nrest\n", "x\n", 0},
		{"ordinary lines are not kept", ".bashrc", "x\n", "export MINE=1\n# a comment\n", "x\n", 0},
		{"not a startup file", ".gitconfig", "x\n", company, "x\n", 0},
		{"nothing arrives but a file", ".bashrc", "", jatLine, jatLine, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, kept := keepLocal(c.rel, []byte(c.incoming), []byte(c.local))
			if string(got) != c.want || len(kept) != c.kept {
				t.Errorf("kept %v, got:\n%s\nwant:\n%s", kept, got, c.want)
			}
			// Receiving the same again changes nothing.
			if again, _ := keepLocal(c.rel, []byte(c.incoming), got); !bytes.Equal(again, got) {
				t.Errorf("a second time:\n%s", again)
			}
		})
	}
}

// What is listed, previewed and written have to be the same file.
func TestReceiveKeepsWhatIsThisMachines(t *testing.T) {
	home := t.TempDir()
	line := "export PATH=\"$HOME/.local/bin:$PATH\""
	writeHome(t, home, map[string]string{".bashrc": "export LOCAL=1\n\n# added by jat install --self\n" + line + "\n"})
	b := testBundle(t, []string{"bash"}, map[string]string{"home/.bashrc": "alias a=b\n", "home/.bash_aliases": "alias c=d\n"})

	_, items, err := readBundle(b, home)
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, l := range receivePreview(b, home, items[0], false).Lines {
		shown = append(shown, string(l.Kind)+strings.TrimLeft(l.Text, "-+ "))
	}
	if !slices.Contains(shown, "-export LOCAL=1") || slices.Contains(shown, "-"+line) || !slices.Contains(shown, " "+line) {
		t.Errorf("the preview does not show the line staying:\n%s", strings.Join(shown, "\n"))
	}
	if !strings.Contains(strings.Join(shown, "\n"), "this machine's own: the line from `jat install --self`") {
		t.Errorf("the preview does not say why:\n%s", strings.Join(shown, "\n"))
	}

	var out strings.Builder
	if _, err := applyBundle(b, home, "7f3a", map[string]string{".bashrc": stateDiffers}, false, &out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(home, ".bashrc"))
	if want := "alias a=b\n\n# added by jat install --self\n" + line + "\n"; string(got) != want {
		t.Errorf("wrote:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(out.String(), "keeps the line from `jat install --self`") {
		t.Errorf("not said:\n%s", &out)
	}
	if _, items, _ = readBundle(b, home); items[0].Files[1].Rel == ".bashrc" && items[0].Files[1].State != stateIdentical ||
		items[0].Files[0].Rel == ".bashrc" && items[0].Files[0].State != stateIdentical {
		t.Error("received, and it still differs")
	}
}

func TestKeepOnly(t *testing.T) {
	home := "/home/u"
	fresh := func() []*bundleItem {
		return []*bundleItem{
			{Name: "bash", Files: []*bundleFile{{Rel: ".bashrc"}, {Rel: ".bash_aliases"}}},
			{Name: "ghostty", Files: []*bundleFile{{Rel: ".config/ghostty/config"}}},
		}
	}
	for _, name := range []string{".bash_aliases", "~/.bash_aliases", "/home/u/.bash_aliases", "./.bash_aliases"} {
		items := fresh()
		chosen, err := keepOnly(items, []string{name}, home)
		if err != nil || !slices.Equal(chosen, []string{"bash"}) || len(items[0].Files) != 1 || items[0].Files[0].Rel != ".bash_aliases" || len(items[1].Files) != 0 {
			t.Errorf("%s: %v, %v", name, chosen, err)
		}
	}
	if _, err := keepOnly(fresh(), []string{".bashrc", ".nope"}, home); err == nil || !strings.Contains(err.Error(), "no .nope") || !strings.Contains(err.Error(), ".config/ghostty/config") {
		t.Errorf("want an error that lists what there is: %v", err)
	}
}
