package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// The part of `jat template edit` that is not a screen: two templates in
// memory, what differs between them, the changes that can be made, and
// writing them back. Nothing here touches the disk until save.

// tplFile is one file under a template's home/. link is where it really
// lives when the template holds a symlink to a shared copy: the contents
// are shown, but belong to that path, and are never written through it.
type tplFile struct {
	data []byte
	mode fs.FileMode
	link string
}

func (f tplFile) isText() bool {
	return !isBinary(f.data) && len(splitLines(f.data)) <= diffMaxLines
}

func (f tplFile) lines() []string {
	if !f.isText() {
		return nil
	}
	return splitLines(f.data)
}

// withLines replaces the contents, keeping whether the file ended in a newline.
func (f tplFile) withLines(lines []string) tplFile {
	nl := len(f.data) == 0 || f.data[len(f.data)-1] == '\n'
	s := strings.Join(lines, "\n")
	if nl && len(lines) > 0 {
		s += "\n"
	}
	f.data = []byte(s)
	return f
}

type tplSide struct {
	name    string
	dir     string // the real directory, links resolved; "" for a built-in
	isNew   bool   // not on disk yet
	spec    templateSpec
	files   map[string]tplFile
	builtin bool
}

// tplPair is the whole editable state; undo keeps copies of it.
type tplPair struct {
	side [2]tplSide
	// shared holds files that linking will create, by path.
	shared map[string]tplFile
}

func (p tplPair) clone() tplPair {
	c := p
	for i := range c.side {
		s := &c.side[i]
		files := map[string]tplFile{}
		for k, f := range s.files {
			files[k] = f // data is replaced, never edited in place
		}
		s.files = files
		s.spec.Actions = slices.Clone(s.spec.Actions)
		s.spec.Extends = slices.Clone(s.spec.Extends)
		w := map[string]when{}
		for k, v := range s.spec.When {
			w[k] = v
		}
		s.spec.When = w
	}
	c.shared = map[string]tplFile{}
	for k, v := range p.shared {
		c.shared[k] = v
	}
	return c
}

// loadSide reads a template for editing: its own files and settings only,
// not what it extends. A secret or an unlisted file is refused, as when a
// template is applied.
func loadSide(arg, home string) (tplSide, error) {
	src, err := findTemplate(arg, home)
	if err != nil {
		return tplSide{}, err
	}
	s := tplSide{name: src.Name, builtin: src.Origin == "built-in", files: map[string]tplFile{}}
	if !s.builtin {
		if s.dir, err = filepath.EvalSymlinks(src.Origin); err != nil {
			return s, err
		}
	}
	if s.spec, err = readSpec(src.FS, "template.json"); err != nil {
		return s, fmt.Errorf("template %s: %w", src.Name, err)
	}
	err = fs.WalkDir(src.FS, "home", func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == "home" {
			return fs.SkipDir
		}
		if err != nil {
			return err
		}
		info, err := fs.Stat(src.FS, p)
		if err != nil {
			return fmt.Errorf("template %s: %s: %w", src.Name, p, err)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel := strings.TrimPrefix(p, "home/")
		if err := carriable(rel); err != nil {
			return fmt.Errorf("template %s: %w", src.Name, err)
		}
		f := tplFile{mode: info.Mode().Perm() | 0o200}
		if f.data, err = fs.ReadFile(src.FS, p); err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if f.link, err = filepath.EvalSymlinks(filepath.Join(s.dir, filepath.FromSlash(p))); err != nil {
				return err
			}
		}
		s.files[rel] = f
		return nil
	})
	return s, err
}

// carriable says whether a template may hold this file at all.
func carriable(rel string) error {
	items := coveringItems(rel)
	if len(items) == 0 {
		return fmt.Errorf("%s belongs to no config item jat carries", rel)
	}
	for _, name := range items {
		if configs[name].Secret {
			return fmt.Errorf("%s is in %s, a secret item — templates never carry secrets", rel, name)
		}
	}
	return nil
}

// specJSON writes template.json the way people write it by hand: short lists
// on one line, one action per line. json.MarshalIndent would spread it out
// and bury a one-line change in the diff.
func specJSON(sp templateSpec) string {
	inline := func(v any) string {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v) // plain structs of strings cannot fail
		raw := strings.TrimSpace(b.String())
		var out strings.Builder
		inStr, esc := false, false
		for i := 0; i < len(raw); i++ {
			c := raw[i]
			out.WriteByte(c)
			switch {
			case esc:
				esc = false
			case inStr && c == '\\':
				esc = true
			case c == '"':
				inStr = !inStr
			case !inStr && (c == ',' || c == ':'):
				out.WriteByte(' ')
			}
		}
		return out.String()
	}
	parts := []string{`  "description": ` + inline(sp.Description)}
	if len(sp.Profiles) > 0 {
		parts = append(parts, `  "profiles": `+inline(sp.Profiles))
	}
	if len(sp.Extends) > 0 {
		parts = append(parts, `  "extends": `+inline(sp.Extends))
	}
	if len(sp.When) > 0 {
		parts = append(parts, `  "when": `+inline(sp.When))
	}
	if len(sp.Actions) > 0 {
		var as []string
		for _, a := range sp.Actions {
			as = append(as, "    "+inline(a))
		}
		parts = append(parts, "  \"actions\": [\n"+strings.Join(as, ",\n")+"\n  ]")
	}
	return "{\n" + strings.Join(parts, ",\n") + "\n}\n"
}

func sameFile(a, b tplFile) bool {
	return a.link == b.link && a.mode == b.mode && bytes.Equal(a.data, b.data)
}

// sideDirty says whether saving would change this side.
func sideDirty(s, o tplSide) bool {
	if s.isNew || specJSON(s.spec) != specJSON(o.spec) || len(s.files) != len(o.files) {
		return true
	}
	for k, f := range s.files {
		if was, ok := o.files[k]; !ok || !sameFile(f, was) {
			return true
		}
	}
	return false
}

// ---- rows: what either template holds ---------------------------------------

const (
	rowFile    = "file"
	rowStep    = "step"
	rowWhen    = "when"
	rowExtends = "extends"
)

const (
	sideSame    = "same"
	sideDiffers = "differs"
	sideLeft    = "only-left"
	sideRight   = "only-right"
	sideLinked  = "linked" // both are links to one file
)

type tplRow struct {
	kind, key string
	label     [2]string // conditions and steps can read differently on each side
	has       [2]bool
	state     string
	header    string // drawn above the first row of its kind
}

func whenText(item string, w when) string {
	var c []string
	if w.Profile != "" {
		c = append(c, "on "+w.Profile)
	}
	if w.App != "" {
		c = append(c, "if "+w.App+" is installed")
	}
	if w.Bin != "" {
		c = append(c, "if "+w.Bin+" is on PATH")
	}
	if len(c) == 0 {
		c = []string{"always"}
	}
	return item + " only " + strings.Join(c, " and ")
}

func findStep(s tplSide, id string) int {
	return slices.IndexFunc(s.spec.Actions, func(a templateAction) bool { return a.id() == id })
}

// pairRows lists everything either side holds, files first. A filter keeps
// the rows whose text contains it.
func pairRows(p tplPair, filter string) []tplRow {
	var out []tplRow
	filter = strings.ToLower(filter)
	add := func(kind, header string, keys func(tplSide) []string, text func(tplSide, string) string, state func(k string) string) {
		var all []string
		for _, s := range p.side {
			for _, k := range keys(s) {
				if !slices.Contains(all, k) {
					all = append(all, k)
				}
			}
		}
		if kind == rowFile {
			slices.Sort(all)
		}
		first := true
		for _, k := range all {
			r := tplRow{kind: kind, key: k}
			for i, s := range p.side {
				if r.has[i] = slices.Contains(keys(s), k); r.has[i] {
					r.label[i] = text(s, k)
				}
			}
			switch {
			case !r.has[1]:
				r.state = sideLeft
			case !r.has[0]:
				r.state = sideRight
			default:
				r.state = state(k)
			}
			if filter != "" && !strings.Contains(strings.ToLower(r.label[0]+" "+r.label[1]), filter) {
				continue
			}
			if first {
				r.header, first = header, false
			}
			out = append(out, r)
		}
	}
	plain := func(_ tplSide, k string) string { return k }

	add(rowFile, "Files", func(s tplSide) []string { return slices.Sorted(maps(s.files)) }, plain, func(k string) string {
		a, b := p.side[0].files[k], p.side[1].files[k]
		switch {
		case a.link != "" && a.link == b.link:
			return sideLinked
		case bytes.Equal(a.data, b.data):
			return sideSame
		}
		return sideDiffers
	})
	add(rowStep, "Steps (jat commands it runs)", func(s tplSide) (out []string) {
		for _, a := range s.spec.Actions {
			if id := a.id(); !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
		return
	}, plain, func(k string) string {
		a, b := p.side[0].spec.Actions[findStep(p.side[0], k)], p.side[1].spec.Actions[findStep(p.side[1], k)]
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if string(ja) == string(jb) {
			return sideSame
		}
		return sideDiffers
	})
	add(rowWhen, "Conditions (when)", func(s tplSide) []string { return slices.Sorted(maps(s.spec.When)) },
		func(s tplSide, k string) string { return whenText(k, s.spec.When[k]) }, func(k string) string {
			if p.side[0].spec.When[k] == p.side[1].spec.When[k] {
				return sideSame
			}
			return sideDiffers
		})
	add(rowExtends, "Built on (extends)", func(s tplSide) []string { return s.spec.Extends }, plain,
		func(string) string { return sideSame })
	return out
}

// ---- lines: one file, side by side --------------------------------------------

// tplLine pairs what the two sides have at one place. idx is the line's
// position in its file, or where it would go when that side lacks it.
type tplLine struct {
	text [2]string
	has  [2]bool
	idx  [2]int
	same bool
}

func (l tplLine) oneSided() bool { return l.has[0] != l.has[1] }

// settingKey names the setting a line sets, so `font-size = 14` lines up with
// `font-size = 11` and is replaced, while two unrelated lines never are.
// Splitting at the last '=' keeps repeatable keys apart: "keybind = cmd+left"
// and "keybind = cmd+right" are different settings. When unsure it answers
// "", and the lines simply stay separate.
func settingKey(l string) string {
	t := strings.TrimSpace(l)
	if t == "" || t[0] == '#' || t[0] == ';' {
		return ""
	}
	i := strings.LastIndexByte(t, '=')
	if i <= 0 {
		return ""
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(t[:i], "=", " = ")), " ")
}

func alignLines(a, b []string) []tplLine {
	var out []tplLine
	i, j := 0, 0
	ops := lineDiff(a, b)
	for k := 0; k < len(ops); {
		if ops[k].kind == ' ' {
			out = append(out, tplLine{text: [2]string{a[i], b[j]}, has: [2]bool{true, true}, idx: [2]int{i, j}, same: true})
			i, j, k = i+1, j+1, k+1
			continue
		}
		ei, ej := i, j
		for ; k < len(ops) && ops[k].kind != ' '; k++ {
			if ops[k].kind == '-' {
				ei++
			} else {
				ej++
			}
		}
		left := func() {
			out = append(out, tplLine{text: [2]string{a[i], ""}, has: [2]bool{true, false}, idx: [2]int{i, j}})
			i++
		}
		right := func() {
			out = append(out, tplLine{text: [2]string{"", b[j]}, has: [2]bool{false, true}, idx: [2]int{i, j}})
			j++
		}
		for i < ei {
			key, hit := settingKey(a[i]), -1
			for q := j; key != "" && q < ej; q++ {
				if settingKey(b[q]) == key {
					hit = q
					break
				}
			}
			if hit < 0 {
				left()
				continue
			}
			for j < hit {
				right()
			}
			out = append(out, tplLine{text: [2]string{a[i], b[j]}, has: [2]bool{true, true}, idx: [2]int{i, j}})
			i, j = i+1, j+1
		}
		for j < ej {
			right()
		}
	}
	return out
}

// ---- changes ------------------------------------------------------------------

type tplOp string

const (
	opCopy   tplOp = "copy"
	opMove   tplOp = "move"
	opRemove tplOp = "remove"
	opLink   tplOp = "link"
)

func (o tplOp) done() string {
	return map[tplOp]string{opCopy: "copied", opMove: "moved", opRemove: "removed", opLink: "linked"}[o]
}

func (p *tplPair) writable(op tplOp, from int) error {
	to := 1 - from
	if op != opRemove && p.side[to].builtin {
		return fmt.Errorf("%s is built in, so it cannot be changed", p.side[to].name)
	}
	if op != opCopy && p.side[from].builtin {
		return fmt.Errorf("%s is built in: copy from it, but it cannot lose or share anything", p.side[from].name)
	}
	return nil
}

// tplClash is what a whole-file change would do to a different file already
// there. It is asked about, never assumed.
type tplClash struct {
	files        []string
	missing      int      // lines only the source has
	lost         []string // lines only the target has, or has with another value
	targetLinked bool     // the target is a link, so adding lines would mean its own copy
}

func (p *tplPair) clash(op tplOp, from int, rows []tplRow) *tplClash {
	if op == opRemove {
		return nil
	}
	to := 1 - from
	c := &tplClash{}
	for _, r := range rows {
		if r.kind != rowFile || r.state != sideDiffers {
			continue
		}
		c.files = append(c.files, r.key)
		c.targetLinked = c.targetLinked || p.side[to].files[r.key].link != ""
		var changed []string
		for _, l := range alignLines(p.side[0].files[r.key].lines(), p.side[1].files[r.key].lines()) {
			text := strings.TrimSpace(l.text[to])
			switch {
			case l.same:
			case l.has[0] && l.has[1]:
				changed = append(changed, text)
			case l.has[from]:
				c.missing++
			case text != "":
				c.lost = append(c.lost, text)
			}
		}
		c.lost = append(c.lost, changed...)
	}
	if len(c.files) == 0 {
		return nil
	}
	return c
}

// sharedPath is where linking puts a file inside the shared folder:
// <config item>/<name>, without the leading dot, so ~/.gitconfig becomes
// git/gitconfig and ~/.config/ghostty/config becomes ghostty/config.
func sharedPath(dir, rel string) string {
	item, name := "", path.Base(rel)
	if items := coveringItems(rel); len(items) > 0 {
		item = items[0]
		for _, pat := range configs[item].Paths {
			if strings.HasPrefix(rel, pat+"/") {
				name = strings.TrimPrefix(rel, pat+"/")
			}
		}
	}
	return filepath.Join(dir, item, filepath.FromSlash(strings.TrimPrefix(name, ".")))
}

// apply makes one change to every row given, or none of them. merge adds the
// lines a differing target lacks and keeps the rest, instead of replacing it.
// It returns how many rows changed.
func (p *tplPair) apply(op tplOp, from int, rows []tplRow, merge bool, sharedDir string) (int, error) {
	if err := p.writable(op, from); err != nil {
		return 0, err
	}
	next := p.clone()
	n := 0
	for _, r := range rows {
		if !r.has[from] {
			continue
		}
		did, err := next.applyRow(op, from, r, merge, sharedDir)
		if err != nil {
			return 0, err
		}
		if did {
			n++
		}
	}
	*p = next
	return n, nil
}

func (p *tplPair) applyRow(op tplOp, from int, r tplRow, merge bool, sharedDir string) (bool, error) {
	src, dst := &p.side[from], &p.side[1-from]
	has := r.has[1-from]
	takes := op == opCopy || op == opMove
	gives := op == opMove || op == opRemove
	settled := has && (r.state == sideSame || r.state == sideLinked) // nothing left to copy

	switch r.kind {
	case rowFile:
		f := src.files[r.key]
		if op == opLink {
			return p.linkFile(src, dst, r.key, sharedDir)
		}
		if takes && !settled {
			if merge && has {
				if !f.isText() || !dst.files[r.key].isText() {
					return false, fmt.Errorf("%s is not a text file, so it can only be replaced", r.key)
				}
				f = mergeInto(dst.files[r.key], f, 1-from)
			}
			dst.files[r.key] = f // a link is copied as the same link, never as a second copy
		}
		if gives {
			delete(src.files, r.key)
		}
	case rowStep:
		if op == opLink {
			return false, errors.New("only files can be shared: copy the step instead")
		}
		a := src.spec.Actions[findStep(*src, r.key)]
		if takes && !settled {
			if i := findStep(*dst, r.key); i >= 0 {
				dst.spec.Actions[i] = a
			} else {
				dst.spec.Actions = append(dst.spec.Actions, a)
			}
		}
		if gives {
			src.spec.Actions = slices.DeleteFunc(src.spec.Actions, func(x templateAction) bool { return x.id() == r.key })
		}
	case rowWhen:
		if op == opLink {
			return false, errors.New("only files can be shared: copy the condition instead")
		}
		if takes {
			dst.spec.When[r.key] = src.spec.When[r.key]
		}
		if gives {
			delete(src.spec.When, r.key)
		}
	case rowExtends:
		if op == opLink {
			return false, errors.New("only files can be shared: copy the row instead")
		}
		if takes && !has {
			if r.key == dst.name {
				return false, fmt.Errorf("%s cannot be built on itself", dst.name)
			}
			dst.spec.Extends = append(dst.spec.Extends, r.key)
		}
		if gives {
			src.spec.Extends = slices.DeleteFunc(src.spec.Extends, func(s string) bool { return s == r.key })
		}
	}
	return gives || !settled, nil
}

// mergeInto adds to dst the lines only src has, where they sit in src. What
// dst already has, including its own values, stays. A linked dst becomes its
// own copy: adding through the link would change every template that uses it.
func mergeInto(dst, src tplFile, to int) tplFile {
	pair := [2][]string{src.lines(), dst.lines()}
	if to == 0 {
		pair[0], pair[1] = pair[1], pair[0]
	}
	lines := slices.Clone(dst.lines())
	al := alignLines(pair[0], pair[1])
	for q := len(al) - 1; q >= 0; q-- {
		if l := al[q]; l.has[1-to] && !l.has[to] {
			lines = slices.Insert(lines, l.idx[to], l.text[1-to])
		}
	}
	out := dst.withLines(lines)
	out.link = ""
	return out
}

// linkFile makes both templates use one file. A file that is already a link
// is shared where it is; otherwise it moves to the shared folder.
func (p *tplPair) linkFile(src, dst *tplSide, rel, sharedDir string) (bool, error) {
	f := src.files[rel]
	if was, ok := dst.files[rel]; ok && f.link != "" && was.link == f.link {
		return false, nil
	}
	if f.link == "" {
		if was, ok := dst.files[rel]; ok && was.link != "" && bytes.Equal(was.data, f.data) {
			f.link = was.link // the other side already shares these contents
		} else {
			if sharedDir == "" {
				return false, errors.New("no shared folder chosen")
			}
			target := sharedPath(sharedDir, rel)
			have, pending := p.shared[target]
			if !pending {
				if b, err := os.ReadFile(target); err == nil {
					have = tplFile{data: b}
				} else if !errors.Is(err, fs.ErrNotExist) {
					return false, err
				} else {
					have = tplFile{data: f.data}
					p.shared[target] = tplFile{data: f.data, mode: f.mode}
				}
			}
			if !bytes.Equal(have.data, f.data) {
				return false, fmt.Errorf("%s already exists and is different: nothing was changed", target)
			}
			f.link = target
		}
		src.files[rel] = f
	}
	dst.files[rel] = f
	return true, nil
}

// ownCopy turns a link back into the template's own file.
func (p *tplPair) ownCopy(side int, rel string) error {
	s := &p.side[side]
	if s.builtin {
		return fmt.Errorf("%s is built in, so it cannot be changed", s.name)
	}
	f, ok := s.files[rel]
	if !ok || f.link == "" {
		return errors.New("that is not a shared file, so there is nothing to separate")
	}
	f.link = ""
	s.files[rel] = f
	return nil
}

// applyLines makes one change to the given lines of a file. It returns how
// many lines changed.
func (p *tplPair) applyLines(op tplOp, from int, rel string, lines []tplLine) (int, error) {
	if op == opLink {
		return 0, errors.New("whole files are shared, not lines: esc back to the list first")
	}
	if err := p.writable(op, from); err != nil {
		return 0, err
	}
	to := 1 - from
	src, okS := p.side[from].files[rel]
	dst, okD := p.side[to].files[rel]
	if !okS {
		return 0, fmt.Errorf("%s has no lines here", p.side[from].name)
	}
	if (op != opCopy && src.link != "") || (op != opRemove && dst.link != "") {
		return 0, errors.New("that file is shared with other templates: press o to give this one its own copy, then change it")
	}
	sl, dl := slices.Clone(src.lines()), slices.Clone(dst.lines())
	sorted := slices.Clone(lines)
	slices.SortStableFunc(sorted, func(a, b tplLine) int { // bottom up, so earlier positions stay true
		if d := b.idx[from] - a.idx[from]; d != 0 {
			return d
		}
		return b.idx[to] - a.idx[to]
	})
	n := 0
	for _, l := range sorted {
		if !l.has[from] || (l.same && op == opCopy) {
			continue
		}
		if op != opRemove {
			if l.has[to] {
				dl[l.idx[to]] = l.text[from]
			} else {
				dl = slices.Insert(dl, l.idx[to], l.text[from])
			}
		}
		if op != opCopy {
			sl = slices.Delete(sl, l.idx[from], l.idx[from]+1)
		}
		n++
	}
	if n == 0 {
		return 0, nil
	}
	if op != opRemove {
		if !okD {
			dst.mode = src.mode
		}
		p.side[to].files[rel] = dst.withLines(dl)
	}
	if op != opCopy {
		if len(sl) == 0 {
			delete(p.side[from].files, rel)
		} else {
			p.side[from].files[rel] = src.withLines(sl)
		}
	}
	return n, nil
}

// ---- advice: things worth saying about a change ----------------------------------

// companionStep is the install step that belongs with a file and stayed
// behind: taking the Ghostty config without `install ghostty`.
func (p *tplPair) companionStep(from int, rel string) (templateAction, bool) {
	for _, item := range coveringItems(rel) {
		id := "install " + item
		if i := findStep(p.side[from], id); i >= 0 && findStep(p.side[1-from], id) < 0 {
			return p.side[from].spec.Actions[i], true
		}
	}
	return templateAction{}, false
}

// stepMisfit says why a step cannot work on the systems a template is for.
func stepMisfit(a templateAction, profiles []string, tbl map[string]Tool) string {
	if len(profiles) == 0 {
		return ""
	}
	if strings.HasPrefix(a.Do, "mac-") && !slices.Contains(profiles, "macos") {
		return a.id() + " only works on macOS"
	}
	if a.Do == "install" {
		for _, pr := range profiles {
			if _, _, err := resolve(tbl[a.Tool], pr, ""); err == nil {
				return ""
			}
		}
		return "jat has no way to install " + a.Tool + " on " + strings.Join(profiles, " or ")
	}
	return ""
}

// twinName is the other name Ghostty reads its config from. With both there,
// config.ghostty wins, so a second file can be ignored without a word.
func twinName(rel string) string {
	switch rel {
	case ".config/ghostty/config":
		return ".config/ghostty/config.ghostty"
	case ".config/ghostty/config.ghostty":
		return ".config/ghostty/config"
	}
	return ""
}

// ---- checking and saving -------------------------------------------------------

// materialise writes a side as an ordinary template under dir, links
// followed, and returns its path. For the loader to read, not to keep.
func (s tplSide) materialise(dir string) (string, error) {
	root := filepath.Join(dir, s.name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(root, "template.json"), []byte(specJSON(s.spec)), 0o644); err != nil {
		return "", err
	}
	for rel, f := range s.files {
		p := filepath.Join(root, "home", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(p, f.data, f.mode|0o200); err != nil {
			return "", err
		}
	}
	return root, nil
}

// check runs the side through the real loader on every system it is for, so
// a template that would refuse to load is never written.
func (s tplSide) check(home string, tbl map[string]Tool) error {
	tmp, err := os.MkdirTemp("", "jat-template-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir, err := s.materialise(tmp)
	if err != nil {
		return err
	}
	if len(s.spec.Profiles) > 0 {
		for _, pr := range s.spec.Profiles {
			if _, err := loadTemplate(dir, home, pr, tbl); err != nil {
				return err
			}
		}
		return nil
	}
	// For any system: it has to load on at least one.
	for _, pr := range knownProfiles() {
		if _, err = loadTemplate(dir, home, pr, tbl); err == nil {
			return nil
		}
	}
	return err
}

// writeAtomic replaces path with data, or leaves it as it was. A link at
// path is replaced, not written through.
func writeAtomic(p string, data []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".jat-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(f.Name(), mode); err != nil {
		return err
	}
	return os.Rename(f.Name(), p)
}

// save writes what changed since orig. Shared files go first, so a link never
// points at something missing; removals go last, so a move that fails half
// way leaves the file in both places rather than in neither.
func (p *tplPair) save(orig tplPair, home string, tbl map[string]Tool) error {
	var dirty []int
	for i := range p.side {
		if !p.side[i].builtin && sideDirty(p.side[i], orig.side[i]) {
			dirty = append(dirty, i)
		}
	}
	for _, i := range dirty {
		s, o := p.side[i], orig.side[i]
		if err := s.check(home, tbl); err != nil {
			return err
		}
		if s.isNew {
			if _, err := os.Lstat(s.dir); err == nil {
				return fmt.Errorf("%s appeared since you started: nothing was saved", s.dir)
			}
			continue
		}
		now, err := loadSide(s.dir, home)
		if err != nil {
			return err
		}
		if sideDirty(now, o) {
			return fmt.Errorf("template %s was changed by something else since you opened it: nothing was saved", s.name)
		}
	}
	used := map[string]bool{}
	for _, s := range p.side {
		for _, f := range s.files {
			used[f.link] = true
		}
	}
	for target, f := range p.shared {
		if !used[target] {
			continue
		}
		if b, err := os.ReadFile(target); err == nil {
			if !bytes.Equal(b, f.data) {
				return fmt.Errorf("%s appeared since you started and is different", target)
			}
			continue
		}
		if err := writeAtomic(target, f.data, f.mode); err != nil {
			return err
		}
	}
	for _, i := range dirty {
		s, o := p.side[i], orig.side[i]
		for _, rel := range slices.Sorted(maps(s.files)) {
			f := s.files[rel]
			if was, ok := o.files[rel]; ok && !s.isNew && sameFile(f, was) {
				continue
			}
			dest := filepath.Join(s.dir, "home", filepath.FromSlash(rel))
			if f.link == "" {
				if err := writeAtomic(dest, f.data, f.mode); err != nil {
					return err
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			// Both ends resolved, or ".." would climb the wrong tree.
			from, err := filepath.EvalSymlinks(filepath.Dir(dest))
			if err != nil {
				return err
			}
			to, err := filepath.EvalSymlinks(f.link)
			if err != nil {
				return err
			}
			rl, err := filepath.Rel(from, to)
			if err != nil {
				return err
			}
			tmp := dest + ".jat-link"
			os.Remove(tmp)
			if err := os.Symlink(rl, tmp); err != nil {
				return err
			}
			if err := os.Rename(tmp, dest); err != nil {
				return err
			}
		}
		if s.isNew || specJSON(s.spec) != specJSON(o.spec) {
			if err := writeAtomic(filepath.Join(s.dir, "template.json"), []byte(specJSON(s.spec)), 0o644); err != nil {
				return err
			}
		}
	}
	for _, i := range dirty {
		s, o := p.side[i], orig.side[i]
		for rel := range o.files {
			if _, ok := s.files[rel]; ok {
				continue
			}
			dest := filepath.Join(s.dir, "home", filepath.FromSlash(rel))
			if err := os.Remove(dest); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			for d := filepath.Dir(dest); d != filepath.Join(s.dir, "home") && strings.HasPrefix(d, s.dir); d = filepath.Dir(d) {
				if os.Remove(d) != nil { // stops at the first folder that still holds something
					break
				}
			}
		}
	}
	return nil
}

// repoRoot is the git checkout a path is in, or "".
func repoRoot(p string) string {
	for d := p; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if d == filepath.Dir(d) {
			return ""
		}
	}
}
