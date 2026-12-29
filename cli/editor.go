package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// waitFlags are the editors that open a window of their own and return at
// once, with the flag that makes each wait until the file is closed. jat reads
// the file back when the editor returns, then removes it, so one that does not
// wait shows an empty file and its changes go nowhere.
var waitFlags = map[string]string{
	"code":          "--wait",
	"code-insiders": "--wait",
	"codium":        "--wait",
	"vscodium":      "--wait",
	"cursor":        "--wait",
	"windsurf":      "--wait",
	"zed":           "--wait",
	"zeditor":       "--wait",
	"subl":          "--wait",
	"mate":          "--wait",
	"gedit":         "--wait",
	"xed":           "--wait",
	"kate":          "--block",
	"gvim":          "--nofork",
}

// shortWaitFlags are the short spellings, for telling that one is there.
var shortWaitFlags = map[string]string{"--wait": "-w", "--block": "-b", "--nofork": "-f"}

// pickedEditor is the one chosen at a prompt; it holds until jat exits.
var pickedEditor string

// editor is the user's editor command, as they set it.
func editor() string {
	if pickedEditor != "" {
		return pickedEditor
	}
	for _, v := range []string{"VISUAL", "EDITOR"} {
		if e := strings.TrimSpace(os.Getenv(v)); e != "" {
			return e
		}
	}
	for _, e := range []string{"sensible-editor", "nano", "vi"} {
		if _, err := exec.LookPath(e); err == nil {
			if e == "sensible-editor" {
				// Look through it: the editor it would start may need a flag.
				if s := selectedEditor(); s != "" {
					return s
				}
			}
			return e
		}
	}
	return "vi"
}

var selectedEditorRe = regexp.MustCompile(`(?m)^\s*SELECTED_EDITOR=["']?([^"'\n]+)["']?\s*$`)

// selectedEditor is the choice Debian's select-editor saved, which is what
// sensible-editor starts when neither variable is set; "" when there is none
// or it is no longer installed.
func selectedEditor() string {
	e := strings.TrimSpace(os.Getenv("SELECTED_EDITOR"))
	if e == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		b, err := os.ReadFile(filepath.Join(home, ".selected_editor"))
		if err != nil {
			return ""
		}
		m := selectedEditorRe.FindStringSubmatch(string(b))
		if m == nil {
			return ""
		}
		e = strings.TrimSpace(m[1])
	}
	prog, _, _ := strings.Cut(e, " ")
	if _, err := exec.LookPath(prog); err != nil {
		return ""
	}
	return e
}

// waiting returns an editor command that returns only when the file is closed,
// and whether it opens a window of its own.
func waiting(command string) (string, bool) {
	prog, args, _ := strings.Cut(strings.TrimSpace(command), " ")
	flag, ok := waitFlags[filepath.Base(strings.Trim(prog, `"'`))]
	if !ok {
		return command, false
	}
	for _, a := range strings.Fields(args) {
		if a == flag || a == shortWaitFlags[flag] {
			return command, true
		}
	}
	return strings.TrimSpace(prog + " " + flag + " " + args), true
}

// editorCommand opens path in the user's editor and returns when they are done
// with it. The editor may carry arguments ("code --wait"), so it runs through
// sh like git's does.
func editorCommand(path string) *exec.Cmd {
	command, window := waiting(editor())
	script := command + ` "$1"`
	if window {
		script = `echo "Waiting for your editor: save the file, then close it there."; ` + script
	}
	return exec.Command("sh", "-c", script, "editor", path)
}

// terminalEditors are offered ahead of the ones with a window.
var terminalEditors = []string{"nano", "micro", "vim", "nvim", "vi", "hx", "emacs"}

// editorChoices are the editors to offer: the one in use, then every other
// one jat knows that is installed.
func editorChoices() []string {
	current := editor()
	prog, _, _ := strings.Cut(current, " ")
	choices := []string{current}
	windowed := make([]string, 0, len(waitFlags))
	for e := range waitFlags {
		windowed = append(windowed, e)
	}
	slices.Sort(windowed)
	for _, e := range slices.Concat(terminalEditors, windowed) {
		if e == filepath.Base(prog) {
			continue
		}
		if _, err := exec.LookPath(e); err == nil {
			choices = append(choices, e)
		}
	}
	return choices
}

// pickEditor asks which editor to use from here on. false means they went back
// without choosing.
func pickEditor() (bool, error) {
	choices := editorChoices()
	fmt.Println("\n" + paintOut.bold("Which editor?"))
	for i, e := range choices {
		note := ""
		if i == 0 {
			note = paintOut.dim("  (the one just used)")
		}
		fmt.Printf("  %d  %s%s\n", i+1, e, note)
	}
	for {
		fmt.Print(paintOut.bold("A number, or any other editor's command") + " [Enter=back] ")
		line, err := stdinReader.ReadString('\n')
		if err != nil && line == "" {
			return false, err
		}
		a := strings.TrimSpace(line)
		if a == "" {
			return false, nil
		}
		if n, err := strconv.Atoi(a); err == nil {
			if n < 1 || n > len(choices) {
				fmt.Println(paintOut.caution(fmt.Sprintf("There is no %d in the list.", n)))
				continue
			}
			pickedEditor = choices[n-1]
			return true, nil
		}
		prog, _, _ := strings.Cut(a, " ")
		if _, err := exec.LookPath(prog); err != nil {
			fmt.Println(paintOut.caution(fmt.Sprintf("%s is not installed.", prog)))
			continue
		}
		pickedEditor = a
		return true, nil
	}
}
