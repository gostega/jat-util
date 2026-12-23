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
	misplaced := "tools: quiet change\n\nChangelog: changed\n\nCo-Authored-By: t <t@example.com>"
	r := newRelRepo(t, "# Changelog\n\nIntro.\n\n## v0.1.0 — 2026-12-01\n\n- first\n", feat, fix, misplaced)
	out, err := r.jat("release", "minor", "--yes", "--repo", "o/r")
	if err != nil {
		t.Fatalf("release: %v\n%s", err, out)
	}
	if !strings.Contains(out, "write a trailer that git does not parse") || !strings.Contains(out, "tools: quiet change") {
		t.Errorf("the misplaced trailer was not reported:\n%s", out)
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
	if strings.Contains(cl, "quiet change") {
		t.Error("a commit whose trailers git ignored was listed")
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

// On a terminal, an unfinished section opens in the editor, and the release
// waits for the gaps to go.
func TestReleaseEditsGapsOnATerminal(t *testing.T) {
	r := newRelRepo(t, "", "tools: something with no trailers")
	editor := filepath.Join(r.home, "editor")
	writeFiles(t, r.home, map[string]string{"editor": "#!/bin/sh\n" +
		`v=$(head -n 1 "$1")` + "\n" +
		`printf '%s\n\n### Fixed\n\n- Written by hand.\n\nUpgrade: nothing to do\n' "$v" > "$1"` + "\n"})
	os.Chmod(editor, 0o755)
	cmd := exec.Command(jat, "release", "patch", "--repo", "o/r")
	cmd.Dir, cmd.Env = r.dir, append(r.env, "EDITOR="+editor)
	f, err := pty.Start(cmd)
	if err != nil {
		t.Skipf("no pty available: %v", err)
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
