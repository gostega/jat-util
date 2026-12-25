package cli

import (
	"regexp"
	"slices"
	"strings"
)

// Some lines in a shell startup file belong to the machine, not to the person:
// the PATH line jat's own install added, fnm's, a block a company's standard
// build or conda put there between markers. Receiving another machine's file
// must not take them away, or following the README in order undoes its own
// first step. So they are carried over to the end of the incoming file.

// startupFiles are the only files this applies to.
var startupFiles = []string{".bashrc", ".bash_profile", ".bash_aliases", ".zshrc", ".zprofile"}

// localBlock is a run of lines that this machine's copy has for itself.
type localBlock struct {
	Name  string // for messages
	Lines []string
	in    func(incoming []string) bool // the incoming file has it already
}

var (
	blockStartRe = regexp.MustCompile(`^\s*#\s*>>>\s*(.+?)\s*(?:>>>)?\s*$`)
	blockEndRe   = regexp.MustCompile(`^\s*#\s*<<<\s*(.+?)\s*(?:<<<)?\s*$`)
	jatLineRe    = regexp.MustCompile(`^# added by (jat .+?)\s*$`)
)

// localBlocks finds them, in file order. A start marker with no end is left
// alone: there is no telling where it was meant to stop.
func localBlocks(lines []string) []localBlock {
	var out []localBlock
	hasLine := func(want string) func([]string) bool {
		return func(in []string) bool {
			return slices.ContainsFunc(in, func(l string) bool { return strings.TrimSpace(l) == strings.TrimSpace(want) })
		}
	}
	for i := 0; i < len(lines); i++ {
		if m := blockStartRe.FindStringSubmatch(lines[i]); m != nil {
			end := slices.IndexFunc(lines[i+1:], func(l string) bool {
				e := blockEndRe.FindStringSubmatch(l)
				return e != nil && e[1] == m[1]
			})
			if end < 0 {
				continue
			}
			out = append(out, localBlock{Name: `the "` + m[1] + `" block`, Lines: lines[i : i+end+2],
				in: func(in []string) bool {
					return slices.ContainsFunc(in, func(l string) bool {
						s := blockStartRe.FindStringSubmatch(l)
						return s != nil && s[1] == m[1]
					})
				}})
			i += end + 1
			continue
		}
		if i+1 >= len(lines) {
			break
		}
		next := lines[i+1]
		if m := jatLineRe.FindStringSubmatch(lines[i]); m != nil && strings.TrimSpace(next) != "" {
			out = append(out, localBlock{Name: "the line from `" + m[1] + "`", Lines: lines[i : i+2], in: hasLine(next)})
			i++
			continue
		}
		// fnm's installer: "# fnm", FNM_PATH="…", then an if that ends in fi.
		if strings.TrimSpace(lines[i]) == "# fnm" && strings.HasPrefix(next, "FNM_PATH=") {
			if end := slices.Index(lines[i+1:], "fi"); end >= 0 {
				out = append(out, localBlock{Name: "fnm's lines", Lines: lines[i : i+end+2], in: hasLine(next)})
				i += end + 1
			}
		}
	}
	return out
}

// keepLocal is incoming with this machine's own blocks added at the end, and
// the names of the ones that were. A block the incoming file has too is not
// touched: that file was chosen, so its version is the one that lands.
func keepLocal(rel string, incoming, local []byte) ([]byte, []string) {
	if !slices.Contains(startupFiles, rel) || isBinary(incoming) || isBinary(local) {
		return incoming, nil
	}
	in := splitLines(incoming)
	var kept []string
	out := strings.TrimRight(string(incoming), "\n")
	for _, b := range localBlocks(splitLines(local)) {
		if b.in(in) {
			continue
		}
		kept = append(kept, b.Name)
		out += "\n\n" + strings.Join(b.Lines, "\n")
	}
	if len(kept) == 0 {
		return incoming, nil
	}
	return []byte(strings.TrimLeft(out, "\n") + "\n"), kept
}
