package syntax

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"musicalang/internal/diag"
	"musicalang/internal/source"
	"musicalang/internal/theory"
)

// Parse reads a file. It always returns a tree. After a mistake it goes on with the next
// line or block, so later mistakes are found too.
func Parse(src *source.File, diags *diag.List) *File {
	f := &File{Source: src, Tokens: Lex(src, diags)}
	p := &parser{src: src, diags: diags}
	for _, t := range f.Tokens {
		if t.Kind != Comment {
			p.toks = append(p.toks, t)
		}
	}
	if !p.checkBraces() {
		return f // the blocks are unclear, so anything more would be guessing
	}
	for p.skipLines(); p.tok().Kind != EOF; p.skipLines() {
		if d := p.decl(); d != nil {
			f.Decls = append(f.Decls, d)
		}
	}
	return f
}

type parser struct {
	src   *source.File
	diags *diag.List
	toks  []Token
	i     int
	close map[int]int     // index of { to index of its }
	short map[string]bool // short names from use that look like a length, such as q
	own   map[string]bool // the patterns of this file, also those below
	names *names          // nil until someone asks
}

const maxDepth = 100

func (p *parser) tok() Token { return p.toks[p.i] }
func (p *parser) peek(n int) Token {
	return p.toks[min(p.i+n, len(p.toks)-1)]
}
func (p *parser) next() Token {
	t := p.tok()
	if t.Kind != EOF {
		p.i++
	}
	return t
}
func (p *parser) skipLines() {
	for p.tok().Kind == NewLine {
		p.i++
	}
}

func (p *parser) fail(at source.Span, code, message, help string) *diag.Diagnostic {
	return p.diags.Add(diag.Diagnostic{Code: code, File: p.src, Span: at, Message: message, Help: help})
}

// lineEnds reports whether the line or block ends here.
func (p *parser) lineEnds() bool {
	t := p.tok()
	return t.Kind == EOF || t.Kind == NewLine || t.Is("}")
}

// skipLine moves to the end of the line, over any blocks that begin on it.
func (p *parser) skipLine() {
	for !p.lineEnds() {
		if p.tok().Is("{") {
			p.i = p.close[p.i]
		}
		p.i++
	}
}

// checkBraces matches every { with its }. If one is missing, the indentation shows which.
func (p *parser) checkBraces() bool {
	p.close = map[int]int{}
	indent := func(i int) int {
		text := p.src.LineText(p.src.Line(p.toks[i].Span.Start))
		return len(text) - len(strings.TrimLeft(text, " \t"))
	}
	line := func(i int) int { return p.src.Line(p.toks[i].Span.Start) }
	var open []int
	suspect := -1
	for i, t := range p.toks {
		if t.Is("{") {
			open = append(open, i)
			if len(open) > maxDepth {
				p.fail(t.Span, "E110", "There are too many blocks inside each other here.", "Use a pattern to split it up.")
				return false
			}
		} else if t.Is("}") {
			if len(open) == 0 {
				p.fail(t.Span, "E102", "This } closes nothing.", "Remove it, or check whether a { is missing above.")
				return false
			}
			from := open[len(open)-1]
			open = open[:len(open)-1]
			p.close[from] = i
			first := i == 0 || p.toks[i-1].Kind == NewLine
			if suspect < 0 && first && line(from) != line(i) && indent(i) < indent(from) {
				suspect = from
			}
		}
	}
	if len(open) == 0 {
		return true
	}
	if suspect < 0 {
		suspect = open[len(open)-1]
	}
	// Name the block by the words before its {.
	start := suspect
	for start > 0 && p.toks[start-1].Kind != NewLine && !p.toks[start-1].Is("{") && !p.toks[start-1].Is("}") {
		start--
	}
	name, end := "This {", p.toks[suspect].Span
	if w := p.toks[start]; w.Kind == Word && blockWords[w.Text] {
		name, end = "This "+w.Text, w.Span
		if w.Text == "measure" && p.toks[start+1].Kind == Number {
			name, end = "Measure "+p.toks[start+1].Text, w.Span.To(p.toks[start+1].Span)
		}
	}
	for _, t := range p.toks {
		if t.Kind == Bad && strings.HasPrefix(t.Text, `"`) && strings.Contains(t.Text, "}") {
			return false // the } is behind a missing quote, which was reported
		}
	}
	p.fail(end, "E101", name+" is never closed.", "Add } at the end.").Mark("opened here")
	return false
}

// block reads { … } and calls each for every line or block inside.
func (p *parser) block(owner string, each func()) bool {
	if p.tok().Kind == Bad && p.peek(1).Is("{") {
		p.i++ // such as measure 1: {, which was reported
	}
	if !p.tok().Is("{") {
		p.fail(p.tok().Span, "E109", fmt.Sprintf("%s needs { } here.", owner), "Write { after it, and } at the end.")
		p.skipLine()
		return false
	}
	end := p.close[p.i]
	p.i++
	for p.skipLines(); p.i < end; p.skipLines() {
		before := p.i
		each()
		if p.i == before {
			p.i++ // never stand still
		}
	}
	p.i = end + 1
	return true
}

// missing reports that something was expected after a word, and skips the line.
func (p *parser) missing(after Token, what, example string) {
	p.fail(after.Span, "E109", fmt.Sprintf("%s needs %s.", after.Text, what), "Write "+example)
	p.skipLine()
}

func (p *parser) unknownWord(t Token, known ...map[string]bool) {
	if message, help := Missing(t.Text); message != "" {
		p.fail(t.Span, "E105", message, help)
		p.skipLine()
		return
	}
	all := map[string]bool{}
	for _, m := range known {
		for w := range m {
			all[w] = true
		}
	}
	help := "Check the spelling."
	if c := Closest(t.Text, all); c != "" {
		help = "Did you mean " + c + "?"
	}
	shown := t.Text
	if t.Kind == Prefix {
		shown += "."
	}
	p.fail(t.Span, "E105", fmt.Sprintf("Musica does not know the word %q.", shown), help)
	p.skipLine()
}

// title reads the name of a composition, section or pattern.
func (p *parser) title(after Token, example string) (Name, bool) {
	t := p.tok()
	if t.Kind != Word && t.Kind != String {
		p.missing(after, "a name", example)
		return Name{}, false
	}
	p.i++
	return Name{t.Text, t.Span}, true
}

// ---- The top of a file ----

func (p *parser) decl() Decl {
	t := p.next()
	switch {
	case t.Is("use"):
		if u := p.use(t); u != nil {
			return u
		}
	case t.Is("composition"):
		if name, ok := p.title(t, "composition Song { }"); ok {
			c := &Composition{Span: t.Span.To(name.Span), Name: name}
			c.Body = p.body("composition")
			return c
		}
	case t.Is("pattern"):
		if x := p.pattern(t); x != nil {
			return x
		}
	case t.Is("main"):
		return p.main(t)
	case t.Is("instrument"):
		if x := p.instrument(t); x != nil {
			return x
		}
	case t.Is("ensemble"):
		if name, ok := p.title(t, "ensemble Trio { }"); ok {
			e := &Ensemble{Span: t.Span.To(name.Span), Name: name}
			p.block("ensemble", func() {
				if u := p.use(Token{Kind: Word, Text: "ensemble", Span: p.tok().Span}); u != nil {
					e.Members = append(e.Members, u)
				}
			})
			return e
		}
	case t.Kind == Word && kindWords[t.Text]:
		if x := p.named(t); x != nil {
			return x
		}
	case t.Kind == Bad:
		p.skipLine()
	case t.Kind == Word && p.isGiven(0):
		return p.noKind(t)
	case t.Is("measure") || t.Is("part") || t.Is("section") || settingWords[t.Text] && t.Kind == Word:
		p.fail(t.Span, "E110", fmt.Sprintf("%q must be inside a composition.", t.Text), "Write composition Song { } around it.")
		p.skipLine()
	default:
		p.unknownWord(t, set("use composition pattern main instrument ensemble"), kindWords)
	}
	if p.tok().Is("}") {
		p.i++
	}
	return nil
}

// use reads what follows the word use. Members of an ensemble look the same.
func (p *parser) use(t Token) *Use {
	u := &Use{Span: t.Span}
	what := p.tok()
	switch what.Kind {
	case String:
		p.i++
		u.File, u.What = true, Name{what.Text, what.Span}
	case Word:
		if t.Is("use") && (p.peek(1).Is(",") || p.peek(1).Is("from")) {
			return p.useNames(u)
		}
		name, ok := p.player()
		if !ok {
			return nil
		}
		u.What = name
	default:
		p.missing(t, "an instrument or a file", "use Violin as vi")
		return nil
	}
	u.Span = t.Span.To(u.What.Span)
	if p.tok().Is("as") {
		as := p.next()
		if p.tok().Kind != Word {
			p.missing(as, "a short name", "use Violin as vi")
			return nil
		}
		w := p.next()
		u.As = Name{w.Text, w.Span}
		if IsLength(w.Text) {
			if p.short == nil {
				p.short = map[string]bool{}
			}
			p.short[w.Text+"."] = true
		}
		u.Span = u.Span.To(w.Span)
	}
	if p.tok().Is("{") {
		u.Setup = p.setup()
	}
	p.endLine()
	return u
}

// useNames reads what follows use in use Motif, tap from "patterns/basic".
func (p *parser) useNames(u *Use) *Use {
	const example = `use Motif, tap from "patterns/basic"`
	for {
		t := p.tok()
		if t.Kind != Word {
			p.missing(p.toks[p.i-1], "a name", example)
			return nil
		}
		p.i++
		u.Names = append(u.Names, Name{t.Text, t.Span})
		if !p.tok().Is(",") {
			break
		}
		p.i++
	}
	last := p.toks[p.i-1]
	if !p.tok().Is("from") || p.peek(1).Kind != String {
		p.fail(u.Span.To(last.Span), "E109", "The file of these names is missing.", "Write "+example)
		p.skipLine()
		return nil
	}
	file := p.peek(1)
	p.i += 2
	u.File, u.What = true, Name{file.Text, file.Span}
	u.Span = u.Span.To(file.Span)
	p.endLine()
	return u
}

func (p *parser) setup() (s Setup) {
	p.block("use", func() {
		t := p.next()
		v := p.tok()
		switch {
		case t.Is("label") && v.Kind == String:
			p.i++
			s.Label = v.Text
		case t.Is("volume") && v.Kind == Percent:
			p.i++
			s.Volume = v.Text
		case t.Is("volume") && p.isName():
			s.VolumeOf = p.ref()
		case t.Is("pan") && (v.Is("left") || v.Is("right") || v.Is("center")):
			p.i++
			s.Pan = []string{v.Text}
			if p.tok().Kind == Percent {
				s.Pan = append(s.Pan, p.next().Text)
			}
		case t.Is("effects"):
			s.Sound = append(s.Sound, p.ownBlock(t))
		case t.Kind == Word && setupWords[t.Text] && !t.Is("label") && !t.Is("volume") && !t.Is("pan"):
			x := Property{Name: Name{t.Text, t.Span}}
			for !p.lineEnds() && !p.tok().Is("{") && (p.tok().Kind != Word || !setupWords[p.tok().Text]) {
				x.Values = append(x.Values, p.next())
			}
			s.Sound = append(s.Sound, x)
		case t.Is("label"):
			p.missing(t, "a text", `label "Violin I"`)
		case t.Is("volume"):
			p.missing(t, "a percentage", "volume 80%")
		case t.Is("pan"):
			p.missing(t, "left, right or center", "pan left 30%")
		default:
			p.unknownWord(t, setupWords)
		}
	})
	return s
}

// player reads an instrument name or human(woman, high).
func (p *parser) player() (Name, bool) {
	t := p.next()
	if t.Kind != Word {
		p.fail(t.Span, "E109", "An instrument is missing here.", "Write its name, such as Violin.")
		p.skipLine()
		return Name{}, false
	}
	if t.Text != "human" {
		return Name{t.Text, t.Span}, true
	}
	var words []string
	if p.tok().Is("(") {
		for p.i++; !p.lineEnds() && !p.tok().Is(")"); p.i++ {
			if !p.tok().Is(",") {
				words = append(words, p.tok().Text)
			}
		}
	}
	name := ""
	if p.tok().Is(")") {
		switch len(words) {
		case 1:
			name = voice(words[0], "")
		case 2:
			name = voice(words[0], words[1])
		}
	}
	if name == "" {
		p.fail(t.Span, "E109", "Musica does not know this voice.", "Write woman or man, then high, middle or low: human(woman, high)")
		p.skipLine()
		return Name{}, false
	}
	end := p.next()
	return Name{name, t.Span.To(end.Span)}, true
}

func (p *parser) pattern(t Token) *Pattern {
	name, ok := p.title(t, "pattern Motif { }")
	if !ok {
		return nil
	}
	x := &Pattern{Span: t.Span.To(name.Span), Name: name}
	if why := Taken(name.Text); why != "" {
		p.fail(name.Span, "E203", fmt.Sprintf("%q cannot be a name, because %s.", name.Text, why), "Choose another, such as Motif.")
	} else if r, _ := utf8.DecodeRuneInString(name.Text); unicode.IsLower(r) {
		p.fail(name.Span, "E203", fmt.Sprintf("%q cannot be the name of a pattern, because it starts with a small letter.", name.Text), "Start it with a capital letter.")
	}
	if p.tok().Is("(") {
		p.i++
		for !p.lineEnds() && !p.tok().Is(")") {
			w := p.next()
			if w.Is(",") {
				continue
			}
			if w.Kind != Word || Taken(w.Text) != "" {
				p.fail(w.Span, "E203", fmt.Sprintf("%q cannot be the name of an input.", w.Text), "Choose another, such as root.")
				continue
			}
			if i := slices.IndexFunc(x.Params, func(old Param) bool { return old.Name.Text == w.Text }); i >= 0 {
				p.fail(w.Span, "E202", fmt.Sprintf("%q is already an input of this pattern.", w.Text), "Choose another name.").Mark("the second").See(p.src, x.Params[i].Name.Span, "the first")
			}
			param := Param{Name: Name{w.Text, w.Span}}
			if p.tok().Is("=") {
				p.i++
				if v, ok := p.value(); ok {
					param.Default = &v
				}
			}
			x.Params = append(x.Params, param)
		}
		if !p.tok().Is(")") {
			p.missing(t, "a ) after its inputs", "pattern Arpeggio(root) { }")
			return nil
		}
		p.i++
	}
	x.Body = p.body("pattern")
	return x
}

func (p *parser) value() (Value, bool) {
	from := p.from()
	t := p.tok()
	if from.Text != "" && t.Kind == Word {
		p.i++
		return Value{from, Name{t.Text, t.Span}, false}, true
	}
	if t.Kind == Word || t.Kind == Number || t.Kind == String {
		p.i++
		return Value{Name: Name{t.Text, t.Span}, Text: t.Kind == String}, true
	}
	p.fail(t.Span, "E109", "An input is missing here.", "Write a note, a distance or a length.")
	return Value{}, false
}

func (p *parser) main(t Token) *Main {
	m := &Main{Span: t.Span}
	p.block("main", func() {
		w := p.tok()
		switch {
		case w.Is("play"):
			if x := p.play(); x != nil {
				m.Plays = append(m.Plays, x)
			}
		case w.Is("effects"):
			p.i++
			m.Effects = append(m.Effects, p.ownBlock(w))
		case w.Kind == Word && settingWords[w.Text]:
			m.Settings = append(m.Settings, p.setting())
		default:
			p.i++
			p.unknownWord(w, settingWords, set("play effects"))
		}
	})
	p.twice(m.Settings)
	return m
}

func (p *parser) play() *Play {
	t := p.next()
	x := &Play{Span: t.Span}
	for p.tok().Kind == Prefix {
		w := p.next()
		x.Prefix = append(x.Prefix, Name{w.Text, w.Span})
	}
	w := p.tok()
	if w.Kind != Word && w.Kind != String {
		p.missing(t, "a composition", "play Melody")
		return nil
	}
	p.i++
	x.Target, x.File = Name{w.Text, w.Span}, w.Kind == String
	if !x.File {
		x.Call = Item{Span: w.Span, Name: x.Target, Prefix: x.Prefix, Times: 1}
		if !p.call(&x.Call) {
			p.skipLine()
			return nil
		}
	}
	if p.tok().Is("on") {
		p.i++
		var ok bool
		if x.On, ok = p.player(); !ok {
			return nil
		}
	}
	if p.tok().Is("{") {
		x.Options, _ = p.properties("play", optionWords, false)
	}
	p.endLine()
	return x
}

func (p *parser) instrument(t Token) *Instrument {
	name, ok := p.title(t, "instrument MyPiano like Piano { }")
	if !ok {
		return nil
	}
	x := &Instrument{Span: t.Span.To(name.Span), Name: name}
	if p.tok().Is("like") {
		like := p.next()
		if x.Like, ok = p.title(like, "like Guitar"); !ok {
			return nil
		}
	}
	x.Properties, x.Layers = p.properties(t.Text, makeWords, t.Text == "instrument")
	return x
}

// properties reads words with their values. Several can stand on one line.
func (p *parser) properties(owner string, known map[string]bool, layers bool) (out []Property, inner []*Instrument) {
	p.block(owner, func() {
		t := p.next()
		if layers && t.Is("layer") {
			if x := p.instrument(t); x != nil {
				inner = append(inner, x)
			}
			return
		}
		if t.Kind != Word || !known[t.Text] {
			p.unknownWord(t, known)
			return
		}
		x := Property{Name: Name{t.Text, t.Span}}
		if OwnBlock(t.Text) {
			out = append(out, p.ownBlock(t))
			return
		}
		if t.Is("plugin") {
			out = append(out, p.plugin(t))
			return
		}
		for !p.lineEnds() {
			named := owner == "effects" && len(x.Values) > 0 && x.Values[len(x.Values)-1].Is("as")
			if p.tok().Kind == Word && known[p.tok().Text] && len(x.Values) > 0 && !named {
				break
			}
			if p.tok().Is("{") {
				p.fail(p.tok().Span, "E110", "This { does not belong here.", "Remove it.")
				p.skipLine()
				return
			}
			x.Values = append(x.Values, p.next())
		}
		if len(x.Values) == 0 {
			p.missing(t, "a value", t.Text+" …")
			return
		}
		out = append(out, x)
	})
	return out, inner
}

// ownBlock reads synth { } or effects { } after its word.
func (p *parser) ownBlock(t Token) Property {
	x := Property{Name: Name{t.Text, t.Span}}
	x.Block, _ = p.properties(t.Text, ownBlocks[t.Text], false)
	return x
}

// plugin reads plugin "Surge XT" as lead { "Filter 1 Cutoff" 40% }. The block may be missing.
func (p *parser) plugin(t Token) Property {
	x := Property{Name: Name{t.Text, t.Span}}
	if p.tok().Kind == String {
		x.Values = append(x.Values, p.next())
	}
	if p.tok().Is("as") {
		x.Values = append(x.Values, p.next())
		if !p.lineEnds() && !p.tok().Is("{") {
			x.Values = append(x.Values, p.next())
		}
	}
	if !p.tok().Is("{") {
		return x
	}
	p.block(t.Text, func() {
		name := p.next()
		if name.Kind != String {
			p.fail(name.Span, "E221", "A setting of a plugin needs its name in quotes.", `Write it as the plugin does: plugin "Surge XT" { "Filter 1 Cutoff" 40% }`)
			p.skipLine()
			return
		}
		one := Property{Name: Name{name.Text, name.Span}}
		for !p.lineEnds() && p.tok().Kind != String && !p.tok().Is("{") {
			one.Values = append(one.Values, p.next())
		}
		x.Block = append(x.Block, one)
	})
	return x
}

// endLine reports anything left over on a line.
func (p *parser) endLine() {
	if t := p.tok(); !p.lineEnds() {
		if t.Kind != Bad {
			p.fail(t.Span, "E110", fmt.Sprintf("%q does not belong here.", t.Text), "Remove it, or start a new line.")
		}
		p.skipLine()
	}
}

// ---- Inside compositions, sections, parts and patterns ----

// inside lists the blocks that may stand in each block.
var inside = map[string]map[string]bool{
	"composition": set("section part measure repeat credits order"),
	"section":     set("part measure repeat"),
	"part":        set("measure repeat"),
	"repeat":      set("part measure repeat ending"),
	"ending":      set("part measure repeat"),
	"pattern":     set("measure"),
}

func (p *parser) body(owner string) (out []Stmt) {
	p.block(owner, func() {
		if s := p.stmt(owner); s != nil {
			out = append(out, s)
		}
	})
	if owner != "part" { // there a setting is a mistake anyway
		p.twice(out)
	}
	return out
}

// twice reports a setting that is written again before any music, so that the first one would
// silently do nothing.
func (p *parser) twice(body []Stmt) {
	first := map[string]*Setting{}
	for _, s := range body {
		switch x := s.(type) {
		case *Setting:
			if x == nil || !onlyOnce[x.Word] {
				continue
			}
			if old := first[x.Word]; old != nil {
				p.fail(x.Span, "E214", x.Word+" is written twice.", "Keep one of them.").Mark("the second").See(p.src, old.Span, "the first")
				continue
			}
			first[x.Word] = x
		case *Measure, *Repeat, *Section, *Part, *Line:
			clear(first)
		}
	}
}

var onlyOnce = set("tempo meter key pickup instrument language")

func (p *parser) stmt(owner string) Stmt {
	t := p.tok()
	if p.mixes() {
		return p.setting()
	}
	if t.Kind == Word && kindWords[t.Text] && p.peek(1).Kind == Word && (p.peek(2).Is("=") || p.peek(2).Is("for")) {
		p.fail(t.Span.To(p.peek(1).Span), "E110", fmt.Sprintf("%q must be at the top of the file, outside every block.", t.Text+" "+p.peek(1).Text), "Move this line above the "+map[bool]string{true: "pattern", false: "composition"}[owner == "pattern"]+".")
		p.skipLine()
		return nil
	}
	if t.Kind == Word {
		structural := t.Text != "repeat" || p.repeatsMeasures()
		if (blockWords[t.Text] || t.Text == "order") && !settingWords[t.Text] && structural && !inside[owner][t.Text] {
			p.fail(t.Span, "E110", fmt.Sprintf("%q cannot be inside a %s.", t.Text, owner), "Move it out of the "+owner+".")
			p.skipLine()
			return nil
		}
		switch {
		case t.Text == "part":
			p.i++
			name, ok := p.player()
			if !ok {
				return nil
			}
			return &Part{t.Span.To(name.Span), name, p.body("part")}
		case t.Text == "section":
			p.i++
			if name, ok := p.title(t, "section Verse { }"); ok {
				return &Section{t.Span.To(name.Span), name, p.body("section")}
			}
			return nil
		case t.Text == "measure":
			return p.measure()
		case t.Text == "repeat" && structural:
			return p.repeat(owner)
		case t.Text == "ending":
			p.i++
			n, at, ok := p.integer(t, "a number", "ending 1 { }")
			if !ok {
				return nil
			}
			return &Ending{t.Span.To(at), n, p.body("ending")}
		case t.Text == "credits":
			p.i++
			return &Credits{t.Span, p.credits(true)}
		case t.Text == "order":
			return p.order()
		case t.Text == "allow":
			return p.allow()
		case t.Text == "at":
			return p.at()
		case settingWords[t.Text]:
			return p.setting()
		}
		// A misspelled block, such as mesure 1 {
		n := 1
		if p.peek(1).Kind == Number || p.peek(1).Kind == String || p.peek(1).Kind == Word {
			n = 2
		}
		if c := Closest(t.Text, inside[owner]); p.peek(n).Is("{") && Taken(t.Text) == "" && c != "" {
			p.i++
			p.unknownWord(t, inside[owner])
			return nil
		}
		music := owner == "part" || owner == "pattern" || owner == "repeat" || owner == "ending"
		if !music && Taken(t.Text) == "" && !otherNote.MatchString(t.Text) && !badOctave(t.Text) {
			p.i++
			p.unknownWord(t, inside[owner], settingWords, set("at allow"))
			return nil
		}
	}
	if l := p.loud(); l != nil {
		return l
	}
	return p.line()
}

// mixes reports whether volume or pan of one player comes here, such as vi. volume 50%.
func (p *parser) mixes() bool {
	return p.tok().Kind == Prefix && (p.peek(1).Is("volume") || p.peek(1).Is("pan"))
}

// loud reads a loudness word alone on a line, for everyone or for one player.
func (p *parser) loud() Stmt {
	at, player := p.i, Name{}
	if p.tok().Kind == Prefix {
		t := p.next()
		player = Name{t.Text, t.Span}
	}
	if t := p.next(); t.Kind == Word && loudWords[t.Text] && p.lineEnds() {
		return &Loud{p.toks[at].Span.To(t.Span), player, t.Text}
	}
	p.i = at
	return nil
}

func (p *parser) integer(after Token, what, example string) (int, source.Span, bool) {
	t := p.tok()
	n, err := strconv.Atoi(t.Text)
	if t.Kind != Number || err != nil || n > 1_000_000 {
		p.missing(after, what, example)
		return 0, t.Span, false
	}
	p.i++
	return n, t.Span, true
}

// repeatsMeasures looks into repeat 4 { … }: does it hold measures, or notes?
func (p *parser) repeatsMeasures() bool {
	i := p.i + 1
	for i < len(p.toks) && !p.toks[i].Is("{") {
		if p.toks[i].Kind == NewLine || p.toks[i].Kind == EOF {
			return true
		}
		i++
	}
	for j := i; j < p.close[i]; j++ {
		if t := p.toks[j]; t.Is("part") || t.Is("ending") || t.Is("measure") && !(p.toks[j-1].Is("as")) {
			return true
		}
	}
	return false
}

func (p *parser) repeat(owner string) Stmt {
	t := p.next()
	n, at, ok := p.integer(t, "a number of times", "repeat 2 { }")
	if !ok {
		return nil
	}
	r := &Repeat{Span: t.Span.To(at), Count: n}
	for _, s := range p.body("repeat") {
		switch e, isEnding := s.(*Ending); {
		case isEnding:
			r.Ending = append(r.Ending, e)
		case len(r.Ending) > 0:
			p.fail(s.Where(), "E110", "This comes after the endings.", "Put it before the first ending, or after the repeat.")
		default:
			r.Body = append(r.Body, s)
		}
	}
	return r
}

func (p *parser) measure() Stmt {
	t := p.next()
	m := &Measure{Span: t.Span}
	if n := p.tok(); n.Kind == Number {
		number, at, ok := p.integer(t, "a whole number", "measure 1 { }")
		if !ok {
			return nil
		}
		m.Number, m.HasNumber, m.Span = number, true, t.Span.To(at)
	}
	p.block("measure", func() {
		if w := p.tok(); w.Is("volume") || w.Is("pan") || p.mixes() {
			if w.Kind == Prefix {
				w = p.peek(1)
			}
			p.fail(w.Span, "E110", fmt.Sprintf("%q cannot be inside a measure.", w.Text), "Write it above the measure. For loud and soft playing there are p, f and cresc.")
			p.skipLine()
			return
		}
		s := p.loud()
		if s == nil {
			s = p.line()
		}
		m.Body = append(m.Body, s)
	})
	return m
}

func (p *parser) setting() Stmt {
	t := p.next()
	start, player := t.Span, Name{}
	if t.Kind == Prefix {
		player = Name{t.Text, t.Span}
		t = p.next()
	}
	s := &Setting{Span: start.To(t.Span), Word: t.Text, Player: player}
	if t.Is("volume") || t.Is("pan") || t.Is("room") || t.Is("fade") {
		// Package sema judges the values, because play has the same words.
		for !p.lineEnds() && !p.tok().Is("{") && (p.tok().Kind != Word || !settingWords[p.tok().Text]) {
			v := p.next()
			s.Values, s.Span = append(s.Values, v), start.To(v.Span)
		}
		return s
	}
	if t.Text == "instrument" {
		name, ok := p.player()
		if !ok {
			return nil
		}
		s.Values = []Token{{Kind: Word, Text: name.Text, Span: name.Span}}
		s.Span = t.Span.To(name.Span)
		p.endLine()
		return s
	}
	if t.Text == "tempo" {
		return p.tempo(s, t)
	}
	// What each setting looks like: w word, s text, n number, / = signs.
	shapes := map[string][]string{
		"players": {"w"}, "language": {"w"}, "feel": {"w"}, "by": {"s"}, "meter": {"n/n"}, "key": {"ww"},
		"pickup": {"w", "n"},
	}
	shape := ""
	for n := 0; ; n++ {
		v := p.peek(n)
		if v.Kind == NewLine || v.Kind == EOF || v.Is("}") || v.Is("{") || len(shape) > 5 {
			break
		}
		shape += map[Kind]string{Word: "w", String: "s", Number: "n", Sign: v.Text, Bad: "?", Prefix: ".", Percent: "%"}[v.Kind]
	}
	fits := 0
	for _, want := range shapes[t.Text] {
		// Another setting may follow on the same line, or a block.
		if strings.HasPrefix(shape, want) && len(want) > fits {
			fits = len(want)
		}
	}
	example := map[string]string{
		"players": "players StringTrio", "language": "language Latin", "feel": "feel natural", "by": `by "W. A. Mozart"`,
		"meter": "meter 3/4", "key": "key D minor", "pickup": "pickup quarter",
	}[t.Text]
	what := map[string]string{
		"players": "the name of an ensemble", "language": "the name of a language", "feel": "natural or swing", "by": "a text",
		"meter": "two numbers", "key": "a note and major or minor", "pickup": "a length",
	}[t.Text]
	if t.Text == "meter" && p.grouped(s, t) {
		return s
	}
	for range fits {
		s.Values = append(s.Values, p.next())
	}
	v := s.Values
	wrong := fits == 0 ||
		t.Text == "key" && (!v[1].Is("major") && !v[1].Is("minor")) ||
		t.Text == "pickup" && v[0].Kind == Word && !IsLength(v[0].Text)
	if wrong {
		p.missing(t, what, example)
		return nil
	}
	s.Span = t.Span.To(v[len(v)-1].Span)
	return s
}

// grouped reads a meter such as 2+3/8. Musica does not know groups yet, so it reports that and
// goes on with 5/8, which is as long.
func (p *parser) grouped(s *Setting, t Token) bool {
	n, sum := 0, 0
	for ; p.peek(n).Kind == Number; n += 2 {
		k, err := strconv.Atoi(p.peek(n).Text)
		if err != nil || k < 1 || k > 64 || sum > 64 {
			return false
		}
		if sum += k; !p.peek(n + 1).Is("+") {
			break
		}
	}
	unit := p.peek(n + 2)
	if n == 0 || !p.peek(n+1).Is("/") || unit.Kind != Number {
		return false
	}
	first, slash := p.tok(), p.peek(n+1)
	all := first.Span.To(unit.Span)
	right := fmt.Sprintf("%d/%s", sum, unit.Text)
	p.fail(all, "E109", "A meter has no groups in Musica yet.", "Write meter "+right).Correct("Write "+right, all, right)
	first.Text = strconv.Itoa(sum)
	s.Values, s.Span = []Token{first, slash, unit}, t.Span.To(unit.Span)
	p.i += n + 3
	return true
}

// tempo reads tempo 90, tempo half = 90 and tempo 90 to 60. A number can be the name of one.
func (p *parser) tempo(s *Setting, t Token) Stmt {
	ok := true
	amount := func() {
		from, n := p.i, p.tok()
		if n.Kind == Number {
			p.i++
		} else if ok = ok && p.isName(); ok {
			p.ref()
		}
		s.Values = append(s.Values, p.toks[from:p.i]...)
	}
	if n := p.tok(); p.peek(1).Is("=") {
		ok = n.Kind == Number || n.Kind == Word && IsLength(n.Text)
		s.Values = append(s.Values, n, p.peek(1))
		p.i += 2
	}
	amount()
	if ok && p.tok().Is("to") {
		s.Values = append(s.Values, p.next())
		amount()
	}
	if !ok {
		p.missing(t, "a number", "tempo 90")
		return nil
	}
	s.Span = t.Span.To(s.Values[len(s.Values)-1].Span)
	if w := p.tok(); w.Kind == Word && strings.EqualFold(w.Text, "bpm") {
		p.fail(w.Span, "E110", fmt.Sprintf("%q does not belong here.", w.Text), "Leave it out. The number already counts quarter notes in a minute.").
			Correct("Remove "+w.Text, source.Span{Start: s.Span.End, End: w.Span.End}, "")
		p.i++
	}
	return s
}

func (p *parser) at() Stmt {
	t := p.next()
	if !p.tok().Is("measure") {
		p.missing(t, "a measure", "at measure 9 tempo 120")
		return nil
	}
	p.i++
	from, span, ok := p.integer(t, "a measure number", "at measure 9 tempo 120")
	if !ok {
		return nil
	}
	a := &At{Span: t.Span.To(span), From: from, To: from}
	if p.tok().Is("to") {
		p.i++
		a.Ranged = true
		if a.To, _, ok = p.integer(t, "a second measure number", "at measure 3 to 5 ff"); !ok {
			return nil
		}
	}
	if w := p.tok(); w.Kind == Word && settingWords[w.Text] || p.mixes() {
		if a.Do = p.setting(); a.Do == nil || a.Do.(*Setting) == nil {
			return nil
		}
	} else if n := p.peek(1); w.Kind == Prefix && n.Kind == Word && !loudWords[n.Text] && (!settingWords[n.Text] || n.Text == "room") {
		// pad. lowpass 300 Hz to 4000 Hz. Package sema knows the effects of the player.
		p.i += 2
		s := &Setting{Span: w.Span.To(n.Span), Player: Name{w.Text, w.Span}, Word: n.Text, At: n.Span}
		for !p.lineEnds() {
			s.Values = append(s.Values, p.next())
			s.Span = w.Span.To(s.Values[len(s.Values)-1].Span)
		}
		a.Do = s
	} else if a.Do = p.loud(); a.Do == nil {
		p.missing(t, "a setting or a loudness", "at measure 9 tempo 120")
		return nil
	}
	return a
}

func (p *parser) order() Stmt {
	t := p.next()
	o := &Order{Span: t.Span}
	for {
		name, ok := p.title(t, "order Verse, Chorus, Verse")
		if !ok {
			return nil
		}
		o.Names = append(o.Names, name)
		if !p.tok().Is(",") {
			break
		}
		p.i++
	}
	p.endLine()
	return o
}

func (p *parser) allow() Stmt {
	t := p.next()
	code, why := p.tok(), p.peek(1)
	if code.Kind != Word || !codeForm.MatchString(code.Text) || why.Kind != String {
		p.missing(t, "a rule and a reason", `allow P201 "two guitarists"`)
		return nil
	}
	p.i += 2
	p.endLine()
	return &Allow{t.Span.To(code.Span), code.Text, why.Text}
}

func (p *parser) credits(top bool) (out []Credit) {
	p.block("credits", func() {
		t := p.next()
		if top && t.Is("based") && p.tok().Is("on") && p.peek(1).Kind == String {
			c := Credit{Word: "based on", Text: p.peek(1).Text}
			p.i += 2
			c.Entries = p.credits(false)
			out = append(out, c)
			return
		}
		if t.Kind != Word || !creditWords[t.Text] {
			p.unknownWord(t, creditWords, set("based"))
			return
		}
		if p.tok().Kind != String {
			p.missing(t, "a text", t.Text+` "…"`)
			return
		}
		out = append(out, Credit{Word: t.Text, Text: p.next().Text})
	})
	return out
}

// ---- Lines of notes ----

// line reads one line of notes, or its words. It always returns something, so that a
// measure with a mistake is still known to have a line there.
func (p *parser) line() Stmt {
	t := p.tok()
	if t.Is("sings") {
		p.i++
		s := &Sings{Span: t.Span, Verse: 1}
		if p.tok().Is("verse") {
			v := p.next()
			n, _, ok := p.integer(v, "a number", `sings verse 2 "…"`)
			if !ok {
				return &Line{Span: t.Span, Bad: true}
			}
			s.Verse = n
		}
		if p.tok().Kind != String {
			p.missing(t, "a text", `sings "Di-es"`)
			return &Line{Span: t.Span, Bad: true}
		}
		s.Text = p.tok().Text
		s.Span = t.Span.To(p.next().Span)
		p.endLine()
		return s
	}
	l := &Line{Span: t.Span}
	if t.Is("then") || t.Is("also") {
		l.Join = p.next().Text
	}
	l.Items, l.Bad = p.items(func() bool { return p.lineEnds() })
	if n := len(l.Items); n > 0 {
		last := l.Items[n-1]
		l.Span = t.Span.To(last.Span)
	} else if !l.Bad {
		p.missing(t, "notes", t.Text+" vi. D5 half")
		l.Bad = true
	}
	return l
}

func (p *parser) items(end func() bool) (out []Item, bad bool) {
	for !end() {
		before := p.i
		it, ok := p.item()
		if !ok {
			// Skip to the end of this line; its other notes would only confuse.
			p.skipLine()
			if p.i == before {
				p.i++
			}
			return out, true
		}
		out = append(out, it)
	}
	return out, false
}

// isCall reports whether a word that looks like a note of another language, such as M or V1, is
// a pattern: because of its inputs, or because this file has it.
func (p *parser) isCall(t Token) bool {
	if s := p.tok(); s.Is("(") && !s.Space {
		return true
	}
	if p.own == nil {
		p.own = map[string]bool{}
		for i, x := range p.toks[:len(p.toks)-1] {
			if x.Is("pattern") && p.toks[i+1].Kind == Word {
				p.own[p.toks[i+1].Text] = true
			}
		}
	}
	return p.own[t.Text]
}

// names is what the file says about the word pedal as a name.
type names struct {
	pedal bool            // it is a name here
	files map[string]bool // short names of other files
}

// isPedal reports whether a word is the pedal of a piano. Before Musica had this word, a piece
// could use it as a name. In a file that does, it stays this name everywhere.
func (p *parser) isPedal(t Token, prefix []Name) bool {
	if t.Kind != Word || t.Text != "pedal" {
		return false
	}
	if p.names == nil {
		p.names = p.namesOf()
	}
	// te.pedal is a name of the file te.
	return !p.names.pedal && (len(prefix) == 0 || !p.names.files[prefix[len(prefix)-1].Text])
}

func (p *parser) namesOf() *names {
	out := &names{files: map[string]bool{}}
	for i, t := range p.toks {
		if t.Kind != Word || i+2 >= len(p.toks) {
			continue
		}
		next := p.toks[i+1]
		switch {
		case kindWords[t.Text] && next.Is("pedal"):
			after := p.toks[i+2]
			out.pedal = out.pedal || after.Is("=") || after.Is("for")
		case t.Text == "pattern" && p.toks[i+2].Is("("): // its inputs
			for k := i + 3; k < len(p.toks) && !p.toks[k].Is(")") && p.toks[k].Kind != NewLine; k++ {
				out.pedal = out.pedal || p.toks[k].Is("pedal") && !p.toks[k-1].Is("=")
			}
		case t.Text == "use" && next.Kind == String:
			name := strings.TrimSuffix(path.Base(next.Text), path.Ext(next.Text))
			if p.toks[i+2].Is("as") && i+3 < len(p.toks) {
				name = p.toks[i+3].Text
			}
			out.files[name] = true
		case t.Text == "use": // use tap, pedal from "patterns/basic"
			found := false
			for k := i + 1; k < len(p.toks) && p.toks[k].Kind != NewLine; k++ {
				found = found || p.toks[k].Is("pedal")
				out.pedal = out.pedal || found && p.toks[k].Is("from")
			}
		}
	}
	return out
}

func badOctave(word string) bool {
	_, octave, ok := theory.ParsePitch(word)
	return ok && len(octave) > 1
}

func (p *parser) item() (it Item, ok bool) {
	it.Times = 1
	if p.numberLength() {
		return it, false
	}
	first := p.tok()
	for p.tok().Kind == Prefix {
		t := p.next()
		it.Prefix = append(it.Prefix, Name{t.Text, t.Span})
	}
	t := p.next()
	it.Span = first.Span.To(t.Span)
	it.Name = Name{t.Text, t.Span}
	switch {
	case t.Is("{"):
		it.Kind = GroupItem
		if it.Items, ok = p.inner(); !ok {
			return it, false
		}
		it.Span = t.Span.To(p.toks[p.i-1].Span)
	case t.Kind == String:
		it.Kind, it.Text = NoteItem, &Name{t.Text, t.Span}
	case t.Kind == Number || t.Kind == Word && IsLength(t.Text):
		if p.short[t.Text] {
			return it, false // the short name was reported
		}
		if !p.afterMark(t) {
			p.fail(t.Span, "E311", fmt.Sprintf("The length %s has no note before it.", t.Text), "Write the note first: C4 "+t.Text)
		}
		return it, false
	case t.Kind == Bad:
		return it, false
	case t.Kind != Word:
		what := fmt.Sprintf("%q does not belong here.", t.Text)
		if t.Kind == NewLine || t.Kind == EOF {
			what = "The notes are missing here."
			t = first
		}
		help := "Write notes, such as D5 quarter."
		switch t.Text {
		case ",":
			p.fail(t.Span, "E110", what, "Leave it out. A space between the notes is enough.").Correct("Remove the comma", t.Span, "")
			return it, false
		case "(":
			help = "For several notes in one length, write { D5 E5 F5 } quarter."
		}
		p.fail(t.Span, "E110", what, help)
		return it, false
	case t.Text == "rest":
		it.Kind = RestItem
	case t.Text == "chord":
		it.Kind = ChordItem
		for w := p.tok(); w.Kind == Prefix && p.isName() || w.Kind == Word && !IsLength(w.Text) && !markWords[w.Text] && !loudWords[w.Text] && !lineWords[w.Text] && !timesForm.MatchString(w.Text) && !p.isPedal(w, nil); w = p.tok() {
			if r, _ := utf8.DecodeRuneInString(w.Text); unicode.IsUpper(r) && !p.isPitch(w) {
				break
			}
			x, ok := p.pitch()
			if !ok {
				return it, false
			}
			it.Pitches = append(it.Pitches, x)
			it.Span = it.Span.To(x.Name.Span)
		}
		if len(it.Pitches) == 0 {
			if w := p.tok(); w.Kind == Word && theory.WrittenChord(w.Text) != "" {
				p.fail(w.Span, "E109", "chord needs notes, not the name "+w.Text+".", "Write chord "+theory.WrittenChord(w.Text)).
					Correct("Write the notes", w.Span, theory.WrittenChord(w.Text))
				return it, false
			}
			p.missing(t, "notes", "chord D4 F4 A4 half")
			return it, false
		}
	case t.Text == "pluck":
		it.Kind = PluckItem
		w := p.tok()
		if w.Kind != Word {
			p.missing(t, "a chord and strings", "pluck D 4 3 2 1")
			return it, false
		}
		p.i++
		it.Name = Name{w.Text, w.Span}
		for p.tok().Kind == Number {
			n := p.next()
			s, _ := strconv.Atoi(n.Text)
			it.Numbers = append(it.Numbers, s)
			it.Span = it.Span.To(n.Span)
		}
		it.Span = it.Span.To(p.toks[p.i-1].Span) // without strings, all of them together
	case t.Text == "same":
		it.Kind = SameItem
		if p.tok().Is("as") {
			p.i++
			if !p.tok().Is("measure") {
				p.missing(t, "a measure", "same as measure 1")
				return it, false
			}
			p.i++
			n, at, ok := p.integer(t, "a measure number", "same as measure 1")
			if !ok {
				return it, false
			}
			it.Count, it.Span = n, it.Span.To(at)
			it.Name.Text = "same as"
		}
		return it, true
	case loudWords[t.Text] || t.Text == "cresc" || t.Text == "dim":
		it.Kind = DynamicItem
		return it, true
	case p.isPedal(t, it.Prefix):
		it.Kind = DynamicItem
		if up := p.tok(); up.Is("up") {
			p.i++
			it.Name = Name{"pedal up", t.Span.To(up.Span)}
			it.Span = it.Span.To(up.Span)
		}
		return it, true
	case t.Text == "each":
		it.Kind = EachItem
		if it.Length = p.length(); it.Length == nil && p.isName() {
			ref := p.ref()
			it.Rhythm = &ref
			it.Span = it.Span.To(ref.Name.Span)
		} else if it.Length == nil {
			p.missing(t, "a length", "C4 D4 each eighth")
			return it, false
		}
		p.marks(&it)
		return it, true
	case t.Text == "repeat":
		it.Kind = RepeatItem
		n, _, ok := p.integer(t, "a number of times", "repeat 4 { D4 eighth }")
		if !ok {
			return it, false
		}
		if n == 0 {
			p.zeroTimes(t.Span)
			return it, false
		}
		it.Count = n
		if !p.tok().Is("{") {
			p.missing(t, "{ }", "repeat 4 { D4 eighth }")
			return it, false
		}
		p.i++
		if it.Items, ok = p.inner(); !ok {
			return it, false
		}
		return it, true
	case otherNote.MatchString(t.Text) && !p.isCall(t):
		help := "Notes are A to G."
		if t.Text[0] == 'H' {
			help = "Notes are A to G. The German H is B, and the German B is Bb."
		} else if !strings.ContainsAny(t.Text, "#b") {
			help = fmt.Sprintf("Notes are A to G. For a pattern from another file, write %s().", t.Text)
		}
		p.fail(t.Span, "E106", "There is no note "+t.Text[:1]+".", help)
		return it, false
	case p.isPitch(t):
		p.i--
		x, ok := p.pitch()
		if !ok {
			return it, false
		}
		it.Pitches = []Pitch{x}
		if s := p.tok(); s.Kind == String {
			p.i++
			it.Text = &Name{s.Text, s.Span}
		}
	case markWords[t.Text]:
		note := "C4"
		if n := p.tok(); n.Kind == Word && p.isPitch(n) {
			note = n.Text
		}
		p.fail(t.Span, "E110", fmt.Sprintf("%q comes after its note.", t.Text), fmt.Sprintf("Write %s %s", note, t.Text))
		return it, false
	case changeWords[t.Text]:
		how := map[string]string{"up": "up octave", "down": "down octave", "mirrored": "mirrored C4", "stretched": "stretched 2"}[t.Text]
		if how == "" {
			how = t.Text
		}
		p.fail(t.Span, "E110", fmt.Sprintf("%q changes a pattern, or notes that have a name.", t.Text), "At the top of the file, write notes tune = C4 quarter D4 quarter. Here, write tune "+how)
		return it, false
	case Taken(t.Text) != "":
		p.fail(t.Span, "E110", fmt.Sprintf("%q does not belong in a line of notes.", t.Text), "Put it on its own line, outside the measure.")
		return it, false
	default:
		if r, _ := utf8.DecodeRuneInString(t.Text); unicode.IsUpper(r) {
			if !p.call(&it) {
				return it, false
			}
			break
		}
		if s := p.tok(); s.Is("(") && !s.Space {
			p.fail(t.Span, "E206", "There is no pattern called "+t.Text+".", "Did you mean "+strings.ToUpper(t.Text[:1])+t.Text[1:]+"?")
			return it, false
		}
		p.i--
		x, ok := p.pitch()
		if !ok {
			return it, false
		}
		it.Pitches = []Pitch{x}
		if s := p.tok(); s.Kind == String {
			p.i++
			it.Text = &Name{s.Text, s.Span}
		}
		if !p.changes(&it) { // the name can stand for several notes
			return it, false
		}
	}
	it.Length = p.length()
	p.marks(&it)
	if i := slices.IndexFunc(it.Marks, func(m Name) bool { return m.Text == "tie" }); i >= 0 && it.Kind == RestItem {
		p.fail(it.Marks[i].Span, "E310", "A rest cannot be tied.", "Leave out tie. A longer rest needs only a longer length.")
	}
	if w := p.tok(); w.Kind == Word && timesForm.MatchString(w.Text) {
		p.i++
		n, err := strconv.Atoi(w.Text[1:])
		if n == 0 {
			p.fail(w.Span, "E701", "A repeat needs a number of times, 1 or more.", "Write x2 to play it twice.")
			return it, false
		}
		if err != nil || n > 1000 {
			p.fail(w.Span, "E802", "This is too many times.", "Use 1000 or fewer.")
			return it, false
		}
		it.Times = n
	}
	return it, true
}

// afterMark reports a length that stands after a mark, such as C4 staccato quarter.
func (p *parser) afterMark(length Token) bool {
	last := p.i - 2 // the word before the length
	first := last
	for first >= 0 && markWords[p.toks[first].Text] {
		first--
	}
	if first < 0 || first == last {
		return false
	}
	note := p.toks[first]
	if note.Kind != Word || !p.isPitch(note) {
		return false
	}
	var marks []string
	for _, m := range p.toks[first+1 : last+1] {
		marks = append(marks, m.Text)
	}
	right := length.Text + " " + strings.Join(marks, " ")
	p.fail(length.Span, "E311", fmt.Sprintf("The length %s comes before %s.", length.Text, marks[0]), fmt.Sprintf("Write %s %s", note.Text, right)).
		Correct("Put the length first", p.toks[first+1].Span.To(length.Span), right)
	return true
}

// numberLength reports a length written as on paper or as spoken: 1/4 or 8th.
func (p *parser) numberLength() bool {
	if p.i == 0 {
		return false
	}
	before, t, part, end := p.toks[p.i-1], p.tok(), "", p.tok()
	switch {
	case before.Kind != Number:
	case t.Is("/") && before.Text == "1" && p.peek(1).Kind == Number:
		end = p.peek(1)
		part = end.Text
	case t.Kind == Word && !t.Space && (t.Text == "th" || t.Text == "nd"):
		part = before.Text
	}
	long := map[string]string{"1": "whole", "2": "half", "4": "quarter", "8": "eighth", "16": "sixteenth", "32": "thirtysecond"}[part]
	if long == "" {
		return false
	}
	at := before.Span.To(end.Span)
	p.fail(at, "E107", fmt.Sprintf("Musica does not know the length %q.", p.src.Text[at.Start:at.End]), "Did you mean "+long+"?")
	return true
}

func (p *parser) zeroTimes(at source.Span) {
	p.fail(at, "E701", "A repeat needs a number of times, 1 or more.", "Write repeat 2 { }.")
}

// inner reads the notes of { … }, after the {. Line breaks inside do not matter.
func (p *parser) inner() ([]Item, bool) {
	end := p.close[p.i-1]
	items, bad := p.items(func() bool {
		p.skipLines()
		return p.i >= end
	})
	if !bad && len(items) == 0 {
		p.fail(p.toks[end].Span, "E109", "There are no notes in this { }.", "Write notes, such as { C5 D5 E5 } quarter.")
		bad = true
	}
	p.i = end + 1 // stay inside the line this belongs to
	return items, !bad
}

func (p *parser) isPitch(t Token) bool {
	_, _, ok := theory.ParsePitch(t.Text)
	return ok && t.Kind == Word
}

func (p *parser) pitch() (Pitch, bool) {
	from := p.from()
	t := p.next()
	if badOctave(t.Text) {
		p.fail(t.Span, "E108", t.Text+" is too high to exist.", "The number after a note is the octave, 0 to 9. For a length, leave a space: C4 2.")
		return Pitch{}, false
	}
	x := Pitch{From: from, Name: Name{t.Text, t.Span}}
	for p.tok().Is("+") || p.tok().Is("-") {
		sign := p.next()
		from := p.from()
		w := p.tok()
		if w.Kind != Word && w.Kind != Number {
			p.missing(sign, "a distance", "root + perfectFifth")
			return x, false
		}
		p.i++
		x.Add = append(x.Add, Distance{sign.Text == "-", from, Name{w.Text, w.Span}})
	}
	return x, true
}

func (p *parser) call(it *Item) bool {
	it.Kind = CallItem
	if p.tok().Is("(") {
		p.i++
		for !p.lineEnds() && !p.tok().Is(")") {
			if p.tok().Is(",") {
				p.i++
				continue
			}
			if n := p.tok(); n.Kind == Word && p.peek(1).Is("=") {
				p.fail(n.Span.To(p.peek(1).Span), "E110", "The name of an input does not belong here.", "Write only what it should be, such as "+it.Name.Text+"(C4).").
					Correct("Remove "+n.Text+" =", source.Span{Start: n.Span.Start, End: p.peek(2).Span.Start}, "")
				return false
			}
			v, ok := p.value()
			if !ok {
				return false
			}
			it.Args = append(it.Args, v)
		}
		if !p.tok().Is(")") {
			p.fail(it.Name.Span, "E109", "The ) after the inputs is missing.", "Write "+it.Name.Text+"(C4).")
			return false
		}
		it.Span = it.Span.To(p.next().Span)
	}
	return p.changes(it)
}

// changes reads up perfectFifth, reversed and so on.
func (p *parser) changes(it *Item) bool {
	for {
		t := p.tok()
		if t.Kind != Word || !changeWords[t.Text] {
			return true
		}
		p.i++
		c := Change{Word: Name{t.Text, t.Span}}
		if t.Text != "reversed" {
			c.From = p.from()
			v := p.tok()
			if v.Kind != Word && v.Kind != Number {
				p.missing(t, "a value", map[string]string{"mirrored": "Motif mirrored D4", "stretched": "Motif stretched 2"}[t.Text])
				return false
			}
			p.i++
			c.Value = Name{v.Text, v.Span}
		}
		it.Changes = append(it.Changes, c)
	}
}

func (p *parser) length() *Length {
	t := p.tok()
	if t.Kind == Number || t.Kind == Word && IsLength(t.Text) {
		p.i++
		return &Length{t.Text, t.Kind == Number, t.Span}
	}
	return nil
}

func (p *parser) marks(it *Item) {
	for t := p.tok(); t.Kind == Word; t = p.tok() {
		switch {
		case markWords[t.Text]:
			p.i++
			it.Marks = append(it.Marks, Name{t.Text, t.Span})
		case t.Text == "with" && p.peek(1).Kind == Word && loudWords[p.peek(1).Text]:
			it.With = p.peek(1).Text
			p.i += 2
		default:
			return
		}
	}
}

// voice returns the voice for human(who, height), or "" if there is none.
func voice(who, height string) string {
	names := map[string][3]string{
		"woman": {"Soprano", "MezzoSoprano", "Alto"},
		"man":   {"Tenor", "Baritone", "Bass"},
	}[who]
	switch height {
	case "high":
		return names[0]
	case "", "middle":
		return names[1]
	case "low":
		return names[2]
	}
	return ""
}
