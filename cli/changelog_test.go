package cli

import (
	"strings"
	"testing"
)

func TestAssembleSection(t *testing.T) {
	// Newest first, as git log gives them.
	commits := []trailerCommit{
		{Hash: "c3", Subject: "docs: tidy", Upgrades: nil},
		{Hash: "c2", Subject: "fix: thing", Changelog: "fixed", Note: "The thing works.", Upgrades: []string{"nothing to do"}},
		{Hash: "c1", Subject: "feat: widget", Changelog: "feat", Upgrades: []string{"Nothing to do"}},
		{Hash: "c0", Subject: "oops", Changelog: "chnaged"},
	}
	d := assembleSection("## v1.2.0 — 2026-12-23", "v1.1.0..HEAD", commits)
	if len(d.Gaps) != 0 {
		t.Fatalf("gaps: %v", d.Gaps)
	}
	for _, want := range []string{
		"## v1.2.0 — 2026-12-23\n\n### Added\n\n- feat: widget\n\n### Fixed\n\n- The thing works.\n\n",
		"### Chnaged\n\n- oops\n", // a typo shows up, it does not vanish
		"\nUpgrade: nothing to do\n",
	} {
		if !strings.Contains(d.Section, want) {
			t.Errorf("section missing %q:\n%s", want, d.Section)
		}
	}
	if strings.Contains(d.Section, "docs: tidy") {
		t.Error("a commit without a Changelog: trailer was listed")
	}
	if strings.Index(d.Section, "### Fixed") > strings.Index(d.Section, "### Chnaged") {
		t.Error("the five standard sections come before any other")
	}
}

func TestAssembleSectionUpgrades(t *testing.T) {
	entry := trailerCommit{Hash: "a", Subject: "x", Changelog: "added"}
	with := func(ups ...string) []trailerCommit {
		c := entry
		c.Upgrades = ups
		return []trailerCommit{c, {Hash: "b", Subject: "y", Upgrades: []string{"nothing to do"}}}
	}
	// A real step outranks "nothing to do" from another commit.
	d := assembleSection("## v1", "r", with("config change: set FOO"))
	if !strings.Contains(d.Section, "Upgrade: config change: set FOO\n") || len(d.Gaps) != 0 {
		t.Errorf("one real step:\n%s %v", d.Section, d.Gaps)
	}
	// Two different steps cannot be folded by a program.
	d = assembleSection("## v1", "r", with("manual step: a", "config change: b"))
	if len(d.Gaps) != 1 || !strings.Contains(d.Section, gapMarker) || !strings.Contains(d.Section, "  - config change: b") {
		t.Errorf("conflicting steps:\n%s %v", d.Section, d.Gaps)
	}
	// Silence is not "nothing to do".
	d = assembleSection("## v1", "r", []trailerCommit{entry})
	if len(d.Gaps) != 1 || strings.Contains(d.Section, "\nUpgrade:") {
		t.Errorf("no upgrade line:\n%s %v", d.Section, d.Gaps)
	}
	// No entries at all is a gap of its own.
	d = assembleSection("## v1", "r", []trailerCommit{{Hash: "z", Subject: "z", Upgrades: []string{"nothing to do"}}})
	if len(d.Gaps) != 1 || !strings.Contains(d.Section, "no commit in r carries") {
		t.Errorf("no entries:\n%s %v", d.Section, d.Gaps)
	}
	if got := gapsIn(d.Section); len(got) != 1 {
		t.Errorf("gapsIn found %v", got)
	}
}

func TestCutChangelog(t *testing.T) {
	section := "## v0.3.0 — 2026-12-23\n\n### Added\n\n- c\n\nUpgrade: nothing to do\n"
	old := "# Changelog\n\nIntro.\n\n## v0.2.0 — 2026-12-01\n\n- b\n\n## v0.1.0 — 2026-11-01\n\n- a\n"
	got := cutChangelog(old, section)
	want := "# Changelog\n\nIntro.\n\n" + section + "\n## v0.2.0 — 2026-12-01\n\n- b\n\n## v0.1.0 — 2026-11-01\n\n- a\n"
	if got != want {
		t.Errorf("above the newest release:\n%s\nwant:\n%s", got, want)
	}

	withUnreleased := "# Changelog\n\n## Unreleased\n\n- by hand\n\n## v0.2.0\n\n- b\n"
	got = cutChangelog(withUnreleased, section)
	if strings.Contains(got, "Unreleased") || !strings.Contains(got, section+"\n## v0.2.0\n") {
		t.Errorf("replacing Unreleased:\n%s", got)
	}

	got = cutChangelog("", section)
	if !strings.HasPrefix(got, "# Changelog\n") || !strings.HasSuffix(got, section) {
		t.Errorf("new file:\n%s", got)
	}
	if got := cutChangelog("# Changelog\n\nNothing yet.\n", section); !strings.HasSuffix(got, "Nothing yet.\n\n"+section) {
		t.Errorf("no sections yet:\n%s", got)
	}
}

func TestChangelogBlock(t *testing.T) {
	c := "# C\n\n## v0.10.0 — x\n\n- ten\n\n## v0.1.0 — y\n\n- one\n"
	if got := changelogBlock(c, "v0.1.0"); got != "## v0.1.0 — y\n\n- one\n" {
		t.Errorf("v0.1.0: %q", got)
	}
	if got := changelogBlock(c, "v0.1"); got != "" {
		t.Errorf("a version is a word, not a prefix: %q", got)
	}
}

func TestTagMessage(t *testing.T) {
	n := &releaseNotes{section: "## v0.3.0 — 2026-12-23\n\n### Added\n\n- c\n\nUpgrade: nothing to do\n"}
	if got := n.tagMessage("v0.3.0"); got != "v0.3.0 — 2026-12-23\n\n### Added\n\n- c\n\nUpgrade: nothing to do\n" {
		t.Errorf("tag message: %q", got)
	}
}

func TestAddsFeatures(t *testing.T) {
	for section, want := range map[string]bool{
		"## v1\n\n### Added\n\n- a thing\n\nUpgrade: nothing to do\n": true,
		"## v1\n\n### Fixed\n\n- a bug\n\nUpgrade: nothing to do\n":   false,
		"## v1\n\n### Added\n\n### Fixed\n\n- a bug\n":                false, // an empty heading adds nothing
		"## v1\n\n- Added a thing, said in a fix's words\n":           false,
	} {
		if got := addsFeatures(section); got != want {
			t.Errorf("addsFeatures(%q) = %v", section, got)
		}
	}
}

func TestRenameSection(t *testing.T) {
	s := "## v0.9.2 — 2026-12-23\n\n- mentions v0.9.2 in passing\n"
	if got := renameSection(s, "v0.9.2", "v0.10.0"); got != "## v0.10.0 — 2026-12-23\n\n- mentions v0.9.2 in passing\n" {
		t.Errorf("renameSection: %q", got)
	}
}
