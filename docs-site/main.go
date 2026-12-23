// Command docs-site builds jat's documentation: Markdown pages whose pictures
// are recorded from real runs of the jat in this repository.
//
// A ```scene block names a command, the keys to press, and the words each
// numbered circle points at. The circles are tied to words, never to
// positions, so the build fails when a screen stops saying what its page
// claims. See README.md for the block's format.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// pages is the site in reading order: the file under pages/, and its short
// name in the menu.
var pages = []struct{ file, label string }{
	{"index", "jat"},
	{"install", "Install"},
	{"move", "Move"},
	{"templates", "Templates"},
	{"secrets", "Secrets"},
	{"password-managers", "Password managers"},
	{"installers", "Your own installers"},
	{"shell-and-mac", "Shell and Mac"},
	{"release", "Release"},
	{"reference", "Reference"},
}

// stamp says which jat the pages were recorded from. It is shown on every
// page, and served as version.json so a deploy can be checked.
type stamp struct {
	Version string  `json:"version"`
	Commit  string  `json:"commit"`
	Built   string  `json:"built"`
	Run     *string `json:"run"`
}

func main() {
	out := flag.String("out", "_site", "folder to write the site to")
	run := flag.String("run", "", "address of the CI run building this")
	flag.Parse()
	if err := build(".", *out, *run); err != nil {
		fmt.Fprintln(os.Stderr, "docs-site:", err)
		os.Exit(1)
	}
}

func build(src, out, run string) error {
	st := stamp{Version: git("describe", "--tags", "--match", "v*", "--always"), Commit: git("rev-parse", "HEAD"), Built: time.Now().UTC().Format(time.RFC3339)}
	if run != "" {
		st.Run = &run
	}
	rec, err := newRecorder(src, st)
	if err != nil {
		return err
	}
	defer rec.close()

	// Every page is built even when one fails, so one run lists everything a
	// changed screen has made untrue.
	bodies, errs := make([]string, len(pages)), make([]error, len(pages))
	var wg sync.WaitGroup
	for i, p := range pages {
		wg.Go(func() {
			md, err := os.ReadFile(filepath.Join(src, "pages", p.file+".md"))
			if err == nil {
				bodies[i], err = renderPage(string(md), rec)
			}
			if err != nil {
				errs[i] = fmt.Errorf("pages/%s.md:\n%w", p.file, err)
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for i, p := range pages {
		html, err := layout(src, i, bodies[i], st)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, p.file+".html"), []byte(html), 0o644); err != nil {
			return err
		}
	}
	for _, f := range []string{"site.css", "site.js"} {
		b, err := os.ReadFile(filepath.Join(src, "theme", f))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, f), b, 0o644); err != nil {
			return err
		}
	}
	b, _ := json.MarshalIndent(st, "", "  ")
	if err := os.WriteFile(filepath.Join(out, "version.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("built %d pages from jat %s in %s\n", len(pages), st.Version, out)
	return nil
}

func git(args ...string) string {
	b, err := exec.Command("git", args...).Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(b))
}
