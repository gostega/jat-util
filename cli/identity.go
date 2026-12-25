package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A template made for someone else should not make them commit as you. Only
// git's own identity counts: the name, email and signing key under [user].

var (
	gitUserRe     = regexp.MustCompile(`(?i)^\s*\[\s*user\s*\]\s*(.*)$`)
	gitSectionRe  = regexp.MustCompile(`^\s*\[`)
	gitIdentityRe = regexp.MustCompile(`(?i)^\s*(name|email|signingkey)\s*(=|$)`)
)

// isGitConfig says whether rel is one of the files the git item carries.
func isGitConfig(rel string) bool { return coveredBy(rel, configs["git"].Paths) }

// withoutIdentity is a git config with the identity lines gone, and how many
// there were. A [user] heading left with nothing under it goes as well.
func withoutIdentity(data []byte) ([]byte, int) {
	var out []string
	n, inUser, heading := 0, false, -1
	drop := false // the last line was dropped and continues onto this one
	closeUser := func() {
		if heading >= 0 && strings.TrimSpace(strings.Join(out[heading+1:], "")) == "" {
			out = out[:heading]
		}
		heading = -1
	}
	for _, l := range splitLines(data) {
		if drop {
			drop = strings.HasSuffix(l, `\`)
			continue
		}
		if m := gitUserRe.FindStringSubmatch(l); m != nil {
			before := n
			closeUser()
			inUser = true
			if gitIdentityRe.MatchString(m[1]) { // [user] name = x, on one line
				n++
				drop = strings.HasSuffix(l, `\`)
				l = "[user]"
			}
			if n > before || strings.TrimSpace(m[1]) == "" {
				heading = len(out)
			}
			out = append(out, l)
			continue
		}
		if gitSectionRe.MatchString(l) {
			if n > 0 {
				closeUser()
			}
			inUser, heading = false, -1
		}
		if inUser && gitIdentityRe.MatchString(l) {
			n++
			drop = strings.HasSuffix(l, `\`)
			continue
		}
		out = append(out, l)
	}
	if n == 0 {
		return data, 0
	}
	closeUser()
	if len(out) == 0 {
		return nil, n
	}
	return []byte(strings.Join(out, "\n") + "\n"), n
}

// identityFiles is every git config on this machine that names who you are.
func identityFiles(home string) []string {
	var out []string
	for _, rel := range expandFiles(home, configs["git"].Paths) {
		b, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		if _, n := withoutIdentity(b); n > 0 {
			out = append(out, rel)
		}
	}
	return out
}
