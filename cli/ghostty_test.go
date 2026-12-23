package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func onOS(t *testing.T, goos string) {
	t.Helper()
	was := hostOS
	hostOS = goos
	t.Cleanup(func() { hostOS = was })
}

func put(t *testing.T, home, rel, body string) {
	t.Helper()
	p := filepath.Join(home, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// sendGhostty bundles the ghostty item from a home holding these files.
func sendGhostty(t *testing.T, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	for rel, body := range files {
		put(t, home, rel, body)
	}
	b := filepath.Join(t.TempDir(), "b.tar.gz")
	man := Manifest{Key: "7f3a", Created: time.Unix(0, 0)}
	if err := writeBundle(b, home, []string{"ghostty"}, &man); err != nil {
		t.Fatal(err)
	}
	return b
}

// receiveAll applies everything in the bundle that is not already here.
func receiveAll(t *testing.T, bundle, home string) *bundleItem {
	t.Helper()
	_, items, err := readBundle(bundle, home)
	if err != nil || len(items) != 1 || items[0].Name != "ghostty" {
		t.Fatalf("items %v, err %v", items, err)
	}
	want := map[string]string{}
	for _, f := range items[0].Files {
		want[f.Rel] = f.State
	}
	if _, err := applyBundle(bundle, home, "7f3a", want, false, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	return items[0]
}

func TestGhosttyAppSupportConfigTravels(t *testing.T) {
	b := sendGhostty(t, map[string]string{
		ghosttyAppSupport + "config.ghostty": "font-size = 14\n",
		ghosttyAppSupport + "cache/state":    "not config\n",
	})
	for goos, dest := range map[string]string{
		"darwin": ghosttyAppSupport + "config.ghostty",
		"linux":  ".config/ghostty/config.ghostty",
	} {
		onOS(t, goos)
		home := t.TempDir()
		it := receiveAll(t, b, home)
		if len(it.Files) != 1 || it.Files[0].Rel != dest {
			t.Errorf("%s: files %+v, want only %s", goos, it.Files[0], dest)
		}
		if got, _ := os.ReadFile(filepath.Join(home, dest)); string(got) != "font-size = 14\n" {
			t.Errorf("%s: %s = %q", goos, dest, got)
		}
		if p := receivePreview(b, t.TempDir(), it, false); !strings.Contains(previewText(p), dest) {
			t.Errorf("%s: the preview does not name %s", goos, dest)
		}
	}
}

// Off macOS two files can want one place. Neither may replace the other.
func TestGhosttyMappingNeverMergesTwoFiles(t *testing.T) {
	b := sendGhostty(t, map[string]string{
		ghosttyAppSupport + "config.ghostty": "app support\n",
		".config/ghostty/config.ghostty":     "xdg\n",
	})
	onOS(t, "linux")
	home := t.TempDir()
	it := receiveAll(t, b, home)
	if got, _ := os.ReadFile(filepath.Join(home, ".config/ghostty/config.ghostty")); string(got) != "xdg\n" {
		t.Errorf("got %q", got)
	}
	if n := ghosttyNotes(home, it); len(n) != 1 || !strings.Contains(n[0], "does not read") {
		t.Errorf("notes %q", n)
	}
}

func TestGhosttyNotesNameTheFileThatWins(t *testing.T) {
	b := sendGhostty(t, map[string]string{".config/ghostty/config": "font-size = 14\n"})
	for _, c := range []struct {
		name, goos, there, body string
		want                    bool
	}{
		{"a later file that sets something", "linux", ".config/ghostty/config.ghostty", "font-size = 11\n", true},
		{"Ghostty's own starter file, all comments", "linux", ".config/ghostty/config.ghostty", "# hello\n\n  # font-size = 11\n", false},
		{"Application Support on a Mac", "darwin", ghosttyAppSupport + "config.ghostty", "font-size = 11\n", true},
		{"Application Support elsewhere is never read", "linux", ghosttyAppSupport + "config.ghostty", "font-size = 11\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			onOS(t, c.goos)
			home := t.TempDir()
			put(t, home, c.there, c.body)
			_, items, err := readBundle(b, home)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(ghosttyNotes(home, items[0])) == 1; got != c.want {
				t.Errorf("warned %v, want %v", got, c.want)
			}
			if got := strings.Contains(previewText(receivePreview(b, home, items[0], false)), "that one wins"); got != c.want {
				t.Errorf("preview warned %v, want %v", got, c.want)
			}
		})
	}
}

func TestGhosttyRival(t *testing.T) {
	two := map[string]tplFile{".config/ghostty/config": {}, ghosttyAppSupport + "config": {}}
	for rel := range two {
		if w, ok := ghosttyRival(rel, two); !ok || w != ghosttyAppSupport+"config" {
			t.Errorf("%s: %q %v", rel, w, ok)
		}
	}
	if _, ok := ghosttyRival(".config/ghostty/config", map[string]tplFile{".config/ghostty/config": {}}); ok {
		t.Error("one file has no rival")
	}
}

func previewText(p Preview) string {
	var b strings.Builder
	for _, l := range p.Lines {
		b.WriteString(l.Text + "\n")
	}
	return b.String()
}
