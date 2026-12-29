package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// releaseNotes is one release's CHANGELOG section on its way to the tag.
type releaseNotes struct {
	path     string // CHANGELOG.md at the repo root
	existing string // its content before this release
	section  string // "## vX.Y.Z — date" and the entry
	gaps     []string
	left     []string // commits whose trailers git did not parse, so not in it
	// write: the section is new and gets committed. false when CHANGELOG.md
	// already has it (written by hand, or by a release whose push failed).
	write bool
}

// changelogPath is CHANGELOG.md at the root of the repo jat runs in.
func changelogPath() (string, error) {
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.Join(top, changelogFile), nil
}

func draftReleaseNotes(next, since string) (*releaseNotes, error) {
	path, err := changelogPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	n := &releaseNotes{path: path, existing: string(b)}
	if s := changelogBlock(n.existing, next); s != "" {
		n.section = s
		fmt.Printf("%s already has a %s section, so it goes out as it is.\n\n", changelogFile, next)
		return n, nil
	}
	d, err := draftChangelog(n.existing, fmt.Sprintf("## %s — %s", next, time.Now().Format("2006-01-02")), since)
	if err != nil {
		return nil, err
	}
	n.section, n.gaps, n.left, n.write = d.Section, d.Gaps, d.Misplaced, true
	n.print()
	warnMisplaced(d.Misplaced)
	if len(d.Misplaced) > 0 {
		fmt.Fprintln(os.Stderr)
	}
	return n, nil
}

// print shows the section as it will be written.
func (n *releaseNotes) print() {
	fmt.Printf("%s\n\n%s\n", paintOut.bold(changelogFile+" section:"), paintOut.notes(indentBlock(n.section)))
}

func indentBlock(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// settle deals with gaps before anything is asked. On a terminal they are
// fixed in an editor, and nothing is released while one is left. With --yes
// they are written as they are, marked, and the release goes ahead. Without
// either there is no one to fix them, so it stops.
//
// A commit left out of the notes is different: the section looks finished and
// may say the opposite of what the commit does, and a release cannot be taken
// back. On a terminal the warning is there to act on before the question;
// --yes has nobody reading it, so it stops.
func (n *releaseNotes) settle(yes bool) error {
	if yes && len(n.left) > 0 {
		return fmt.Errorf("%d commit(s) named above would be missing from the notes, so --yes will not release. Put what they say under `## Unreleased` in %s and commit it, or run without --yes and press e to edit the section", len(n.left), changelogFile)
	}
	if len(n.gaps) == 0 {
		return nil
	}
	if yes {
		fmt.Fprintln(os.Stderr, paintErr.warning(fmt.Sprintf("the %s section is unfinished; it is written with %s lines:", changelogFile, gapMarker)))
		for _, g := range n.gaps {
			fmt.Fprintln(os.Stderr, "  - "+g)
		}
		fmt.Fprintln(os.Stderr)
		return nil
	}
	if !stdinIsTerminal() {
		return fmt.Errorf("the %s section is unfinished (%d %s lines) — run on a terminal to edit it, or pass --yes to write it as it is", changelogFile, len(n.gaps), gapMarker)
	}
	fmt.Println(paintOut.caution(fmt.Sprintf("The section above is unfinished. Opening it in your editor: replace each %s line.", gapMarker)))
	return n.edit()
}

// edit opens the section in $VISUAL / $EDITOR until it names the release and
// has no gap left, or the user gives up.
func (n *releaseNotes) edit() error {
	version := blockVersion(n.section)
	for {
		var problems []string
		edited, err := editText(n.section, "jat-release-"+version+"-*.md")
		if err != nil {
			// Not the end: another editor may work.
			problems = append(problems, err.Error())
		}
		// What was saved is kept even then, unless there is nothing in it.
		if err == nil || strings.TrimSpace(edited) != "" {
			n.section = strings.TrimRight(strings.TrimLeft(edited, "\n"), "\n") + "\n"
		}
		n.gaps = gapsIn(n.section)
		if !strings.HasPrefix(n.section, "## ") || blockVersion(n.section) != version {
			problems = append(problems, fmt.Sprintf("the first line must stay a `## %s …` heading", version))
		}
		for _, g := range n.gaps {
			problems = append(problems, "still "+gapMarker+" "+firstLine(g))
		}
		if len(problems) == 0 {
			fmt.Println()
			n.print()
			return nil
		}
		fmt.Println(paintOut.caution("Not finished:"))
		for _, p := range problems {
			fmt.Println("  - " + p)
		}
		if err := editAgain(); err != nil {
			return err
		}
	}
}

// editAgain returns when the section should be opened again, in the same editor
// or another one, and with an error when the user gives up.
func editAgain() error {
	for {
		fmt.Print(paintOut.bold("Edit again, abort, or go back and pick another editor?") + " [E/a/b=back] ")
		line, err := stdinReader.ReadString('\n')
		if err != nil && line == "" {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "a", "abort":
			return fmt.Errorf("aborted: nothing was committed or tagged")
		case "b", "back":
			picked, err := pickEditor()
			if err != nil {
				return err
			}
			if !picked {
				continue
			}
		}
		return nil
	}
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// editText round-trips text through the editor. When the editor fails, what it
// saved comes back with the error.
func editText(text, pattern string) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	cmd := editorCommand(f.Name())
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	runErr := cmd.Run()
	b, err := os.ReadFile(f.Name())
	if runErr != nil {
		runErr = fmt.Errorf("editor %q: %w", editor(), runErr)
		if err != nil {
			runErr = fmt.Errorf("%w; and what it saved could not be read: %v", runErr, err)
		}
		return string(b), runErr
	}
	return string(b), err
}

// commit writes the section into CHANGELOG.md and commits only that file.
// The subject carries no Changelog: trailer, so it never lists itself.
func (n *releaseNotes) commit(next, since string) error {
	if err := os.WriteFile(n.path, []byte(cutChangelog(n.existing, n.section)), 0o644); err != nil {
		return err
	}
	from := "the start of the history"
	if since != "" {
		from = since
	}
	if _, err := git("add", "--", n.path); err != nil {
		return err
	}
	if _, err := git("commit", "--quiet", "-m", "CHANGELOG: cut "+next,
		"-m", "Written by `jat release` from the commit trailers since "+from+".", "--", n.path); err != nil {
		// Put the file back: the tree was clean on the way in.
		git("reset", "--quiet", "--", n.path)
		git("checkout", "--", n.path)
		if n.existing == "" {
			os.Remove(n.path)
		}
		return err
	}
	return nil
}

// tagMessage is "vX.Y.Z — date" and the entry, which the release workflow
// uses as the GitHub Release's body.
func (n *releaseNotes) tagMessage(next string) string {
	heading, body, _ := strings.Cut(n.section, "\n")
	title := strings.TrimSpace(strings.TrimPrefix(heading, "##"))
	if title == "" {
		title = next
	}
	return title + "\n\n" + strings.TrimSpace(body) + "\n"
}

// annotatedTag tags HEAD with message as it is: --cleanup=verbatim, because
// the default cleanup strips "### Added" as a comment.
func annotatedTag(tag, message string) error {
	f, err := os.CreateTemp("", "jat-tag-*.txt")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(message); err != nil {
		f.Close()
		return err
	}
	f.Close()
	_, err = git("tag", "-a", "--cleanup=verbatim", "-F", f.Name(), tag)
	return err
}
