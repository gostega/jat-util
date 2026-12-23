package main

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"html/template"
	"image/color"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
)

type scene struct {
	name, home, run, dir string
	cols, rows           int
	keys                 []string
	notes                []note
}

// note is one circle: the words it sits beside, and what it says.
type note struct{ words, text string }

var fence = regexp.MustCompile("(?ms)^```(scene|output)([^\n]*)\n(.*?)^```$\n?")

// renderPage turns a page into HTML. scene and output blocks are recorded;
// everything else is ordinary Markdown.
func renderPage(md string, rec *recorder) (string, error) {
	found := fence.FindAllStringSubmatchIndex(md, -1)
	parts, errs := make([]string, 2*len(found)+1), make([]error, 2*len(found)+1)
	var wg sync.WaitGroup
	at := 0
	for i, m := range append(found, []int{len(md), len(md)}) {
		var b bytes.Buffer
		errs[2*i] = goldmark.Convert([]byte(md[at:m[0]]), &b)
		parts[2*i], at = strings.ReplaceAll(b.String(), "<pre>", codeBlock), m[1]
		if i < len(found) {
			wg.Go(func() {
				parts[2*i+1], errs[2*i+1] = block(md[m[2]:m[3]], strings.TrimSpace(md[m[4]:m[5]]), md[m[6]:m[7]], rec)
			})
		}
	}
	wg.Wait()
	out := strings.Join(parts, "\n")
	out = strings.ReplaceAll(out, "<blockquote>\n<p>", `<p class="lede">`)
	out = strings.ReplaceAll(out, "</p>\n</blockquote>", "</p>")
	return out, errors.Join(errs...)
}

// codeBlock opens commands to type and what they print. Recorded screens are
// drawn by figure, whose own <pre> must not get this one's padding.
const codeBlock = `<pre class="try" tabindex="0">`

func block(kind, name, body string, rec *recorder) (string, error) {
	sc, err := parseScene(name, body)
	if err != nil {
		return "", err
	}
	if kind == "output" {
		out, err := rec.output(sc.home, sc.run, sc.dir)
		if err != nil {
			return "", err
		}
		return codeBlock + "<code>" + html.EscapeString("$ "+sc.run+"\n"+out) + "</code></pre>", nil
	}
	if sc.cols == 0 || len(sc.notes) == 0 {
		return "", fmt.Errorf("scene %s needs a size and at least one @ note", name)
	}
	got, err := rec.screen(sc, func(s *screen) bool { _, err := place(s, sc); return err == nil })
	if err != nil {
		return "", fmt.Errorf("scene %s: %w", name, err)
	}
	pins, err := place(got, sc)
	if err != nil {
		return "", err
	}
	return figure(sc, got, pins)
}

func parseScene(name, body string) (scene, error) {
	sc := scene{name: name, home: "new"}
	for _, l := range strings.Split(strings.TrimSpace(body), "\n") {
		if w, ok := strings.CutPrefix(l, "@ "); ok {
			words, text, ok := strings.Cut(w, " | ")
			if !ok {
				return sc, fmt.Errorf("scene %s: %q has no ` | note`", name, l)
			}
			sc.notes = append(sc.notes, note{words, text})
			continue
		}
		k, v, _ := strings.Cut(l, ": ")
		switch k {
		case "home":
			sc.home = v
		case "run":
			sc.run = v
		case "dir":
			sc.dir = v
		case "keys":
			sc.keys = strings.Fields(v)
		case "size":
			if _, err := fmt.Sscanf(v, "%dx%d", &sc.cols, &sc.rows); err != nil {
				return sc, fmt.Errorf("scene %s: size %q: %w", name, v, err)
			}
		default:
			return sc, fmt.Errorf("scene %s: unknown line %q", name, l)
		}
	}
	if sc.run == "" {
		return sc, fmt.Errorf("scene %s says nothing to run", name)
	}
	return sc, nil
}

type pin struct{ row, col int }

// place finds where each circle goes: after its words, in the first gap wide
// enough that it covers nothing. Words that are missing, or that appear more
// than once, are an error, because either way the note would be wrong.
func place(s *screen, sc scene) ([]pin, error) {
	var pins []pin
	var errs []error
	taken := map[pin]bool{}
	for _, n := range sc.notes {
		// A run of spaces is layout, not wording.
		fs := strings.Fields(n.words)
		for i := range fs {
			fs[i] = regexp.QuoteMeta(fs[i])
		}
		re := regexp.MustCompile(strings.Join(fs, `\s+`))
		var hits []pin
		for y, l := range s.lines {
			for _, m := range re.FindAllStringIndex(l, -1) {
				hits = append(hits, pin{y, len([]rune(l[:m[1]]))})
			}
		}
		if len(hits) != 1 {
			errs = append(errs, fmt.Errorf("scene %s: %q is on the screen %d times, and must be there exactly once", sc.name, n.words, len(hits)))
			continue
		}
		p := hits[0]
		row := append([]rune(s.lines[p.row]), []rune(strings.Repeat(" ", sc.cols+8))...)
		for string(row[p.col:p.col+4]) != "    " || taken[pin{p.row, p.col + 1}] {
			p.col++
		}
		p.col++
		taken[p] = true
		pins = append(pins, p)
	}
	if errs != nil {
		errs = append(errs, errors.New("the screen was:\n"+strings.Join(s.lines, "\n")))
	}
	return pins, errors.Join(errs...)
}

func figure(sc scene, s *screen, pins []pin) (string, error) {
	var b, notes strings.Builder
	esc := html.EscapeString
	width := sc.cols
	fmt.Fprintf(&b, `<div class="figrow"><figure class="fig" id="%s"><figcaption><span class="figname">%s</span><span class="figmeta">%s</span><button class="enlarge" type="button">Enlarge</button></figcaption>`, esc(sc.name), esc(sc.name), esc(sc.run))
	fmt.Fprintf(&b, `<div class="term-scroll" tabindex="0"><div class="term" style="width:calc(%dch + 32px)"><pre>`+"\n", width)
	for _, row := range s.cells {
		b.WriteString(drawRow(row) + "\n")
	}
	b.WriteString("</pre>")
	for i, p := range pins {
		fmt.Fprintf(&b, `<span class="pin on" id="%s-%d" style="left:%dch;top:%sem"><b>%d</b></span>`, esc(sc.name), i+1, p.col, strconv.FormatFloat(float64(p.row)*1.5, 'f', -1, 64), i+1)
		var t bytes.Buffer
		if err := goldmark.Convert([]byte(sc.notes[i].text), &t); err != nil {
			return "", err
		}
		fmt.Fprintf(&notes, `<li><a class="pin" href="#%s-%d" aria-label="Show circle %d on the screen">%d</a>%s</li>`, esc(sc.name), i+1, i+1, i+1, strings.TrimSpace(t.String()))
	}
	fmt.Fprintf(&b, `</div></div></figure><ol class="notes">%s</ol></div>`, notes.String())
	return b.String(), nil
}

// drawRow is one terminal row as HTML. Characters outside ASCII sit in boxes
// of an exact width, since a web font may not have them, and its stand-in
// would push the rest of the row along.
func drawRow(row []uv.Cell) string {
	end := len(row)
	for end > 0 && row[end-1].Content == " " && row[end-1].Style.Bg == nil {
		end--
	}
	var out strings.Builder
	for i := 0; i < end; {
		j, st := i, cellStyle(row[i].Style)
		var text strings.Builder
		for ; j < end && cellStyle(row[j].Style) == st; j++ {
			text.WriteString(row[j].Content)
		}
		t := nonASCII.ReplaceAllStringFunc(html.EscapeString(text.String()), func(s string) string {
			return fmt.Sprintf(`<i style="width:%dch">%s</i>`, len([]rune(s)), s)
		})
		if st != "" {
			t = fmt.Sprintf(`<span style="%s">%s</span>`, st, t)
		}
		out.WriteString(t)
		i = j
	}
	return out.String()
}

var nonASCII = regexp.MustCompile(`[^\x00-\x7f]+`)

func cellStyle(s uv.Style) string {
	fg, bg := s.Fg, s.Bg
	var out string
	if s.Attrs&uv.AttrReverse != 0 {
		fg, bg = bg, fg
		if fg == nil {
			out += "color:var(--t-bg);"
		}
		if bg == nil {
			out += "background:var(--t-fg);"
		}
	}
	if s.Attrs&uv.AttrFaint != 0 && fg == nil {
		out += "color:#8a909b;"
	}
	if fg != nil {
		out += "color:" + hex(fg) + ";"
	}
	if bg != nil {
		out += "background:" + hex(bg) + ";"
	}
	if s.Attrs&uv.AttrBold != 0 {
		out += "font-weight:700;"
	}
	return out
}

// The sixteen named colours, chosen to read on the dark terminal. Programs
// pick them by number and leave the shade to the terminal, which here is us.
var named = [16]string{
	"#5c6370", "#ff6b6b", "#6fdc7a", "#ffd75f", "#7aa7ff", "#ff87d7", "#5fd7ff", "#c9ccd1",
	"#8a909b", "#ff6b6b", "#6fdc7a", "#ffd75f", "#7aa7ff", "#ff87d7", "#5fd7ff", "#ffffff",
}

func hex(c color.Color) string {
	switch c := c.(type) {
	case ansi.BasicColor:
		return named[c%16]
	case ansi.IndexedColor:
		if c < 16 {
			return named[c]
		}
		if c == 240 { // hint text: this grey is too faint at a page's text size
			return named[8]
		}
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

var heading = regexp.MustCompile(`<h1>(.*?)</h1>`)

func layout(src string, i int, body string, st stamp) (string, error) {
	t, err := template.ParseFiles(filepath.Join(src, "theme", "page.html"))
	if err != nil {
		return "", err
	}
	m := heading.FindStringSubmatch(body)
	if m == nil {
		return "", fmt.Errorf("pages/%s.md has no # title", pages[i].file)
	}
	title := html.UnescapeString(m[1])
	if i == 0 {
		title += " docs"
	} else {
		title += " · jat docs"
	}
	type link struct {
		Href, Label string
		Current     bool
	}
	var nav []link
	for j, p := range pages {
		nav = append(nav, link{p.file + ".html", p.label, i == j})
	}
	data := map[string]any{"Title": title, "Nav": nav, "Body": template.HTML(body), "Stamp": st}
	if i+1 < len(pages) {
		data["Next"] = nav[i+1]
	}
	var b strings.Builder
	err = t.Execute(&b, data)
	return b.String(), err
}
