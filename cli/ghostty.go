package cli

import (
	"archive/tar"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Ghostty reads up to four config files and says nothing when one overrides
// another, so a file can be received, land correctly and have no effect.

// ghosttyPaths is every config file Ghostty reads by default, in the order it
// loads them: where two set the same thing, the later file wins. The last two
// are macOS only. From loadDefaultFiles in Ghostty's src/config/Config.zig,
// the same in 1.3.1 and on main (2026-12-23).
var ghosttyPaths = []string{
	".config/ghostty/config",
	".config/ghostty/config.ghostty",
	ghosttyAppSupport + "config",
	ghosttyAppSupport + "config.ghostty",
}

const (
	ghosttyXDG        = ".config/ghostty/"
	ghosttyAppSupport = "Library/Application Support/com.mitchellh.ghostty/"
)

// hostOS is runtime.GOOS; a variable so tests can be either system.
var hostOS = runtime.GOOS

// ghosttyReads says whether Ghostty on this system reads rel at all.
func ghosttyReads(rel, goos string) bool {
	return slices.Contains(ghosttyPaths, rel) && (goos == "darwin" || !strings.HasPrefix(rel, ghosttyAppSupport))
}

// landingPath is where a bundled file belongs on this system. Ghostty's
// Application Support folder means nothing off macOS, so its files go to
// ~/.config/ghostty under the same name, unless the bundle has a file for
// that place already: then it stays put, and ghosttyNotes says so.
func landingPath(rel string, bundled []string, goos string) string {
	name, ok := strings.CutPrefix(rel, ghosttyAppSupport)
	if !ok || goos == "darwin" || !slices.Contains(ghosttyPaths, rel) || slices.Contains(bundled, ghosttyXDG+name) {
		return rel
	}
	return ghosttyXDG + name
}

// landing is one bundled file as it would arrive on this machine.
type landing struct {
	Rel  string
	Mode fs.FileMode
	Size int64
	R    io.Reader
	Kept []string // this machine's own blocks carried into it (blocks.go)
}

// maxStartupFile is more than any shell startup file: a bigger one is taken
// as it comes rather than read into memory.
const maxStartupFile = 1 << 20

// walkBundleHere is walkBundle with every file as it would land in home on
// this system: at its place here, with this machine's own blocks kept.
// Everything that compares, previews or writes a bundle's files uses it, so
// they cannot disagree. With home empty nothing is read from this machine.
func walkBundleHere(bundlePath, home string, fn func(landing) error) (Manifest, error) {
	var names []string
	if man, err := walkBundle(bundlePath, func(rel string, _ *tar.Header, _ io.Reader) error {
		names = append(names, rel)
		return nil
	}); err != nil {
		return man, err
	}
	return walkBundle(bundlePath, func(rel string, hdr *tar.Header, r io.Reader) error {
		l := landing{Rel: landingPath(rel, names, hostOS), Mode: hdr.FileInfo().Mode().Perm(), Size: hdr.Size, R: r}
		if home != "" && slices.Contains(startupFiles, l.Rel) && hdr.Size <= maxStartupFile {
			incoming, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			// Unreadable or not here: nothing to keep, and the comparison
			// that follows says so.
			if local, err := os.ReadFile(filepath.Join(home, l.Rel)); err == nil {
				incoming, l.Kept = keepLocal(l.Rel, incoming, local)
			}
			l.R, l.Size = bytes.NewReader(incoming), int64(len(incoming))
		}
		return fn(l)
	})
}

// ghosttyNotes says what would keep an incoming Ghostty config from taking
// effect here: a file already on this machine that Ghostty loads later, or a
// location this system's Ghostty never reads.
func ghosttyNotes(home string, it *bundleItem) []string {
	incoming := map[string]bool{}
	for _, f := range it.Files {
		incoming[f.Rel] = true
	}
	var out []string
	for i, rel := range ghosttyPaths {
		if !incoming[rel] {
			continue
		}
		if !ghosttyReads(rel, hostOS) {
			out = append(out, "Ghostty does not read "+rel+" on this system, and "+ghosttyXDG+filepath.Base(rel)+" comes from the same source: merge them by hand")
			continue
		}
		for _, later := range ghosttyPaths[i+1:] {
			if !incoming[later] && ghosttyReads(later, hostOS) && setsSomething(filepath.Join(home, filepath.FromSlash(later))) {
				out = append(out, "Ghostty also reads ~/"+later+", already here: where both set the same thing, that one wins")
			}
		}
	}
	return out
}

// setsSomething is false for a missing file and for one that is all comments,
// such as the starter file Ghostty writes itself: that overrides nothing.
func setsSomething(p string) bool {
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	for _, l := range splitLines(b) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return true
		}
	}
	return false
}

// ghosttyRival is another Ghostty config among a template's files, and which
// of the two wins where both set the same thing.
func ghosttyRival(rel string, files map[string]tplFile) (winner string, ok bool) {
	at := slices.Index(ghosttyPaths, rel)
	if at < 0 {
		return "", false
	}
	for i, p := range ghosttyPaths {
		if _, has := files[p]; has && i != at {
			return ghosttyPaths[max(i, at)], true
		}
	}
	return "", false
}
