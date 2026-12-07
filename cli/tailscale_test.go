package cli

import "testing"

func TestTailscaleResolvesPerProfile(t *testing.T) {
	for profile, want := range map[string]string{
		"macos":  "brew install --cask tailscale-app",
		"debian": "curl -fsSL https://tailscale.com/install.sh | sh",
	} {
		_, cmd, err := resolve(tools["tailscale"], profile, "")
		if err != nil || cmd != want {
			t.Errorf("%s: %q, %v; want %q", profile, cmd, err, want)
		}
	}
}
