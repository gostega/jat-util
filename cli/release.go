package cli

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// firstRelease is what a repo with no published releases starts at.
const firstRelease = "v0.1.0"

func cmdRelease(args []string) error {
	fs := flag.NewFlagSet("release", flag.ExitOnError)
	remote := fs.String("remote", "origin", "git remote to push the tag to")
	yes := fs.Bool("yes", false, "skip the confirmation prompt")
	repoFlag := fs.String("repo", "", "GitHub owner/name (default: read from the remote's URL)")
	show := fs.Bool("show", false, "print what would be committed, tagged and pushed, and do none of it")
	noChangelog := fs.Bool("no-changelog", false, "tag only: leave CHANGELOG.md alone")
	fs.Parse(flagsFirst(fs, args))

	bump := "patch"
	if fs.NArg() > 1 {
		return fmt.Errorf("usage: jat release [patch|minor|major] [--remote <name>] [--repo <owner/name>] [--no-changelog] [--yes] [--show]")
	}
	if fs.NArg() == 1 {
		bump = fs.Arg(0)
	}

	// Refuse anything but a clean, pushed main: a tag is public the moment it
	// lands, and pointing one at a commit nobody else has is not undoable.
	branch, err := git("branch", "--show-current")
	if err != nil {
		return err
	}
	if branch != "main" {
		return fmt.Errorf("releases are cut from main (currently on %q)", branch)
	}
	dirty, err := git("status", "--porcelain")
	if err != nil {
		return err
	}
	if dirty != "" {
		return fmt.Errorf("working tree has uncommitted changes — commit or stash first")
	}
	if err := headMatchesRemote(*remote, branch); err != nil {
		return err
	}

	// The repo being released is the one jat runs in, not jat's own: reading
	// jat-util's releases here once proposed tagging another repo with jat's
	// next version.
	repo := *repoFlag
	if repo == "" {
		url, err := git("remote", "get-url", *remote)
		if err != nil {
			return err
		}
		if repo, err = repoFromRemote(url); err != nil {
			return err
		}
	}
	// The version comes from the repo's own tags, checked against GitHub's
	// latest release; trusting either alone has picked the wrong one.
	if _, err := git("fetch", "--quiet", "--tags", *remote); err != nil {
		return err
	}
	tags, err := git("tag", "--list", "--merged", "HEAD")
	if err != nil {
		return err
	}
	released, err := latestReleaseTag(repo)
	if err != nil {
		return err
	}
	current, err := currentVersion(highestTag(strings.Split(tags, "\n")), released, repo)
	if err != nil {
		return err
	}

	var next string
	if current == "" {
		next = firstRelease
		fmt.Printf("No published releases yet — starting at %s\n", paintOut.version(next))
	} else {
		if next, err = bumpVersion(current, bump); err != nil {
			return err
		}
		fmt.Println(releaseLine(current, next, bump))
	}
	fmt.Printf("%s   %s\n%s %s\n\n", paintOut.dim("Repo:"), repo, paintOut.dim("Remote:"), *remote)

	commits, err := commitsSince(current)
	if err != nil {
		return err
	}
	if len(commits) == 0 {
		fmt.Println(paintOut.caution("No commits since the last release — this will tag the same commit again."))
	} else {
		fmt.Println(paintOut.bold(fmt.Sprintf("Commits to be released (%d):", len(commits))))
		for _, c := range commits {
			hash, subject, _ := strings.Cut(c, " ")
			fmt.Printf("  %s %s\n", paintOut.dim(hash), subject)
		}
	}
	fmt.Println()

	// The CHANGELOG section is drafted from the commit trailers, shown, and
	// committed on main just before the tag, so main, the tag and the notes
	// the tag carries go out in one push.
	var cl *releaseNotes
	if !*noChangelog {
		if cl, err = draftReleaseNotes(next, current); err != nil {
			return err
		}
		if !*show {
			if err := cl.settle(*yes); err != nil {
				return err
			}
		}
		// A feature bumps the minor, however small (semver): a patch release
		// whose notes add something is the wrong number. Caught here because
		// this is the first moment the notes and the bump are both known.
		if bump == "patch" && current != "" && addsFeatures(cl.section) {
			minor, err := bumpVersion(current, "minor")
			if err != nil {
				return err
			}
			wrong := fmt.Sprintf("the notes have an \"Added\" section, so this is a feature release: semver makes it %s, not the patch %s.", minor, next)
			if *show && cl.write {
				fmt.Println(paintOut.warning(wrong))
				fmt.Printf("Without --yes, jat offers to switch. To see that one: %s\n\n", paintOut.command("jat release minor --show"))
			} else if *yes || !cl.write {
				fmt.Fprintln(os.Stderr, paintErr.warning(wrong))
				if !cl.write {
					fmt.Fprintf(os.Stderr, "  %s already names %s, so it goes out as that; rename the section and run `jat release minor` to change it.\n\n", changelogFile, next)
				} else {
					fmt.Fprintln(os.Stderr, "  --yes keeps the number you asked for; run `jat release minor` for the other.")
					fmt.Fprintln(os.Stderr)
				}
			} else {
				fmt.Printf("%s\n\n", paintOut.warning(wrong))
				switchIt, err := askDefaultYes(paintOut.block(fmt.Sprintf("Release it as %s instead?", minor)))
				if err != nil {
					return err
				}
				if switchIt {
					cl.section = renameSection(cl.section, next, minor)
					next, bump = minor, "minor"
					fmt.Printf("\n%s\n\n", releaseLine(current, next, bump))
					cl.print()
				}
			}
		}
	}

	if *show {
		showRelease(cl, next, *remote, branch, *yes)
		return nil
	}

	if !*yes {
		what := fmt.Sprintf("Tag HEAD as %s and push to %s?", next, *remote)
		if cl != nil && cl.write {
			what = fmt.Sprintf("Commit the %s section, tag it %s and push both to %s?", changelogFile, next, *remote)
		}
		for {
			answer, err := ask(paintOut.bold(what), cl != nil && cl.write)
			if err != nil {
				return err
			}
			if answer == "e" {
				if err := cl.edit(); err != nil {
					return err
				}
				continue
			}
			if answer != "y" {
				return fmt.Errorf("aborted")
			}
			break
		}
	}

	// Belt and braces: whatever led here, never try to move an existing tag.
	if _, err := git("rev-parse", "-q", "--verify", "refs/tags/"+next); err == nil {
		return fmt.Errorf("tag %s already exists locally — the release list and your tags disagree; check `gh release list --repo %s`", next, repo)
	}

	// Undo whatever this run committed, so a failed release leaves main as it
	// found it. The tree was clean on the way in, so --keep loses nothing.
	committed := false
	undo := func(cause error) error {
		if !committed {
			return cause
		}
		if _, err := git("reset", "--quiet", "--keep", "HEAD~1"); err != nil {
			return fmt.Errorf("%w; and the %s commit could not be undone: %v", cause, changelogFile, err)
		}
		return fmt.Errorf("%w (the %s commit was undone)", cause, changelogFile)
	}

	message := "Release " + next + "\n"
	if cl != nil {
		if cl.write {
			if err := cl.commit(next, current); err != nil {
				return err
			}
			committed = true
		}
		message = cl.tagMessage(next)
	}
	if err := annotatedTag(next, message); err != nil {
		return undo(err)
	}
	// Atomic: main and the tag land together or not at all, so a tag never
	// points at a CHANGELOG commit the remote does not have.
	if _, err := git("push", "--atomic", *remote, "HEAD:refs/heads/"+branch, "refs/tags/"+next); err != nil {
		// Roll the local tag back so a retry isn't blocked by a tag that exists
		// here and nowhere else.
		if _, delErr := git("tag", "-d", next); delErr != nil {
			return undo(fmt.Errorf("push failed (%w) and the local tag %s could not be removed: %v", err, next, delErr))
		}
		return undo(fmt.Errorf("push failed, local tag rolled back: %w", err))
	}

	if committed {
		fmt.Printf("%s, with its %s section — the workflow builds and publishes the binaries.\n", paintOut.good("Released "+next), changelogFile)
	} else {
		fmt.Printf("%s — the workflow builds and publishes the binaries.\n", paintOut.good("Released "+next))
	}
	return nil
}

// releaseLine is what is being released: "Release v0.1.0 -> v0.2.0 (minor)".
func releaseLine(current, next, bump string) string {
	return fmt.Sprintf("%s %s -> %s (%s)", paintOut.bold("Release"), current, paintOut.version(next), bump)
}

// showRelease is the end of `jat release --show`: the steps a real run would
// take from here, and what would stop it first. The checks before this point
// are the real ones, so a repo that cannot be released has already said so.
func showRelease(cl *releaseNotes, next, remote, branch string, yes bool) {
	if cl != nil && len(cl.left) > 0 {
		fmt.Println(paintOut.caution(fmt.Sprintf("With --yes this would stop: %d commit(s) named above would be missing from the notes.", len(cl.left))))
		if yes {
			return
		}
	}
	if cl != nil && len(cl.gaps) > 0 {
		if yes {
			fmt.Println(paintOut.caution(fmt.Sprintf("The section is unfinished, and --yes writes its %s lines as they are.", gapMarker)))
		} else {
			fmt.Println(paintOut.caution("The section is unfinished, so it would open in your editor first."))
		}
	}
	if yes {
		fmt.Println(paintOut.bold("would run:"))
	} else {
		fmt.Println(paintOut.bold("would run, after asking:"))
	}
	run := func(cmd string) { fmt.Println("  " + paintOut.command(cmd)) }
	if cl != nil && cl.write {
		run(fmt.Sprintf("git commit -m \"CHANGELOG: cut %s\" -- %s", next, changelogFile))
	}
	run("git tag -a " + next)
	run(fmt.Sprintf("git push --atomic %s HEAD:refs/heads/%s refs/tags/%s", remote, branch, next))
	fmt.Println(paintOut.dim("nothing was committed, tagged or pushed"))
}

// headMatchesRemote fetches, then requires HEAD to be exactly the remote tip,
// so a release can't tag a commit that hasn't been pushed.
func headMatchesRemote(remote, branch string) error {
	if _, err := git("fetch", "--quiet", remote, branch); err != nil {
		return err
	}
	local, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	upstream, err := git("rev-parse", remote+"/"+branch)
	if err != nil {
		return err
	}
	if local != upstream {
		return fmt.Errorf("HEAD (%.7s) does not match %s/%s (%.7s) — push or pull first",
			local, remote, branch, upstream)
	}
	return nil
}

var semverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)`)

// releaseTagRe matches a promoted release tag; rc and other pre-release tags
// never set the base version.
var releaseTagRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// repoFromRemote turns a GitHub remote URL into owner/name.
func repoFromRemote(url string) (string, error) {
	m := regexp.MustCompile(`github\.com[:/]([^/]+/[^/]+?)(\.git)?/?$`).FindStringSubmatch(strings.TrimSpace(url))
	if m == nil {
		return "", fmt.Errorf("remote %q is not a GitHub repo — pass --repo owner/name", url)
	}
	return m[1], nil
}

// highestTag returns the highest vX.Y.Z tag, or "" when there is none.
func highestTag(tags []string) string {
	best, bestKey := "", ""
	for _, t := range tags {
		m := releaseTagRe.FindStringSubmatch(strings.TrimSpace(t))
		if m == nil {
			continue
		}
		if k := versionKey(m[0]); best == "" || k > bestKey {
			best, bestKey = m[0], k
		}
	}
	return best
}

// versionKey makes vX.Y.Z compare correctly as a string (v0.10.0 > v0.9.1).
// Anything that is not semver keys as "".
func versionKey(v string) string {
	m := semverRe.FindStringSubmatch(v)
	if m == nil {
		return ""
	}
	var k string
	for _, n := range m[1:4] {
		i, _ := strconv.Atoi(n)
		k += fmt.Sprintf("%09d", i)
	}
	return k
}

// currentVersion settles the base version from the highest release tag and
// GitHub's latest release. A tag with no release is fine (the release may
// have been made by hand, or its workflow skipped); a release the tags don't
// reach means the tags here are stale or the two have drifted, so refuse.
func currentVersion(tag, released, repo string) (string, error) {
	if released != "" && (tag == "" || versionKey(released) > versionKey(tag)) {
		return "", fmt.Errorf("the latest GitHub release of %s is %s but the highest version tag on HEAD is %q — fetch tags or check `gh release list --repo %s`", repo, released, tag, repo)
	}
	return tag, nil
}

func bumpVersion(current, bump string) (string, error) {
	m := semverRe.FindStringSubmatch(current)
	if m == nil {
		return "", fmt.Errorf("latest release %q is not semver (vX.Y.Z)", current)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])

	switch bump {
	case "major":
		major, minor, patch = major+1, 0, 0
	case "minor":
		minor, patch = minor+1, 0
	case "patch":
		patch++
	default:
		return "", fmt.Errorf("unknown bump %q (want patch, minor or major)", bump)
	}
	return fmt.Sprintf("v%d.%d.%d", major, minor, patch), nil
}

func commitsSince(tag string) ([]string, error) {
	spec := "HEAD"
	if tag != "" {
		spec = tag + "..HEAD"
	}
	out, err := git("log", "--oneline", spec)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// ask reads y, n or (when edit is offered) e. Anything else is no.
func ask(prompt string, edit bool) (string, error) {
	choices := "[y/N]"
	if edit {
		choices = "[y/N/e=edit]"
	}
	fmt.Printf("%s %s ", prompt, choices)
	line, err := stdinReader.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	switch a := strings.ToLower(strings.TrimSpace(line)); {
	case a == "y" || a == "yes":
		return "y", nil
	case edit && (a == "e" || a == "edit"):
		return "e", nil
	}
	return "n", nil
}

// askDefaultYes is ask with yes as the default: Enter, or y, is yes.
func askDefaultYes(prompt string) (bool, error) {
	fmt.Printf("%s [Y/n] ", prompt)
	line, err := stdinReader.ReadString('\n')
	if err != nil && line == "" {
		return false, err
	}
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "" || a == "y" || a == "yes", nil
}

// stdinReader is shared, so answers typed ahead are not lost between prompts.
var stdinReader = bufio.NewReader(os.Stdin)

func confirm(prompt string) (bool, error) {
	a, err := ask(prompt, false)
	return a == "y", err
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
