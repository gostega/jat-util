package cli

import (
	"strings"
	"testing"
)

// jat vault tells a user without bw to "jat install bw"; that has to be a
// tool that installs on every profile, or the hint is a dead end.
func TestBwInstallsOnEveryProfile(t *testing.T) {
	for profile, want := range map[string]string{
		"macos":  "brew install bitwarden-cli",
		"debian": "app=cli&platform=",
	} {
		_, cmd, err := resolve(tools["bw"], profile, "")
		if err != nil || !strings.Contains(cmd, want) {
			t.Errorf("%s: %q, %v; want it to contain %q", profile, cmd, err, want)
		}
	}
}

func TestBitwardenDesktopInstallsOnDebian(t *testing.T) {
	method, cmd, err := resolve(tools["bitwarden"], "debian", "")
	if err != nil || method != "apt" || !strings.Contains(cmd, "variant=deb") {
		t.Errorf("debian: %s %q, %v; want the .deb through apt", method, cmd, err)
	}
	if _, cmd, _ := resolve(tools["bitwarden"], "macos", ""); cmd != "brew install --cask bitwarden" {
		t.Errorf("macos: %q; want the cask", cmd)
	}
}
