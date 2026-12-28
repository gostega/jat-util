package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// `jat update <app>`: jat decides whether there is anything to do and checks
// the result; the app's own installer does the replacing. Only the installer
// knows what else has to happen (a checksum, a menu entry, a restart), so jat
// never swaps an app's file itself the way it does its own.

// updateApp takes any tool with a Repo. It assumes three things of one: its
// releases are GitHub releases, running its install command again moves it to
// the latest, and `<bin> --version` names the version it is on.
func updateApp(name string, check bool) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	tbl := effectiveTools(cfg)
	name = canonicalTool(tbl, name)
	t, ok := tbl[name]
	if !ok {
		return fmt.Errorf("unknown tool %q (try: jat list)", name)
	}
	if t.Repo == "" {
		msg := fmt.Sprintf("jat can't update %s: it only updates itself and %s. Update %s with whatever installed it",
			name, strings.Join(updatable(tbl), ", "), name)
		if t.Docs != "" {
			msg += "; its docs: " + t.Docs
		}
		return fmt.Errorf("%s", msg)
	}
	method, cmd, err := resolve(t, cfg.Profile, "")
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if cmd == "" {
		return fmt.Errorf("%s has no automatable install here (%s), so jat can't update it: %s", name, method, orUnknown(t.Docs))
	}
	if _, err := lookPath(toolBin(tbl, name)); err != nil && offPath(tbl, name) == "" {
		return fmt.Errorf("%s is not installed (run: jat install %s)", name, name)
	}
	have, err := toolVersion(toolPath(tbl, name))
	if err != nil {
		return fmt.Errorf("could not tell which version of %s is installed: %w", name, err)
	}
	latest, err := latestReleaseTag(t.Repo)
	if err != nil {
		return err
	}

	if check {
		fmt.Printf("installed: %s\n", have)
		if latest == "" {
			fmt.Printf("latest:    (no releases published for %s yet)\n", t.Repo)
			return nil
		}
		fmt.Printf("latest:    %s\n", latest)
		switch {
		case sameVersion(have, latest):
			fmt.Println("up to date")
		case !isReleaseVersion(have):
			fmt.Println("installed is a local build, so jat update leaves it alone")
		default:
			fmt.Printf("to update: %s\n", cmd)
		}
		return nil
	}

	if latest == "" {
		return fmt.Errorf("%s has no published releases to update to", t.Repo)
	}
	if !isReleaseVersion(have) {
		return fmt.Errorf("%s is a local build (version %q) — refusing to replace it with release %s; to switch to the release: jat install %s", name, have, latest, name)
	}
	if sameVersion(have, latest) {
		fmt.Printf("%s is already on %s\n", name, latest)
		return nil
	}

	fmt.Printf("updating %s: %s -> %s\n$ %s\n", name, have, latest, cmd)
	c := exec.Command("sh", "-c", cmd)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("the installer for %s failed: %w", name, err)
	}
	if err := finishInstall(tbl, name, method, cfg.Profile); err != nil {
		return err
	}
	// The installer's exit status is not enough: `curl … | sh` succeeds when
	// the download fails, and another copy earlier on PATH would still win.
	bin := toolPath(tbl, name)
	now, err := toolVersion(bin)
	if err != nil {
		return fmt.Errorf("the installer finished, but jat could not tell which version of %s is here now: %w", name, err)
	}
	if !sameVersion(now, latest) {
		if p, err := lookPath(bin); err == nil {
			bin = p
		}
		return fmt.Errorf("the installer finished, but %s is still %s, not %s", bin, now, latest)
	}
	fmt.Printf("updated %s to %s\n", name, latest)
	return nil
}

// updatable is every tool jat update can take, by name.
func updatable(tbl map[string]Tool) []string {
	var names []string
	for n, t := range tbl {
		if t.Repo != "" {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names
}

// toolVersion asks a tool for its version: the first word of `--version` that
// starts like one.
func toolVersion(bin string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s --version: %w", bin, err)
	}
	for _, w := range strings.Fields(string(out)) {
		if semverRe.MatchString(w) {
			return w, nil
		}
	}
	return "", fmt.Errorf("%s --version says %q", bin, firstLine(strings.TrimSpace(string(out))))
}
