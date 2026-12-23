package main

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Everything here that a stranger reads is written for someone who has only
// this repository. A sentence meant for the maintainer's own machines, such as
// a private host, a home folder or a name, errors nowhere and helps nobody.
//
// Checked: every Markdown file, and everything in examples/ and
// cli/templates/, which ship to users. A new file is checked until someone
// adds it to the internal list, which is the safe way round.
var internalDocs = []string{"AGENTS.md", "CLAUDE.md", "CLAUDE.local.md"}

type docRule struct {
	re  *regexp.Regexp
	why string
}

// Leaks by their shape, whoever's machine it is. These run everywhere.
// "Vault" is not one of them here: password-manager vaults are a feature.
var shapeRules = []docRule{
	{regexp.MustCompile(`(?i)\.ts\.net\b`), "names a host on a private network"},
	{regexp.MustCompile(`\b(10\.\d{1,3}|192\.168|172\.(1[6-9]|2\d|3[01])|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7]))\.\d{1,3}\.\d{1,3}\b`), "is a private network address"},
	{regexp.MustCompile(`(/home|/Users)/[a-z][\w.-]*`), "is a path in someone's home folder; write ~ or $HOME"},
}

// Leaks that are leaks only because of who wrote them. Listing those here
// would publish them, so they are read from outside the repository:
// $PRIVATE_DOC_TERMS, else ~/.config/private-doc-terms. One RE2 expression
// per line, # for comments. It is data: nothing in it is executed.
func privateRules(t *testing.T, path string) []docRule {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		t.Skip("no private term list (PRIVATE_DOC_TERMS or ~/.config/private-doc-terms): only the shape rules ran")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rules, bad := parseRules(bufio.NewScanner(f))
	if bad != "" {
		t.Fatalf("private term list: %s", bad)
	}
	if len(rules) == 0 {
		t.Fatal("the private term list is empty, so it checks nothing")
	}
	return rules
}

func parseRules(sc *bufio.Scanner) (rules []docRule, bad string) {
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		re, err := regexp.Compile(l)
		if err != nil {
			return nil, err.Error()
		}
		rules = append(rules, docRule{re, "is on the private term list"})
	}
	if err := sc.Err(); err != nil {
		return nil, err.Error()
	}
	return rules, ""
}

func readerFacing(rel string) bool {
	if slices.Contains(internalDocs, rel) {
		return false
	}
	return strings.HasSuffix(rel, ".md") || strings.HasPrefix(rel, "examples/") || strings.HasPrefix(rel, "cli/templates/")
}

// docLeaks checks every reader-facing file under root. checked is how many
// there were: a walk that found nothing would pass and prove nothing.
func docLeaks(root string, rules []docRule) (leaks []string, checked int, err error) {
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			// backlog is untracked, and a link out of the repo on some machines.
			if rel == ".git" || rel == "backlog" || rel == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !readerFacing(rel) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		checked++
		for i, line := range strings.Split(string(b), "\n") {
			for _, r := range rules {
				if m := r.re.FindString(line); m != "" {
					leaks = append(leaks, rel+":"+strconv.Itoa(i+1)+": "+m+" "+r.why)
				}
			}
		}
		return nil
	})
	return leaks, checked, err
}

func checkDocs(t *testing.T, rules []docRule) {
	t.Helper()
	leaks, checked, err := docLeaks(".", rules)
	if err != nil {
		t.Fatal(err)
	}
	if checked < 6 {
		t.Fatalf("checked only %d files: the walk is not finding them", checked)
	}
	for _, l := range leaks {
		t.Error(l)
	}
}

func TestDocsPointNowherePrivate(t *testing.T) { checkDocs(t, shapeRules) }

func TestDocsCarryNoPrivateTerm(t *testing.T) {
	path := os.Getenv("PRIVATE_DOC_TERMS")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Skip("no home folder, so no private term list")
		}
		path = filepath.Join(home, ".config", "private-doc-terms")
	}
	checkDocs(t, privateRules(t, path))
}

// The guard itself, on planted leaks: one of each kind, in a file nobody
// listed, and none reported from an internal one or from honest text.
func TestDocGuardCatchesPlantedLeaks(t *testing.T) {
	root := t.TempDir()
	plant := func(rel, body string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plant("docs/new.md", "see box.tail1234.ts.net\nor 100.101.2.3\nor 192.168.1.4\nin /home/sam/x\nask Zebedee\n")
	plant("examples/a/config", "path = /Users/sam/bin\n")
	plant("AGENTS.md", "box.tail1234.ts.net\n")
	plant("README.md", "version 10.2.1, your vault, ~/x, $HOME/y, 8.8.8.8, https://example.com/home\n")
	private, bad := parseRules(bufio.NewScanner(strings.NewReader("# people\n\n\\bZebedee\\b\n")))
	if bad != "" || len(private) != 1 {
		t.Fatalf("rules %v, %s", private, bad)
	}
	leaks, checked, err := docLeaks(root, append(slices.Clone(shapeRules), private...))
	if err != nil || checked != 3 {
		t.Fatalf("checked %d, err %v", checked, err)
	}
	var where []string
	for _, l := range leaks {
		where = append(where, strings.Join(strings.SplitN(l, ":", 3)[:2], ":"))
	}
	want := []string{"docs/new.md:1", "docs/new.md:2", "docs/new.md:3", "docs/new.md:4", "docs/new.md:5", "examples/a/config:1"}
	if !slices.Equal(where, want) {
		t.Errorf("got  %q\nwant %q", leaks, want)
	}
	if _, bad := parseRules(bufio.NewScanner(strings.NewReader("(unclosed\n"))); bad == "" {
		t.Error("a malformed expression passed")
	}
}
