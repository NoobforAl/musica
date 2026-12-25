package lsp

import (
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/packages"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// other is a file that the piece could use.
type other struct {
	use, file string // what stands after use, and the full name
	tree      *syntax.File
}

// parsed is a file as it was at some time.
type parsed struct {
	changed time.Time
	size    int64
	tree    *syntax.File
}

const (
	mostOthers = 200     // how many files are read for their names
	mostText   = 4 << 20 // and how much text is in them
)

// others finds the files beside a piece, and in its packages, that use "…" can name. Files
// that did not change are not read again.
func (s *server) others(f *file) (list []other) {
	if !f.saved {
		return nil
	}
	folder := filepath.Dir(f.name)
	looked, text := 0, int64(0)
	now := map[string]parsed{}
	_ = filepath.WalkDir(folder, func(name string, d fs.DirEntry, err error) error {
		looked++
		inside, bad := filepath.Rel(folder, name)
		switch {
		case err != nil || bad != nil:
			return nil
		case looked > maxFiles:
			return fs.SkipAll
		case d.IsDir() && name != folder && (strings.HasPrefix(d.Name(), ".") || strings.Count(filepath.ToSlash(inside), "/") > 2):
			return fs.SkipDir
		case !d.Type().IsRegular() || !strings.HasSuffix(name, ".muse") || s.open(filepath.ToSlash(name)) == f:
			return nil
		}
		o := other{use: strings.TrimSuffix(filepath.ToSlash(inside), ".muse"), file: filepath.ToSlash(name)}
		if p := strings.Split(o.use, "/"); len(p) == 4 && p[0] == packages.Folder {
			if o.use = strings.Join(p[1:], "/"); p[2] == p[3] {
				o.use = p[1] + "/" + p[2] // the short name of a package
			}
		}
		if info, err := d.Info(); err == nil && len(now) < mostOthers && text+info.Size() <= mostText {
			text += info.Size()
			x, known := s.parsed[o.file]
			if !known || x.size != info.Size() || !x.changed.Equal(info.ModTime()) {
				x = parsed{info.ModTime(), info.Size(), parse(folder, name)}
			}
			now[o.file] = x
			o.tree = x.tree
			if s.open(o.file) != nil {
				o.tree = s.tree(folder, o.file) // as it is in the editor, saved or not
			}
		}
		list = append(list, o)
		return nil
	})
	s.parsed = now
	return list
}

// free are the files that the piece does not use yet, and that do not use the piece.
func (n *names) free(list []other) (out []other) {
	at := map[string]*syntax.File{}
	for _, o := range list {
		at[strings.ToLower(o.file)] = o.tree
	}
	own := strings.ToLower(n.file())
	var uses func(file string, seen map[string]bool) bool
	uses = func(file string, seen map[string]bool) bool {
		if file == own || seen[file] || at[file] == nil {
			return file == own
		}
		seen[file] = true
		return slices.ContainsFunc(at[file].Decls, func(d syntax.Decl) bool {
			u, ok := d.(*syntax.Use)
			return ok && u.File && uses(strings.ToLower(path.Join(path.Dir(file), u.What.Text+".muse")), seen)
		})
	}
	for _, o := range list {
		used := false
		for _, file := range n.files {
			used = used || strings.EqualFold(file, o.file)
		}
		if !used && o.tree != nil && !uses(strings.ToLower(o.file), map[string]bool{}) {
			out = append(out, o)
		}
	}
	return out
}

// inside says in a few words what a file has for others.
func (o other) inside() string {
	if o.tree == nil {
		return ""
	}
	var made []string
	for _, d := range o.tree.Decls {
		switch d := d.(type) {
		case *syntax.Instrument:
			made = append(made, d.Name.Text)
		case *syntax.Ensemble:
			made = append(made, d.Name.Text)
		case *syntax.Pattern:
			made = append(made, head(d))
		case *syntax.Named:
			made = append(made, d.Name.Text)
		}
	}
	if len(made) > 6 {
		made = append(made[:6], "…")
	}
	return strings.Join(made, ", ")
}

// nick is the short name that a file gets in this piece, and the words of its use line.
func (n *names) nick(o other) (nick, line string) {
	base := path.Base(o.use)
	nick = n.unused(base)
	line = "use \"" + o.use + "\""
	if nick != base {
		line += " as " + nick
	}
	return nick, line
}

// unused makes a short name that means nothing else in this file.
func (n *names) unused(from string) string {
	var b strings.Builder
	up := false
	for _, r := range from {
		switch {
		case !unicode.IsLetter(r) && (!unicode.IsDigit(r) || b.Len() == 0):
			up = b.Len() > 0
			continue
		case up:
			r = unicode.ToUpper(r)
		}
		b.WriteRune(r)
		up = false
	}
	name := b.String()
	if name == "" {
		name = "other"
	}
	for i := 1; ; i++ {
		try := name
		if i > 1 {
			try += strconv.Itoa(i)
		}
		_, player := n.uses[try]
		_, file := n.files[try]
		if !player && !file && syntax.Taken(try) == "" || i > 99 {
			return try
		}
	}
}

// bringNames offers the instruments or ensembles of files that the piece does not use yet.
// Who takes one also gets the line that uses its file.
func (n *names) bringNames(l *list, others []other, ensembles bool) {
	for _, o := range n.free(others) {
		_, line := n.nick(o)
		for _, d := range o.tree.Decls {
			if i, ok := d.(*syntax.Instrument); ok && !ensembles {
				l.bring(i.Name.Text, kindClass, "from \""+o.use+"\"", line, true)
			}
			if e, ok := d.(*syntax.Ensemble); ok {
				l.bring(e.Name.Text, kindClass, "from \""+o.use+"\"", line, true)
			}
		}
	}
}

// bringPatterns offers the patterns of files that the piece does not use yet: all of them, or
// after a short name only those of the file that would get it.
func (n *names) bringPatterns(l *list, others []other, after string) {
	for _, o := range n.free(others) {
		nick, line := n.nick(o)
		if after != "" && after != nick {
			continue
		}
		for _, d := range o.tree.Decls {
			p, ok := d.(*syntax.Pattern)
			if !ok {
				continue
			}
			label := nick + "." + p.Name.Text
			if after != "" {
				label = p.Name.Text
			}
			l.bring(label, kindFunction, head(p)+" from \""+o.use+"\"", line, true)
		}
	}
}

// bringMusic offers what notes can get from files and instruments that the piece does not use.
func (s *server) bringMusic(l *list, f *file, n *names, x spot, block string, at int) {
	if block == "composition" || block == "section" {
		return
	}
	piece, before := n.pieceAt(at), x.before(1)
	if before.Kind == syntax.Prefix {
		_, file := n.files[before.Text]
		_, use := n.uses[before.Text]
		_, member := n.membersOf(piece)[before.Text]
		if file || use || member {
			before.Text = ""
		}
		if !file {
			n.bringPatterns(l, s.others(f), before.Text)
		}
		return
	}
	n.bringPatterns(l, s.others(f), "")
	if block == "measure" && (len(x.line) == 0 || before.Is("then") || before.Is("also")) {
		n.bringPlayers(l, piece)
	}
}

// bringPlayers offers instruments that nobody plays yet, at the start of a line of notes.
func (n *names) bringPlayers(l *list, piece string) {
	for _, d := range n.tree.Decls {
		c, ok := d.(*syntax.Composition)
		if !ok || c.Name.Text != piece {
			continue
		}
		for _, x := range c.Body {
			if x, ok := x.(*syntax.Setting); ok && x != nil && x.Word == "instrument" {
				return // one instrument plays everything
			}
		}
	}
	plays := map[string]bool{}
	for _, m := range []map[string]player{n.uses, n.membersOf(piece)} {
		for _, p := range m {
			plays[p.instrument] = true
		}
	}
	for _, name := range slices.Concat(sortedKeys(n.instruments), sortedKeys(instrument.Built)) {
		if !plays[name] {
			first := []rune(name)
			first[0] = unicode.ToLower(first[0])
			short := n.unused(string(first))
			l.bring(short+".", kindVariable, "a new player: "+name, "use "+name+" as "+short, false)
		}
	}
}

// bring offers a word together with a line that the file needs for it.
func (l *list) bring(label string, kind int, detail, line string, file bool) {
	if l.seen[label] || l.seen[label+"\n"+line] {
		return
	}
	l.seen[label+"\n"+line] = true
	at, text := useLine(l.src, line, file)
	l.out = append(l.out, completionItem{
		Label: label, Kind: kind, Detail: detail, Docs: "Also adds this line above:\n" + line, SortText: "8" + label,
		TextEdit: &textEdit{rangeOf(l.src, l.at), label},
		More:     []textEdit{{rangeOf(l.src, source.Span{Start: at, End: at}), text}},
	})
}

// useLine finds the place for a new use line: files stand first, then the players. It only
// looks at words, because the text can have mistakes while someone writes.
func useLine(src *source.File, line string, file bool) (at int, text string) {
	first, block, after := -1, -1, -1
	depth, begin := 0, true
	mine := false // in a use line that the new one goes after
	for i, toks := 0, syntax.Lex(src, &diag.List{}); i < len(toks); i++ {
		t := toks[i]
		if t.Kind == syntax.Comment {
			continue
		}
		if t.Kind == syntax.NewLine || t.Kind == syntax.EOF {
			if depth == 0 {
				if mine {
					after = t.Span.Start
				}
				begin, mine = true, false
			}
			continue
		}
		if begin && depth == 0 {
			if block < 0 {
				block = t.Span.Start
			}
			if t.Is("use") {
				if first < 0 {
					first = t.Span.Start
				}
				mine = !file || i+1 < len(toks) && toks[i+1].Kind == syntax.String
			}
			begin = false
		}
		if t.Is("{") {
			depth++
		} else if t.Is("}") && depth > 0 {
			depth--
		}
	}
	switch {
	case after >= 0:
		return after, "\n" + line
	case first >= 0:
		return first, line + "\n"
	case block < 0:
		return 0, line + "\n\n"
	}
	// Above the first block and the comment that belongs to it.
	n := src.Line(block)
	for n > 1 && strings.HasPrefix(strings.TrimLeft(src.LineText(n-1), " \t"), "//") {
		n--
	}
	at, _ = src.LineStart(n)
	return at, line + "\n\n"
}
