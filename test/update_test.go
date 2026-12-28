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
