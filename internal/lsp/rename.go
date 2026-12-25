package lsp

import (
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/packages"
	"musicalang/internal/perform"
	"musicalang/internal/plan"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
)

// maxFiles is how many files the server looks through for the uses of a name.
const maxFiles = 1000

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// namesOf returns the names of a file. If its blocks are not clear now, because someone is
// writing, the last ones are used.
func (s *server) namesOf(f *file) *names {
	if f.names == nil {
		w := newWorld(mostUsed, func(folder, name string) *syntax.File {
			tree := s.tree(folder, name)
			if tree != nil && name == f.name && len(tree.Decls) == 0 {
				return closed(tree)
			}
			return tree
		})
		w.list = s.inFolder(f)
		f.names = w.names(f.name)
	}
	if len(f.names.tree.Decls) > 0 || f.before == nil {
		f.before = f.names
	}
	return f.names
}

// closed reads a text again with the } that are still missing at its end, because without
// them the parser does not guess what belongs where.
func closed(f *syntax.File) *syntax.File {
	open := 0
	for _, t := range f.Tokens {
		if t.Is("{") {
			open++
		} else if t.Is("}") {
			open--
		}
	}
	if open <= 0 {
		return f
	}
	src := f.Source
	return syntax.Parse(source.New(src.Name, src.Text+strings.Repeat("\n}", open)), &diag.List{})
}

// inFolder lists the files of folders that a piece uses. A piece that was never saved has none.
func (s *server) inFolder(f *file) func(folder, name string) []string {
	if !f.saved {
		return nil
	}
	return func(folder, name string) []string {
		inside, err := filepath.Rel(folder, name)
		if err != nil {
			return nil
		}
		list, _ := studio.ListInside(folder, inside)
		return list
	}
}

func (s *server) at(f *file, p position) (mention, bool) {
	n := s.namesOf(f)
	return n.at(offset(n.tree.Source, p))
}

func (s *server) definition(f *file, p position) any {
	m, ok := s.at(f, p)
	if !ok || m.symbol.file == "" {
		return nil
	}
	n := s.namesOf(f)
	if m.symbol.file != f.name {
		if n = n.w.names(m.symbol.file); n == nil {
			return nil
		}
	}
	tree := n.tree
	end := m.at
	if m.kind != aFile {
		end += len(m.name)
		if strings.HasPrefix(tree.Source.Text[min(m.at, len(tree.Source.Text)):], `"`) {
			end += 2
		}
	}
	if end > len(tree.Source.Text) {
		return nil
	}
	return s.location(tree.Source, source.Span{Start: m.at, End: end})
}

func (s *server) highlights(f *file, p position) any {
	out := []object{}
	n := s.namesOf(f)
	if m, ok := s.at(f, p); ok {
		for _, x := range n.mentions {
			if x.symbol == m.symbol {
				out = append(out, object{"range": rangeOf(n.tree.Source, x.span)})
			}
		}
	}
	return out
}

func (s *server) references(f *file, p position, withMade bool) any {
	out := []location{}
	m, ok := s.at(f, p)
	if !ok {
		return out
	}
	uses, _ := s.mentions(f, m.symbol)
	for _, x := range uses {
		if withMade || !x.made() {
			out = append(out, s.location(x.src, x.span))
		}
	}
	return out
}

type use struct {
	mention
	src *source.File
}

// mentions finds every place where a symbol is written: in this file, and in the files of the
// folder that is open. It reports false if there were too many files to look at all.
func (s *server) mentions(f *file, y symbol) (out []use, all bool) {
	list, all := s.neighbours(f)
	w := newWorld(2*maxFiles, s.reader(list))
	w.list = s.inFolder(f)
	for _, name := range list {
		n := w.names(name)
		if n == nil {
			continue
		}
		for _, m := range n.mentions {
			if m.symbol == y {
				out = append(out, use{m, n.tree.Source})
			}
		}
	}
	return out, all
}

// reader reads the files of a list at the same time, and later gives what was read.
func (s *server) reader(list []string) func(folder, name string) *syntax.File {
	trees := make([]*syntax.File, len(list))
	at := map[string]int{}
	var wait sync.WaitGroup
	places := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i, name := range list {
		if s.open(name) != nil {
			continue // what is open belongs to the server, which does one thing at a time
		}
		at[name] = i
		places <- struct{}{}
		wait.Go(func() {
			defer func() { <-places }()
			trees[i] = parse(path.Dir(name), name)
		})
	}
	wait.Wait()
	return func(folder, name string) *syntax.File {
		if i, ok := at[name]; ok && folder == path.Dir(name) {
			return trees[i]
		}
		return s.tree(folder, name)
	}
}

// neighbours are this file, the other open ones, and those in the folder that is open.
func (s *server) neighbours(f *file) (list []string, all bool) {
	seen := map[string]bool{}
	add := func(name string) {
		if o := s.open(name); o != nil {
			name = o.name // the same letters, large or small
		}
		if !seen[name] {
			seen[name] = true
			list = append(list, name)
		}
	}
	add(f.name)
	for _, uri := range sortedKeys(s.files) {
		add(s.files[uri].name)
	}
	if !f.saved {
		return list, true
	}
	folder := filepath.ToSlash(filepath.Dir(f.name))
	for _, open := range s.folders {
		if strings.HasPrefix(folder+"/", strings.TrimSuffix(open, "/")+"/") {
			folder = open
		}
	}
	all = true
	looked := 0
	_ = filepath.WalkDir(folder, func(name string, d fs.DirEntry, err error) error {
		looked++
		switch {
		case err != nil:
			return nil
		case looked > 50*maxFiles || len(list) > maxFiles:
			all = false
			return fs.SkipAll
		case d.IsDir() && name != folder && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules"):
			return fs.SkipDir
		case d.Type().IsRegular() && strings.HasSuffix(name, ".muse"):
			add(filepath.ToSlash(name))
		}
		return nil
	})
	return list, all
}

// ---- Rename ----

func (s *server) canRename(f *file, p position) (any, error) {
	n := s.namesOf(f)
	m, ok := s.at(f, p)
	switch {
	case !ok:
		return nil, refuse("There is no name here that can be changed.")
	case m.kind == aFile:
		return nil, refuse("This is the name of a file. Rename the file itself.")
	case m.symbol.file == "":
		return nil, refuse("%s comes with Musica, so it keeps its name.", m.name)
	case packages.Inside(m.symbol.file):
		return nil, refuse("%s belongs to a package, so it keeps its name.", m.name)
	case m.kind == aPlayer && n.isInstrument(m):
		return nil, refuse("To give %s a short name, write: use %s as %s", m.name, m.name, strings.ToLower(m.name[:min(2, len(m.name))]))
	}
	span := m.span
	if n.tree.Source.Text[span.Start] == '"' {
		span.Start++
		span.End--
	}
	return object{"range": rangeOf(n.tree.Source, span), "placeholder": m.name}, nil
}

// isInstrument reports whether a player has no short name, as after use Violin.
func (n *names) isInstrument(m mention) bool {
	p, ok := n.uses[m.name]
	return ok && p.symbol == m.symbol && p.instrument == m.name
}

func (s *server) rename(f *file, p position, to string) (*workspaceEdit, error) {
	if _, err := s.canRename(f, p); err != nil {
		return nil, err
	}
	m, _ := s.at(f, p)
	if c := s.check(f); !c.Fine() {
		return nil, refuse("Correct the mistakes first. Musica can then make sure that the music stays the same.")
	}
	uses, all := s.mentions(f, m.symbol)
	if !all {
		return nil, refuse("This folder has too many files to find every place. Open a smaller folder.")
	}
	quoted := slices.ContainsFunc(uses, func(u use) bool { return u.src.Text[u.span.Start] == '"' })
	if why := unusable(m.kind, to, quoted); why != "" {
		return nil, refuse("%s", why)
	}
	// Work on copies of the texts, and compare the music before anything changes.
	texts := map[string]string{}
	edits := map[string][]textEdit{}
	for name, list := range byFile(uses) {
		text := list[0].src.Text
		slices.SortFunc(list, func(a, b use) int { return cmp.Compare(b.span.Start, a.span.Start) }) // from the end
		for _, u := range list {
			now := to
			if text[u.span.Start] == '"' {
				now = `"` + to + `"`
			}
			text = text[:u.span.Start] + now + text[u.span.End:]
			uri := s.address(name)
			edits[uri] = append(edits[uri], textEdit{rangeOf(u.src, u.span), now})
		}
		texts[name] = text
	}
	files, _ := s.neighbours(f)
	for _, name := range files {
		if err := s.sameMusic(name, texts, to); err != nil {
			return nil, err
		}
	}
	return &workspaceEdit{edits}, nil
}

func byFile(uses []use) map[string][]use {
	out := map[string][]use{}
	for _, u := range uses {
		out[u.file] = append(out[u.file], u)
	}
	return out
}

// unusable says why a name cannot be used, or "".
func unusable(k kind, to string, quoted bool) string {
	if quoted {
		if to == "" || strings.ContainsAny(to, "\"\r\n") || source.FirstHidden(to) >= 0 {
			return "A name cannot be empty, and cannot have quotes in it."
		}
		return ""
	}
	toks := syntax.Lex(source.New("", to), &diag.List{})
	if len(toks) != 2 || toks[0].Kind != syntax.Word || toks[0].Text != to {
		return "A name is one word of letters and digits, and starts with a letter."
	}
	if why := syntax.Taken(to); why != "" {
		return "\"" + to + "\" cannot be a name, because " + why + "."
	}
	if first := to[:1]; k == aPattern && first == strings.ToLower(first) {
		return "The name of a pattern starts with a capital letter."
	} else if (k == anInput || k == aValue) && first != strings.ToLower(first) {
		return "The name of " + map[kind]string{anInput: "an input", aValue: "a value"}[k] + " starts with a small letter."
	}
	return ""
}

// sameMusic compiles a file with the new texts. A file that was fine must stay fine, and
// must sound the same.
func (s *server) sameMusic(name string, texts map[string]string, to string) error {
	f := s.open(name)
	if f == nil {
		text, err := studio.ReadInside(filepath.Dir(name), filepath.Base(name))
		if err != nil {
			return nil
		}
		f = &file{name: name, saved: true, text: text}
	}
	old := s.check(f)
	touched := texts[name] != ""
	for other := range old.Music.Sources {
		touched = touched || texts[other] != ""
	}
	if !touched || !old.Fine() {
		return nil
	}
	open := func(name string) (string, bool) {
		if text := texts[name]; text != "" {
			return text, true
		}
		return s.openText(name)
	}
	text, ok := open(name)
	if !ok {
		text = f.text
	}
	c := studio.Compile(f.name, text, s.load(f, open))
	if !c.Fine() {
		return refuse("The name %s cannot be used here. In %s: %s", to, filepath.Base(name), c.Diags.Sorted()[0].Message)
	}
	if !slices.Equal(heard(old.Music), heard(c.Music)) {
		return refuse("The music would change with the name %s, so nothing was done.", to)
	}
	return nil
}

// heard lists every sound of the music, without names.
func heard(m *ir.Music) (out []oneNote) {
	add := func(p *plan.Plan, err error) {
		if err != nil {
			return
		}
		mixed := make([]string, len(p.Tracks))
		for i, t := range p.Tracks {
			mixed[i] = fmt.Sprint(t.Gain, t.Pan, t.Fades, t.Pans, t.Bass, t.Middle, t.Treble, t.Even, t.Echo, t.RoomName, t.File)
		}
		for _, n := range p.Notes {
			t := p.Tracks[n.Track]
			out = append(out, oneNote{int64(n.Start), int64(n.Length), n.Key, n.Velocity, t.Program, mixed[n.Track], n.Text, n.Style})
		}
	}
	for _, p := range m.Pieces {
		add(perform.Piece(p))
	}
	if m.Main != nil {
		add(perform.Main(m.Main, ""))
	}
	slices.SortFunc(out, oneNote.compare)
	return out
}

type oneNote struct {
	start, length      int64
	key, velocity, prg int
	mixed, text, style string
}

func (a oneNote) compare(b oneNote) int {
	return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(a.key, b.key), cmp.Compare(a.length, b.length), cmp.Compare(a.velocity, b.velocity),
		cmp.Compare(a.prg, b.prg), cmp.Compare(a.mixed, b.mixed), cmp.Compare(a.text, b.text), cmp.Compare(a.style, b.style))
}

// ---- Outline ----

// Kinds of entries in the outline, which choose the icon.
const (
	symbolModule   = 2
	symbolClass    = 5
	symbolFunction = 12
	symbolVariable = 13
	symbolArray    = 18
	symbolObject   = 19
)

// outline lists the pieces, sections, parts and patterns of a file.
func outline(f *syntax.File) []symbolInfo {
	out := []symbolInfo{}
	src := f.Source
	// A block ends at its }, which only the tokens know.
	ends := map[int]int{}
	var open []int
	for _, t := range f.Tokens {
		if t.Is("{") {
			open = append(open, t.Span.Start)
		} else if t.Is("}") && len(open) > 0 {
			ends[open[len(open)-1]] = t.Span.End
			open = open[:len(open)-1]
		}
	}
	starts := slices.Sorted(maps.Keys(ends))
	whole := func(head source.Span) source.Span {
		i, _ := slices.BinarySearch(starts, head.End)
		if i == len(starts) || strings.TrimSpace(src.Text[head.End:starts[i]]) != "" && !strings.HasPrefix(strings.TrimSpace(src.Text[head.End:starts[i]]), "(") {
			return head
		}
		return source.Span{Start: head.Start, End: ends[starts[i]]}
	}
	entry := func(name syntax.Name, kind int, detail string, head source.Span) symbolInfo {
		title := name.Text
		if title == "" {
			title = detail
		}
		return symbolInfo{Name: title, Detail: detail, Kind: kind, Range: rangeOf(src, whole(head)), Selected: rangeOf(src, name.Span)}
	}
	var inner func(body []syntax.Stmt) []symbolInfo
	inner = func(body []syntax.Stmt) (list []symbolInfo) {
		for _, s := range body {
			switch s := s.(type) {
			case *syntax.Section:
				e := entry(s.Name, symbolObject, "section", s.Span)
				e.Children = inner(s.Body)
				list = append(list, e)
			case *syntax.Part:
				list = append(list, entry(s.Name, symbolArray, "part", s.Span))
			case *syntax.Measure:
				name := syntax.Name{Text: strings.TrimSpace(src.Text[s.Span.Start:s.Span.End]), Span: s.Span}
				list = append(list, entry(name, symbolVariable, "", s.Span))
			}
		}
		return list
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *syntax.Composition:
			e := entry(d.Name, symbolModule, "composition", d.Span)
			e.Children = inner(d.Body)
			out = append(out, e)
		case *syntax.Pattern:
			out = append(out, entry(d.Name, symbolFunction, "pattern", d.Span))
		case *syntax.Named:
			out = append(out, symbolInfo{Name: d.Name.Text, Detail: d.Kind.Text, Kind: symbolVariable, Range: rangeOf(src, d.Span), Selected: rangeOf(src, d.Name.Span)})
		case *syntax.Instrument:
			out = append(out, entry(d.Name, symbolClass, "instrument", d.Span))
		case *syntax.Ensemble:
			out = append(out, entry(d.Name, symbolClass, "ensemble", d.Span))
		case *syntax.Main:
			out = append(out, entry(syntax.Name{Text: "main", Span: d.Span}, symbolModule, "", d.Span))
		}
	}
	return out
}
