package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

// A repo to release: a clone of a bare "origin" with v0.1.0 tagged and
// released, then the commits given. gh is a stand-in that reports v0.1.0 as
// the latest release, so nothing reaches GitHub.
type relRepo struct {
	t                 *testing.T
	dir, remote, home string
	env               []string
}

func newRelRepo(t *testing.T, changelog string, commits ...string) *relRepo {
	t.Helper()
	root := t.TempDir()
	r := &relRepo{t: t, dir: filepath.Join(root, "work"), remote: filepath.Join(root, "remote.git"), home: filepath.Join(root, "home")}
	bin := filepath.Join(root, "bin")
	writeFiles(t, bin, map[string]string{"gh": `#!/bin/sh
case "$1 $2" in
"release view") echo v0.1.0 ;;
"repo view") exit 0 ;;
*) echo "stand-in gh: $*" >&2; exit 1 ;;
esac
`})
	os.Chmod(filepath.Join(bin, "gh"), 0o755)
	os.MkdirAll(r.home, 0o755)
	r.env = []string{
		"HOME=" + r.home, "PATH=" + bin + ":" + os.Getenv("PATH"), "TERM=dumb",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	}
	r.git(root, "init", "-q", "--bare", "-b", "main", r.remote)
	r.git(root, "init", "-q", "-b", "main", r.dir)
	r.git(r.dir, "remote", "add", "origin", r.remote)
	if changelog != "" {
		writeFiles(t, r.dir, map[string]string{"CHANGELOG.md": changelog})
		r.git(r.dir, "add", "CHANGELOG.md")
	}
	r.git(r.dir, "commit", "-q", "--allow-empty", "-m", "start")
	r.git(r.dir, "tag", "-a", "v0.1.0", "-m", "Release v0.1.0")
	for _, msg := range commits {
		r.git(r.dir, "commit", "-q", "--allow-empty", "-m", msg)
	}
	r.git(r.dir, "push", "-q", "origin", "main", "v0.1.0")
	return r
}

func (r *relRepo) git(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// remoteGit asks the bare remote, which is what anyone else would see.
func (r *relRepo) remoteGit(args ...string) string {
	r.t.Helper()
	return r.git(r.dir, append([]string{"--git-dir", r.remote}, args...)...)
}

func (r *relRepo) jat(args ...string) (string, error) {
	cmd := exec.Command(jat, args...)
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// jatIn runs jat with stdin as given: piped, so not a terminal.
func (r *relRepo) jatIn(stdin string, args ...string) (string, error) {
	cmd := exec.Command(jat, args...)
	cmd.Dir, cmd.Env = r.dir, r.env
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const feat = "tools: add a widget\n\nChangelog: added\nUpgrade: nothing to do\nCo-Authored-By: t <t@example.com>"
const fix = "tools: fix the thing\n\nChangelog: fixed\nRelease-Note: The thing works again.\nUpgrade: nothing to do"

func TestReleaseCommitsTheChangelogThenTags(t *testing.T) {
	r := newRelRepo(t, "# Changelog\n\nIntro.\n\n## v0.1.0 — 2026-12-01\n\n- first\n", feat, fix)
	out, err := r.jat("release", "minor", "--yes", "--repo", "o/r")
	if err != nil {
		t.Fatalf("release: %v\n%s", err, out)
	}
	if got := r.remoteGit("log", "-1", "--format=%s", "main"); got != "CHANGELOG: cut v0.2.0" {
		t.Errorf("remote main is %q, want the CHANGELOG commit", got)
	}
	if tag, main := r.remoteGit("rev-parse", "v0.2.0^{commit}"), r.remoteGit("rev-parse", "main"); tag != main {
		t.Errorf("v0.2.0 is %s, not the CHANGELOG commit %s", tag, main)
	}
	cl := r.remoteGit("show", "main:CHANGELOG.md")
	for _, want := range []string{"### Added\n\n- tools: add a widget\n", "### Fixed\n\n- The thing works again.\n", "Upgrade: nothing to do\n\n## v0.1.0"} {
		if !strings.Contains(cl, want) {
			t.Errorf("CHANGELOG.md missing %q:\n%s", want, cl)
		}
	}
	if !strings.HasPrefix(cl, "# Changelog\n\nIntro.\n\n## v0.2.0 — ") {
		t.Errorf("the section is not under the preamble:\n%s", cl)
	}
	// The tag carries the notes, headings and all (default cleanup would
	// strip "### Added" as a comment), for the release workflow to publish.
	msg := r.remoteGit("for-each-ref", "refs/tags/v0.2.0", "--format=%(contents)")
	if !strings.HasPrefix(msg, "v0.2.0 — ") || !strings.Contains(msg, "### Added\n\n- tools: add a widget") {
		t.Errorf("tag message:\n%s", msg)
	}
	if st := r.git(r.dir, "status", "--porcelain"); st != "" {
		t.Errorf("left the tree dirty: %s", st)
	}
}

// Git reads only the last paragraph as trailers, so what this one says about
// upgrading never reaches the notes, which would say there is nothing to do.
const lost = "tools: move the files\n\nChangelog: changed\nUpgrade: run the script\n\nCo-Authored-By: t <t@example.com>"

// untouched fails unless the repo and its remote are as they were made.
func (r *relRepo) untouched(before string) {
	r.t.Helper()
	if r.git(r.dir, "rev-parse", "HEAD") != before || r.remoteGit("rev-parse", "main") != before ||
		r.git(r.dir, "tag", "-l") != "v0.1.0" || r.remoteGit("tag", "-l") != "v0.1.0" || r.git(r.dir, "status", "--porcelain") != "" {
		r.t.Error("the repo or its remote changed")
	}
}

func TestReleaseYesStopsWhenACommitIsLeftOut(t *testing.T) {
	halfLost := "tools: move the files\n\nUpgrade: run the script\n\nChangelog: changed"
	for name, msg := range map[string]string{"all of it": lost, "only its Upgrade line": halfLost} {
		t.Run(name, func(t *testing.T) {
			r := newRelRepo(t, "", fix, msg)
			before := r.git(r.dir, "rev-parse", "HEAD")
			out, err := r.jat("release", "patch", "--yes", "--repo", "o/r")
			if err == nil || !strings.Contains(out, "tools: move the files") || !strings.Contains(out, "## Unreleased") {
				t.Errorf("want a refusal that names the commit and the way out: %v\n%s", err, out)
			}
			r.untouched(before)
		})
	}

	// The way out it names: what the commit says, written by hand. The warning
	// has been acted on, so it goes too.
	r := newRelRepo(t, "# Changelog\n\n## Unreleased\n\n### Changed\n\n- The files moved.\n\nUpgrade: run the script\n", fix, lost)
	for _, args := range [][]string{{"changelog"}, {"release", "patch", "--yes", "--repo", "o/r"}} {
		out, err := r.jat(args...)
		if err != nil || !strings.Contains(out, "The files moved.") || strings.Contains(out, "does not parse") {
			t.Errorf("jat %v: %v\n%s", args, err, out)
		}
	}
	if cl := r.remoteGit("show", "v0.1.1:CHANGELOG.md"); !strings.Contains(cl, "Upgrade: run the script") {
		t.Errorf("released notes:\n%s", cl)
	}
}

func TestReleaseShowChangesNothing(t *testing.T) {
	for _, c := range []struct {
		name    string
		commits []string
		args    []string
		want    []string
	}{
		{"a minor", []string{feat}, []string{"minor"}, []string{"Release v0.1.0 -> v0.2.0", "- tools: add a widget", "would run, after asking:",
			`git commit -m "CHANGELOG: cut v0.2.0" -- CHANGELOG.md`, "git tag -a v0.2.0", "git push --atomic origin HEAD:refs/heads/main refs/tags/v0.2.0"}},
		{"the wrong number", []string{feat}, nil, []string{"semver makes it v0.2.0, not the patch v0.1.1", "jat release minor --show"}},
		{"unfinished", []string{"tools: no trailers"}, []string{"patch"}, []string{"would open in your editor first", "git tag -a v0.1.1"}},
		{"left out", []string{fix, lost}, []string{"patch"}, []string{"With --yes this would stop", "git tag -a v0.1.1"}},
		{"only a tag", []string{feat}, []string{"minor", "--no-changelog"}, []string{"git tag -a v0.2.0"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRelRepo(t, "", c.commits...)
			before := r.git(r.dir, "rev-parse", "HEAD")
			out, err := r.jat(append(append([]string{"release"}, c.args...), "--show", "--repo", "o/r")...)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			for _, w := range append(c.want, "nothing was committed, tagged or pushed") {
				if !strings.Contains(out, w) {
					t.Errorf("no %q in:\n%s", w, out)
				}
			}
			if strings.Contains(out, "CHANGELOG: cut") == (c.name == "only a tag") {
				t.Errorf("the commit line is wrong for %s:\n%s", c.name, out)
			}
			r.untouched(before)
		})
	}

	// With --yes it says what --yes would do, which here is to stop.
	r := newRelRepo(t, "", fix, lost)
	if out, err := r.jat("release", "patch", "--yes", "--show", "--repo", "o/r"); err != nil || !strings.Contains(out, "this would stop") || strings.Contains(out, "git push") {
		t.Errorf("--yes --show with a commit left out: %v\n%s", err, out)
	}
}

func TestReleaseWithGapsAndYesWritesThemMarked(t *testing.T) {
	r := newRelRepo(t, "", "tools: something with no trailers")
	out, err := r.jat("release", "patch", "--yes", "--repo", "o/r")
	if err != nil {
		t.Fatalf("release: %v\n%s", err, out)
	}
	if !strings.Contains(out, "warning: the CHANGELOG.md section is unfinished") {
		t.Errorf("no warning:\n%s", out)
	}
	cl := r.remoteGit("show", "main:CHANGELOG.md")
	if !strings.HasPrefix(cl, "# Changelog\n") || strings.Count(cl, "TODO(jat):") != 2 || !strings.Contains(cl, "## v0.1.1 — ") {
		t.Errorf("CHANGELOG.md, created with both gaps marked:\n%s", cl)
	}
}

func TestReleaseWithGapsAndNoTerminalStops(t *testing.T) {
	r := newRelRepo(t, "", "tools: something with no trailers")
	before := r.git(r.dir, "rev-parse", "HEAD")
	out, err := r.jat("release", "patch", "--repo", "o/r")
	if err == nil || !strings.Contains(out, "run on a terminal to edit it, or pass --yes") {
		t.Fatalf("want a refusal: %v\n%s", err, out)
	}
	if r.git(r.dir, "rev-parse", "HEAD") != before || r.git(r.dir, "tag", "-l", "v0.1.1") != "" || r.git(r.dir, "status", "--porcelain") != "" {
		t.Error("a refused release changed the repo")
	}
}

func TestReleasePushFailureUndoesEverything(t *testing.T) {
	r := newRelRepo(t, "", feat)
	writeFiles(t, r.remote, map[string]string{"hooks/pre-receive": "#!/bin/sh\necho no >&2\nexit 1\n"})
	os.Chmod(filepath.Join(r.remote, "hooks", "pre-receive"), 0o755)
	before := r.git(r.dir, "rev-parse", "HEAD")
	out, err := r.jat("release", "patch", "--yes", "--repo", "o/r")
	if err == nil || !strings.Contains(out, "the CHANGELOG.md commit was undone") {
		t.Fatalf("want a failed push, rolled back: %v\n%s", err, out)
	}
	if r.git(r.dir, "rev-parse", "HEAD") != before || r.git(r.dir, "tag", "-l", "v0.1.1") != "" || r.git(r.dir, "status", "--porcelain") != "" {
		t.Errorf("not rolled back:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "CHANGELOG.md")); err == nil {
		t.Error("CHANGELOG.md was left behind")
	}
}

func TestReleaseNoChangelogOnlyTags(t *testing.T) {
	r := newRelRepo(t, "", feat)
	out, err := r.jat("release", "patch", "--yes", "--no-changelog", "--repo", "o/r")
	if err != nil {
		t.Fatalf("release: %v\n%s", err, out)
	}
	if got := r.remoteGit("log", "-1", "--format=%s", "v0.1.1"); got != "tools: add a widget" {
		t.Errorf("v0.1.1 is on %q", got)
	}
	if got := r.remoteGit("for-each-ref", "refs/tags/v0.1.1", "--format=%(contents)"); got != "Release v0.1.1" {
		t.Errorf("tag message %q", got)
	}
}

// writeNotes is a stand-in editor's script: it finishes the section.
const writeNotes = `v=$(head -n 1 "$1")` + "\n" +
	`printf '%s\n\n### Fixed\n\n- Written by hand.\n\nUpgrade: nothing to do\n' "$v" > "$1"` + "\n"

// On a terminal, an unfinished section opens in the editor, and the release
// waits for the gaps to go.
func TestReleaseEditsGapsOnATerminal(t *testing.T) {
	t.Run("in the terminal", func(t *testing.T) {
		releaseWithEditor(t, "editor", "#!/bin/sh\n"+writeNotes)
	})
	// VS Code returns at once unless it is told to wait, and jat then removed
	// the file it was about to show: this one does the same.
	t.Run("in its own window", func(t *testing.T) {
		releaseWithEditor(t, "code", "#!/bin/sh\n[ \"$1\" = --wait ] || exit 0\nshift\n"+writeNotes)
	})
}

// An editor that fails can be swapped at the prompt, and what it saved goes
// along: the second one here changes nothing.
func TestReleasePicksAnotherEditor(t *testing.T) {
	releaseWithEditor(t, "failing", "#!/bin/sh\n"+writeNotes+"exit 3\n", func(home string, waitFor func(string), send func(string)) {
		writeFiles(t, home, map[string]string{"my tools/other": "#!/bin/sh\n"})
		other, missing := filepath.Join(home, "my tools", "other"), filepath.Join(home, "missing")
		os.Chmod(other, 0o755)
		waitFor("[E/a/b=back]")
		send("b\r")
		waitFor("(the one just used)")
		waitFor("[Enter=back]")
		send(missing + "\r")
		waitFor(missing + " is not installed")
		send(`"` + other + `"` + "\r")
	})
}

func releaseWithEditor(t *testing.T, name, script string, before ...func(home string, waitFor func(string), send func(string))) {
	r := newRelRepo(t, "", "tools: something with no trailers")
	editor := filepath.Join(r.home, name)
	writeFiles(t, r.home, map[string]string{name: script})
	os.Chmod(editor, 0o755)
	cmd := exec.Command(jat, "release", "patch", "--repo", "o/r")
	cmd.Dir, cmd.Env = r.dir, append(r.env, "EDITOR="+editor)
	f, err := pty.Start(cmd)
	if err != nil {
		noPty(t, err)
	}
	defer f.Close()
	var all strings.Builder
	got := make(chan string, 64)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				got <- string(buf[:n])
			}
			if err != nil {
				close(got)
				return
			}
		}
	}()
	waitFor := func(s string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for !strings.Contains(all.String(), s) {
			select {
			case c, ok := <-got:
				if !ok {
					t.Fatalf("jat exited before %q:\n%s", s, all.String())
				}
				all.WriteString(c)
			case <-deadline:
				t.Fatalf("no %q:\n%s", s, all.String())
			}
		}
	}
	for _, step := range before {
		step(r.home, waitFor, func(keys string) { f.Write([]byte(keys)) })
	}
	waitFor("[y/N/e=edit]")
	if !strings.Contains(all.String(), "Opening it in your editor") || !strings.Contains(all.String(), "- Written by hand.") {
		t.Errorf("the editor's text was not shown back:\n%s", all.String())
	}
	f.Write([]byte("y\r"))
	waitFor("Released v0.1.1")
	cmd.Wait()
	if cl := r.remoteGit("show", "main:CHANGELOG.md"); !strings.Contains(cl, "- Written by hand.") || strings.Contains(cl, "TODO(jat)") {
		t.Errorf("CHANGELOG.md:\n%s", cl)
	}
}

// A patch release whose notes add a feature is the wrong number: asked, it
// becomes the minor; with --yes it stays a patch, with a warning.
func TestReleasePatchWithAFeatureOffersMinor(t *testing.T) {
	t.Run("accept", func(t *testing.T) {
		r := newRelRepo(t, "", feat)
		out, err := r.jatIn("\ny\n", "release", "patch", "--repo", "o/r") // Enter takes the default
		if err != nil {
			t.Fatalf("release: %v\n%s", err, out)
		}
		if !strings.Contains(out, "semver makes it v0.2.0, not the patch v0.1.1") {
			t.Errorf("no offer:\n%s", out)
		}
		if r.git(r.dir, "tag", "-l", "v0.2.0") == "" || r.git(r.dir, "tag", "-l", "v0.1.1") != "" {
			t.Errorf("want v0.2.0 and no v0.1.1:\n%s", out)
		}
		if cl := r.remoteGit("show", "main:CHANGELOG.md"); !strings.Contains(cl, "## v0.2.0 — ") || strings.Contains(cl, "v0.1.1") {
			t.Errorf("the section was not renamed:\n%s", cl)
		}
		if got := r.remoteGit("log", "-1", "--format=%s", "main"); got != "CHANGELOG: cut v0.2.0" {
			t.Errorf("commit subject %q", got)
		}
	})
	t.Run("decline", func(t *testing.T) {
		r := newRelRepo(t, "", feat)
		out, err := r.jatIn("n\ny\n", "release", "patch", "--repo", "o/r")
		if err != nil {
			t.Fatalf("release: %v\n%s", err, out)
		}
		if r.git(r.dir, "tag", "-l", "v0.1.1") == "" {
			t.Errorf("declining keeps the patch:\n%s", out)
		}
	})
	t.Run("yes", func(t *testing.T) {
		r := newRelRepo(t, "", feat)
		out, err := r.jat("release", "patch", "--yes", "--repo", "o/r")
		if err != nil {
			t.Fatalf("release: %v\n%s", err, out)
		}
		if !strings.Contains(out, "warning: the notes have an \"Added\" section") || r.git(r.dir, "tag", "-l", "v0.1.1") == "" {
			t.Errorf("--yes warns and keeps the patch:\n%s", out)
		}
	})
	t.Run("a fix is not asked about", func(t *testing.T) {
		r := newRelRepo(t, "", fix)
		out, err := r.jatIn("y\n", "release", "patch", "--repo", "o/r")
		if err != nil || strings.Contains(out, "semver makes it") || r.git(r.dir, "tag", "-l", "v0.1.1") == "" {
			t.Errorf("a fix-only patch: %v\n%s", err, out)
		}
	})
}

// The suggested version is the last chance to get the number right, so on a
// terminal it has to stand out. The colour stays on the screen.
func TestReleaseWarnsInColourOnATerminalOnly(t *testing.T) {
	const esc = "\x1b["
	for _, c := range []struct {
		name   string
		env    []string
		colour bool
	}{
		{"a terminal", []string{"TERM=xterm-256color"}, true},
		{"NO_COLOR", []string{"TERM=xterm-256color", "NO_COLOR=1"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRelRepo(t, "", feat)
			cmd := exec.Command(jat, "release", "--repo", "o/r")
			cmd.Dir, cmd.Env = r.dir, append(r.env, c.env...)
			f, err := pty.Start(cmd)
			if err != nil {
				noPty(t, err)
			}
			defer f.Close()
			stuck := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
			defer stuck.Stop()
			var b strings.Builder
			buf := make([]byte, 4096)
			// Answered as each is asked, starting with the terminal library's
			// own question about the background colour, which would otherwise
			// swallow the rest. Then: switch, and release.
			answers := [][2]string{{"\x1b[6n", "\x1b]11;rgb:0000/0000/0000\x1b\\\x1b[1;1R"}, {"[Y/n]", "y\r"}, {"[y/N/e=edit]", "y\r"}}
			for {
				n, err := f.Read(buf)
				b.Write(buf[:n])
				if len(answers) > 0 && strings.Contains(b.String(), answers[0][0]) {
					f.Write([]byte(answers[0][1]))
					answers = answers[1:]
				}
				if err != nil {
					break
				}
			}
			if err := cmd.Wait(); err != nil {
				t.Fatalf("%v\n%s", err, &b)
			}
			// That question comes once, before anything else. Asked later, it
			// would swallow an answer typed ahead.
			before, out, _ := strings.Cut(b.String(), "\x1b[6n")
			if !strings.HasPrefix(before, "\x1b]11;?") || strings.Contains(out, "\x1b]11;?") {
				t.Errorf("the background was not asked for once, first:\n%q", b.String())
			}
			block := "\x1b[1;30;103m Release it as v0.2.0 instead? \x1b[0m [Y/n]"
			if strings.Contains(out, block) != c.colour || strings.Contains(out, esc) != c.colour {
				t.Errorf("want colour %v:\n%q", c.colour, out)
			}
			for what, text := range map[string]string{
				"CHANGELOG.md": r.remoteGit("show", "main:CHANGELOG.md"),
				"the tag":      r.remoteGit("for-each-ref", "refs/tags/v0.2.0", "--format=%(contents)"),
			} {
				if !strings.Contains(text, "tools: add a widget") || strings.Contains(text, esc) {
					t.Errorf("%s:\n%q", what, text)
				}
			}
		})
	}

	// Into a pipe there is none, on stdout or stderr, whatever the environment
	// says.
	r := newRelRepo(t, "", feat, lost)
	r.env = append(r.env, "TERM=xterm-256color", "CLICOLOR_FORCE=1")
	if out, err := r.jat("changelog"); err != nil || strings.Contains(out, esc) || !strings.Contains(out, "warning: these commits") || !strings.Contains(out, "## Unreleased\n\n### Added\n\n- tools: add a widget\n") {
		t.Errorf("piped: %v\n%q", err, out)
	}
}
