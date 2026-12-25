package syntax

import (
	"fmt"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"

	"musicalang/internal/diag"
	"musicalang/internal/source"
)

// Values with a kind and a name: rhythm tap = 1 1 1 1.

// kindExamples shows how each kind of value is written.
var kindExamples = map[string]string{
	"note": "note home = D3", "notes": "notes theme = D4 F4 A4", "chord": "chord bright = D4 F#4 A4",
	"rhythm": "rhythm tap = 1 1 1 1", "number": "number fast = 140",
}

// IsKind reports whether a word is a kind of value, such as rhythm.
func IsKind(word string) bool { return kindWords[word] }

// from reads the short name of a file before a name, such as te. in te.theme.
func (p *parser) from() Name {
	if t := p.tok(); t.Kind == Prefix && p.peek(1).Kind == Word {
		p.i++
		return Name{t.Text, t.Span}
	}
	return Name{}
}

// isName reports whether the name of a value can stand here, with or without its file.
func (p *parser) isName() bool {
	t := p.tok()
	if t.Kind == Prefix {
		t = p.peek(1)
	}
	r, _ := utf8.DecodeRuneInString(t.Text)
	return t.Kind == Word && Taken(t.Text) == "" && !unicode.IsUpper(r)
}

func (p *parser) ref() Ref {
	from := p.from()
	t := p.next()
	return Ref{from, Name{t.Text, t.Span}}
}

// isGiven reports whether = comes n tokens after this one. The sign := was reported already.
func (p *parser) isGiven(n int) bool {
	t := p.peek(n)
	return t.Is("=") || t.Kind == Bad && t.Text == ":" && p.peek(n+1).Is("=")
}

// noKind reports tap = 1 1 1 1, and guesses the kind that is missing.
func (p *parser) noKind(name Token) *Named {
	x := &Named{Span: name.Span, Name: Name{name.Text, name.Span}, Bad: true}
	for !p.tok().Is("=") {
		p.i++
	}
	p.i++
	kind, notes := "", 0
	count := 0
	for ; !p.lineEnds() && !p.tok().Is("{"); p.i++ {
		t := p.tok()
		count++
		switch {
		case p.isPitch(t):
			notes++
			kind = "notes"
		case kind == "" && (t.Kind == Number || t.Kind == Word && (IsLength(t.Text) || t.Text == "rest")):
			kind = "rhythm"
		case kind == "" && t.Kind == Percent:
			kind = "number"
		}
	}
	if count == 1 && kind == "rhythm" && p.toks[p.i-1].Kind == Number {
		kind = "number"
	} else if count == 1 && notes == 1 {
		kind = "note"
	}
	x.Kind.Text, x.Amount = kind, p.toks[p.i-1]
	p.skipLine()
	if kind == "" {
		p.fail(name.Span, "E223", fmt.Sprintf("Musica cannot tell what kind of value %s is.", name.Text), "Write note, notes, chord, rhythm or number before it: "+kindExamples["rhythm"])
		return x
	}
	p.fail(name.Span, "E223", fmt.Sprintf("The kind of %s is missing.", name.Text), "Write "+kind+" "+name.Text+" = …").
		Correct("Add "+kind, source.Span{Start: name.Span.Start, End: name.Span.Start}, kind+" ")
	return x
}

// named reads a value after the word for its kind.
func (p *parser) named(kind Token) *Named {
	example := kindExamples[kind.Text]
	t := p.tok()
	if t.Kind != Word {
		p.missing(kind, "a name", example)
		return nil
	}
	p.i++
	x := &Named{Span: kind.Span.To(t.Span), Kind: Name{kind.Text, kind.Span}, Name: Name{t.Text, t.Span}}
	r, _ := utf8.DecodeRuneInString(t.Text)
	if why := Taken(t.Text); why != "" || kindWords[t.Text] {
		if why == "" {
			why = "it is a kind of value"
		}
		p.fail(t.Span, "E203", fmt.Sprintf("%q cannot be a name, because %s.", t.Text, why), "Choose another, such as "+map[string]string{"note": "home", "notes": "theme", "chord": "bright", "rhythm": "tap", "number": "fast"}[kind.Text]+".")
		x.Bad = true
	} else if unicode.IsUpper(r) {
		p.fail(t.Span, "E203", fmt.Sprintf("%q cannot be the name of a value, because it starts with a capital letter.", t.Text), "Start it with a small letter. Capital letters are for patterns.")
		x.Bad = true
	}
	if p.tok().Is("for") {
		word := p.next()
		if kind.Text == "number" {
			p.fail(word.Span, "E110", "A number is for every instrument.", "Leave out for and the instrument.")
			x.Bad = true
		}
		for {
			name, ok := p.player()
			if !ok {
				return nil
			}
			x.For = append(x.For, name)
			if !p.tok().Is(",") {
				break
			}
			p.i++
		}
		x.Span = x.Span.To(x.For[len(x.For)-1].Span)
	}
	if !p.isGiven(0) {
		p.fail(x.Span, "E109", fmt.Sprintf("%s has no value.", t.Text), "Write = and its value after it: "+example)
		p.skipLine()
		x.Bad = true
		return x
	}
	for !p.next().Is("=") {
	}
	if p.lineEnds() {
		p.fail(x.Span, "E109", fmt.Sprintf("%s has no value.", t.Text), "Write its value after the =: "+example)
		x.Bad = true
		return x
	}
	ok := false
	switch kind.Text {
	case "number":
		ok = p.amount(x)
	case "rhythm":
		ok = p.beats(x)
	case "chord":
		ok = p.together(x)
	default:
		var bad bool
		x.Items, bad = p.items(p.lineEnds)
		ok = !bad && (kind.Text == "notes" || p.single(x))
	}
	if !ok {
		x.Bad = true
		p.skipLine()
	}
	p.endLine()
	return x
}

func (p *parser) amount(x *Named) bool {
	t := p.tok()
	if t.Kind != Number && t.Kind != Percent {
		p.wrongKind(x, t, "one number, such as 140 or 60%")
		return false
	}
	x.Amount = p.next()
	if !p.lineEnds() {
		p.wrongKind(x, p.tok(), "one number, such as 140 or 60%")
		return false
	}
	return true
}

func (p *parser) beats(x *Named) bool {
	for !p.lineEnds() {
		b := Beat{Times: 1}
		t := p.tok()
		if b.Rest = t.Is("rest"); b.Rest {
			p.i++
		}
		l := p.length()
		switch {
		case l == nil && b.Rest:
			p.fail(t.Span, "E253", "A rest in a rhythm needs a length.", "Write rest quarter")
			return false
		case l == nil:
			p.wrongKind(x, t, "lengths and rests, such as quarter eighth eighth")
			return false
		}
		b.Length = *l
		if w := p.tok(); w.Kind == Word && timesForm.MatchString(w.Text) {
			p.i++
			n, err := strconv.Atoi(w.Text[1:])
			if n == 0 && err == nil {
				p.zeroTimes(w.Span)
				return false
			}
			if err != nil || n > 1000 {
				p.fail(w.Span, "E802", "This is too many times.", "Use 1000 or fewer.")
				return false
			}
			b.Times = n
		}
		x.Beats = append(x.Beats, b)
	}
	return true
}

// together reads the notes of a chord.
func (p *parser) together(x *Named) bool {
	it := Item{Kind: ChordItem, Span: p.tok().Span, Times: 1}
	for !p.lineEnds() {
		t := p.tok()
		if !p.isPitch(t) && !p.isName() {
			p.wrongKind(x, t, "notes without lengths, such as D4 F#4 A4")
			return false
		}
		n, ok := p.pitch()
		if !ok {
			return false
		}
		it.Pitches = append(it.Pitches, n)
		it.Span = it.Span.To(p.toks[p.i-1].Span)
	}
	x.Items = []Item{it}
	return true
}

// single checks that a value has exactly one note, without a length.
func (p *parser) single(x *Named) bool {
	it := x.Items[0]
	fine := len(x.Items) == 1 && it.Kind == NoteItem && len(it.Pitches) == 1 && len(it.Prefix) < 2 && it.Text == nil &&
		it.Length == nil && len(it.Marks) == 0 && it.With == "" && it.Times == 1 && len(it.Changes) == 0
	if !fine {
		p.wrongKind(x, Token{Span: it.Span.To(p.toks[p.i-1].Span)}, "one note without a length, such as D3")
	}
	return fine
}

// wrongKind reports a value that does not fit its kind. If it is clear which kind was meant,
// the message shows it.
func (p *parser) wrongKind(x *Named, t Token, needs string) *diag.Diagnostic {
	meant := ""
	line := p.toks[:p.i]
	start := len(line)
	for start > 0 && !line[start-1].Is("=") {
		start--
	}
	var pitches, lengths, others int
	for i := start; i < len(p.toks) && p.toks[i].Kind != NewLine && p.toks[i].Kind != EOF; i++ {
		switch w := p.toks[i]; {
		case p.isPitch(w):
			pitches++
		case w.Kind == Number || w.Kind == Word && (IsLength(w.Text) || w.Text == "rest" || timesForm.MatchString(w.Text)):
			lengths++
		default:
			others++
		}
	}
	switch {
	case x.Kind.Text != "notes" && pitches > 0 && (pitches+lengths+others > 1 || x.Kind.Text == "note"):
		meant = "notes"
	case pitches == 1 && lengths+others == 0:
		meant = "note"
	case pitches == 0 && others == 0 && lengths > 0:
		meant = "rhythm"
	}
	if slices.Contains([]string{"", x.Kind.Text}, meant) {
		return p.fail(t.Span, "E224", fmt.Sprintf("%s is a %s, which needs %s.", x.Name.Text, x.Kind.Text, needs), "Write "+kindExamples[x.Kind.Text])
	}
	d := p.fail(t.Span, "E224", fmt.Sprintf("%s is a %s, which needs %s.", x.Name.Text, x.Kind.Text, needs), "If you mean this, change its kind: "+meant+" "+x.Name.Text+" = …")
	return d.Correct("Change to "+meant, x.Kind.Span, meant)
}
