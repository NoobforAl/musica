package lsp

import (
	"path"
	"slices"
	"strings"

	"musicalang/docs"
	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/plugins"
	"musicalang/internal/sound"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// spot is what stands around the cursor.
type spot struct {
	blocks []string       // the words of the open blocks, from outside
	owner  string         // the name after the innermost block word
	line   []syntax.Token // the words before the cursor on its line
	typed  source.Span    // the word that is being written
	quoted bool           // the cursor is in a text
	silent bool           // the cursor is in a comment, or in a text that is not closed
}

func look(src *source.File, at int) spot {
	x := spot{typed: source.Span{Start: at, End: at}}
	var owners []string
	begin := func() (word, name string) {
		// The words before a {, back to the start of the line or the last brace.
		if len(x.line) == 0 {
			return "", ""
		}
		if len(x.line) > 1 {
			name = x.line[1].Text
		}
		if x.line[0].Kind == syntax.Word {
			word = x.line[0].Text
		}
		return word, name
	}
	for _, t := range syntax.Lex(src, &diag.List{}) {
		if t.Span.Start >= at || t.Kind == syntax.EOF {
			break
		}
		switch {
		case t.Kind == syntax.NewLine:
			x.line = nil
			continue
		case t.Kind == syntax.Comment:
			x.silent = t.Span.End >= at
			continue
		case t.Kind == syntax.String && t.Span.End > at:
			x.quoted, x.typed = true, source.Span{Start: t.Span.Start + 1, End: t.Span.End - 1}
			return withOwner(x, owners)
		case t.Kind == syntax.Bad && strings.HasPrefix(t.Text, `"`) && t.Span.End >= at:
			x.quoted, x.typed = true, source.Span{Start: t.Span.Start + 1, End: at}
			return withOwner(x, owners)
		case t.Span.End >= at && t.Kind == syntax.Word:
			x.typed = t.Span
			return withOwner(x, owners)
		case t.Is("{"):
			word, name := begin()
			if last := x.before(1); last.Kind == syntax.Word && syntax.OwnBlock(last.Text) {
				word, name = last.Text, "" // instrument Pad { synth {
			} else if !slices.Contains(syntax.Words("block"), word) && word != "use" {
				word, name = "", "" // a group of notes: { C5 D5 E5 }
			}
			x.blocks, owners = append(x.blocks, word), append(owners, name)
			x.line = nil
			continue
		case t.Is("}"):
			if n := len(x.blocks); n > 0 {
				x.blocks, owners = x.blocks[:n-1], owners[:n-1]
			}
			x.line = nil
			continue
		}
		x.line = append(x.line, t)
	}
	return withOwner(x, owners)
}

func withOwner(x spot, owners []string) spot {
	if n := len(owners); n > 0 {
		x.owner = owners[n-1]
	}
	return x
}

// block is the innermost block with a name.
func (x spot) block() string {
	for _, b := range slices.Backward(x.blocks) {
		if b != "" {
			return b
		}
	}
	return ""
}

// before is a word before the cursor, counted back from 1.
func (x spot) before(n int) syntax.Token {
	if len(x.line) < n {
		return syntax.Token{}
	}
	return x.line[len(x.line)-n]
}

type list struct {
	src  *source.File
	at   source.Span
	seen map[string]bool
	out  []completionItem
}

// add offers a word. Lower ranks come first.
func (l *list) add(rank string, kind int, label, detail, about string) {
	if l.seen[label] {
		return
	}
	l.seen[label] = true
	edit := &textEdit{rangeOf(l.src, l.at), label}
	l.out = append(l.out, completionItem{Label: label, Kind: kind, Detail: detail, Docs: about, SortText: rank + label, TextEdit: edit})
}

func (l *list) words(rank string, words []string) { l.wordsIn("", rank, words) }

// wordsIn offers words with the meaning that they have in a block.
func (l *list) wordsIn(block, rank string, words []string) {
	for _, w := range words {
		d, _ := docs.Explain(w, helpFor(block))
		l.add(rank, kindKeyword, w, d.Meaning, d.Example)
	}
}

func (s *server) complete(f *file, p position) any {
	src := source.New(f.name, f.text)
	at := offset(src, p)
	x := look(src, at)
	l := &list{src: src, at: x.typed, seen: map[string]bool{}, out: []completionItem{}}
	if x.silent {
		return l.out
	}
	n := s.namesOf(f)
	if len(n.tree.Decls) == 0 && f.before != nil {
		n = f.before // the blocks are not clear while someone is writing
	}
	before := x.before(1)
	if x.quoted {
		if before.Is("use") {
			for _, o := range s.others(f) {
				l.add("1", kindFile, o.use, o.inside(), "")
			}
		}
		if before.Is("plugin") {
			offerPlugins(l)
		}
		return l.out
	}
	block := x.block()
	switch {
	case block == "" && len(x.line) > 0 && syntax.IsKind(x.line[0].Text):
		n.offerForValue(l, x)
	case block == "" && len(x.line) > 1 && x.line[0].Is("use") && (before.Is(",") || before.Kind == syntax.Word && x.before(2).Is(",")):
		if before.Kind == syntax.Word {
			l.add("1", kindKeyword, "from", "the file of these names", "")
		}
	case before.Is("use") || before.Is("like") || before.Is("layer") || before.Is("on"):
		n.offerInstruments(l)
		others := s.others(f)
		n.bringNames(l, others, false)
		if before.Is("on") {
			n.players(l, "", "")
		}
		if before.Is("use") && block == "" {
			for _, o := range n.free(others) {
				_, line := n.nick(o)
				l.add("3", kindFile, strings.TrimPrefix(line, "use "), o.inside(), "")
			}
		}
	case before.Is("instrument") && block != "":
		n.offerInstruments(l)
		n.bringNames(l, s.others(f), false)
	case before.Is("part"):
		n.players(l, n.pieceAt(at), "")
	case before.Is("players"):
		for _, k := range sortedKeys(n.ensembles) {
			l.add("1", kindClass, k, "ensemble", "")
		}
		for _, k := range sortedKeys(instrument.Ensembles) {
			l.add("2", kindClass, k, "ensemble", "")
		}
		n.bringNames(l, s.others(f), true)
	case before.Is("play") || before.Is("after"):
		for _, k := range sortedKeys(n.pieces) {
			l.add("1", kindModule, k, "composition", "")
		}
		n.offerPatterns(l, n)
	case before.Is("major") || before.Is("minor"):
	case x.before(2).Is("key"):
		l.words("1", []string{"major", "minor"})
	case before.Is("key"):
		for k := range strings.FieldsSeq("C G D A E B F Bb Eb Ab Db F# C#") {
			l.add("1", kindValue, k, "", "")
		}
	case before.Is("pan"):
		l.words("1", []string{"left", "right", "center"})
	case before.Is("room"):
		l.words("1", ir.Rooms)
	case before.Is("bass") || before.Is("middle") || before.Is("treble"):
		if block == "use" || block == "play" {
			l.words("1", []string{"up", "down"})
		}
	case before.Is("fade"):
		l.words("1", []string{"in", "out"})
	case before.Is("feel"):
		l.words("1", []string{"natural", "swing"})
	case before.Is("pickup"):
		l.words("1", lengths)
	case before.Is("tempo"):
		n.offerValues(l, nil, "number")
		l.words("2", lengths)
	case before.Is("volume"):
		n.offerValues(l, nil, "number")
	case before.Is("order") || before.Is(",") && len(x.line) > 0 && x.line[0].Is("order"):
		for _, m := range n.mentions {
			if m.kind == aSection && m.made() {
				l.add("1", kindModule, m.name, "section", "")
			}
		}
	case block == "":
		if len(x.line) == 0 {
			l.wordsIn("top", "1", []string{"use", "composition", "pattern", "main", "instrument", "ensemble"})
			l.wordsIn("top", "2", syntax.Words("kind"))
		}
	case block == "credits":
		if len(x.line) == 0 {
			l.words("1", syntax.Words("credit"))
		}
	case block == "use":
		l.wordsIn("play", "1", syntax.Words("setup"))
	case block == "ensemble":
	case block == "instrument" || block == "layer":
		if block == "instrument" && len(x.line) == 0 {
			l.words("1", []string{"layer"})
		}
		l.wordsIn(block, "1", syntax.Words("make"))
	case block == "effects":
		offerEffects(l, x)
	case block == "synth":
		n.offerSynth(l, x)
	case block == "play":
		l.wordsIn(block, "1", syntax.Words("option"))
	case block == "main":
		if len(x.line) == 0 {
			l.words("1", []string{"play", "tempo", "meter", "room", "fade", "effects"})
		}
	case len(x.line) > 0 && x.line[0].Is("at") && slices.ContainsFunc(x.line, func(t syntax.Token) bool { return t.Kind == syntax.Prefix }):
		n.offerChanges(l, x)
	default:
		if len(x.line) == 0 && block != "measure" {
			if m, err := next(src, at, s.coversOf(f)); err == nil {
				l.add("0", kindKeyword, m.title(), "the next measure", "")
			}
		}
		n.music(l, x, block, at)
		s.bringMusic(l, f, n, x, block, at)
	}
	return l.out
}

var distances = strings.Fields("minorSecond majorSecond minorThird majorThird perfectFourth perfectFifth minorSixth majorSixth minorSeventh majorSeventh octave")

// helpFor is the name that docs/spec/help.md has for a block.
func helpFor(block string) string {
	if block == "instrument" || block == "layer" {
		return "make"
	}
	return block
}

// offerPlugins offers the plugins that are allowed on this computer. It starts none.
func offerPlugins(l *list) {
	allowed, _ := plugins.List()
	for _, a := range allowed {
		for _, p := range a.Plugins {
			l.add("1", kindModule, p.Name, p.Vendor, "")
		}
	}
}

// offerEffects offers what can stand in effects { }.
func offerEffects(l *list, x spot) {
	if x.before(1).Kind == syntax.Number {
		l.wordsIn("effects", "1", sound.Units)
		return
	}
	if x.before(1).Is("delay") {
		l.words("1", lengths)
		return
	}
	for _, t := range slices.Backward(x.line) {
		if slices.Contains(syntax.Words("effect"), t.Text) {
			l.wordsIn("effects", "1", sound.Options(t.Text))
			break
		}
	}
	l.wordsIn("effects", "2", syntax.Words("effect"))
}

// offerChanges offers what can change after at measure 5 vi.
func (n *names) offerChanges(l *list, x spot) {
	who := slices.IndexFunc(x.line, func(t syntax.Token) bool { return t.Kind == syntax.Prefix })
	var effects []syntax.Property
	for _, d := range n.tree.Decls {
		u, ok := d.(*syntax.Use)
		if !ok || u.File || x.line[who].Text != u.As.Text && (u.As.Text != "" || x.line[who].Text != u.What.Text) {
			continue
		}
		for _, p := range u.Setup.Sound {
			effects = append(effects, p.Block...)
		}
	}
	if x.before(1).Kind == syntax.Number {
		l.wordsIn("effects", "1", sound.Units)
		return
	}
	if len(x.line) > who+1 {
		word := x.line[who+1].Text
		for _, e := range effects {
			if e.Name.Text == word || len(e.Values) > 1 && e.Values[len(e.Values)-2].Is("as") && e.Values[len(e.Values)-1].Text == word {
				l.wordsIn("effects", "2", sound.Options(e.Name.Text))
				break
			}
		}
		l.words("1", []string{"to"})
		return
	}
	for _, e := range effects {
		if i := len(e.Values) - 2; i >= 0 && e.Values[i].Is("as") {
			l.add("1", kindValue, e.Values[i+1].Text, e.Name.Text, "")
		} else {
			l.wordsIn("effects", "1", []string{e.Name.Text})
		}
	}
	l.wordsIn("use", "2", []string{"volume", "pan", "room", "bass", "middle", "treble", "even"})
}

// offerSynth offers what can stand in synth { }.
func (n *names) offerSynth(l *list, x spot) {
	word := ""
	for _, t := range x.line {
		if slices.Contains(syntax.Words("synth"), t.Text) {
			word = t.Text
		}
	}
	switch {
	case x.before(1).Is("wave"):
		l.wordsIn("synth", "1", sound.Shapes)
		return
	case x.before(1).Kind == syntax.Number:
		l.wordsIn("synth", "1", sound.Units)
		return
	case word == "wave":
		l.wordsIn("synth", "1", []string{"octave", "detune"})
	case word == "lowpass" || word == "highpass":
		l.wordsIn("synth", "1", []string{"sharp"})
	}
	l.wordsIn("synth", "2", syntax.Words("synth"))
}

var lengths = strings.Fields("whole half quarter eighth sixteenth thirtysecond")

// music offers what can stand in a composition, a measure or a pattern.
func (n *names) music(l *list, x spot, block string, at int) {
	before := x.before(1)
	piece := n.pieceAt(at)
	if before.Kind == syntax.Prefix {
		if file, ok := n.files[before.Text]; ok {
			if other := n.w.names(file); other != nil {
				who := n.playing(x, block, piece)
				switch {
				case x.before(2).Is("each"):
					other.offerValues(l, who, "rhythm")
				case x.before(2).Is("chord"):
					other.offerValues(l, who, "chord", "note")
				default:
					n.offerPatterns(l, other)
					other.offerValues(l, who, "note", "notes")
				}
			}
			return
		}
	}
	start := len(x.line) == 0
	if start && block != "measure" {
		l.words("1", syntax.Inside(block))
		if block != "pattern" {
			l.words("2", syntax.Words("setting"))
			l.words("2", []string{"at", "allow"})
		}
	}
	if block == "composition" || block == "section" {
		return // notes stand in measures or parts
	}
	if start || before.Is("then") || before.Is("also") {
		n.players(l, piece, ".")
		if start {
			l.words("4", []string{"then", "also", "sings"})
		}
	}
	i := n.playing(x, block, piece)
	if before.Is("each") {
		n.offerValues(l, i, "rhythm")
		l.words("2", lengths)
		return
	}
	n.offerValues(l, i, "note")
	if before.Is("chord") {
		n.offerValues(l, i, "chord")
	} else {
		n.offerValues(l, i, "notes")
	}
	if i != nil && i.Unpitched() {
		for _, d := range i.Drums {
			l.add("1", kindValue, d, "drum", "")
		}
	}
	if p := n.patternAt(at); p != nil {
		for _, in := range p.Params {
			l.add("1", kindVariable, in.Name.Text, "input of "+p.Name.Text, "")
		}
	}
	if before.Is("+") || before.Is("-") || before.Is("up") || before.Is("down") {
		l.words("1", distances)
	}
	if !start {
		l.words("2", lengths)
		l.words("3", []string{"each"})
		l.words("4", syntax.Words("mark"))
		l.words("6", []string{"up", "down", "reversed", "mirrored", "stretched", "with"})
	}
	l.words("3", []string{"rest", "chord", "same", "pluck"})
	n.offerPatterns(l, n)
	for _, nick := range sortedKeys(n.files) {
		l.add("5", kindModule, nick+".", "patterns of "+path.Base(n.files[nick]), "")
	}
	l.words("7", strings.Fields("ppp pp p mp mf f ff fff cresc dim"))
	if i == nil || i.HasPedal() {
		l.words("7", []string{"pedal", "pedal up"})
	}
}

// playing is the instrument of the line at the cursor, or nil if it is not clear.
func (n *names) playing(x spot, block, piece string) *instrument.Instrument {
	who := ""
	for _, t := range x.line {
		if _, file := n.files[t.Text]; t.Kind == syntax.Prefix && !file {
			who = t.Text
		}
	}
	if who == "" && block == "part" {
		who = x.owner
	}
	return n.instrumentOf(who, piece)
}

// offerValues offers the values of some kinds that an instrument may use.
func (n *names) offerValues(l *list, i *instrument.Instrument, kinds ...string) {
	for _, k := range sortedKeys(n.values) {
		d := n.named[n.values[k]]
		if d == nil || !slices.Contains(kinds, d.Kind.Text) {
			continue
		}
		// Without for, a value has notes, which drums do not have.
		fits := i == nil || len(d.For) == 0 && (!i.Unpitched() || d.Kind.Text == "rhythm")
		var who []string
		for _, x := range d.For {
			who = append(who, x.Text)
			fits = fits || x.Text == i.Name || x.Text == i.Like || instrument.Built[x.Text].Same(i)
		}
		if fits {
			detail := d.Kind.Text
			if len(who) > 0 {
				detail += " for " + strings.Join(who, ", ")
			}
			l.add("1", kindVariable, k, detail, "")
		}
	}
}

// offerForValue offers what can stand in a line such as notes riff for Guitar = E2 G2.
func (n *names) offerForValue(l *list, x spot) {
	kind := x.line[0].Text
	if !slices.ContainsFunc(x.line, func(t syntax.Token) bool { return t.Is("=") }) {
		if x.before(1).Is("for") || x.before(1).Is(",") {
			n.offerInstruments(l)
		} else if len(x.line) == 2 && kind != "number" {
			l.add("1", kindKeyword, "for", "only for some instruments", "")
		}
		return
	}
	switch kind {
	case "rhythm":
		l.words("1", lengths)
		l.words("2", []string{"rest"})
	case "notes":
		n.offerValues(l, nil, "note", "notes")
		l.words("2", lengths)
		l.words("3", []string{"rest", "chord", "each", "repeat"})
	case "chord", "note":
		n.offerValues(l, nil, "note")
	}
}

func (n *names) offerInstruments(l *list) {
	for _, k := range sortedKeys(n.instruments) {
		l.add("1", kindClass, k, "your instrument", "")
	}
	for _, k := range sortedKeys(instrument.Built) {
		l.add("2", kindClass, k, reach(instrument.Built[k]), "")
	}
}

// reach is the range of an instrument in a few words.
func reach(i *instrument.Instrument) string {
	switch {
	case i.Low != "":
		return i.Low + " to " + i.High
	case i.Unpitched():
		return "drums"
	}
	return ""
}

func (n *names) players(l *list, piece, after string) {
	members := n.membersOf(piece)
	for _, m := range []map[string]player{members, n.uses} {
		for _, k := range sortedKeys(m) {
			l.add("1", kindVariable, k+after, m[k].instrument, "")
		}
	}
}

func (n *names) membersOf(piece string) map[string]player {
	for _, d := range n.tree.Decls {
		if c, ok := d.(*syntax.Composition); ok && c.Name.Text == piece {
			return n.membersIn(c)
		}
	}
	return nil
}

func (n *names) offerPatterns(l *list, of *names) {
	for _, k := range sortedKeys(of.patterns) {
		l.add("5", kindFunction, k, head(of.inputs[of.patterns[k]]), "")
	}
}

// pieceAt is the composition around an offset, or "".
func (n *names) pieceAt(at int) string {
	c, _ := n.around(at).(*syntax.Composition)
	if c == nil {
		return ""
	}
	return c.Name.Text
}

func (n *names) patternAt(at int) *syntax.Pattern {
	p, _ := n.around(at).(*syntax.Pattern)
	return p
}

// around is the last thing at the top of the file that starts before an offset.
func (n *names) around(at int) (found syntax.Decl) {
	for _, d := range n.tree.Decls {
		start := at + 1
		switch d := d.(type) {
		case *syntax.Composition:
			start = d.Span.Start
		case *syntax.Pattern:
			start = d.Span.Start
		case *syntax.Main:
			start = d.Span.Start
		case *syntax.Instrument:
			start = d.Span.Start
		case *syntax.Ensemble:
			start = d.Span.Start
		case *syntax.Use:
			start = d.Span.Start
		}
		if start <= at {
			found = d
		}
	}
	return found
}

// instrumentOf finds what a player plays. Without a name, it is the instrument of the piece.
func (n *names) instrumentOf(who, piece string) *instrument.Instrument {
	for _, d := range n.tree.Decls {
		c, ok := d.(*syntax.Composition)
		if who != "" || !ok || c.Name.Text != piece {
			continue
		}
		for _, s := range c.Body {
			if s, ok := s.(*syntax.Setting); ok && s != nil && s.Word == "instrument" {
				who = s.Values[0].Text
			}
		}
	}
	for _, m := range []map[string]player{n.membersOf(piece), n.uses} {
		if p, ok := m[who]; ok {
			who = p.instrument
			break
		}
	}
	return instrument.Built[who]
}
