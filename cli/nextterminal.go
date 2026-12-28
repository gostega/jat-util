package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// What an installer leaves undone. Some only print the line a shell startup
// file needs (mise), some assume ~/.local/bin is on PATH, and one installs a
// program that then cannot start (node, without libatomic1). Each looks like
// success here and fails later, in another window, so jat finishes the job or
// says that it is not done.

// startPath is the PATH jat was started with, before reach changes it: the
// nearest thing to what a new terminal will have.
var startPath = os.Getenv("PATH")

// localBinTools are put in ~/.local/bin by their curlscript, which is on PATH
// on Debian only if it existed at login, and never on a stock Mac.
var localBinTools = []string{"act", "awscli", "bw", "screen-cam", "yq"}

// startupLine is the line rc needs for a new terminal to find what method
// just installed, or "" when it is there already or none is needed.
func startupLine(tbl map[string]Tool, name, method, profile, home, rc string) string {
	b, _ := os.ReadFile(rc)
	has := func(s string) bool { return strings.Contains(string(b), s) }
	path := filepath.SplitList(startPath)
	switch {
	case name == "mise" || method == "mise":
		shims := slices.ContainsFunc(path, func(d string) bool { return strings.HasSuffix(d, "/mise/shims") })
		if shims || has("mise activate") || has("mise/shims") || has(`mise" activate`) {
			return ""
		}
		mise := misePath(tbl, profile, home)
		switch filepath.Base(rc) {
		case "config.fish":
			return mise + " activate fish | source"
		case ".zshrc":
			return `eval "$(` + mise + ` activate zsh)"`
		}
		return `eval "$(` + mise + ` activate bash)"`
	case method == "curlscript" && slices.Contains(localBinTools, name):
		dir := filepath.Join(home, ".local", "bin")
		if slices.Contains(path, dir) || has(".local/bin") {
			return ""
		}
		return pathLine(dir, rc)
	}
	return ""
}

// misePath is how a startup file should call mise: by its full path, since
// nothing says its directory is on PATH by then.
func misePath(tbl map[string]Tool, profile, home string) string {
	p := filepath.Join(home, ".local", "bin", "mise")
	if d := offPath(tbl, "mise"); d != "" {
		p = filepath.Join(d, "mise")
	} else if found, err := lookPath("mise"); err == nil && filepath.IsAbs(found) {
		p = found
	} else if m, _, err := resolve(tbl["mise"], profile, ""); err == nil && m == "brew" {
		return "mise" // not here yet, and Homebrew's own line puts it on PATH
	}
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
		p = "$HOME/" + rest
	}
	if strings.Contains(p, " ") {
		p = `"` + p + `"`
	}
	return p
}

// startupChange is startupLine for this person's shell, with the file it
// would go in; both are "" when there is nothing to add.
func startupChange(tbl map[string]Tool, name, method, profile string) (rc, line string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	rc = rcFile(home)
	if line = startupLine(tbl, name, method, profile, home, rc); line == "" {
		return "", ""
	}
	return rc, line
}

// finishInstall runs after an install command has succeeded. An error means
// the tool is here but cannot be used.
func finishInstall(tbl map[string]Tool, name, method, profile string) error {
	reach(tbl, name)
	if rc, line := startupChange(tbl, name, method, profile); line != "" {
		if err := appendNoted(rc, "# added by jat install "+name, line); err != nil {
			fmt.Printf("  could not add to %s (%v). New terminals need this line:\n    %s\n", rc, err, line)
		} else {
			fmt.Printf("  added to %s, so new terminals find it:\n    %s\n", rc, line)
		}
	}
	if tbl[name].Starts {
		if err := starts(toolPath(tbl, name)); err != nil {
			if errors.Is(err, exec.ErrNotFound) { // `curl … | sh` succeeds when the download fails
				return fmt.Errorf("the installer finished, but %s is not here", toolBin(tbl, name))
			}
			return fmt.Errorf("it was installed, but it does not start: %w", err)
		}
	}
	return nil
}

// toolPath is the tool's executable: by name when PATH finds it, else where
// its installer put it.
func toolPath(tbl map[string]Tool, name string) string {
	bin := toolBin(tbl, name)
	if d := offPath(tbl, name); d != "" {
		return filepath.Join(d, bin)
	}
	return bin
}

// starts runs `<bin> --version` and returns what it said if that failed. A
// variable so tests never depend on what this machine has.
var starts = func(bin string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput()
	if err == nil {
		return nil
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		return fmt.Errorf("%s", firstLine(s))
	}
	return err
}
