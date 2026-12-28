package cli

import (
	"os"
	"path/filepath"
	"slices"
)

// An installer puts its tool in a directory of its own and adds that to a
// shell rc file, which only a new terminal reads. jat is still running with
// the PATH it was started with, so without help the next step of the same
// run cannot find what the last one installed.

// toolDirs is where a tool lands when its installer relies on a new terminal
// to find it. Only tools that others are installed with, or that jat runs
// itself, are here. A variable so tests never depend on what this machine has.
var toolDirs = func(name string) []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	// fnm's own order: an existing ~/.fnm wins, then the data directory.
	fnm := []string{
		filepath.Join(home, ".fnm"),
		filepath.Join(data, "fnm"),
		filepath.Join(home, "Library", "Application Support", "fnm"),
	}
	if d := os.Getenv("FNM_DIR"); d != "" {
		fnm = append([]string{d}, fnm...)
	}
	switch name {
	case "homebrew":
		if p := os.Getenv("HOMEBREW_PREFIX"); p != "" {
			return []string{filepath.Join(p, "bin")}
		}
		return []string{"/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin"}
	case "fnm":
		return fnm
	case "mise", "act", "awscli", "bw", "screen-cam", "yq":
		return []string{filepath.Join(home, ".local", "bin")}
	case "node":
		var dirs []string
		for _, d := range fnm {
			dirs = append(dirs, filepath.Join(d, "aliases", "default", "bin"))
		}
		return append(dirs, filepath.Join(data, "mise", "shims"))
	case "pnpm", "ruby":
		return []string{filepath.Join(data, "mise", "shims")}
	}
	return nil
}

// offPath is the directory holding a tool that is installed but not on PATH,
// or "" when it is on PATH or not here at all.
func offPath(tbl map[string]Tool, name string) string {
	bin := toolBin(tbl, name)
	if _, err := lookPath(bin); err == nil {
		return ""
	}
	for _, d := range toolDirs(name) {
		if st, err := os.Stat(filepath.Join(d, bin)); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return d
		}
	}
	return ""
}

// reach puts an installed tool on this process's PATH, first, which is where
// its own rc line will put it in the next terminal. Nothing on disk changes.
func reach(tbl map[string]Tool, name string) {
	d := offPath(tbl, name)
	path := os.Getenv("PATH")
	if d == "" || slices.Contains(filepath.SplitList(path), d) {
		return
	}
	if path != "" {
		d += string(os.PathListSeparator) + path
	}
	os.Setenv("PATH", d)
}
