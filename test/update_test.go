package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The way back from a local build to the release: the test binary reports
// "dev", and the stand-in gh hands out a "release" that says so.
func TestUpdateReplacesALocalBuild(t *testing.T) {
	home := t.TempDir()
	b, err := os.ReadFile(jat)
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, home, map[string]string{
		"bin/jat": string(b),
		"bin/gh": `#!/bin/sh
case "$1 $2" in
"release view") echo v9.9.9 ;;
"release download") printf '#!/bin/sh\necho the release\n' > "$9" ;;
esac
`})
	own := filepath.Join(home, "bin", "jat")
	os.Chmod(own, 0o755)
	os.Chmod(filepath.Join(home, "bin", "gh"), 0o755)
	do := func(args ...string) string {
		cmd := exec.Command(own, args...)
		cmd.Env = []string{"HOME=" + home, "PATH=" + filepath.Join(home, "bin") + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("jat %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	if out := do("update", "--check"); !strings.Contains(out, "installed: dev (local build)") {
		t.Errorf("--check does not say it is a local build:\n%s", out)
	}
	if out := do("update"); !strings.Contains(out, "dev (local build) -> v9.9.9") {
		t.Errorf("update does not say it replaced a local build:\n%s", out)
	}
	if out := do("version"); out != "the release\n" {
		t.Errorf("still the local build: %s", out)
	}
}

// updHome is a machine with Screen Cam installed at have ("" for not
// installed), a stand-in gh whose latest release is v0.2.0, and a stand-in
// installer that leaves a mark when it runs and installs version gets.
func updHome(t *testing.T, have, gets string) (home string, env []string) {
	t.Helper()
	home = t.TempDir()
	bin := filepath.Join(home, "bin")
	app := func(v string) string { return "#!/bin/sh\necho screen-cam " + v + "\n" }
	writeFiles(t, home, map[string]string{
		"bin/gh":   "#!/bin/sh\n[ \"$1 $2 $4\" = 'release view gostega/screen-cam' ] && echo v0.2.0\n",
		"next":     app(gets),
		".profile": "",
		".jat/config.json": `{"profile":"debian","host":"test",
			"installers":{"stand-in":{"method":"curlscript","command":"touch ~/ran && install -D -m 755 ~/next ~/.local/bin/screen-cam"}},
			"defaults":{"screen-cam":"stand-in"}}`,
	})
	os.Chmod(filepath.Join(bin, "gh"), 0o755)
	if have != "" {
		writeFiles(t, home, map[string]string{".local/bin/screen-cam": app(have)})
		os.Chmod(filepath.Join(home, ".local/bin/screen-cam"), 0o755)
	}
	return home, []string{"PATH=" + bin + ":/usr/bin:/bin"}
}

func TestUpdateApp(t *testing.T) {
	for _, c := range []struct {
		name       string
		have, gets string
		args       []string
		ran, fails bool
		want       []string
	}{
		{name: "older release", have: "v0.1.0", gets: "v0.2.0", ran: true,
			want: []string{"v0.1.0 -> v0.2.0", "$ touch ~/ran", "updated screen-cam to v0.2.0"}},
		{name: "already latest", have: "v0.2.0", gets: "v0.2.0",
			want: []string{"already on v0.2.0"}},
		{name: "local build ahead of the release", have: "v0.2.0-7-gb48c8e8", gets: "v0.2.0", ran: true,
			want: []string{"v0.2.0-7-gb48c8e8 (local build) -> v0.2.0", "updated screen-cam to v0.2.0"}},
		{name: "local build with no version", have: "dev", gets: "v0.2.0", ran: true,
			want: []string{"dev (local build) -> v0.2.0"}},
		{name: "installer changes nothing", have: "v0.1.0", gets: "v0.1.0", ran: true, fails: true,
			want: []string{"still v0.1.0, not v0.2.0"}},
		{name: "not installed", gets: "v0.2.0", fails: true,
			want: []string{"not installed", "jat install screen-cam"}},
		{name: "check", have: "v0.1.0", gets: "v0.2.0", args: []string{"--check"},
			want: []string{"installed: v0.1.0", "latest:    v0.2.0", "to update: touch ~/ran"}},
		{name: "check a local build", have: "v0.1.0-7-gb48c8e8", gets: "v0.2.0", args: []string{"--check"},
			want: []string{"installed: v0.1.0-7-gb48c8e8 (local build)", "to update: touch ~/ran"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, env := updHome(t, c.have, c.gets)
			out, err := run(t, home, env, append([]string{"update", "screen-cam"}, c.args...)...)
			if (err != nil) != c.fails {
				t.Errorf("error = %v, want failure %v", err, c.fails)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q", w)
				}
			}
			if ran := fileExists(filepath.Join(home, "ran")); ran != c.ran {
				t.Errorf("installer ran = %v, want %v", ran, c.ran)
			}
			if t.Failed() {
				t.Log(out)
			}
		})
	}
}

// Another copy earlier on PATH is the one that would run, so updating the
// other one is not an update.
func TestUpdateAppNoticesAnotherCopyOnPath(t *testing.T) {
	home, env := updHome(t, "v0.1.0", "v0.2.0")
	writeFiles(t, home, map[string]string{"bin/screen-cam": "#!/bin/sh\necho screen-cam v0.1.0\n"})
	os.Chmod(filepath.Join(home, "bin/screen-cam"), 0o755)
	out, err := run(t, home, env, "update", "screen-cam")
	if err == nil || !strings.Contains(out, filepath.Join(home, "bin/screen-cam")+" is still v0.1.0") {
		t.Errorf("update with a shadowing copy: %v\n%s", err, out)
	}
}

func TestUpdateSaysWhatItCannotUpdate(t *testing.T) {
	home, env := updHome(t, "v0.1.0", "v0.2.0")
	for args, want := range map[string]string{
		"nmap":            "jat can't update nmap: it only updates itself and screen-cam",
		"nonsense":        `unknown tool "nonsense"`,
		"screen-cam nmap": "usage: jat update",
	} {
		out, err := run(t, home, env, append([]string{"update"}, strings.Fields(args)...)...)
		if err == nil || !strings.Contains(out, want) {
			t.Errorf("update %s: %v, want %q\n%s", args, err, want, out)
		}
	}
}

// `curl … | sh` succeeds when the download fails, so jat looks for itself.
func TestInstallNoticesNothingWasInstalled(t *testing.T) {
	home, env := updHome(t, "", "v0.2.0")
	run(t, home, env, "install", "add-installer", "broken", "--method", "curlscript", "--command", "false | true")
	run(t, home, env, "install", "set-default", "screen-cam", "broken")
	out, err := run(t, home, env, "install", "screen-cam")
	if err == nil || !strings.Contains(out, "the installer finished, but screen-cam is not here") {
		t.Errorf("install that installed nothing: %v\n%s", err, out)
	}
}
