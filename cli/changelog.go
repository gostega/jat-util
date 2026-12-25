package cli

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// A release's CHANGELOG.md section is assembled from commit trailers, never
// harvested from the whole log: a commit opts in with a `Changelog:` trailer,
// may override its subject with `Release-Note:`, and states what a promotion
// must do with `Upgrade:`. Git parses only a message's last paragraph as
// trailers, so a trailer written as a paragraph of its own is prose that looks
// like one; draftChangelog reports those rather than silently dropping them.
//
// Everything here is local git: no network, no gh, no helper script, so
// `jat changelog` and the draft `jat release` shows work anywhere jat does.

// gapMarker starts every line that stands in for something the trailers did
// not say. `jat release` will not release interactively while one is left,
// and with --yes it writes them into CHANGELOG.md where they stay visible.
const gapMarker = "TODO(jat):"

// changelogFile is where the sections go, at the repo root.
const changelogFile = "CHANGELOG.md"

const changelogPreamble = `# Changelog

Newest first, one section per release. Entries come from commit trailers
(` + "`Changelog:`, `Release-Note:`, `Upgrade:`" + `), which ` + "`jat release`" + ` assembles.
Every entry ends with an ` + "`Upgrade:`" + ` line, even when it is "nothing to do".
`

// trailerCommit is one commit's subject and the trailers git parsed from it.
type trailerCommit struct {
	Hash, Subject string
	Changelog     string
	Note          string
	Upgrades      []string
	// Misplaced: the message writes a trailer that git did not parse as one,
	// so what it says is missing from the notes.
	Misplaced bool
}

// changelogDraft is a section ready to show, edit and write.
type changelogDraft struct {
	Section   string   // starts with its "## " heading
	Gaps      []string // what the trailers left unsaid; each is a gapMarker line too
	Misplaced []string // "hash subject" of commits whose trailers git ignored
}

var trailerTextRe = regexp.MustCompile(`(?m)^\s*(Changelog|Release-Note|Upgrade):`)

// misplacedTrailer says whether body writes a trailer that is not among the
// ones git parsed. Each is looked for on its own, because one can be parsed
// and another lost: an `Upgrade:` a paragraph above a good `Changelog:` would
// otherwise vanish, and the notes could say there is nothing to do. When git
// parsed some, only an unindented line counts, so quoting one is not a slip.
func misplacedTrailer(body string, c trailerCommit) bool {
	parsed := map[string]bool{"Changelog": c.Changelog != "", "Release-Note": c.Note != "", "Upgrade": len(c.Upgrades) > 0}
	some := parsed["Changelog"] || parsed["Release-Note"] || parsed["Upgrade"]
	for _, m := range trailerTextRe.FindAllStringSubmatch(body, -1) {
		if !some || !parsed[m[1]] && strings.HasPrefix(strings.TrimLeft(m[0], "\n"), m[1]) {
			return true
		}
	}
	return false
}

// readTrailerCommits reads rangeSpec's non-merge commits, newest first.
func readTrailerCommits(rangeSpec string) ([]trailerCommit, error) {
	const f, r = "\x1f", "\x1e"
	format := strings.Join([]string{
		"%h", "%s",
		"%(trailers:key=Changelog,valueonly,separator=%x2c)",
		"%(trailers:key=Release-Note,valueonly,separator=%x20)",
		"%(trailers:key=Upgrade,valueonly,separator=%x1d)",
		"%B",
	}, "%x1f") + "%x1e"
	out, err := git("log", "--no-merges", "--format="+format, rangeSpec)
	if err != nil {
		return nil, err
	}
	var commits []trailerCommit
	for _, rec := range strings.Split(out, r) {
		fields := strings.Split(strings.TrimLeft(rec, "\n"), f)
		if len(fields) < 6 {
			continue
		}
		c := trailerCommit{
			Hash:      fields[0],
			Subject:   fields[1],
			Changelog: strings.ToLower(strings.TrimSpace(fields[2])),
			Note:      strings.TrimSpace(fields[3]),
		}
		for _, u := range strings.Split(fields[4], "\x1d") {
			if u = strings.TrimSpace(u); u != "" {
				c.Upgrades = append(c.Upgrades, u)
			}
		}
		c.Misplaced = misplacedTrailer(fields[5], c)
		commits = append(commits, c)
	}
	return commits, nil
}

// changelogSections are Keep a Changelog's five, in its order.
var changelogSections = []string{"Added", "Changed", "Fixed", "Removed", "Security"}

// sectionFor maps a Changelog: value onto a section. Anything unrecognised
// passes through capitalised, so a typo shows up instead of vanishing.
func sectionFor(v string) string {
	switch v {
	case "add", "added", "feat", "feature", "new":
		return "Added"
	case "change", "changed", "improve", "improved":
		return "Changed"
	case "fix", "fixed", "bug", "bugfix":
		return "Fixed"
	case "remove", "removed", "drop":
		return "Removed"
	case "security", "sec":
		return "Security"
	}
	return strings.ToUpper(v[:1]) + v[1:]
}

// assembleSection builds a section from commits. what names the range in gap
// lines ("v0.8.0..HEAD").
func assembleSection(heading, what string, commits []trailerCommit) changelogDraft {
	d := changelogDraft{}
	lines := map[string][]string{}
	var extra []string
	var upgrades []string
	// Oldest first reads in the order things happened.
	for i := len(commits) - 1; i >= 0; i-- {
		c := commits[i]
		if c.Misplaced {
			d.Misplaced = append(d.Misplaced, c.Hash+" "+c.Subject)
		}
		for _, u := range c.Upgrades {
			if !slices.ContainsFunc(upgrades, func(s string) bool { return strings.EqualFold(s, u) }) {
				upgrades = append(upgrades, u)
			}
		}
		if c.Changelog == "" {
			continue
		}
		sec := sectionFor(strings.SplitN(c.Changelog, ",", 2)[0])
		if _, ok := lines[sec]; !ok && !slices.Contains(changelogSections, sec) {
			extra = append(extra, sec)
		}
		text := c.Note
		if text == "" {
			text = c.Subject
		}
		lines[sec] = append(lines[sec], "- "+text)
	}

	var b strings.Builder
	b.WriteString(heading + "\n\n")
	gap := func(msg string) {
		d.Gaps = append(d.Gaps, msg)
		b.WriteString(gapMarker + " " + msg + "\n\n")
	}
	if len(lines) == 0 {
		gap(fmt.Sprintf("no commit in %s carries a `Changelog:` trailer. Say what this release changes for a user.", what))
	}
	for _, sec := range append(slices.Clone(changelogSections), extra...) {
		if len(lines[sec]) == 0 {
			continue
		}
		b.WriteString("### " + sec + "\n\n" + strings.Join(lines[sec], "\n") + "\n\n")
	}

	// "nothing to do" only says something when nothing else does.
	var real []string
	for _, u := range upgrades {
		if !nothingToDo(u) {
			real = append(real, u)
		}
	}
	switch {
	case len(upgrades) == 0:
		gap(fmt.Sprintf("no commit in %s declares an `Upgrade:` line, which is not the same as there being nothing to do. Replace this with `Upgrade: …`.", what))
	case len(real) == 0:
		b.WriteString("Upgrade: nothing to do\n")
	case len(real) == 1:
		b.WriteString("Upgrade: " + real[0] + "\n")
	default:
		gap("the commits declare different upgrade steps. Fold them into one `Upgrade:` line:\n  - " + strings.Join(real, "\n  - "))
	}
	d.Section = strings.TrimRight(b.String(), "\n") + "\n"
	return d
}

// nothingToDo says whether an Upgrade: line's text asks for nothing.
func nothingToDo(upgrade string) bool {
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(upgrade), "."), "nothing to do")
}

// gapsIn lists the gap lines still in an (edited) section.
func gapsIn(section string) []string {
	var gaps []string
	for _, l := range strings.Split(section, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), gapMarker) {
			gaps = append(gaps, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), gapMarker)))
		}
	}
	return gaps
}

// changelogBlocks splits a CHANGELOG into its preamble and its "## " blocks,
// each block running from its heading to the next.
func changelogBlocks(content string) (preamble string, blocks []string) {
	lines := strings.SplitAfter(content, "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "## ") {
			if start < 0 {
				preamble = strings.Join(lines[:i], "")
			} else {
				blocks = append(blocks, strings.Join(lines[start:i], ""))
			}
			start = i
		}
	}
	if start < 0 {
		return content, nil
	}
	return preamble, append(blocks, strings.Join(lines[start:], ""))
}

// blockVersion is the first word after "## ": a version, or "Unreleased".
func blockVersion(block string) string {
	f := strings.Fields(strings.SplitN(block, "\n", 2)[0])
	if len(f) < 2 {
		return ""
	}
	return f[1]
}

// changelogBlock returns the block whose heading names version, or "".
// Compared as a word, never as a pattern: a version's dots are literal.
func changelogBlock(content, version string) string {
	_, blocks := changelogBlocks(content)
	for _, b := range blocks {
		if strings.EqualFold(blockVersion(b), version) {
			return strings.TrimRight(b, "\n") + "\n"
		}
	}
	return ""
}

// cutChangelog puts section into content: in place of "## Unreleased" if
// there is one, else above the newest release, else after the preamble. A
// new file gets a preamble.
func cutChangelog(content, section string) string {
	if strings.TrimSpace(content) == "" {
		content = changelogPreamble
	}
	preamble, blocks := changelogBlocks(content)
	section = strings.TrimRight(section, "\n") + "\n\n"
	var out []string
	placed := false
	for _, b := range blocks {
		switch {
		case !placed && strings.EqualFold(blockVersion(b), "Unreleased"):
			out = append(out, section)
			placed = true
		case !placed:
			out = append(out, section, b)
			placed = true
		default:
			out = append(out, b)
		}
	}
	if !placed {
		out = append(out, section)
	}
	preamble = strings.TrimRight(preamble, "\n") + "\n\n"
	return strings.TrimRight(preamble+strings.Join(out, ""), "\n") + "\n"
}

// draftChangelog drafts the section for heading. A hand-written
// "## Unreleased" block in CHANGELOG.md wins over the trailers, since someone
// wrote it on purpose; it is renamed, and only a missing Upgrade: line counts
// as a gap. Nothing is assembled from trailers then, so none can be left out
// and none is reported. Otherwise the section comes from the trailers in
// since..HEAD.
func draftChangelog(existing, heading, since string) (changelogDraft, error) {
	rangeSpec, what := "HEAD", "the history"
	if since != "" {
		rangeSpec, what = since+"..HEAD", since+"..HEAD"
	}
	_, body, _ := strings.Cut(changelogBlock(existing, "Unreleased"), "\n")
	if strings.TrimSpace(body) != "" {
		section := heading + "\n" + body
		d := changelogDraft{Section: strings.TrimRight(section, "\n") + "\n"}
		if !regexp.MustCompile(`(?m)^Upgrade:`).MatchString(section) {
			msg := "the `## Unreleased` section has no `Upgrade:` line. Replace this with `Upgrade: …`."
			d.Gaps = append(d.Gaps, msg)
			d.Section += "\n" + gapMarker + " " + msg + "\n"
		}
		return d, nil
	}
	commits, err := readTrailerCommits(rangeSpec)
	if err != nil {
		return changelogDraft{}, err
	}
	return assembleSection(heading, what, commits), nil
}

// lastRelease is the highest vX.Y.Z tag reachable from HEAD, or "".
func lastRelease() (string, error) {
	tags, err := git("tag", "--list", "--merged", "HEAD")
	if err != nil {
		return "", err
	}
	return highestTag(strings.Split(tags, "\n")), nil
}

func warnMisplaced(misplaced []string) {
	if len(misplaced) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, paintErr.warning("these commits write a trailer that git does not parse as one:"))
	for _, m := range misplaced {
		fmt.Fprintln(os.Stderr, "  "+m)
	}
	fmt.Fprintln(os.Stderr, "  Git reads only a message's last paragraph as trailers. A blank line above\n"+
		"  Changelog:/Release-Note:/Upgrade: makes them prose, so what they say is left out above.")
}

// cmdChangelog prints the next release's section, from the last release (or
// the range given) to HEAD. It reads git and CHANGELOG.md and writes nothing.
func cmdChangelog(args []string) error {
	fs := flag.NewFlagSet("changelog", flag.ExitOnError)
	heading := fs.String("heading", "Unreleased", "what the section's heading names")
	fs.Parse(flagsFirst(fs, args))
	if fs.NArg() > 1 {
		return fmt.Errorf("usage: jat changelog [<since-tag>] [--heading <text>]")
	}
	since := fs.Arg(0)
	if since == "" {
		var err error
		if since, err = lastRelease(); err != nil {
			return err
		}
	}
	existing, _ := os.ReadFile(changelogFile)
	d, err := draftChangelog(string(existing), "## "+*heading, since)
	if err != nil {
		return err
	}
	fmt.Print(paintOut.notes(d.Section))
	if len(d.Misplaced) > 0 {
		fmt.Fprintln(os.Stderr)
	}
	warnMisplaced(d.Misplaced)
	return nil
}

// addsFeatures reports whether a section lists anything under "### Added":
// something a user can do that they could not before.
func addsFeatures(section string) bool {
	in := false
	for _, l := range strings.Split(section, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "### ") {
			in = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(t, "###")), "Added")
			continue
		}
		if in && strings.HasPrefix(t, "- ") {
			return true
		}
	}
	return false
}

// renameSection changes the version in a section's "## " heading only.
func renameSection(section, from, to string) string {
	heading, rest, _ := strings.Cut(section, "\n")
	f := strings.Fields(heading)
	if len(f) >= 2 && f[0] == "##" && f[1] == from {
		heading = strings.Replace(heading, from, to, 1)
	}
	return heading + "\n" + rest
}
