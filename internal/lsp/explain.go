package lsp

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"musicalang/docs"
	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// card is what the editor shows for the word under the mouse.
type card struct {
	lines   []string // the first is the title
	label   string   // stands above the code
	example string   // Musica code
}

// longest is how many lines of code a card shows.
const longest = 16

func (c card) show(markdown bool) markup {
	var lines []string
	for _, l := range c.lines {
		if l = strings.TrimSpace(diag.Clean(l)); l != "" {
			lines = append(lines, l)
		}
	}
	code := strings.Split(strings.TrimRight(c.example, " \n"), "\n")
	if len(code) > longest {
		code = append(code[:longest], "...")
	}
	for i, l := range code {
		code[i] = diag.Clean(strings.ReplaceAll(l, "\t", "    "))
	}
	text := strings.Join(code, "\n")
	if !markdown {
		all := strings.Join(lines, "\n")
		if text != "" {
			all += "\n\n" + c.label + ":\n" + text
		}
		return markup{"plaintext", all}
	}
	for i, l := range lines {
		lines[i] = escape(l)
	}
	if len(lines) > 0 {
		lines[0] = "**" + lines[0] + "**"
	}
	all := strings.Join(lines, "  \n")
	if text != "" {
		fence := "```"
		for strings.Contains(text, fence) {
			fence += "`"
		}
		all += "\n\n" + c.label + ":\n\n" + fence + "musica\n" + text + "\n" + fence
	}
	return markup{"markdown", all}
}

// escape keeps text as it is in Markdown. Names and comments can come from other people, and
// must not become links or pictures.
func escape(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r < 0x80 && (unicode.IsPunct(r) || unicode.IsSymbol(r)) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// explain says what stands under the mouse.
func (s *server) explain(f *file, p position) *hover {
	n := s.namesOf(f)
	src := n.tree.Source
	at := offset(src, p)
	if m, ok := n.at(at); ok {
		return &hover{s.about(n, m).show(s.markdown), rangeOf(src, m.span)}
	}
	var here syntax.Token
	for _, t := range n.tree.Tokens {
		if t.Span.Start <= at && at < t.Span.End {
			here = t
		}
	}
	if here.Kind != syntax.Word {
		return nil
	}
	c, ok := s.word(f, here, helpFor(blockAt(src, here.Span.Start)))
	if !ok {
		return nil
	}
	return &hover{c.show(s.markdown), rangeOf(src, here.Span)}
}

func blockAt(src *source.File, at int) string {
	if b := look(src, at).block(); b != "" {
		return b
	}
	return "top"
}

// word explains a word that is not a name.
func (s *server) word(f *file, here syntax.Token, block string) (card, bool) {
	text := here.Text
	_, octave, pitch := theory.ParsePitch(text)
	drum := slices.Contains(instrument.DrumNames(), text)
	if pitch || drum {
		if c := s.check(f); c.Fine() {
			if lines := note(c.Music, f.name, here); lines != nil {
				return card{lines: lines}, true
			}
		}
	}
	switch {
	case drum:
		return card{[]string{text, "A drum. Write it like a note."}, "Example", "use DrumKit as drums\n\ndrums. kick quarter  snare quarter"}, true
	case pitch && octave != "":
		return card{lines: []string{text, "The note " + strings.TrimSuffix(text, octave) + " in octave " + octave + ". C4 is the C in the middle of a piano."}}, true
	}
	w, ok := docs.Explain(strings.TrimRight(text, "."), block)
	if !ok {
		return card{}, false
	}
	lines := []string{text, w.Meaning}
	if syntax.IsLength(text) {
		lines = []string{beats(text), w.Meaning}
		if strings.HasSuffix(text, ".") {
			lines = append(lines, "The dot makes it half as long again.")
		}
	}
	return card{lines, "Example", w.Example}, true
}

// about says what a name stands for.
func (s *server) about(n *names, m mention) card {
	switch m.kind {
	case aPlayer:
		for _, group := range n.ensembles {
			if p, ok := group.members[m.name]; ok && p.symbol == m.symbol {
				return n.plays(m.name, p.instrument)
			}
		}
		if p, ok := n.uses[m.name]; ok && p.symbol == m.symbol {
			return n.plays(m.name, p.instrument)
		}
		for _, group := range instrument.Ensembles {
			for _, u := range group.Members {
				if m.symbol.file == "" && u.As.Text == m.name {
					return n.plays(m.name, u.What.Text)
				}
			}
		}
	case anInstrument:
		return n.plays("", m.name)
	case anEnsemble:
		return n.ensembleCard(m)
	case aPattern:
		from := n
		if m.symbol.file != n.file() {
			from = n.w.names(m.symbol.file)
		}
		if from == nil {
			break
		}
		if p := from.inputs[m.symbol]; p != nil {
			c := card{[]string{"pattern " + head(p)}, "It plays", from.code(p.Span)}
			c.lines = append(c.lines, commentAbove(from.tree, p.Span.Start)...)
			c.lines = append(c.lines, n.inFile(m.symbol)...)
			return c
		}
	case aValue:
		from := n
		if m.symbol.file != n.file() {
			from = n.w.names(m.symbol.file)
		}
		if from == nil {
			break
		}
		if d := from.named[m.symbol]; d != nil {
			src := from.tree.Source
			c := card{lines: []string{d.Kind.Text + " " + d.Name.Text}, label: "Its value", example: strings.TrimSpace(src.LineText(src.Line(d.Span.Start)))}
			c.lines = append(c.lines, commentAbove(from.tree, d.Span.Start)...)
			if len(d.For) > 0 {
				var who []string
				for _, x := range d.For {
					who = append(who, x.Text)
				}
				c.lines = append(c.lines, "Only for "+strings.Join(who, " and ")+".")
			}
			c.lines = append(c.lines, howToUse(d))
			c.lines = append(c.lines, n.inFile(m.symbol)...)
			return c
		}
	case anInput:
		return card{lines: []string{m.name + ": an input of this pattern", "You choose it each time you use the pattern."}}
	case aFile:
		return n.library(m)
	}
	return card{lines: []string{string(m.kind) + " " + m.name}}
}

// howToUse shows where a value can stand.
func howToUse(d *syntax.Named) string {
	name := d.Name.Text
	return "Write " + map[string]string{
		"note": name + " quarter", "notes": name + " each quarter, or only " + name + " if it has lengths", "chord": "chord " + name + " half",
		"rhythm": "each " + name + ", after the notes", "number": name + " in place of a number",
	}[d.Kind.Text]
}

// code is the text from a place to the end of the block that begins there.
func (n *names) code(span source.Span) string {
	open, end := 0, span.End
	for _, t := range n.tree.Tokens {
		if t.Span.Start < span.Start {
			continue
		}
		if t.Is("{") {
			open++
		} else if t.Is("}") {
			if open--; open <= 0 {
				end = t.Span.End
				break
			}
		}
	}
	return n.tree.Source.Text[span.Start:end]
}

// library lists what a file has for others.
func (n *names) library(m mention) card {
	c := card{lines: []string{"The file " + path.Base(m.symbol.file)}}
	from := n.w.names(m.symbol.file)
	if from == nil {
		return c
	}
	if len(from.tree.Tokens) > 0 && from.tree.Tokens[0].Kind == syntax.Comment {
		last := 1
		for strings.HasPrefix(strings.TrimSpace(from.tree.Source.LineText(last+1)), "//") {
			last++
		}
		for l := 1; l <= last; l++ {
			c.lines = append(c.lines, strings.TrimLeft(strings.TrimSpace(from.tree.Source.LineText(l)), "/ "))
		}
	}
	for _, d := range from.tree.Decls {
		switch d := d.(type) {
		case *syntax.Pattern:
			c.lines = append(c.lines, "pattern "+head(d))
		case *syntax.Named:
			c.lines = append(c.lines, d.Kind.Text+" "+d.Name.Text)
		case *syntax.Instrument:
			c.lines = append(c.lines, "instrument "+d.Name.Text)
		case *syntax.Ensemble:
			c.lines = append(c.lines, "ensemble "+d.Name.Text)
		}
	}
	if len(c.lines) > longest {
		c.lines = append(c.lines[:longest], "...")
	}
	return c
}

func (n *names) ensembleCard(m mention) card {
	c := card{lines: []string{"ensemble " + m.name}}
	if own, ok := n.ensembles[m.name]; ok {
		for _, k := range sortedKeys(own.members) {
			c.lines = append(c.lines, k+": "+own.members[k].instrument)
		}
		c.lines = append(c.lines, n.inFile(own.symbol)...)
	} else if built := instrument.Ensembles[m.name]; built != nil {
		for _, u := range built.Members {
			c.lines = append(c.lines, u.As.Text+": "+u.What.Text)
		}
	}
	c.label, c.example = "Example", "composition Song {\n    players "+m.name+"\n}"
	return c
}

func (n *names) plays(short, name string) card {
	first := name
	if short != "" && short != name {
		first = short + ": " + name
	}
	if s, ok := n.instruments[name]; ok {
		c := card{lines: append([]string{first + ", your own instrument"}, n.inFile(s)...)}
		if from := n.w.names(s.file); from != nil {
			for _, d := range from.tree.Decls {
				if i, ok := d.(*syntax.Instrument); ok && i.Name.Span.Start == s.at {
					c.lines = append(c.lines, commentAbove(from.tree, i.Span.Start)...)
					c.label, c.example = "Made like this", from.code(i.Span)
				}
			}
		}
		return c
	}
	i := instrument.Built[name]
	if i == nil {
		return card{lines: []string{first}}
	}
	out := []string{first}
	switch {
	case i.Unpitched():
		out = append(out, "Drums: "+strings.Join(i.Drums, " "))
	case i.Low != "":
		out = append(out, "Range: "+reach(i))
	}
	if len(i.Open) > 0 {
		out = append(out, "Strings: "+strings.Join(i.Open, " "))
	}
	if i.Written != "" {
		out = append(out, "Written "+i.Written+" from how it sounds")
	}
	return card{out, "Example", exampleFor(i, short)}
}

// exampleFor is a small piece for an instrument of the library, in the middle of its range.
func exampleFor(i *instrument.Instrument, short string) string {
	if short == "" {
		short = strings.ToLower(i.Name) + "1"
	}
	music := "C4 half  G4 half"
	if i.Unpitched() {
		music = i.Drums[0] + " half  " + i.Drums[1%len(i.Drums)] + " half"
	} else if i.Low != "" {
		_, low, _ := theory.ParsePitch(i.Low)
		_, high, _ := theory.ParsePitch(i.High)
		from, _ := strconv.Atoi(low)
		to, _ := strconv.Atoi(high)
		middle := strconv.Itoa((from + to) / 2)
		music = "C" + middle + " half  G" + middle + " half"
	}
	return "use " + i.Name + " as " + short + "\n\ncomposition Song {\n    measure 1 { " + short + ". " + music + " }\n}"
}

func (n *names) inFile(s symbol) []string {
	if s.file == n.file() {
		return nil
	}
	return []string{"Made in " + s.file[strings.LastIndex(s.file, "/")+1:]}
}

// commentAbove is the comment on the lines just above a place.
func commentAbove(f *syntax.File, at int) (out []string) {
	line := f.Source.Line(at)
	for l := line - 1; l > 0; l-- {
		text, ok := strings.CutPrefix(strings.TrimSpace(f.Source.LineText(l)), "//")
		if !ok {
			break
		}
		out = append([]string{strings.TrimSpace(text)}, out...)
	}
	return out
}

// beats says how long a word such as quarter. is.
func beats(word string) string {
	name := strings.TrimRight(word, ".")
	dots := len(word) - len(name)
	long := map[string]string{"w": "whole", "h": "half", "q": "quarter", "e": "eighth", "s": "sixteenth", "t": "thirtysecond"}[name]
	if long == "" {
		long = name
	}
	size := map[string]float64{"whole": 4, "half": 2, "quarter": 1, "eighth": 0.5, "sixteenth": 0.25, "thirtysecond": 0.125}[long]
	total, part := size, size
	for range dots {
		part /= 2
		total += part
	}
	unit := "quarter notes"
	if total <= 1 {
		unit = "of a quarter note"
		if total == 1 {
			unit = "quarter note"
		}
	}
	return fmt.Sprintf("%s: %s %s", long+strings.Repeat(".", dots), strconv.FormatFloat(total, 'g', -1, 64), unit)
}

// note tells what the music has at a place in the text: the note as it sounds, when, and
// how it is printed for an instrument that is written higher or lower.
func note(m *ir.Music, file string, at syntax.Token) []string {
	var first *ir.Event
	var piece *ir.Piece
	var who *ir.Player
	count := 0
	for _, p := range m.Pieces {
		for _, x := range p.Players {
			p.Events(x.ID, timing.Rat{}, p.End(), func(e ir.Event) bool {
				o := origin(e)
				if o != nil && o.File == file && o.Start <= at.Span.Start && at.Span.End <= o.End {
					if count++; first == nil {
						first, piece, who = &e, p, x
					}
				}
				return true
			})
		}
	}
	if first == nil {
		return nil
	}
	e := *first
	written := *e.Note
	var out []string
	if written.Drum != "" {
		out = append(out, written.Drum)
	} else {
		var names []string
		for _, p := range written.Pitches {
			names = append(names, p.String())
		}
		out = append(out, strings.Join(names, " "))
	}
	t := piece.Timeline
	w := t.Measures[piece.At(e.At)]
	beat := e.At.Sub(w.Start).Times(w.Meter.Unit).Add(timing.R(1, 1))
	place := fmt.Sprintf("Measure %d, beat %s, %s", w.Number, shortNumber(beat), who.ID)
	if who.Instrument != who.ID {
		place += " (" + who.Instrument + ")"
	}
	out = append(out, place, "Length: "+shortNumber(e.Length.Times(4))+" quarter notes, loudness "+e.Loud+moves(piece, who.ID, e))
	if i := who.Plays(); i != nil && i.Written != "" && len(written.Pitches) > 0 {
		way, size, _ := strings.Cut(i.Written, " ")
		if by, ok := theory.ParseInterval(size); ok {
			var names []string
			for _, p := range written.Pitches {
				names = append(names, p.Up(by, way == "down", t.KeyAt(w.Start)).String())
			}
			out = append(out, "Printed as "+strings.Join(names, " "))
		}
	}
	if count > 1 {
		out = append(out, fmt.Sprintf("Used %d times", count))
	}
	return out
}

// moves tells that the loudness of a note lies inside a cresc or dim.
func moves(piece *ir.Piece, player string, e ir.Event) string {
	if e.Note.With != "" {
		return ""
	}
	for _, l := range piece.LoudnessFor(player, e.Line) {
		if l.IsChange() && !e.At.Less(l.From) && e.At.Less(l.To) {
			return map[string]string{"cresc": ", growing", "dim": ", fading"}[l.Word]
		}
	}
	return ""
}

func origin(e ir.Event) *ir.Origin {
	if e.Note == nil {
		return nil
	}
	return &e.Note.Origin
}

func shortNumber(r timing.Rat) string {
	if r.Den() == 1 {
		return r.String()
	}
	return strconv.FormatFloat(float64(r.Num())/float64(r.Den()), 'g', 3, 64)
}
