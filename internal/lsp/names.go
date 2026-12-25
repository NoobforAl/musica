package lsp

import (
	"path"
	"slices"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// kind says what a name is for.
type kind string

const (
	aPlayer      kind = "player"
	aPattern     kind = "pattern"
	aValue       kind = "value"
	anInput      kind = "input"
	aPiece       kind = "composition"
	aSection     kind = "section"
	anInstrument kind = "instrument"
	anEnsemble   kind = "ensemble"
	aFile        kind = "file"
)

// symbol is one thing with a name. Two symbols with the same name differ in file or place.
type symbol struct {
	kind kind
	file string // empty for what comes with Musica
	at   int    // where it is made
	name string
}

// mention is a place where a symbol is written.
type mention struct {
	symbol
	file string // where it is written
	span source.Span
}

// made reports whether this is the place that makes the symbol.
func (m mention) made() bool { return m.symbol.file == m.file && m.at == m.span.Start }

// player is what is known about a short name.
type player struct {
	symbol
	instrument string
}

// ensemble is a group of players, with the file that it is in.
type ensemble struct {
	symbol
	members map[string]player
}

// names are the names of one file. They follow the same rules as package sema.
type names struct {
	tree        *syntax.File
	uses        map[string]player
	files       map[string]string // the file behind a nickname
	patterns    map[string]symbol
	inputs      map[symbol]*syntax.Pattern
	values      map[string]symbol
	named       map[symbol]*syntax.Named
	instruments map[string]symbol
	ensembles   map[string]ensemble
	pieces      map[string]symbol
	mentions    []mention
	w           *world
}

// world reads files for their names. Each file is read once.
type world struct {
	// read gives nil if there is no such file in the folder.
	read  func(folder, name string) *syntax.File
	list  func(folder, name string) []string // the .muse files in a folder; may be nil
	files map[string]*names
	most  int // how many files are read; package sema has the same limit for one piece
}

// mostUsed is the limit for one piece with the files that it uses.
const mostUsed = 200

func newWorld(most int, read func(folder, name string) *syntax.File) *world {
	return &world{read: read, files: map[string]*names{}, most: most}
}

// names returns the names of a file, or nil.
func (w *world) names(file string) *names { return w.used(path.Dir(file), file) }

// used returns the names of a file that must be in a folder.
func (w *world) used(folder, file string) *names {
	if n, ok := w.files[file]; ok {
		return n // nil while it is being read, for files that use each other
	}
	if len(w.files) >= w.most {
		return nil // names are not enough to notice a circle where A.muse and a.muse are one file
	}
	w.files[file] = nil
	var tree *syntax.File
	if file != "" {
		tree = w.read(folder, file)
	}
	if tree == nil {
		return nil
	}
	n := &names{
		tree: tree, uses: map[string]player{}, files: map[string]string{}, patterns: map[string]symbol{}, inputs: map[symbol]*syntax.Pattern{},
		values: map[string]symbol{}, named: map[symbol]*syntax.Named{},
		instruments: map[string]symbol{}, ensembles: map[string]ensemble{}, pieces: map[string]symbol{}, w: w,
	}
	n.collect()
	w.files[file] = n
	for _, d := range tree.Decls {
		n.decl(d)
	}
	return n
}

func (n *names) file() string { return n.tree.Source.Name }

func (n *names) symbol(k kind, name syntax.Name) symbol {
	return symbol{k, n.file(), name.Span.Start, name.Text}
}

// usedFile is the name of the file in use "patterns/basic", or "" if it may not be used.
func (n *names) usedFile(u *syntax.Use) string {
	if !sema.InFolder(u.What.Text) {
		return ""
	}
	own := path.Join(path.Dir(n.file()), u.What.Text+".muse")
	inside, short := sema.InPackage(u.What.Text)
	if !short || n.w.used(path.Dir(n.file()), own) != nil {
		return own
	}
	// The packages are in the folder of the piece, which may be one above.
	for dir, k := path.Dir(n.file()), 0; k < 4; dir, k = path.Dir(dir), k+1 {
		if file := path.Join(dir, inside); n.w.used(dir, file) != nil {
			return file
		}
	}
	return own
}

// collect finds what the file makes, and what it gets from other files.
func (n *names) collect() {
	for _, d := range n.tree.Decls {
		switch d := d.(type) {
		case *syntax.Instrument:
			if _, ok := n.instruments[d.Name.Text]; !ok {
				n.instruments[d.Name.Text] = n.symbol(anInstrument, d.Name)
			}
		case *syntax.Ensemble:
			n.ensembles[d.Name.Text] = ensemble{n.symbol(anEnsemble, d.Name), n.members(d)}
		case *syntax.Pattern:
			if _, ok := n.patterns[d.Name.Text]; !ok {
				s := n.symbol(aPattern, d.Name)
				n.patterns[d.Name.Text], n.inputs[s] = s, d
			}
		case *syntax.Named:
			if _, ok := n.values[d.Name.Text]; !ok {
				s := n.symbol(aValue, d.Name)
				n.values[d.Name.Text], n.named[s] = s, d
			}
		case *syntax.Composition:
			if _, ok := n.pieces[d.Name.Text]; !ok {
				n.pieces[d.Name.Text] = n.symbol(aPiece, d.Name)
			}
		}
	}
	for _, d := range n.tree.Decls {
		u, ok := d.(*syntax.Use)
		switch {
		case !ok:
		case u.File:
			folder := path.Dir(n.file())
			if inside := n.folder(u); inside != nil {
				for _, file := range inside {
					nick := strings.TrimSuffix(path.Base(file), ".muse")
					if _, ok := n.files[nick]; !ok && sema.ShortName(nick) {
						n.files[nick] = file
					}
					n.join(n.w.used(folder, file), nil)
				}
				continue
			}
			other := n.w.used(folder, n.usedFile(u))
			if len(u.Names) > 0 {
				n.join(other, u.Names)
				continue
			}
			nick := u.As.Text
			if nick == "" {
				nick = path.Base(u.What.Text)
			}
			n.files[nick] = n.usedFile(u)
			n.join(other, nil)
		default:
			if p := n.use(u); n.uses[p.name].name == "" {
				n.uses[p.name] = p
			}
		}
	}
}

// folder lists the files of a used folder, or gives nil if the name means a file.
func (n *names) folder(u *syntax.Use) (files []string) {
	if n.w.list == nil || !sema.InFolder(u.What.Text) || n.w.used(path.Dir(n.file()), n.usedFile(u)) != nil {
		return nil
	}
	folder := path.Join(path.Dir(n.file()), u.What.Text)
	for _, name := range n.w.list(path.Dir(n.file()), folder) {
		if file := path.Join(folder, name); file != n.file() {
			files = append(files, file)
		}
	}
	return files
}

// join adds the names of another file: its instruments and ensembles, or only those in a list.
func (n *names) join(other *names, only []syntax.Name) {
	if other == nil {
		return
	}
	wanted := func(name string) bool {
		return only == nil || slices.ContainsFunc(only, func(x syntax.Name) bool { return x.Text == name })
	}
	for k, v := range other.instruments {
		if _, ok := n.instruments[k]; !ok && wanted(k) {
			n.instruments[k] = v
		}
	}
	for k, v := range other.ensembles {
		if _, ok := n.ensembles[k]; !ok && wanted(k) {
			n.ensembles[k] = v
		}
	}
	for _, x := range only {
		if s, ok := other.patterns[x.Text]; ok && n.patterns[x.Text].name == "" {
			n.patterns[x.Text], n.inputs[s] = s, other.inputs[s]
		}
		if s, ok := other.values[x.Text]; ok && n.values[x.Text].name == "" {
			n.values[x.Text], n.named[s] = s, other.named[s]
		}
	}
}

// use is the player that a line makes. Without as, the instrument is also the name.
func (n *names) use(u *syntax.Use) player {
	name := u.As
	if name.Text == "" {
		name = u.What
	}
	return player{n.symbol(aPlayer, name), u.What.Text}
}

func (n *names) members(e *syntax.Ensemble) map[string]player {
	out := map[string]player{}
	for _, u := range e.Members {
		p := n.use(u)
		out[p.name] = p
	}
	return out
}

// group finds an ensemble by name. The ones of Musica have no file.
func (n *names) group(name string) (ensemble, bool) {
	if e, ok := n.ensembles[name]; ok {
		return e, true
	}
	d := instrument.Ensembles[name]
	if d == nil {
		return ensemble{}, false
	}
	e := ensemble{symbol{kind: anEnsemble, name: name}, map[string]player{}}
	for _, u := range d.Members {
		e.members[u.As.Text] = player{symbol{kind: aPlayer, name: u.As.Text}, u.What.Text}
	}
	return e, true
}

// ---- Where names are written ----

func (n *names) add(s symbol, at syntax.Name) {
	span := at.Span
	written := n.tree.Source.Text[span.Start:span.End]
	switch written {
	case at.Text, `"` + at.Text + `"`:
	case at.Text + ".":
		span.End-- // vi.D5
	default:
		return // such as human(woman, high), which is not a name
	}
	n.mentions = append(n.mentions, mention{s, n.file(), span})
}

func (n *names) instrument(at syntax.Name) {
	if s, ok := n.instruments[at.Text]; ok {
		n.add(s, at)
	} else if instrument.Built[at.Text] != nil {
		n.add(symbol{kind: anInstrument, name: at.Text}, at)
	}
}

// place is where a line of notes stands.
type place struct {
	members map[string]player
	inputs  map[string]symbol
}

func (n *names) player(at syntax.Name, pl place) {
	for _, m := range []map[string]player{pl.members, n.uses} {
		if p, ok := m[at.Text]; ok {
			n.add(p.symbol, at)
			return
		}
	}
	n.instrument(at)
}

func (n *names) used(u *syntax.Use) {
	if u.File {
		at := u.What
		for _, x := range u.Names {
			n.pattern(x, "")
			n.value(x, "")
			n.instrument(x)
			if e, ok := n.ensembles[x.Text]; ok {
				n.add(e.symbol, x)
			}
		}
		if n.folder(u) != nil {
			return
		}
		n.mentions = append(n.mentions, mention{symbol{aFile, n.usedFile(u), 0, at.Text}, n.file(), at.Span})
		return
	}
	n.instrument(u.What)
	if of := u.Setup.VolumeOf; of.Name.Text != "" {
		n.ref(of.From, of.Name, place{})
	}
	for _, x := range u.Setup.Sound {
		n.numbers(x)
	}
	if u.As.Text != "" {
		n.add(n.symbol(aPlayer, u.As), u.As)
	}
}

func (n *names) decl(d syntax.Decl) {
	switch d := d.(type) {
	case *syntax.Use:
		n.used(d)
	case *syntax.Ensemble:
		n.add(n.symbol(anEnsemble, d.Name), d.Name)
		for _, u := range d.Members {
			n.used(u)
		}
	case *syntax.Instrument:
		n.add(n.symbol(anInstrument, d.Name), d.Name)
		n.instrument(d.Like)
		for _, l := range d.Layers {
			n.instrument(l.Name)
		}
	case *syntax.Composition:
		n.add(n.symbol(aPiece, d.Name), d.Name)
		pl := place{members: n.membersIn(d)}
		n.body(d.Body, pl, sections(n, d.Body))
	case *syntax.Pattern:
		n.add(n.symbol(aPattern, d.Name), d.Name)
		pl := place{inputs: map[string]symbol{}}
		for _, x := range d.Params {
			pl.inputs[x.Name.Text] = n.symbol(anInput, x.Name)
			n.add(pl.inputs[x.Name.Text], x.Name)
		}
		n.body(d.Body, pl, nil)
	case *syntax.Named:
		n.add(n.symbol(aValue, d.Name), d.Name)
		for _, x := range d.For {
			n.instrument(x)
		}
		n.items(d.Items, place{})
	case *syntax.Main:
		n.body(d.Settings, place{}, nil)
		for _, x := range d.Effects {
			n.numbers(x)
		}
		for _, p := range d.Plays {
			n.play(p)
		}
	}
}

// membersIn are the players that a composition gets with the word players.
func (n *names) membersIn(c *syntax.Composition) map[string]player {
	out := map[string]player{}
	for _, s := range c.Body {
		if s, ok := s.(*syntax.Setting); ok && s != nil && s.Word == "players" && len(s.Values) > 0 {
			e, _ := n.group(s.Values[0].Text)
			for k, v := range e.members {
				out[k] = v
			}
		}
	}
	return out
}

func sections(n *names, body []syntax.Stmt) map[string]symbol {
	out := map[string]symbol{}
	for _, s := range body {
		if s, ok := s.(*syntax.Section); ok {
			out[s.Name.Text] = n.symbol(aSection, s.Name)
		}
	}
	return out
}

func (n *names) play(p *syntax.Play) {
	inFile := ""
	for _, x := range p.Prefix {
		if f, ok := n.files[x.Text]; ok {
			inFile = f
		} else {
			n.player(x, place{})
		}
	}
	n.target(p.Target, inFile)
	for _, o := range p.Options {
		if o.Name.Text != "after" {
			n.numbers(o)
		}
	}
	n.inputsOf(&p.Call, place{})
	n.player(p.On, place{})
	for _, o := range p.Options {
		if o.Name.Text == "after" && len(o.Values) == 1 {
			n.target(syntax.Name{Text: o.Values[0].Text, Span: o.Values[0].Span}, "")
		}
	}
}

// target is a composition or a pattern.
func (n *names) target(at syntax.Name, inFile string) {
	if s, ok := n.pieces[at.Text]; ok && inFile == "" {
		n.add(s, at)
		return
	}
	n.pattern(at, inFile)
}

func (n *names) pattern(at syntax.Name, inFile string) {
	from := n
	if inFile != "" {
		from = n.w.names(inFile)
	}
	if from != nil {
		if s, ok := from.patterns[at.Text]; ok {
			n.add(s, at)
		}
	}
}

// value is the name of a value, of this file or of another one.
func (n *names) value(at syntax.Name, inFile string) {
	from := n
	if inFile != "" {
		from = n.w.names(inFile)
	}
	if from != nil {
		if s, ok := from.values[at.Text]; ok {
			n.add(s, at)
		}
	}
}

// ref is the name of a value, with the short name of its file if one is written.
func (n *names) ref(from, at syntax.Name, pl place) {
	if from.Text != "" {
		if file, ok := n.files[from.Text]; ok && file != "" {
			n.value(at, file)
		}
		return
	}
	if s, ok := pl.inputs[at.Text]; ok {
		n.add(s, at)
		return
	}
	n.value(at, "")
}

// numbers finds the names of numbers in what follows a setting.
func (n *names) numbers(x syntax.Property) {
	for i, t := range x.Values {
		from := syntax.Name{}
		if t.Kind != syntax.Word || i > 0 && x.Values[i-1].Is("as") {
			continue
		}
		at := n
		if i > 0 && x.Values[i-1].Kind == syntax.Prefix {
			from.Text = x.Values[i-1].Text
			at = n.w.names(n.files[from.Text])
		}
		if at == nil {
			continue
		}
		if d := at.named[at.values[t.Text]]; d != nil && d.Kind.Text == "number" {
			n.ref(from, syntax.Name{Text: t.Text, Span: t.Span}, place{})
		}
	}
	for _, y := range x.Block {
		n.numbers(y)
	}
}

func (n *names) body(body []syntax.Stmt, pl place, parts map[string]symbol) {
	for _, s := range body {
		switch s := s.(type) {
		case *syntax.Setting:
			if s == nil {
				continue
			}
			if s.Player.Text != "" {
				n.player(s.Player, pl)
			}
			if len(s.Values) == 0 {
				continue
			}
			at := syntax.Name{Text: s.Values[0].Text, Span: s.Values[0].Span}
			switch s.Word {
			default:
				n.numbers(syntax.Property{Values: s.Values})
			case "key", "language", "feel", "by", "meter", "pickup":
			case "instrument":
				n.instrument(at)
			case "players":
				if e, ok := n.group(at.Text); ok {
					n.add(e.symbol, at)
				}
			}
		case *syntax.Loud:
			n.player(s.Player, pl)
		case *syntax.At:
			n.body([]syntax.Stmt{s.Do}, pl, parts)
		case *syntax.Section:
			n.add(n.symbol(aSection, s.Name), s.Name)
			n.body(s.Body, pl, parts)
		case *syntax.Order:
			for _, x := range s.Names {
				if made, ok := parts[x.Text]; ok {
					n.add(made, x)
				}
			}
		case *syntax.Part:
			n.player(s.Name, pl)
			n.body(s.Body, pl, parts)
		case *syntax.Measure:
			n.body(s.Body, pl, parts)
		case *syntax.Repeat:
			n.body(s.Body, pl, parts)
			for _, e := range s.Ending {
				n.body(e.Body, pl, parts)
			}
		case *syntax.Ending:
			n.body(s.Body, pl, parts)
		case *syntax.Line:
			n.items(s.Items, pl)
		}
	}
}

func (n *names) items(items []syntax.Item, pl place) {
	for i := range items {
		it := &items[i]
		inFile := ""
		for k, x := range it.Prefix {
			_, member := pl.members[x.Text]
			_, used := n.uses[x.Text]
			if f, ok := n.files[x.Text]; ok && !member && !used && (it.Kind == syntax.CallItem || it.Kind == syntax.NoteItem && len(it.Pitches) == 1) && k == len(it.Prefix)-1 {
				inFile = f
				if it.Kind == syntax.NoteItem {
					n.value(it.Pitches[0].Name, f)
				}
				continue
			}
			n.player(x, pl)
		}
		if it.Kind == syntax.CallItem {
			n.pattern(it.Name, inFile)
		}
		n.inputsOf(it, pl)
		if it.Rhythm != nil {
			n.ref(it.Rhythm.From, it.Rhythm.Name, pl)
		}
		for _, p := range it.Pitches {
			if inFile == "" {
				n.ref(p.From, p.Name, pl)
			}
			for _, d := range p.Add {
				n.ref(d.From, d.Name, pl)
			}
		}
		n.items(it.Items, pl)
	}
}

func (n *names) inputsOf(it *syntax.Item, pl place) {
	for _, v := range it.Args {
		if !v.Text {
			n.ref(v.From, v.Name, pl)
		}
	}
	for _, c := range it.Changes {
		n.ref(c.From, c.Value, pl)
	}
}

// at finds the name at an offset, also just after its last letter.
func (n *names) at(offset int) (mention, bool) {
	for _, m := range n.mentions {
		if m.span.Start <= offset && offset <= m.span.End {
			return m, true
		}
	}
	return mention{}, false
}

// head is how a pattern is written, such as Arpeggio(root, times = 2).
func head(p *syntax.Pattern) string {
	if len(p.Params) == 0 {
		return p.Name.Text
	}
	var in []string
	for _, x := range p.Params {
		s := x.Name.Text
		if x.Default != nil {
			s += " = " + x.Default.Name.Text
		}
		in = append(in, s)
	}
	return p.Name.Text + "(" + strings.Join(in, ", ") + ")"
}
