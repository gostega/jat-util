package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// repo is where jat's own releases are published; update reads it. Release
// works on whichever repo it is run in (see cmdRelease).
const repo = "gostega/jat-util"

// assetName must match what the release workflow uploads.
func assetName() string {
	return fmt.Sprintf("jat-%s-%s", runtime.GOOS, runtime.GOARCH)
}

func cmdUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	check := fs.Bool("check", false, "report the latest version without installing it")
	fs.Parse(flagsFirst(fs, args))
	if fs.NArg() > 1 {
		return errors.New("usage: jat update [<app>] [--check]")
	}
	if fs.NArg() == 1 && fs.Arg(0) != "jat" {
		return updateApp(fs.Arg(0), *check)
	}

	latest, err := latestReleaseTag(repo)
	if err != nil {
		return err
	}

	if *check {
		fmt.Printf("installed: %s%s\n", Version, localNote(Version))
		if latest == "" {
			fmt.Printf("latest:    (no releases published for %s yet)\n", repo)
			return nil
		}
		fmt.Printf("latest:    %s\n", latest)
		if sameVersion(Version, latest) {
			fmt.Println("up to date")
		}
		return nil
	}

	if latest == "" {
		return fmt.Errorf("%s has no published releases to update to — cut one with `jat release`", repo)
	}
	if sameVersion(Version, latest) {
		fmt.Printf("already on %s\n", latest)
		return nil
	}

	dest, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not locate the running binary: %w", err)
	}
	// Replace what the symlink points at, not the symlink itself.
	if resolved, err := filepath.EvalSymlinks(dest); err == nil {
		dest = resolved
	}

	// A local build is replaced too: this is the way back from one to the
	// release. It may be ahead of the release, so it is named, not hidden.
	fmt.Printf("updating %s: %s%s -> %s\n", dest, Version, localNote(Version), latest)
	if err := downloadRelease(latest, dest); err != nil {
		return err
	}
	fmt.Printf("updated to %s\n", latest)
	return nil
}

// downloadRelease fetches this platform's asset and moves it over dest.
//
// Staged alongside dest and renamed in, never downloaded over it: writing in
// place keeps dest's inode, and rewriting the inode of a binary that a process
// still has mapped as running code can wedge it. A rename swaps the directory
// entry, leaving the running process on its old inode.
func downloadRelease(tag, dest string) error {
	staged := fmt.Sprintf("%s.new-%d", dest, os.Getpid())
	defer os.Remove(staged)

	out, err := exec.Command("gh", "release", "download", tag,
		"--repo", repo, "--pattern", assetName(), "--output", staged).CombinedOutput()
	if err != nil {
		return fmt.Errorf("could not download %s from release %s: %w: %s",
			assetName(), tag, err, strings.TrimSpace(string(out)))
	}
	if err := os.Chmod(staged, 0o755); err != nil {
		return err
	}
	return os.Rename(staged, dest)
}

// latestReleaseTag asks gh rather than reading git tags, so it reflects what
// was actually published. Returns "" when the repo has no releases yet.
func latestReleaseTag(repo string) (string, error) {
	out, err := exec.Command("gh", "release", "view",
		"--repo", repo, "--json", "tagName", "-q", ".tagName").CombinedOutput()
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	if !strings.Contains(string(out), "release not found") {
		return "", fmt.Errorf("could not read the latest release for %s: %w: %s",
			repo, err, strings.TrimSpace(string(out)))
	}
	// "release not found" is also what gh says when it cannot see the repo at
	// all — a switched `gh auth` account, say. Treating that as "no releases
	// yet" would silently restart versioning from the first tag, so confirm
	// the repo really is visible before believing it.
	if vErr := exec.Command("gh", "repo", "view", repo, "--json", "name").Run(); vErr != nil {
		return "", fmt.Errorf("cannot see %s — check `gh auth status`, the active account may not have access", repo)
	}
	return "", nil
}

// sameVersion compares ignoring a leading "v", since tags carry it and the
// ldflags-injected version doesn't.
func sameVersion(a, b string) bool {
	return strings.TrimPrefix(a, "v") == strings.TrimPrefix(b, "v")
}

var releaseVersionRe = regexp.MustCompile(`^v?\d+\.\d+\.\d+$`)

// isReleaseVersion reports whether v looks like it came from a release build
// rather than a local one. Local builds are stamped with `git describe`: a
// bare sha before the first tag, "1.2.3-4-gb9bdf3f" after one, "-dirty" when
// the tree was modified. Release candidates are never published, so one of
// those is local too.
func isReleaseVersion(v string) bool {
	return releaseVersionRe.MatchString(v)
}

// localNote follows a version that did not come from a release.
func localNote(v string) string {
	if isReleaseVersion(v) {
		return ""
	}
	return " (local build)"
}
