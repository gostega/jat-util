package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/creack/pty"
)

// recorder runs jat as a made-up person, Sam, whose files are in homes/.
//
// Each run gets its own copy of a home, and a PATH holding only jat, the
// ones in stand-ins/ and the few real tools jat calls. So a page cannot show
// what is installed on the machine that built it, and one scene cannot see
// another's changes. It is not a security boundary: the scenes are ours.
type recorder struct {
	src, tools string
}

// realTools are linked into the sandbox from the machine. Everything else a
// scene needs is a stand-in.
var realTools = []string{"sh", "bash", "git", "cat", "env", "sed", "mktemp", "uname"}

func newRecorder(src string, st stamp) (*recorder, error) {
	src, err := filepath.Abs(src)
	if err != nil {
		return nil, err
	}
	tools, err := os.MkdirTemp("", "jat-docs-")
	if err != nil {
		return nil, err
	}
	r := &recorder{src: src, tools: tools}
	const pkg = "github.com/gostega/jat-util/cli"
	c := exec.Command("go", "build", "-ldflags", fmt.Sprintf("-X %s.Version=%s -X %s.Commit=%.7s", pkg, strings.TrimPrefix(st.Version, "v"), pkg, st.Commit), "-o", filepath.Join(tools, "jat"), ".")
	c.Dir = filepath.Dir(src)
	if b, err := c.CombinedOutput(); err != nil {
		r.close()
		return nil, fmt.Errorf("building jat: %w\n%s", err, b)
	}
	for _, t := range realTools {
		p, err := exec.LookPath(t)
		if err == nil {
			err = os.Symlink(p, filepath.Join(tools, t))
		}
		if err != nil {
			r.close()
			return nil, err
		}
	}
	if err := os.CopyFS(filepath.Join(tools, "stand-ins"), os.DirFS(filepath.Join(src, "stand-ins"))); err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}

func (r *recorder) close() { os.RemoveAll(r.tools) }

// What a reader should see in place of the sandbox's own folders. The real
// ones are made to the same length, so swapping them in the output moves
// nothing on the screen.
const (
	shownHome = "/home/sam"
	shownBin  = "/usr/local/bin"
)

type sandbox struct {
	home, bin string
	env       []string
}

// sandbox copies a home from homes/ and prepares it. homes/<name>/setup.sh,
// if there is one, runs first; homes/<name>/bundle.json asks for a bundle.
func (r *recorder) sandbox(home string) (*sandbox, error) {
	s := &sandbox{}
	for range 50 {
		tag := fmt.Sprintf("%05x", rand.IntN(1<<20))
		h, b := "/tmp/"+tag[1:], "/tmp/"+tag+"/bin"
		if os.Mkdir(h, 0o700) != nil {
			continue
		}
		if os.Mkdir(filepath.Dir(b), 0o700) != nil {
			os.Remove(h)
			continue
		}
		s.home, s.bin = h, b
		break
	}
	if s.home == "" || len(s.home) != len(shownHome) || len(s.bin) != len(shownBin) {
		return nil, errors.New("could not make a sandbox in /tmp")
	}
	s.env = []string{"HOME=" + s.home, "PATH=" + s.bin, "USER=sam", "TERM=xterm-256color", "COLORTERM=truecolor", "LANG=C.UTF-8", "TZ=UTC", "HOMEBREW_PREFIX=/nonexistent"}
	if err := s.fill(r, home); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *sandbox) fill(r *recorder, home string) error {
	if err := os.Mkdir(s.bin, 0o755); err != nil {
		return err
	}
	for _, dir := range []string{r.tools, filepath.Join(r.tools, "stand-ins")} {
		es, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range es {
			if !e.IsDir() {
				if err := os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(s.bin, e.Name())); err != nil {
					return err
				}
			}
		}
	}
	if err := os.CopyFS(s.home, os.DirFS(filepath.Join(r.src, "homes", home))); err != nil {
		return err
	}
	if b, err := os.ReadFile(filepath.Join(s.home, "without")); err == nil {
		os.Remove(filepath.Join(s.home, "without"))
		for _, name := range strings.Fields(string(b)) {
			if err := os.Remove(filepath.Join(s.bin, name)); err != nil {
				return fmt.Errorf("homes/%s/without: %w", home, err)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(s.home, "bundle.json")); err == nil {
		os.Remove(filepath.Join(s.home, "bundle.json"))
		if err := writeBundle(b, filepath.Join(r.src, "homes"), s.home); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(s.home, "setup.sh")); err == nil {
		c := exec.Command(filepath.Join(s.bin, "sh"), "setup.sh")
		c.Dir, c.Env = s.home, s.env
		if out, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("homes/%s/setup.sh: %w\n%s", home, err, out)
		}
	}
	return nil
}

func (s *sandbox) close() {
	os.RemoveAll(s.home)
	os.RemoveAll(filepath.Dir(s.bin))
}

// writeBundle makes the file `jat migrate send` would have made on another of
// Sam's machines. It is written here rather than by jat because a real send
// records the account it runs as, which would be whoever builds the docs.
func writeBundle(spec []byte, homes, dest string) error {
	var b struct {
		File, From string
		Manifest   json.RawMessage
	}
	if err := json.Unmarshal(spec, &b); err != nil {
		return fmt.Errorf("bundle.json: %w", err)
	}
	p := filepath.Join(dest, b.File)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	add := func(name string, body []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body))}); err != nil {
			return err
		}
		_, err := tw.Write(body)
		return err
	}
	if err := add("manifest.json", b.Manifest); err != nil {
		return err
	}
	from := filepath.Join(homes, b.From)
	err = filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(from, p)
		if err != nil || d.IsDir() || strings.HasPrefix(rel, ".jat/") || rel == ".ssh/id_ed25519" {
			return err
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return add("home/"+filepath.ToSlash(rel), body)
	})
	return errors.Join(err, tw.Close(), gz.Close())
}

// swap puts the shown folders in place of the sandbox's.
func (s *sandbox) swap(b []byte) []byte {
	b = bytes.ReplaceAll(b, []byte(s.bin), []byte(shownBin))
	return bytes.ReplaceAll(b, []byte(s.home), []byte(shownHome))
}

func (s *sandbox) command(run, dir string) *exec.Cmd {
	args := strings.Fields(run)
	c := exec.Command(filepath.Join(s.bin, args[0]), args[1:]...)
	c.Dir, c.Env = filepath.Join(s.home, dir), s.env
	return c
}

// output is what a command prints when nobody is at the terminal.
func (r *recorder) output(home, run, dir string) (string, error) {
	s, err := r.sandbox(home)
	if err != nil {
		return "", err
	}
	defer s.close()
	b, err := s.command(run, dir).CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) { // usage exits non-zero, and is worth showing
		return "", err
	}
	text := strings.Trim(string(s.swap(b)), "\n")
	if text == "" {
		return "", fmt.Errorf("%s printed nothing", run)
	}
	return text, leaks(text)
}

var keyBytes = map[string]string{
	"up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
	"shift+right": "\x1b[1;2C", "shift+left": "\x1b[1;2D",
	"enter": "\r", "esc": "\x1b", "tab": "\t", "space": " ",
}

// screen runs a command in a terminal of the given size, presses the keys and
// returns what is showing once ready says it is complete. When it never is,
// the last screen is returned and the caller says what was missing.
func (r *recorder) screen(sc scene, ready func(*screen) bool) (*screen, error) {
	s, err := r.sandbox(sc.home)
	if err != nil {
		return nil, err
	}
	defer s.close()
	c := s.command(sc.run, sc.dir)
	tty, err := pty.StartWithSize(c, &pty.Winsize{Rows: uint16(sc.rows), Cols: uint16(sc.cols)})
	if err != nil {
		return nil, err
	}
	defer func() { c.Process.Kill(); c.Wait(); tty.Close() }()

	em := cvt.NewEmulator(sc.cols, sc.rows)
	defer em.Close()
	go io.Copy(tty, em) // the terminal's answers to what the program asks it

	chunks := make(chan []byte, 64)
	go func() {
		defer close(chunks)
		for {
			buf := make([]byte, 65536)
			n, err := tty.Read(buf)
			if n > 0 {
				chunks <- buf[:n]
			}
			if err != nil {
				return
			}
		}
	}()
	var held []byte // the tail of a chunk, in case a path is split across two
	feed := func(b []byte, flush bool) {
		b = s.swap(append(held, b...))
		held = nil
		if i := bytes.LastIndex(b, []byte("/t")); !flush && i >= 0 && len(b)-i < len(shownBin) {
			b, held = b[:i], bytes.Clone(b[i:])
		}
		em.Write(b)
	}
	// settle waits for output to start, then for it to stop.
	settle := func(first, quiet time.Duration) {
		for wait := first; ; wait = quiet {
			select {
			case b, ok := <-chunks:
				if !ok {
					feed(nil, true)
					return
				}
				feed(b, false)
			case <-time.After(wait):
				feed(nil, true)
				return
			}
		}
	}
	settle(10*time.Second, 200*time.Millisecond)
	for _, k := range sc.keys {
		if b, ok := keyBytes[k]; ok {
			k = b
		}
		io.WriteString(tty, k)
		settle(250*time.Millisecond, 60*time.Millisecond)
	}
	var got *screen
	for deadline := time.Now().Add(4 * time.Second); ; {
		if got, err = readScreen(em, sc.cols, sc.rows); err != nil {
			return nil, err
		}
		if ready(got) || time.Now().After(deadline) {
			break
		}
		settle(100*time.Millisecond, 60*time.Millisecond)
	}
	return got, leaks(strings.Join(got.lines, "\n"))
}

// screen is a recorded terminal: every cell, and each row as plain text whose
// n-th character is the n-th cell.
type screen struct {
	cells [][]uv.Cell
	lines []string
}

func readScreen(em *cvt.Emulator, cols, rows int) (*screen, error) {
	sc := &screen{}
	last := 0
	for y := range rows {
		row, line := make([]uv.Cell, cols), make([]rune, cols)
		for x := range cols {
			row[x], line[x] = uv.Cell{Content: " ", Width: 1}, ' '
			c := em.CellAt(x, y)
			if c == nil || c.Content == "" {
				continue
			}
			rs := []rune(c.Content)
			if len(rs) != 1 || c.Width != 1 {
				return nil, fmt.Errorf("%q is not one cell wide, which the page cannot line up", c.Content)
			}
			row[x], line[x] = *c, rs[0]
		}
		text := strings.TrimRight(string(line), " ")
		if text != "" {
			last = y + 1
		}
		sc.cells, sc.lines = append(sc.cells, row), append(sc.lines, text)
	}
	sc.cells, sc.lines = sc.cells[:last], sc.lines[:last]
	return sc, nil
}

// leaks fails a page that shows something about the machine building it.
func leaks(text string) error {
	var own []string
	if u, err := user.Current(); err == nil {
		own = append(own, u.Username)
	}
	if h, err := os.Hostname(); err == nil {
		own = append(own, h)
	}
	for _, w := range own {
		if len(w) > 3 && w != "root" && regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(w)+`\b`).MatchString(text) {
			return fmt.Errorf("the output names this machine or its user (%q):\n%s", w, text)
		}
	}
	if h, _ := os.UserHomeDir(); len(h) > 1 && strings.Contains(text, h) {
		return fmt.Errorf("the output shows this machine's home folder:\n%s", text)
	}
	return nil
}
