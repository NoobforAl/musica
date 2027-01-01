package sema

import (
	"fmt"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Values with a kind and a name, such as rhythm tap = 1 1 1 1.

// maxSteps is how many notes or lengths one value may have.
const maxSteps = 10_000

// value is a named value, with the file whose names it uses.
type value struct {
	*syntax.Named
	scope   *scope
	open    bool // being worked out, to notice values that use themselves
	checked bool
	done    map[string][]unit
}

// input is what a pattern was given: a word, or a named value.
type input struct {
	syntax.Value
	of *value
}

// kinds says in a few words what a value is.
var kinds = map[string]string{"note": "one note", "notes": "several notes", "chord": "a chord", "rhythm": "a rhythm", "number": "a number"}

// settingNames are words after a setting, so a value with such a name would be unclear.
var settingNames = strings.Fields("left right center none small hall church in out second seconds ms measures cut natural swing Hz kHz dB cents sharp ratio gain feedback")

// addValue collects a value of a file.
func (s *scope) addValue(c *compiler, d *syntax.Named) {
	name := d.Name.Text
	if old := s.values[name]; old != nil {
		s.fail(c, d.Name.Span, "E202", fmt.Sprintf("%q is already a value, from line %d.", name, s.file.Line(old.Span.Start)), "Choose another name.").Mark("the second").See(old.scope.file, old.Name.Span, "the first")
		return
	}
	if !d.Bad {
		why := ""
		if slices.Contains(settingNames, name) {
			why = "it is a Musica word"
		} else if slices.Contains(instrument.DrumNames(), name) {
			why = "it is a drum"
		}
		if why != "" {
			s.fail(c, d.Name.Span, "E203", fmt.Sprintf("%q cannot be a name, because %s.", name, why), "Choose another name.")
			d = &syntax.Named{Span: d.Span, Kind: d.Kind, Name: d.Name, Bad: true}
		}
	}
	s.values[name] = &value{Named: d, scope: s, done: map[string][]unit{}}
}

// checkValue finds mistakes in a value, also if nothing uses it.
func (c *compiler) checkValue(v *value) {
	if v == nil || v.checked {
		return
	}
	v.checked = true
	if v.Bad {
		return
	}
	inst := instrument.Built["Piano"]
	for _, n := range v.For {
		i := v.scope.instrument(n.Text)
		if i == nil {
			c.noInstrument(v.scope, n)
			v.Bad = true
			return
		}
		if n == v.For[0] {
			inst = i
		}
	}
	b := newBuilder(c, v.scope, "")
	pl := &place{b: b, s: v.scope, inst: inst, octave: startOctave(inst)}
	calls := c.calls
	c.calls = nil // the mistake is here, not where the value is used
	defer func() { c.calls = calls }()
	before := c.diags.Errors()
	b.safely(v.Span, func() {
		switch v.Kind.Text {
		case "notes":
			if kit := drumsIn(v.Items); kit != nil && len(v.For) == 0 {
				at := source.Span{Start: v.Name.Span.End, End: v.Name.Span.End}
				v.scope.fail(c, v.Name.Span, "E228", fmt.Sprintf("%s has drums, so only a drum instrument can play it.", v.Name.Text), "Write who it is for: notes "+v.Name.Text+" for "+kit.Name+" = …").
					Correct("Add for "+kit.Name, at, " for "+kit.Name)
				return
			}
			if !pl.noPlayer(v.Items) {
				return
			}
			for _, it := range v.Items {
				if it.Kind == syntax.SameItem {
					v.scope.fail(c, it.Span, "E110", `"same" cannot be in a value.`, "Write the notes in full.")
					return
				}
			}
			pl.unitsOf(v)
		case "note":
			pl.single(v)
		case "chord":
			pl.together(v)
		case "rhythm":
			pl.steps(v)
		}
	})
	v.Bad = v.Bad || c.diags.Errors() > before
}

// within is the place inside a value: its own names, played by the same instrument.
func (pl *place) within(v *value) *place {
	return &place{b: pl.b, s: v.scope, inst: pl.inst, who: pl.who, octave: startOctave(pl.inst)}
}

// enter does something inside a value. It reports false after a mistake.
func (pl *place) enter(v *value, at source.Span, do func(*place) bool) bool {
	if v.open {
		pl.fail(at, "E251", fmt.Sprintf("The value %s uses itself, so it would never end.", v.Name.Text), "Write its notes in full.")
		return false
	}
	v.open = true
	calls := pl.b.calls
	pl.b.calls = append(slices.Clone(calls), diag.Place{File: pl.s.file, Span: at})
	defer func() { v.open, pl.b.calls = false, calls }()
	return do(pl.within(v))
}

// find looks up a name: an input, a value of this file, or with from one of another file. The
// last result is false after a mistake; all are empty if the name means no value.
func (pl *place) find(from, name syntax.Name) (in input, found, ok bool) {
	if from.Text == "" {
		if in, found = pl.inputs[name.Text]; found {
			return in, true, true
		}
		if v := pl.s.values[name.Text]; v != nil {
			pl.b.checkValue(v)
			return input{syntax.Value{Name: name}, v}, true, !v.Bad
		}
		return in, false, true
	}
	other, file := pl.s.files[from.Text]
	if !file {
		pl.fail(from.Span, "E201", fmt.Sprintf("%q is not known.", from.Text), "Check the spelling, or use the file that has "+name.Text+".")
		return in, false, false
	}
	if other == nil {
		return in, false, false // the file could not be read, and that was reported
	}
	v := other.values[name.Text]
	if v == nil {
		pl.fail(name.Span, "E225", fmt.Sprintf("The file %s has no value called %s.", from.Text, name.Text), other.similar(name.Text, ""))
		return in, false, false
	}
	pl.b.checkValue(v)
	return input{syntax.Value{From: from, Name: name}, v}, true, !v.Bad
}

// similar suggests a value with nearly the same name.
func (s *scope) similar(name, kind string) string {
	known := map[string]bool{}
	for n, v := range s.values {
		if kind == "" || v.Kind.Text == kind {
			known[n] = true
		}
	}
	if n := syntax.Closest(name, known); n != "" {
		return "Did you mean " + n + "?"
	}
	return "Check the spelling."
}

// may reports whether the instrument may use a value, and says so if not.
func (pl *place) may(v *value, at source.Span) bool {
	if len(v.For) == 0 {
		return true
	}
	var names []string
	for _, n := range v.For {
		if pl.isLike(v, n.Text) {
			return true
		}
		names = append(names, n.Text)
	}
	help := "Choose another value, or add " + pl.inst.Name + " after for."
	if x := v.scope.instrument(names[0]); x != nil && x.Unpitched() && !pl.inst.Unpitched() {
		help = "Drums need a drum instrument, such as " + names[0] + "."
	}
	pl.fail(at, "E227", fmt.Sprintf("%s is only for %s, and %s plays here.", v.Name.Text, strings.Join(names, " and "), pl.inst.Name), help).
		Mark("used by "+pl.inst.Name).See(v.scope.file, v.For[0].Span, "only for "+names[0])
	return false
}

// isLike reports whether what plays here is an instrument of that name, is made from it, or has
// the same strings or drums.
func (pl *place) isLike(v *value, name string) bool {
	if pl.inst.Name == name || pl.inst.Like == name {
		return true
	}
	at := pl.inst.Name
	for range 100 { // instruments made from each other in a circle were reported
		block := pl.b.s.blocks[at]
		if block == nil {
			break
		}
		if at = block.Like.Text; at == name {
			return true
		}
	}
	return v.scope.instrument(name).Same(pl.inst)
}

// wrong reports a value of the wrong kind. needs is what belongs at this place.
func (pl *place) wrong(v *value, at source.Span, needs, help string) *diag.Diagnostic {
	return pl.fail(at, "E226", fmt.Sprintf("%s is %s, but %s belongs here.", v.Name.Text, kinds[v.Kind.Text], needs), help).
		See(v.scope.file, v.Kind.Span.To(v.Name.Span), "made here")
}

// ---- Notes ----

// fileNote moves the short name of a file from the item to its note: te. in vi.te.theme.
func (pl *place) fileNote(it *syntax.Item) *syntax.Item {
	n := len(it.Prefix)
	if it.Kind != syntax.NoteItem || n == 0 || len(it.Pitches) != 1 || !pl.s.isFile(it.Prefix[n-1].Text) {
		return it
	}
	x := *it
	x.Pitches = slices.Clone(it.Pitches)
	x.Pitches[0].From = it.Prefix[n-1]
	x.Prefix = it.Prefix[:n-1]
	return &x
}

func (s *scope) isFile(name string) bool { _, ok := s.files[name]; return ok }

// valueNote reports whether an item is only the name of a value, so that a short name before it
// can be that of a file.
func valueNote(it *syntax.Item) bool {
	if it.Kind != syntax.NoteItem || len(it.Pitches) != 1 {
		return false
	}
	_, _, pitch := theory.ParsePitch(it.Pitches[0].Name.Text)
	return !pitch
}

// expand gives the notes that a name in a line stands for. It is not done if the name means one
// note, or no value at all.
func (pl *place) expand(it *syntax.Item) (out []unit, done, ok bool) {
	if it.Kind != syntax.NoteItem || len(it.Pitches) != 1 {
		return nil, false, true
	}
	x := it.Pitches[0]
	in, found, ok := pl.find(x.From, x.Name)
	if !ok {
		return nil, true, false
	}
	v := in.of
	if !found || v == nil || v.Kind.Text == "note" {
		if len(it.Changes) > 0 {
			c := it.Changes[0]
			help := "Write it after a pattern or after the name of several notes: theme up octave"
			if c.Word.Text == "up" || c.Word.Text == "down" {
				help = fmt.Sprintf("For one note, write %s %s %s", x.Name.Text, map[string]string{"up": "+", "down": "-"}[c.Word.Text], c.Value.Text)
			}
			if !found && !pl.isDrum(x) {
				pl.unknownWord(x.Name)
			} else {
				pl.fail(c.Word.Span, "E110", fmt.Sprintf("%q changes several notes, but %s is one note.", c.Word.Text, x.Name.Text), help)
			}
			return nil, true, false
		}
		return nil, false, true
	}
	name := v.Name.Text
	switch v.Kind.Text {
	case "chord":
		at := source.Span{Start: x.Name.Span.Start, End: x.Name.Span.Start}
		if x.From.Text != "" {
			at.Start, at.End = x.From.Span.Start, x.From.Span.Start
		}
		pl.wrong(v, x.Name.Span, "a note", "Write chord before it: chord "+name+" half").Correct("Add chord", at, "chord ")
		return nil, true, false
	case "rhythm":
		pl.wrong(v, x.Name.Span, "a note", "Write each before it, after the notes: C4 D4 E4 F4 each "+name)
		return nil, true, false
	case "number":
		pl.wrong(v, x.Name.Span, "a note", "Write a note, such as C4.")
		return nil, true, false
	}
	switch {
	case !pl.may(v, x.Name.Span):
		return nil, true, false
	case len(x.Add) > 0:
		word := map[bool]string{true: "down", false: "up"}[x.Add[0].Down]
		pl.fail(x.Name.Span, "E226", fmt.Sprintf("%s has several notes, and + moves only one.", name), fmt.Sprintf("Write %s %s %s", name, word, x.Add[0].Name.Text))
		return nil, true, false
	case it.Text != nil:
		pl.fail(it.Text.Span, "E226", fmt.Sprintf("%s has several notes, but this text is for one.", name), `Write the words on the next line: sings "…"`)
		return nil, true, false
	case it.Length != nil:
		pl.fail(it.Length.Span, "E229", fmt.Sprintf("%s has several notes, so it is not clear what %s is for.", name, it.Length.Text), fmt.Sprintf("For each note: %s each %s. For all of them together: { %s } %s.", name, it.Length.Text, name, it.Length.Text))
		return nil, true, false
	}
	fine := pl.enter(v, x.Name.Span, func(in *place) bool { out, ok = in.unitsOf(v); return ok })
	if !fine || !pl.room(len(out)*it.Times, it.Span, name) {
		return nil, true, false
	}
	out, ok = pl.wrapped(it, v, slices.Clone(out))
	if !ok {
		return nil, true, false
	}
	for i := range out {
		u := &out[i]
		if u.zero {
			continue
		}
		if !pl.copies(u, it) {
			return nil, true, false
		}
		u.addMarks(it)
	}
	if len(out)*it.Times > maxSteps {
		pl.fail(it.Span, "E802", "These are too many notes at once.", fmt.Sprintf("Use repeat 4 { %s }.", name))
		return nil, true, false
	}
	one := out
	for range it.Times - 1 {
		out = append(out, one...)
	}
	return out, true, true
}

// wrapped changes the notes of a value, and marks them with the place where it is used. If all
// have a length, they become one unit, like a pattern.
func (pl *place) wrapped(it *syntax.Item, v *value, units []unit) ([]unit, bool) {
	var length timing.Rat
	all := true
	for _, u := range units {
		if u.length != nil {
			length = length.Add(*u.length)
		} else if !u.zero {
			all = false
		}
	}
	at := it.Pitches[0].Name.Span
	made := func(body ir.Node, changes []string) ir.Node {
		return &ir.Instance{Pattern: v.Name.Text, Args: []string{}, Changes: changes, Body: body, Origin: pl.origin(at)}
	}
	var changes []string
	for _, c := range it.Changes {
		changes = append(changes, strings.TrimSpace(c.Word.Text+" "+c.Value.Text))
	}
	if all {
		body := sequence(units, timing.Rat{})
		for _, c := range it.Changes {
			if !pl.room(copies(body, c), it.Span, v.Name.Text) {
				return nil, false
			}
			var ok bool
			if body, ok = pl.change(body, c); !ok {
				return nil, false
			}
		}
		length = body.Length()
		return []unit{{length: &length, at: at, text: v.Name.Text, call: v.Name.Text, build: func(timing.Rat) ir.Node { return made(body, changes) }}}, true
	}
	for _, c := range it.Changes {
		switch c.Word.Text {
		case "stretched":
			pl.fail(c.Word.Span, "E253", fmt.Sprintf("The notes of %s have no length to stretch.", v.Name.Text), "Write lengths in "+v.Name.Text+", or here: "+v.Name.Text+" each quarter")
			return nil, false
		case "reversed":
			all := 0
			for _, u := range units {
				if all <= maxCopied {
					all += copies(u.build(u.long()), c)
				}
			}
			if !pl.room(all, it.Span, v.Name.Text) {
				return nil, false
			}
			units = reversedUnits(units)
			continue
		}
		for i, u := range units {
			if u.zero {
				continue
			}
			one := u.build(u.long())
			if !pl.room(size(one, maxCopied), it.Span, v.Name.Text) {
				return nil, false
			}
			made, ok := pl.change(one, c)
			if !ok {
				return nil, false
			}
			long := u.long()
			units[i].build = func(r timing.Rat) ir.Node { // equal uses share it
				if long != r {
					made, _ = pl.change(u.build(r), c)
					long = r
				}
				return made
			}
		}
	}
	for i, u := range units {
		units[i].at, units[i].text = at, v.Name.Text
		if !u.zero {
			units[i].build = func(r timing.Rat) ir.Node { return made(u.build(r), changes) }
		}
	}
	return units, true
}

// size counts what a change has to copy, up to a limit.
func size(n ir.Node, most int) int {
	all := 1
	var in []ir.Node
	switch n := n.(type) {
	case *ir.Note:
		all += len(n.Pitches) + len(n.Marks)
	case *ir.Sequence:
		in = n.Items
	case *ir.Parallel:
		in = n.Voices
	case *ir.Tuplet:
		in = []ir.Node{n.Child}
	case *ir.Repeat:
		in = []ir.Node{n.Child}
	case *ir.Instance:
		in = []ir.Node{n.Body}
	}
	for _, c := range in {
		if all > most {
			break
		}
		all += size(c, most-all)
	}
	return all
}

// unitsOf reads the notes of a value, from inside it. Equal uses share the result.
func (pl *place) unitsOf(v *value) ([]unit, bool) {
	id := fmt.Sprintf("%q", []string{pl.inst.Name, pl.b.meter.String(), pl.b.key.String(), pl.b.last[pl.who].String()})
	if out, known := v.done[id]; known {
		return out, out != nil
	}
	out, ok := pl.units(v.Items)
	if ok && len(out) > maxSteps {
		pl.fail(v.Name.Span, "E802", fmt.Sprintf("%s has too many notes.", v.Name.Text), "Use repeat 4 { } for notes that come back.")
		ok = false
	}
	if !ok {
		out = nil
	}
	v.done[id] = out
	return out, ok
}

// single gives the note of a value, from inside it.
func (pl *place) single(v *value) (theory.Pitch, bool) {
	it := pl.fileNote(&v.Items[0])
	if len(it.Prefix) > 0 {
		pl.noPlayer(v.Items)
		return theory.Pitch{}, false
	}
	if pl.inst.Unpitched() && pl.isDrum(it.Pitches[0]) {
		pl.fail(it.Span, "E226", fmt.Sprintf("%s is a drum, not a note with a pitch.", it.Pitches[0].Name.Text), "Write notes in place of note.")
		return theory.Pitch{}, false
	}
	return pl.pitch(it.Pitches[0])
}

// together gives the notes of a chord, from inside its value.
func (pl *place) together(v *value) ([]theory.Pitch, bool) { return pl.pitches(v.Items[0].Pitches) }

// pitches reads the notes of a chord. A name in it can mean a chord too.
func (pl *place) pitches(from []syntax.Pitch) (out []theory.Pitch, ok bool) {
	for _, x := range from {
		in, found, ok := pl.find(x.From, x.Name)
		if !ok {
			return nil, false
		}
		if v := in.of; found && v != nil && v.Kind.Text == "chord" {
			var more []theory.Pitch
			if len(x.Add) > 0 {
				pl.fail(x.Name.Span, "E226", fmt.Sprintf("%s is a chord, and + moves only one note.", v.Name.Text), "Write the notes of the other chord in full.")
				return nil, false
			}
			if !pl.may(v, x.Name.Span) || !pl.enter(v, x.Name.Span, func(in *place) bool { more, ok = in.together(v); return ok }) {
				return nil, false
			}
			out = append(out, more...)
		} else {
			p, ok := pl.pitch(x)
			if !ok {
				return nil, false
			}
			out = append(out, p)
		}
		if len(out) > 128 {
			pl.fail(x.Name.Span, "E802", "This chord has too many notes.", "Leave some of them out.")
			return nil, false
		}
	}
	return out, true
}

// ---- Rhythms ----

type step struct {
	rest   bool
	length timing.Rat
}

// steps gives the lengths of a rhythm. Beats count in the meter of the place that uses it.
func (pl *place) steps(v *value) (out []step, ok bool) {
	sounds := false
	for _, beat := range v.Beats {
		r, ok := pl.b.length(&beat.Length)
		if !ok {
			pl.fail(beat.Length.Span, "E109", "A length must be more than 0.", "Write quarter.")
			return nil, false
		}
		if len(out)+beat.Times > maxSteps {
			pl.fail(v.Name.Span, "E802", fmt.Sprintf("%s has too many lengths.", v.Name.Text), "Leave some out. A rhythm starts again by itself.")
			return nil, false
		}
		for range beat.Times {
			out = append(out, step{beat.Rest, r})
		}
		sounds = sounds || !beat.Rest
	}
	if !sounds {
		pl.fail(v.Name.Span, "E224", v.Name.Text+" has only rests, so no note would ever sound.", "Add a length without rest.")
		return nil, false
	}
	return out, true
}

// rhythm finds the steps for each tap.
func (pl *place) rhythm(it *syntax.Item) (out []step, ok bool) {
	from, name := it.Rhythm.From, it.Rhythm.Name
	in, found, ok := pl.find(from, name)
	if !ok {
		return nil, false
	}
	v := in.of
	if v == nil {
		if found { // an input that is a plain word
			if l := (&syntax.Length{Text: in.Name.Text, Span: name.Span}); syntax.IsLength(l.Text) || number(l.Text) {
				l.Number = number(l.Text)
				if r, ok := pl.b.length(l); ok {
					return []step{{false, r}}, true
				}
			}
			pl.fail(name.Span, "E254", fmt.Sprintf("%s needs a rhythm or a length here, but was given %s.", name.Text, in.Name.Text), "Give it a length, such as eighth.")
			return nil, false
		}
		known := map[string]bool{}
		for w := range syntax.LengthWords() {
			known[w] = true
		}
		for n, v := range pl.s.values {
			known[n] = known[n] || v.Kind.Text == "rhythm"
			if !known[n] {
				delete(known, n)
			}
		}
		help := "Write a length, such as each eighth, or make it at the top of the file: rhythm " + name.Text + " = 1 1 1 1"
		if shorter(name.Text) {
			help = fmt.Sprintf("The shortest word is thirtysecond. In %s, write each %s", pl.b.meter, timing.R(pl.b.meter.Unit, 64).Decimal())
		} else if c := syntax.Closest(name.Text, known); c != "" {
			help = "Did you mean " + c + "?"
		}
		pl.fail(name.Span, "E107", fmt.Sprintf("Musica does not know the length %q.", name.Text), help)
		return nil, false
	}
	if v.Kind.Text != "rhythm" {
		pl.wrong(v, name.Span, "a rhythm or a length", "Write a length, such as each eighth.")
		return nil, false
	}
	if !pl.may(v, name.Span) || !pl.enter(v, name.Span, func(in *place) bool { out, ok = in.steps(v); return ok }) {
		return nil, false
	}
	return out, true
}

func number(text string) bool { _, ok := timing.ParseDecimal(text); return ok }

// give gives the lengths of a rhythm to the notes without one. The rhythm starts again when
// there are more notes, and rests in it become rests between them.
func (pl *place) give(units []unit, steps []step, it *syntax.Item) (out []unit, any, ok bool) {
	pauses, needy := 0, 0
	for _, s := range steps {
		if s.rest {
			pauses++
		}
	}
	for _, u := range units {
		if u.length == nil && !u.zero {
			needy++
		}
	}
	rounds := needy/max(1, len(steps)-pauses) + 1
	if !pl.room(rounds*pauses, it.Span, it.Rhythm.Name.Text) {
		return nil, false, false
	}
	k := 0
	rests := func() {
		for steps[k].rest {
			r := steps[k].length
			out = append(out, unit{length: &r, at: it.Span, text: "rest", build: func(r timing.Rat) ir.Node { return &ir.Rest{Dur: r} }})
			if k = (k + 1) % len(steps); k == 0 && any {
				return
			}
		}
	}
	last := -1
	for i, u := range units {
		if u.length == nil && !u.zero {
			last = i
		}
	}
	for i, u := range units {
		if u.length == nil && !u.zero {
			for steps[k].rest {
				rests()
			}
			if !pl.copies(&u, it) {
				return nil, false, false
			}
			r := steps[k].length
			u.length, any = &r, true
			u.addMarks(it)
			k = (k + 1) % len(steps)
		}
		out = append(out, u)
		if i == last && k > 0 {
			rests() // those that end the rhythm belong to it
		}
	}
	return out, any, true
}

// maxCopied is how many notes and rests the names of values may stand for in one piece. A short
// file could otherwise ask for more than the computer can hold.
const maxCopied = 1_000_000

// shorter reports a name for a 64th note.
func shorter(word string) bool {
	switch strings.ToLower(word) {
	case "sixtyfourth", "sixtyfourths", "hemidemisemiquaver":
		return true
	}
	return false
}

// room counts notes before they are made, and reports when there are too many.
func (pl *place) room(more int, at source.Span, name string) bool {
	c := pl.b.compiler
	if c.copied > maxCopied {
		return false // it was reported
	}
	if c.copied += more; c.copied <= maxCopied {
		return true
	}
	pl.fail(at, "E802", fmt.Sprintf("With %s, the piece has too many notes.", name), "Use repeat 4 { } for notes that come back.")
	return false
}

// ---- Numbers ----

// numbers puts the numbers in place of their names, in what follows a setting.
func (c *compiler) numbers(s *scope, from []syntax.Token) []syntax.Token {
	var out []syntax.Token
	for i := 0; i < len(from); i++ {
		t := from[i]
		var v *value
		at := t.Span
		if t.Kind == syntax.Word && (i == 0 || !from[i-1].Is("as")) {
			v = s.values[t.Text]
		} else if t.Kind == syntax.Prefix && i+1 < len(from) && from[i+1].Kind == syntax.Word && s.files[t.Text] != nil {
			if v = s.files[t.Text].values[from[i+1].Text]; v != nil {
				i++
				at = at.To(from[i].Span)
			}
		}
		if v != nil && v.Kind.Text == "number" && v.Amount.Text != "" {
			t = syntax.Token{Kind: v.Amount.Kind, Text: v.Amount.Text, Span: at, Space: t.Space}
		}
		out = append(out, t)
	}
	return out
}

// withNumbers does the same for a property and its block.
func (c *compiler) withNumbers(s *scope, x syntax.Property) syntax.Property {
	x.Values = c.numbers(s, x.Values)
	x.Block = slices.Clone(x.Block)
	for i := range x.Block {
		x.Block[i] = c.withNumbers(s, x.Block[i])
	}
	return x
}

// plain is the text of a distance, a note or a factor. A name is replaced by its value.
func (pl *place) plain(from, name syntax.Name, kind string) (string, bool) {
	in, found, ok := pl.find(from, name)
	if !ok || !found {
		return name.Text, ok
	}
	v := in.of
	if v == nil {
		return in.Name.Text, true
	}
	if v.Kind.Text != kind {
		pl.wrong(v, name.Span, kinds[kind], map[string]string{"number": "Write a number or a distance, such as octave.", "note": "Write a note, such as D4."}[kind])
		return "", false
	}
	if kind == "number" {
		if v.Amount.Kind == syntax.Percent {
			pl.fail(name.Span, "E226", fmt.Sprintf("%s is %s%%, but a plain number belongs here.", name.Text, v.Amount.Text), "Write a number without %.")
			return "", false
		}
		return v.Amount.Text, !v.Bad
	}
	var p theory.Pitch
	ok = pl.may(v, name.Span) && pl.enter(v, name.Span, func(in *place) bool { p, ok = in.single(v); return ok })
	return p.String(), ok
}

// uses lists the values for certain instruments that a pattern names.
func (p *pattern) uses() (out []*value) {
	var look func([]syntax.Item)
	look = func(items []syntax.Item) {
		for _, it := range items {
			refs := []syntax.Ref{}
			for _, x := range it.Pitches {
				refs = append(refs, syntax.Ref{From: x.From, Name: x.Name})
				if n := len(it.Prefix); n > 0 {
					refs = append(refs, syntax.Ref{From: it.Prefix[n-1], Name: x.Name})
				}
			}
			if it.Rhythm != nil {
				refs = append(refs, *it.Rhythm)
			}
			for _, r := range refs {
				from := p.scope
				if r.From.Text != "" {
					from = p.scope.files[r.From.Text]
				}
				if from == nil {
					continue
				}
				if v := from.values[r.Name.Text]; v != nil && len(v.For) > 0 {
					out = append(out, v)
				}
			}
			look(it.Items)
		}
	}
	for _, s := range p.Body {
		if l, ok := s.(*syntax.Line); ok {
			look(l.Items)
		}
	}
	return out
}
