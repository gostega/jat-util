package cli

import (
	"strings"
	"testing"
)

func TestFlyctlIsBuiltIn(t *testing.T) {
	for profile, want := range map[string]string{"macos": "brew install flyctl", "debian": "curl -L https://fly.io/install.sh | sh"} {
		_, cmd, err := resolve(tools["flyctl"], profile, "")
		if err != nil || cmd != want {
			t.Errorf("%s: %q, %v; want %q", profile, cmd, err, want)
		}
	}
}

func TestToolAlias(t *testing.T) {
	if got := canonicalTool(effectiveTools(Config{}), "fly"); got != "flyctl" {
		t.Errorf("fly = %q, want flyctl", got)
	}
	// A tool the user defined under the alias's name wins over the alias.
	own := effectiveTools(Config{Defaults: map[string]string{"fly": "mine"},
		Installers: map[string]Installer{"mine": {Method: "npm", Command: "x"}}})
	if got := canonicalTool(own, "fly"); got != "fly" {
		t.Errorf("user's own fly = %q, want fly", got)
	}
	// No alias may shadow a built-in tool or point nowhere.
	for alias, name := range toolAliases {
		if _, ok := tools[alias]; ok {
			t.Errorf("alias %q is also a tool", alias)
		}
		if _, ok := tools[name]; !ok {
			t.Errorf("alias %q points at unknown tool %q", alias, name)
		}
	}
}

// set-default and unset-default through the alias act on the real tool, rather
// than creating a second tool called fly.
func TestSetDefaultThroughAlias(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := cmdSetDefault([]string{"fly", "brew"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig()
	if err != nil || cfg.Defaults["flyctl"] != "brew" || len(cfg.Defaults) != 1 {
		t.Fatalf("defaults = %v, %v; want only flyctl=brew", cfg.Defaults, err)
	}
	if err := cmdUnsetDefault([]string{"fly"}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ = loadConfig(); len(cfg.Defaults) != 0 {
		t.Errorf("defaults = %v, want none", cfg.Defaults)
	}
}

func TestInstallByAlias(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := saveConfig(Config{Profile: "macos"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdInstall([]string{"fly", "--show"}); err != nil && strings.Contains(err.Error(), "unknown tool") {
		t.Error(err)
	}
}
