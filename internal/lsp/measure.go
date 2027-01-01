package lsp

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
)

// Helpers for writing faster: the next measure, a counter of beats, and links that play one
// composition or pattern. The first looks only at words, because the text can have mistakes
// while someone writes.

// block is something between { and }.
type block struct {
	word       string // measure, part and so on, or empty for a group of notes
	number     int    // of a measure, or -1
	start      int    // of the word
	open, end  int    // the place of {, and behind }
	inside     int    // the block around it, or -1
	lines      [][]syntax.Token
	unfinished bool
}

// blocksOf finds all blocks of a text, in the order of their starts.
func blocksOf(src *source.File) (all []block) {
	now := -1
	var line []syntax.Token
	var saved [][]syntax.Token
	finish := func() {
		if now >= 0 && len(line) > 0 {
			all[now].lines = append(all[now].lines, line)
		}
		line = nil
	}
	for _, t := range syntax.Lex(src, &diag.List{}) {
		switch {
		case t.Kind == syntax.EOF:
		case t.Kind == syntax.Comment:
		case t.Kind == syntax.NewLine:
			finish()
		case t.Is("{"):
			b := block{number: -1, start: t.Span.Start, open: t.Span.Start, end: len(src.Text), inside: now, unfinished: true}
			if len(line) > 0 && line[0].Kind == syntax.Word && slices.Contains(syntax.Words("block"), line[0].Text) {
				if line[0].Is("repeat") && now >= 0 && (all[now].word == "measure" || all[now].word == "pattern") {
					line[0].Kind = syntax.Bad // it repeats notes, not measures
				} else {
					b.word, b.start = line[0].Text, line[0].Span.Start
				}
				if b.word == "measure" && len(line) > 1 {
					if n, err := strconv.Atoi(line[1].Text); err == nil {
						b.number = n
					}
				}
			}
			all, saved = append(all, b), append(saved, line)
			now, line = len(all)-1, nil
		case t.Is("}"):
			finish()
			if now < 0 {
				continue
			}
			all[now].end, all[now].unfinished = t.Span.End, false
			if all[now].word == "" {
				line = saved[len(saved)-1] // the line goes on after a group of notes
			}
			now, saved = all[now].inside, saved[:len(saved)-1]
		default:
			line = append(line, t)
		}
	}
	finish()
	return all
}

// measureToAdd is a measure that does not exist yet.
type measureToAdd struct {
	number int    // or -1 for one without a number
	after  *block // the measure before it, or nil
	in     *block // the block that gets it
	gap    bool   // an empty line stands between measures here
}

func (m measureToAdd) title() string {
	if m.number < 0 {
		return "measure"
	}
	return "measure " + strconv.Itoa(m.number)
}

// next finds the next free number after the cursor, and where that measure belongs. covers says
// how many measures the notes of one last.
func next(src *source.File, at int, covers func(block) int) (measureToAdd, error) {
	all := blocksOf(src)
	around := func(i int, words ...string) int {
		for ; i >= 0 && !slices.Contains(words, all[i].word); i = all[i].inside {
		}
		return i
	}
	here := -1
	for i, b := range all {
		if b.open < at && (at < b.end || b.unfinished) {
			here = i
		}
	}
	piece := around(here, "composition")
	if piece < 0 {
		return measureToAdd{}, refuse("Put the cursor into a composition first.")
	}
	// The measures of a part count alone. All others of the piece count together.
	part := around(here, "part")
	var mine []int
	for i, b := range all {
		if b.word == "measure" && around(i, "composition") == piece && around(i, "part") == part {
			mine = append(mine, i)
		}
	}
	if len(mine) == 0 {
		in := &all[around(here, "part", "section", "repeat", "ending", "composition")]
		first := 1
		if slices.ContainsFunc(all[piece].lines, func(l []syntax.Token) bool { return l[0].Is("pickup") }) {
			first = 0
		}
		return measureToAdd{number: first, in: in}, nil
	}
	now := mine[0]
	for _, i := range mine {
		if all[i].start <= at || src.Line(all[i].start) == src.Line(at) {
			now = i
		}
	}
	number := -1
	for now >= 0 && all[now].number >= 0 {
		number = all[now].number + covers(all[now])
		taken := slices.IndexFunc(mine, func(i int) bool { return all[i].number == number })
		if taken < 0 {
			break
		}
		now = mine[taken]
	}
	m := measureToAdd{number: number, after: &all[now], in: &all[all[now].inside]}
	for _, i := range mine {
		if b := all[i]; b.inside == all[now].inside && b.end <= all[now].start {
			between := src.Text[b.end:all[now].start]
			m.gap = strings.Count(strings.ReplaceAll(strings.ReplaceAll(between, "\r", ""), " ", ""), "\n\n") > 0
		}
	}
	return m, nil
}

// coversOf says how many measures the notes of a measure last, as far as that is known.
func (s *server) coversOf(f *file) func(block) int {
	c := s.check(f)
	return func(b block) int {
		n := 1
		for _, p := range c.Music.Pieces {
			for _, x := range p.Filled {
				if x.File == c.File.Source && x.Lines[0].Start > b.open && x.Lines[0].Start < b.end {
					n = max(n, x.Covers)
				}
			}
		}
		return n
	}
}

// nextMeasure gives the text of a new measure, with a line for each player of the one before.
// The places to write are marked as in a snippet of the editor: $1, $2 and at the end $0.
func (s *server) nextMeasure(f *file, p position) (any, error) {
	src := source.New(f.name, f.text)
	m, err := next(src, offset(src, p), s.coversOf(f))
	if err != nil {
		return nil, err
	}
	const tab = "    "
	var out strings.Builder
	out.WriteString("\n")
	if m.gap {
		out.WriteString("\n")
	}
	at, shift := 0, ""
	if m.after == nil {
		inside := src.Text[:m.in.end]
		if !m.in.unfinished {
			inside = inside[:len(inside)-1]
		}
		at = len(strings.TrimRight(inside, " \t\r\n"))
		if src.Line(at-1) == src.Line(m.in.open) {
			shift = tab
		}
		out.WriteString(shift + m.title() + " { $1 }$0")
		if src.Line(at-1) == src.Line(m.in.end-1) && !m.in.unfinished {
			out.WriteString("\n") // the } stood on the same line
		}
		return object{"position": where(src, at), "text": out.String()}, nil
	}
	at = m.after.end
	line := src.Line(at - 1)
	first, _ := src.LineStart(line)
	if rest := strings.TrimSpace(src.Text[at : first+len(src.LineText(line))]); strings.HasPrefix(rest, "//") {
		at = first + len(strings.TrimRight(src.LineText(line), " \t\r"))
	}
	players := s.linesFor(f, src, *m.after)
	if src.Line(m.after.open) == line && len(players) < 2 {
		out.WriteString(m.title() + " { " + strings.Join(players, "") + "$1 }$0")
	} else {
		out.WriteString(m.title() + " {\n")
		for i, who := range players {
			out.WriteString(tab + who + "$" + strconv.Itoa(i+1) + "\n")
		}
		if len(players) == 0 {
			out.WriteString(tab + "$1\n")
		}
		out.WriteString("}$0")
	}
	return object{"position": where(src, at), "text": out.String()}, nil
}

// linesFor are the beginnings of the lines in a measure, one for each player, as they are
// written there: "vi.  ".
func (s *server) linesFor(f *file, src *source.File, b block) (out []string) {
	n := s.namesOf(f)
	seen := map[string]bool{}
	for _, l := range b.lines {
		if l[0].Is("also") || l[0].Is("then") || l[0].Is("sings") {
			continue
		}
		who := l[0]
		if _, file := n.files[who.Text]; who.Kind != syntax.Prefix || file || seen[who.Text] || len(l) < 2 {
			continue
		}
		if len(l) == 2 && slices.Contains(syntax.Words("loudness"), l[1].Text) {
			continue // vi. f is about the whole measure
		}
		seen[who.Text] = true
		start := src.Text[who.Span.Start:l[1].Span.Start]
		if strings.ContainsAny(start, "\n/$") {
			start = src.Text[who.Span.Start:who.Span.End] + " "
		}
		out = append(out, start)
	}
	return out
}

// beats says how full the line with the cursor is, or null.
func (s *server) beats(f *file, p position) any {
	c := s.check(f)
	src := c.File.Source
	for _, piece := range c.Music.Pieces {
		for _, x := range piece.Filled {
			if x.File == src && slices.ContainsFunc(x.Lines, func(l source.Span) bool { return src.Line(l.Start) == p.Line+1 }) {
				return object{"text": sema.Beats(x), "full": x.Has.Cmp(x.Of) == 0}
			}
		}
	}
	return nil
}

// ---- Links that play ----

// links stand above each composition and each pattern.
func (s *server) links(f *file) []codeLens {
	out := []codeLens{}
	if !s.playLinks {
		return out
	}
	tree := s.check(f).File
	add := func(kind string, name syntax.Name) {
		out = append(out, codeLens{rangeOf(tree.Source, name.Span), command{"▶ Play", "musica.playPart", []any{f.uri, kind, name.Text}}})
	}
	for _, d := range tree.Decls {
		switch d := d.(type) {
		case *syntax.Composition:
			add("piece", d.Name)
		case *syntax.Pattern:
			add("pattern", d.Name)
		}
	}
	return out
}

// used is the first place in a composition that uses a pattern.
type used struct {
	call       string // Up(C5)
	instrument string
	tempo      string
}

// patternAlone makes a small piece that plays only one pattern: as in the first place that uses
// it, or on a piano. The places of its notes stay those of the file. It gives nil if the
// pattern cannot stand alone.
func (s *server) patternAlone(f *file, c *studio.Checked, name string) *studio.Checked {
	n := s.namesOf(f)
	src := c.File.Source
	first := n.firstUse(src, name)
	call := name + "()"
	if i := slices.IndexFunc(n.tree.Decls, func(d syntax.Decl) bool { x, ok := d.(*syntax.Pattern); return ok && x.Name.Text == name }); i >= 0 {
		var inputs []string
		for _, p := range n.tree.Decls[i].(*syntax.Pattern).Params {
			if p.Default == nil {
				inputs = append(inputs, "C4")
			}
		}
		call = name + "(" + strings.Join(inputs, ", ") + ")"
	}
	// Another main would be in the way. Spaces in its place keep every other place as it is.
	text := []byte(src.Text)
	for _, b := range blocksOf(src) {
		if b.word == "main" {
			for i := b.start; i < b.end; i++ {
				if text[i] != '\n' && text[i] != '\r' {
					text[i] = ' '
				}
			}
		}
	}
	tries := []used{{call, "Piano", ""}, {call, "DrumKit", ""}}
	if first != nil {
		tries = append([]used{*first, {first.call, first.instrument, ""}, {first.call, "Piano", ""}}, tries...)
	}
	for _, t := range tries {
		alone := string(text) + "\nmain {\n    " + t.tempo + "\n    play " + t.call + " on " + cmp.Or(t.instrument, "Piano") + "\n}\n"
		if x := studio.Compile(f.name, alone, s.load(f, s.openText)); x.Fine() {
			return x
		}
	}
	return nil
}

// firstUse looks for a pattern in the compositions of its file.
func (n *names) firstUse(src *source.File, name string) (found *used) {
	for _, d := range n.tree.Decls {
		c, ok := d.(*syntax.Composition)
		if !ok {
			continue
		}
		everyone, tempo := "", ""
		for _, x := range c.Body {
			if x, ok := x.(*syntax.Setting); ok && len(x.Values) > 0 {
				switch x.Word {
				case "instrument":
					everyone = x.Values[0].Text
				case "tempo":
					tempo = cmp.Or(tempo, src.Text[x.Span.Start:x.Values[len(x.Values)-1].Span.End])
				}
			}
		}
		members := n.membersOf(c.Name.Text)
		plays := func(who string) string {
			if p, ok := members[who]; ok {
				return p.instrument
			}
			if p, ok := n.uses[who]; ok {
				return p.instrument
			}
			return who
		}
		var items func([]syntax.Item, string)
		items = func(list []syntax.Item, who string) {
			for _, it := range list {
				if len(it.Prefix) > 0 {
					if _, file := n.files[it.Prefix[0].Text]; !file {
						who = plays(it.Prefix[0].Text)
					}
				}
				if it.Kind == syntax.CallItem && it.Name.Text == name && found == nil {
					found = &used{src.Text[it.Name.Span.Start:it.Span.End], who, tempo}
				}
				items(it.Items, who)
			}
		}
		var body func([]syntax.Stmt, string)
		body = func(list []syntax.Stmt, who string) {
			for _, x := range list {
				switch x := x.(type) {
				case *syntax.Section:
					body(x.Body, who)
				case *syntax.Part:
					body(x.Body, plays(x.Name.Text))
				case *syntax.Measure:
					body(x.Body, who)
				case *syntax.Repeat:
					body(x.Body, who)
					for _, e := range x.Ending {
						body(e.Body, who)
					}
				case *syntax.Line:
					items(x.Items, who)
				}
			}
		}
		if body(c.Body, everyone); found != nil {
			return found
		}
	}
	return nil
}
