package sema

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// unit is one item of a line. Its length may not be known until the whole measure is read.
type unit struct {
	length *timing.Rat
	call   string      // the pattern, if it is one
	zero   bool        // a loudness word: it takes no time
	word   source.Span // the length, if it is written beside the note
	at     source.Span
	text   string // as written, for messages
	build  func(timing.Rat) ir.Node
}

type lineWords struct {
	*syntax.Sings
	from, to int // units
}

type voice struct {
	units []unit
	lines []source.Span
	words []lineWords
	bad   bool
}

// place is what a line needs to know about where it stands.
type place struct {
	b      *builder
	s      *scope // where names are looked up: a pattern keeps those of its own file
	inst   *instrument.Instrument
	who    string
	inputs map[string]input
	octave int
}

func (pl *place) fail(at source.Span, code, message, help string) *diag.Diagnostic {
	return pl.s.fail(pl.b.compiler, at, code, message, help)
}

// ---- One measure ----

func (b *builder) measure(m *syntax.Measure, i int, only *ir.Player) {
	b.safely(m.Span, func() { b.measureLines(m, i, only) })
}

func (b *builder) measureLines(m *syntax.Measure, i int, only *ir.Player) {
	type entry struct {
		p      *ir.Player
		voices []voice
		same   *ir.Cell
		at     source.Span
	}
	b.enter(i)
	var entries []*entry
	find := func(p *ir.Player) *entry {
		for _, e := range entries {
			if e.p == p {
				return e
			}
		}
		return nil
	}
	name := fmt.Sprintf("measure %d", b.number(i))
	began := false
	var last *voice
	lastLine := 0 // units of that voice before its last line
	who := ""
	lost := false // the line above had a mistake, so its words cannot be checked
	for _, s := range m.Body {
		switch s := s.(type) {
		case *syntax.Loud:
			who := ""
			if s.Player.Text != "" {
				p := b.resolve(s.Player)
				if p == nil {
					continue
				}
				who = p.ID
			} else if only != nil {
				who = only.ID
			}
			if began {
				example := s.Word + " D5"
				if ps := b.p.Players; len(ps) > 0 && b.s.uses[ps[len(ps)-1].ID] != nil {
					example = ps[len(ps)-1].ID + ". " + example
				}
				b.fail(s.Span, "E406", "Loudness for the whole measure must come before the notes.", fmt.Sprintf("Move %s to the first line, or write it before a note: %s", s.Word, example))
				continue
			}
			b.loud = append(b.loud, loud{s.Word, who, i, i + 1, timing.Rat{}, 3, 0, ir.Origin{}, nil})
			b.entry(Entry{Player: who, Measure: i, InMeasure: true, Stmt: s})
		case *syntax.Sings:
			began = true
			b.entry(Entry{Player: who, Measure: i, InMeasure: true, Stmt: s})
			if last == nil {
				if !lost {
					b.fail(s.Span, "E502", "These words have no notes above them.", "Write the singer's notes first, then sings.")
				}
				continue
			}
			last.words = append(last.words, lineWords{s, lastLine, len(last.units)})
		case *syntax.Line:
			began = true
			p, units, ok := b.line(s, only)
			if p == nil {
				last, lost = nil, true
				continue
			}
			who = p.ID
			b.entry(Entry{Player: who, Measure: i, InMeasure: true, Stmt: s})
			e := find(p)
			if e == nil {
				e = &entry{p: p, at: s.Span}
				entries = append(entries, e)
			}
			if !ok {
				// The line is known to be there, but the measure cannot be added up.
				e.voices = append(e.voices, voice{bad: true})
				last, lost = nil, true
				continue
			}
			lost = false
			if len(units) == 1 && units[0].text == "same" {
				cell := b.sameAs(p, s.Items[0], i)
				if cell == nil {
					e.voices = append(e.voices, voice{bad: true})
					continue
				}
				if len(e.voices) > 0 {
					b.twoLines(p, name, s.Span, e.at)
					continue
				}
				e.same = cell
				last = nil
				continue
			}
			switch {
			case s.Join == "" && (len(e.voices) > 0 || e.same != nil):
				if len(e.voices) == 0 || !e.voices[len(e.voices)-1].bad {
					b.twoLines(p, name, s.Span, e.at)
				}
				// How the lines belong together is not known, so their lengths are not checked.
				e.voices = append(e.voices, voice{bad: true})
				last, lost = nil, true
			case s.Join == "then" && len(e.voices) == 0:
				b.fail(s.Span, "E403", `"then" has nothing before it.`, `Remove "then".`)
				e.voices = append(e.voices, voice{bad: true})
				last, lost = nil, true
			case s.Join == "then" && e.voices[len(e.voices)-1].bad:
				last, lost = nil, true // it continues a line with a mistake
			case s.Join == "then":
				last = &e.voices[len(e.voices)-1]
				lastLine = len(last.units)
				last.units = append(last.units, units...)
				last.lines = append(last.lines, s.Span)
			default:
				e.voices = append(e.voices, voice{units: units, lines: []source.Span{s.Span}})
				last = &e.voices[len(e.voices)-1]
				lastLine = 0
			}
		}
	}
	for _, e := range entries {
		b.safely(m.Span, func() {
			if e.same != nil {
				b.copyCell(e.p, e.same, i, m.Span)
				return
			}
			covers, bad := 1, false
			for v := range e.voices {
				bad = bad || e.voices[v].bad
			}
			if bad {
				return
			}
			for v := range e.voices {
				n, ok := b.fill(&e.voices[v], e.p, i)
				bad = bad || !ok
				covers = max(covers, n)
			}
			if !bad {
				at := m.Span
				if len(e.voices[0].units) > 0 {
					at = e.voices[0].units[0].at
				}
				b.cell(e.p, i, covers, e.voices, at)
			}
		})
	}
}

func (b *builder) twoLines(p *ir.Player, where string, at, first source.Span) {
	b.fail(at, "E401", fmt.Sprintf("%s has two lines in %s.", upper(b.called(p)), where), `Write "then" if this comes after the line above, or "also" if both sound together.`).Mark("the second line").See(b.s.file, first, "the first line")
}

// sameAs finds the cell to copy.
func (b *builder) sameAs(p *ir.Player, it syntax.Item, i int) *ir.Cell {
	from := b.index(it.Count)
	if it.Name.Text == "same" {
		for from = i - 1; from >= 0 && b.taken[p.ID][from] == nil; from-- {
		}
	}
	if c := b.taken[p.ID][from]; c != nil && from < i && c.Measure == from {
		return c
	}
	if it.Name.Text != "same" && from == i {
		b.fail(it.Span, "E407", fmt.Sprintf("Measure %d cannot copy itself.", it.Count), "Write its notes, or the number of an earlier measure.")
		return nil
	}
	if it.Name.Text != "same" && from > i {
		b.fail(it.Span, "E407", fmt.Sprintf("Measure %d comes later, so it cannot be copied here.", it.Count), fmt.Sprintf("Write the notes here, and same as measure %d there.", b.number(i)))
		return nil
	}
	message := fmt.Sprintf("%s plays nothing in measure %d, so there is nothing to copy.", upper(b.called(p)), it.Count)
	if it.Name.Text == "same" {
		message = fmt.Sprintf("%s has played nothing yet, so there is nothing to copy.", upper(b.called(p)))
	}
	b.fail(it.Span, "E407", message, "Check the measure number.")
	return nil
}

func (b *builder) copyCell(p *ir.Player, from *ir.Cell, i int, at source.Span) {
	number := b.number(from.Measure)
	c := &ir.Cell{Player: p.ID, Measure: i, Covers: from.Covers, SameAs: &number, Voices: from.Voices}
	if !b.ensure(i+c.Covers-1, at) {
		return
	}
	var room timing.Rat
	for k := range c.Covers {
		room = room.Add(b.p.Timeline.Measures[i+k].Length)
	}
	if room.Cmp(from.Voices[0].Length()) != 0 {
		m := b.p.Timeline.Measures[i]
		b.fail(at, "E301", fmt.Sprintf("Measure %d has another length than measure %d.", m.Number, number), "Write the notes again.")
		return
	}
	b.put(c, at, "")
}

// cell makes the cell of finished lines.
func (b *builder) cell(p *ir.Player, i, covers int, voices []voice, at source.Span) {
	c := &ir.Cell{Player: p.ID, Measure: i, Covers: covers}
	long := ""
	var words []pendingWords
	for v, x := range voices {
		var nodes []ir.Node
		for _, u := range x.units {
			var length timing.Rat
			if u.length != nil {
				length = *u.length
			}
			nodes = append(nodes, u.build(length))
			if u.call != "" {
				long = u.call
			}
		}
		c.Voices = append(c.Voices, ir.NewSequence(nodes))
		for _, w := range x.words {
			words = append(words, pendingWords{cell: c, words: ir.Words{Voice: v, From: w.from, To: w.to, Verse: w.Verse}, text: w.Text, at: w.Span})
		}
	}
	if b.put(c, at, long) {
		b.words = append(b.words, words...)
	} else if len(words) > 0 {
		b.wordsLost = true
	}
}

// put stores a cell. It reports false if the player is already busy there, or if there are
// too many notes.
func (b *builder) put(c *ir.Cell, at source.Span, long string) bool {
	mine := b.taken[c.Player]
	if mine == nil {
		mine = map[int]*ir.Cell{}
		b.taken[c.Player] = mine
	}
	p := b.p.Player(c.Player)
	for k := range c.Covers {
		old := mine[c.Measure+k]
		if old == nil {
			continue
		}
		if old.Measure != c.Measure {
			first, what := old, longName(old)
			if old.Measure > c.Measure {
				first, what = c, long
			}
			if what == "" {
				what = "the music"
			}
			b.fail(at, "E408", fmt.Sprintf("%s is still playing %s from measure %d.", upper(b.called(p)), what, b.number(first.Measure)),
				fmt.Sprintf("%s lasts %d measures. Start this in measure %d.", upper(what), first.Covers, b.number(first.Measure+first.Covers))).See(b.s.file, b.where[old], "the other notes")
		} else {
			b.fail(at, "E409", fmt.Sprintf("%s already has notes in measure %d.", upper(b.called(p)), b.number(c.Measure)), "Write each measure of a player only once.").Mark("again").See(b.s.file, b.where[old], "the first time")
		}
		return false
	}
	for k := range c.Covers {
		mine[c.Measure+k] = c
	}
	b.reach = max(b.reach, c.Measure+c.Covers)
	for _, v := range c.Voices {
		b.notes += v.Count()
		if b.notes > maxNotes {
			if !b.full {
				b.fail(at, "E802", "This composition has too many notes.", fmt.Sprintf("Musica allows %d. Check the repeats.", maxNotes))
			}
			b.full = true
			return false // without the cell: reading it could take hours
		}
	}
	b.p.Cells = append(b.p.Cells, c)
	b.where[c] = at
	c.LoudnessWords(func(word *ir.Dynamic, line int, at timing.Rat) {
		narrow := 4
		if line > 0 {
			narrow = 5 // of two at the same place, the one of the line itself wins
		}
		b.loud = append(b.loud, loud{word.Word, c.Player, c.Measure, -1, at, narrow, line, word.Origin, c})
	})
	return true
}

func longName(c *ir.Cell) string {
	for _, v := range c.Voices {
		for _, n := range v.Items {
			if x, ok := n.(*ir.Instance); ok {
				return x.Pattern
			}
		}
	}
	return ""
}

// fill gives lengths to the notes that share a measure, and checks that it is full.
// It returns how many measures the notes cover.
func (b *builder) fill(v *voice, p *ir.Player, i int) (int, bool) {
	m := b.p.Timeline.Measures[i]
	real := func() (int, bool) { return b.fillMeasure(v, p, i) }
	total, all := timing.Rat{}, true
	for _, u := range v.units {
		if u.length != nil {
			total = total.Add(*u.length)
		} else if !u.zero {
			all = false
		}
	}
	if all && b.mayBeShort(p, i, m.Length.Sub(total), func() { real() }) {
		b.filled(v, i, 1)
		return 1, true
	}
	n, ok := real()
	b.filled(v, i, max(n, 1))
	return n, ok
}

// filled notes for the editor how full the measure is. Notes without a length, which could not
// share it, say nothing.
func (b *builder) filled(v *voice, i, covers int) {
	x := ir.Filled{File: b.s.file, Lines: v.lines, Meter: b.p.Timeline.Measures[i].Meter, Covers: covers}
	for _, u := range v.units {
		if u.length != nil {
			x.Has = x.Has.Add(*u.length)
		} else if !u.zero {
			return
		}
	}
	for k := range covers {
		x.Of = x.Of.Add(b.p.Timeline.Measures[i+k].Length)
	}
	b.p.Filled = append(b.p.Filled, x)
}

// Beats says how full a measure is, such as 3 of 4 beats.
func Beats(x ir.Filled) string {
	if x.Covers > 1 {
		return fmt.Sprintf("%s in %d measures", beats(x.Has, x.Meter), x.Covers)
	}
	return plainBeats(x.Has, x.Meter) + " of " + beats(x.Of, x.Meter)
}

func (b *builder) fillMeasure(v *voice, p *ir.Player, i int) (int, bool) {
	m := b.p.Timeline.Measures[i]
	return fill(v.units, m.Length, m.Meter, func(k int) (timing.Rat, bool) {
		if !b.ensure(i+k, v.units[0].at) {
			return timing.Rat{}, false
		}
		return b.p.Timeline.Measures[i+k].Length, true
	}, func(at source.Span, code, message, help string) *diag.Diagnostic {
		return b.sayMeter(b.fail(at, code, message, help), i)
	}, m.Number, b.called(p))
}

func fill(units []unit, room timing.Rat, meter timing.Meter, more func(int) (timing.Rat, bool), fail instrument.Fail, number int, who string) (int, bool) {
	var fixed timing.Rat
	var shares []int
	calls := true
	over := -1 // the first unit that no longer fits
	for k, u := range units {
		if u.zero {
			continue
		}
		calls = calls && u.call != ""
		if u.length == nil {
			shares = append(shares, k)
			continue
		}
		fixed = fixed.Add(*u.length)
		if over < 0 && room.Less(fixed) {
			over = k
		}
	}
	where := fmt.Sprintf("Measure %d", number)
	if number < 0 {
		where = "This measure"
	}
	c := fixed.Cmp(room)
	if c > 0 {
		if calls && more != nil && len(shares) == 0 {
			total, n := room, 1
			for total.Less(fixed) {
				next, ok := more(n)
				if !ok {
					return 0, false
				}
				total, n = total.Add(next), n+1
			}
			if total.Cmp(fixed) == 0 {
				return n, true
			}
		}
		extra := fixed.Sub(room)
		help := "Remove " + beats(extra, meter) + "."
		if last := units[len(units)-1]; last.length != nil && last.length.Cmp(extra) == 0 && number >= 0 {
			help = fmt.Sprintf("Remove %s, or move the last note to measure %d.", beats(extra, meter), number+1)
		}
		d := fail(units[over].at, "E301", fmt.Sprintf("%s has %s for %s, but %s has %s.", where, beats(fixed, meter), who, meter, plainBeats(room, meter)), help).Mark(beats(extra, meter) + " too many")
		if last := units[over]; over == len(units)-1 && last.word.End > 0 {
			if name := lengthName(last.length.Sub(extra)); name != "" {
				d.Correct("Shorten it to "+name, last.word, name)
			}
		}
		return 0, false
	}
	if len(shares) == 0 {
		if c == 0 {
			return 1, true
		}
		left := room.Sub(fixed)
		at := units[len(units)-1].at
		d := fail(at, "E302", fmt.Sprintf("%s has %s for %s, but %s has %s.", where, beats(fixed, meter), who, meter, plainBeats(room, meter)),
			"Add "+beats(left, meter)+suggestRest(left)+".").Mark(beats(left, meter) + " missing after this")
		addRest(d, at.End, left)
		return 0, false
	}
	first := units[shares[0]]
	if c == 0 {
		help := "Shorten another note, or remove it."
		if shares[0] > 0 && number >= 0 {
			help = fmt.Sprintf("Shorten %s, or move %s to measure %d.", units[shares[0]-1].text, first.text, number+1)
		}
		fail(first.at, "E304", fmt.Sprintf("%s has no length, and %s is already full.", upper(first.text), lowerFirst(where)), help).Mark("no room for this")
		return 0, false
	}
	left := room.Sub(fixed)
	share := left.Div(timing.R(int64(len(shares)), 1))
	if !plain(share, len(shares) == 1 || meter.Unit >= 8) {
		help := "Add a note, or write the lengths."
		if name := lengthName(left); len(shares) == 3 && name != "" && len(shares) == len(units) {
			var names []string
			for _, k := range shares {
				names = append(names, units[k].text)
			}
			help = fmt.Sprintf("Add a note, write the lengths, or write { %s } %s for a triplet.", strings.Join(names, " "), name)
		}
		what := fmt.Sprintf("%d notes cannot share %s evenly.", len(shares), beats(left, meter))
		if len(shares) == 1 {
			what = fmt.Sprintf("%s cannot fill %s with one length.", upper(first.text), beats(left, meter))
			help = "Write two notes with a tie, or add a rest."
		}
		fail(first.at.To(units[shares[len(shares)-1]].at), "E303", what, help).Mark("these have no length")
		return 0, false
	}
	for _, k := range shares {
		units[k].length = &share
	}
	return 1, true
}

// plain reports whether a length can be written as one word, with a dot if allowed.
func plain(r timing.Rat, dotted bool) bool {
	d := r.Den()
	return r.Sign() > 0 && d&(d-1) == 0 && !timing.R(1, 1).Less(r) && (r.Num() == 1 && d <= 32 || dotted && r.Num() == 3 && d <= 64)
}

// ---- One line ----

// strangeWord returns the first word of a line without a player, if it can mean nothing: no
// note, no value and no drum.
func (b *builder) strangeWord(l *syntax.Line) syntax.Name {
	if it := l.Items[0]; it.Kind == syntax.NoteItem && len(it.Pitches) == 1 && it.Pitches[0].From.Text == "" {
		name := it.Pitches[0].Name
		_, _, note := theory.ParsePitch(name.Text)
		if !note && b.s.values[name.Text] == nil && drumOwner(name.Text) == "" {
			return name
		}
	}
	return syntax.Name{}
}

// drumOwner returns the instrument that has a drum, the DrumKit first, or "".
func drumOwner(drum string) string {
	if drums := instrument.Built["DrumKit"]; drums != nil && slices.Contains(drums.Drums, drum) {
		return "DrumKit"
	}
	for _, name := range slices.Sorted(maps.Keys(instrument.Built)) {
		if slices.Contains(instrument.Built[name].Drums, drum) {
			return name
		}
	}
	return ""
}

// line reads a line. It returns the player even after a mistake, if it is known.
func (b *builder) line(l *syntax.Line, only *ir.Player) (*ir.Player, []unit, bool) {
	who, fine := b.whose(l.Items, only)
	if l.Bad || !fine {
		return who, nil, false
	}
	if who == nil {
		if b.deflt == "?" {
			return nil, nil, false
		}
		if b.deflt == "" {
			help := "Add instrument Piano to the composition, or start the line with a short name."
			if l.Join != "" {
				help = "Write the short name of the player after " + l.Join + ", such as " + l.Join + " pf. C3 half"
			}
			if word := b.strangeWord(l); word.Text != "" {
				help := "Start the line with who plays, then the notes, such as vi. D5 quarter"
				if note := syntax.NoteFor(word.Text); note != "" {
					help = "Did you mean " + note + "?"
				}
				b.fail(word.Span, "E105", fmt.Sprintf("Musica does not know the word %q.", word.Text), help)
				return nil, nil, false
			}
			b.fail(l.Span, "E404", "Who plays this?", help)
			return nil, nil, false
		}
		who = b.p.Player(b.deflt)
	}
	inst := b.instrumentOf(who)
	pl := &place{b: b, s: b.s, inst: inst, who: who.ID, octave: startOctave(inst)}
	units, ok := pl.units(l.Items)
	return who, units, ok
}

// whose finds the player of a line from the short names in it.
func (b *builder) whose(items []syntax.Item, only *ir.Player) (*ir.Player, bool) {
	who := only
	named := syntax.Name{}
	for _, it := range items {
		for k, n := range it.Prefix {
			if _, file := b.s.files[n.Text]; file && b.members[n.Text] == nil && b.s.uses[n.Text] == nil {
				if it.Kind != syntax.CallItem && !valueNote(&it) || k != len(it.Prefix)-1 {
					b.fail(n.Span, "E206", fmt.Sprintf("%q is a file with patterns, not a player.", n.Text), "Write a pattern after it, such as "+n.Text+".Arpeggio(C4).")
					return who, false
				}
				continue
			}
			p := b.resolve(n)
			if p == nil {
				return who, false
			}
			if who != nil && who != p {
				first := named.Text
				if first == "" {
					first = who.ID
				}
				b.fail(n.Span, "E402", fmt.Sprintf("This line has two players, %s and %s.", first, n.Text), "Give each player their own line.")
				return who, false
			}
			who, named = p, n
		}
		if len(it.Items) > 0 {
			p, ok := b.whose(it.Items, who)
			if !ok {
				return who, false
			}
			who = p
		}
	}
	return who, true
}

// startOctave is the octave of a first note without a number: 3 for low instruments, whose
// range has its middle at middle C or below.
func startOctave(i *instrument.Instrument) int {
	low, _, ok := theory.ParsePitch(i.Low)
	high, _, _ := theory.ParsePitch(i.High)
	if ok && low.MIDI()+high.MIDI() <= 2*60 {
		return 3
	}
	return 4
}

// units reads the items of a line.
func (pl *place) units(items []syntax.Item) (out []unit, ok bool) {
	start := 0 // where "each" reaches back to
	var asked *syntax.Item
	for k := range items {
		it := pl.fileNote(&items[k])
		if it.Rhythm != nil {
			steps, okay := pl.rhythm(it)
			if !okay {
				return nil, false
			}
			given, any, okay := pl.give(out[start:], steps, it)
			if !okay {
				return nil, false
			}
			if !any {
				pl.noNotes(it, start < len(out), it.Rhythm.Name.Text)
				return nil, false
			}
			out = append(out[:start:start], given...)
			start = len(out)
			continue
		}
		if it.Kind == syntax.EachItem {
			length, okay := pl.b.length(it.Length)
			if !okay {
				pl.fail(it.Length.Span, "E109", "A length must be more than 0.", "Write each eighth.")
				return nil, false
			}
			any := false
			for i := start; i < len(out); i++ {
				if u := &out[i]; u.length == nil && !u.zero {
					if !pl.copies(u, it) {
						return nil, false
					}
					u.length, any = &length, true
					u.addMarks(it)
				}
			}
			if !any {
				pl.noNotes(it, start < len(out), it.Length.Text)
				return nil, false
			}
			start = len(out)
			continue
		}
		if it.Kind == syntax.SameItem {
			asked = it
		}
		if it.Kind == syntax.PluckItem {
			// Each string is a note of its own, and shares the measure like any other.
			notes, okay := pl.pluck(it)
			if !okay {
				return nil, false
			}
			for range it.Times {
				for _, n := range notes {
					u := unit{at: it.Span, text: n.Pitches[0].String()}
					if len(n.Pitches) > 1 {
						u.text = pl.written(it.Span)
					}
					if it.Length != nil {
						r, _ := pl.b.length(it.Length)
						r = r.Div(timing.R(int64(len(notes)), 1))
						u.length = &r
					}
					n.Origin = pl.origin(it.Span)
					u.build = func(r timing.Rat) ir.Node { x := n; x.Dur = r; return &x }
					u.addMarks(it)
					out = append(out, u)
				}
			}
			continue
		}
		more, done, okay := pl.expand(it)
		if !okay {
			return nil, false
		}
		if done {
			out = append(out, more...)
			continue
		}
		u, okay := pl.unit(it)
		if !okay {
			return nil, false
		}
		for range it.Times {
			out = append(out, u)
		}
	}
	if asked != nil && len(items) > 1 {
		pl.fail(asked.Span, "E110", `"same" must be alone on its line.`, "Write the other notes in full.")
		return nil, false
	}
	return out, true
}

// noNotes reports each without notes that need a length.
func (pl *place) noNotes(it *syntax.Item, full bool, length string) {
	if full {
		pl.fail(it.Span, "E309", `Every note before "each" already has a length.`, `Remove "each", or the other lengths.`)
	} else {
		pl.fail(it.Span, "E309", `"each" has no notes before it.`, "Write the notes first: C4 D4 E4 F4 each "+length)
	}
}

func (u *unit) addMarks(it *syntax.Item) {
	if len(it.Marks) == 0 && it.With == "" {
		return
	}
	build, marks, with := u.build, it.Marks, it.With
	var made ir.Node // equal uses share it
	var long timing.Rat
	u.build = func(r timing.Rat) ir.Node {
		if made == nil || long != r {
			made, long = mark(build(r), marks, with), r
		}
		return made
	}
}

// copies counts what new marks have to copy.
func (pl *place) copies(u *unit, it *syntax.Item) bool {
	if len(it.Marks) == 0 && it.With == "" {
		return true
	}
	return pl.room(size(u.build(u.long()), maxCopied)*(1+len(it.Marks)), it.Span, u.text)
}

// long is the length of a unit, or any length if it has none yet.
func (u *unit) long() timing.Rat {
	if u.length != nil {
		return *u.length
	}
	return timing.R(1, 4)
}

// mark adds marks to every note of a node, on a copy.
func mark(n ir.Node, marks []syntax.Name, with string) ir.Node {
	if len(marks) == 0 && with == "" {
		return n
	}
	return change(n, func(x ir.Note) ir.Note {
		x.Marks = append([]string(nil), x.Marks...)
		for _, m := range marks {
			if m.Text == "tie" {
				x.Tie = true
			} else {
				x.Marks = append(x.Marks, m.Text)
			}
		}
		if with != "" && x.With == "" {
			x.With = with
		}
		return x
	})
}

func (pl *place) origin(at source.Span) ir.Origin {
	return ir.Origin{File: pl.s.file.Name, Line: pl.s.file.Line(at.Start), Span: at}
}

func (pl *place) written(at source.Span) string {
	return strings.Join(strings.Fields(pl.s.file.Text[at.Start:at.End]), " ")
}

func (pl *place) unit(it *syntax.Item) (unit, bool) {
	b := pl.b
	at := it.Span
	if n := len(it.Prefix); n > 0 {
		at.Start = it.Prefix[n-1].Span.End
		for at.Start < at.End && strings.ContainsRune(" \t", rune(pl.s.file.Text[at.Start])) {
			at.Start++
		}
	}
	u := unit{at: at, text: pl.written(at)}
	if it.Length != nil {
		r, ok := b.length(it.Length)
		if !ok {
			pl.fail(it.Length.Span, "E109", "A length must be more than 0.", "Write C4 quarter.")
			return u, false
		}
		u.length = &r
		u.at = at.To(it.Length.Span)
		u.word = it.Length.Span
	}
	origin := pl.origin(it.Span)
	origin.Span = u.at
	switch it.Kind {
	case syntax.RestItem:
		u.build = func(r timing.Rat) ir.Node { return &ir.Rest{Dur: r} }
		return u, true
	case syntax.DynamicItem:
		u.zero = true
		word := it.Name.Text
		u.build = func(timing.Rat) ir.Node { return &ir.Dynamic{Word: word, Origin: origin} }
		return u, true
	case syntax.SameItem:
		u.text = "same"
		return u, true
	case syntax.NoteItem, syntax.ChordItem:
		note, ok := pl.note(it)
		if !ok {
			return u, false
		}
		note.Origin = origin
		u.build = func(r timing.Rat) ir.Node { x := note; x.Dur = r; return &x }
	case syntax.CallItem:
		n, ok := pl.call(it, origin)
		if !ok {
			return u, false
		}
		length := n.Length()
		if u.length != nil {
			if u.length.Cmp(length) != 0 {
				n = ir.NewTuplet(u.length.Div(length), n)
			}
		} else {
			u.length = &length
		}
		u.call = it.Name.Text
		u.build = func(timing.Rat) ir.Node { return n }
	case syntax.RepeatItem:
		inner, ok := pl.units(it.Items)
		if !ok {
			return u, false
		}
		times := int64(it.Count)
		child := func(r timing.Rat) ir.Node { return sequence(inner, r.Div(timing.R(times, 1))) }
		all := true
		var one timing.Rat
		for _, x := range inner {
			if x.length != nil {
				one = one.Add(*x.length)
			} else if !x.zero {
				all = false
			}
		}
		if all {
			total := one.Times(times)
			u.length = &total
		} else if !one.IsZero() {
			pl.fail(at, "E313", "Only some of these notes have a length.", "Write a length for every note in { }, or for none.")
			return u, false
		}
		u.build = func(r timing.Rat) ir.Node { return ir.NewRepeat(times, child(r)) }
	case syntax.GroupItem:
		inner, ok := pl.units(it.Items)
		if !ok {
			return u, false
		}
		var sum timing.Rat
		open, count := 0, 0
		for _, x := range inner {
			if x.zero {
				continue
			}
			count++
			if x.length == nil {
				open++
			} else {
				sum = sum.Add(*x.length)
			}
		}
		if open > 0 && open < count {
			pl.fail(at, "E313", "Only some of these notes have a length.", "Write a length for every note in { }, or for none.")
			return u, false
		}
		if count == 0 {
			pl.fail(at, "E109", "There are no notes in this { }.", "Write notes, such as { C5 D5 E5 } quarter.")
			return u, false
		}
		u.build = func(r timing.Rat) ir.Node {
			if open == 0 {
				return tuplet(r.Div(sum), sequence(inner, sum))
			}
			// Write each note as the shortest plain length that is not faster than it sounds:
			// three in a quarter are eighths, played in 2/3 of their time.
			n, one := timing.R(int64(count), 1), timing.R(1, 1)
			for !n.Mul(one).Less(r.Times(2)) {
				one = one.Mul(timing.R(1, 2))
			}
			written := n.Mul(one)
			return tuplet(r.Div(written), sequence(inner, written))
		}
	}
	build, marks, with := u.build, it.Marks, it.With
	// Copies made by x8 have the same length, so they can share one node. Without this,
	// { { C4 x1000 } x1000 } x1000 would build a billion notes before the limit is checked.
	var made ir.Node
	var length timing.Rat
	u.build = func(r timing.Rat) ir.Node {
		if made == nil || length.Cmp(r) != 0 {
			made, length = mark(build(r), marks, with), r
		}
		return made
	}
	return u, true
}

func tuplet(ratio timing.Rat, n ir.Node) ir.Node {
	if ratio.Cmp(timing.R(1, 1)) == 0 {
		return n
	}
	return ir.NewTuplet(ratio, n)
}

// sequence builds units in total length r; those without a length share it.
func sequence(units []unit, r timing.Rat) ir.Node {
	open := int64(0)
	for _, u := range units {
		if u.length == nil && !u.zero {
			open++
		}
	}
	var nodes []ir.Node
	for _, u := range units {
		var length timing.Rat
		if u.length != nil {
			length = *u.length
		} else if !u.zero {
			length = r.Div(timing.R(open, 1))
		}
		nodes = append(nodes, u.build(length))
	}
	return ir.NewSequence(nodes)
}

func (b *builder) length(l *syntax.Length) (timing.Rat, bool) {
	if l.Number {
		r, ok := timing.ParseDecimal(l.Text)
		if !ok || r.Sign() <= 0 {
			return r, false
		}
		return r.Mul(timing.R(1, b.meter.Unit)), true
	}
	return timing.ParseLength(l.Text)
}

// ---- Notes ----

func (pl *place) note(it *syntax.Item) (ir.Note, bool) {
	var n ir.Note
	if it.Text != nil {
		n.Text = it.Text.Text
	}
	if len(it.Pitches) == 0 { // only a text: sing the last note again
		p, ok := pl.b.last[pl.who]
		if !ok {
			low, _, okay := theory.ParsePitch(pl.inst.Low)
			high, _, _ := theory.ParsePitch(pl.inst.High)
			if !okay {
				pl.fail(it.Span, "E404", "This text has no note.", `Write a note before it: C4 "Ha"`)
				return n, false
			}
			p = pl.b.key.Spell((low.MIDI() + high.MIDI()) / 2)
			pl.b.last[pl.who] = p
			pl.b.report(diag.Info, pl.s.file, it.Span, "I101", fmt.Sprintf("No note was given, so Musica chose %s, a comfortable one.", p), "To choose yourself, write "+p.String()+" before the text.")
		}
		n.Pitches = []theory.Pitch{p}
		return n, true
	}
	if it.Kind == syntax.ChordItem {
		var ok bool
		if !slices.ContainsFunc(it.Pitches, pl.isDrum) && (!pl.inst.Unpitched() || len(pl.inst.Drums) == 0) {
			if n.Pitches, ok = pl.pitches(it.Pitches); ok {
				pl.b.last[pl.who] = n.Pitches[len(n.Pitches)-1]
			}
			return n, ok
		}
	}
	for _, x := range it.Pitches {
		if drum := x.Name.Text; pl.isDrum(x) {
			if len(it.Pitches) > 1 {
				pl.fail(x.Name.Span, "E110", "Drums cannot be in a chord.", "Write a second line that starts with also.")
				return n, false
			}
			n.Drum = drum
			return n, true
		}
		p, ok := pl.pitch(x)
		if !ok {
			return n, false
		}
		if pl.inst.Unpitched() && len(pl.inst.Drums) > 0 {
			pl.fail(x.Name.Span, "E226", fmt.Sprintf("%s is a note, but a drum belongs here.", x.Name.Text), drumList(pl.inst))
			return n, false
		}
		n.Pitches = append(n.Pitches, p)
		pl.b.last[pl.who] = p
	}
	return n, true
}

func (pl *place) isDrum(x syntax.Pitch) bool {
	if _, input := pl.inputs[x.Name.Text]; input || !pl.inst.Unpitched() || len(x.Add) > 0 || x.From.Text != "" || pl.s.values[x.Name.Text] != nil {
		return false
	}
	if len(pl.inst.Drums) == 0 {
		_, _, pitch := theory.ParsePitch(x.Name.Text)
		return !pitch
	}
	return slices.Contains(pl.inst.Drums, x.Name.Text)
}

func (pl *place) pitch(x syntax.Pitch) (theory.Pitch, bool) {
	name := x.Name.Text
	v, input, ok := pl.find(x.From, x.Name)
	if !ok {
		return theory.Pitch{}, false
	}
	var p theory.Pitch
	var octave string
	if of := v.of; of != nil {
		if of.Kind.Text != "note" {
			pl.wrong(of, x.Name.Span, "one note", "Write one note, such as C4.")
			return p, false
		}
		if !pl.may(of, x.Name.Span) || !pl.enter(of, x.Name.Span, func(in *place) bool {
			in.octave = pl.octave // a note without a number takes it from here
			p, ok = in.single(of)
			return ok
		}) {
			return p, false
		}
		octave = "written"
	} else {
		if input {
			name = v.Name.Text
		}
		p, octave, ok = theory.ParsePitch(name)
	}
	if !ok {
		if input {
			pl.fail(x.Name.Span, "E254", fmt.Sprintf("%s needs a note here, but was given %s.", x.Name.Text, v.Name.Text), "Give it a note, such as C4.")
		} else {
			pl.unknownWord(x.Name)
		}
		return p, false
	}
	if octave == "" {
		p.Octave = pl.octave
	}
	pl.octave = p.Octave
	for _, d := range x.Add {
		text, ok := pl.plain(d.From, d.Name, "number")
		if !ok {
			return p, false
		}
		by, ok := theory.ParseInterval(text)
		if !ok {
			if _, _, note := theory.ParsePitch(text); note && d.Down {
				first, sign := x.Name.Span.End, d.Name.Span.Start
				pl.fail(d.Name.Span, "E255", text+" is a note, not a distance.", "Leave a space between two notes: "+name+" "+text).
					Correct("Write a space", source.Span{Start: first, End: sign}, " ")
				return p, false
			}
			pl.fail(d.Name.Span, "E255", fmt.Sprintf("Musica does not know the distance %q.", text), "Write perfectFifth, P5 or a number of semitones.")
			return p, false
		}
		p = p.Up(by, d.Down, pl.b.key)
	}
	if m := p.MIDI(); m < 0 || m > 127 {
		pl.fail(x.Name.Span, "E108", p.String()+" is too high or too low to hear.", "Choose another octave.")
		return p, false
	}
	return p, true
}

// unknownWord reports a small word that is no drum and no input.
func (pl *place) unknownWord(name syntax.Name) {
	text := name.Text
	// After a note on the same line it was probably meant as a length: C4 quater.
	before := strings.Fields(pl.s.file.Text[:name.Span.Start])
	line := pl.s.file.Line(name.Span.Start)
	after := false
	if len(before) > 0 && strings.TrimSpace(pl.s.file.LineText(line)[:min(len(pl.s.file.LineText(line)), columnBytes(pl.s.file, name.Span.Start))]) != "" {
		w := before[len(before)-1]
		if i := strings.LastIndexByte(w, '.'); i >= 0 {
			w = w[i+1:]
		}
		_, _, after = theory.ParsePitch(w)
	}
	if c := syntax.Closest(text, syntax.LengthWords()); c != "" && after {
		pl.fail(name.Span, "E107", fmt.Sprintf("Musica does not know the length %q.", text), "Did you mean "+c+"?")
		return
	}
	owner := drumOwner(text)
	if owner != "" && !pl.inst.Unpitched() {
		pl.fail(name.Span, "E228", text+" is a drum, so only a drum instrument can play it.", fmt.Sprintf("Write use %s as dr at the top, and dr. %s here.", owner, text))
		return
	}
	known := map[string]bool{}
	for _, d := range pl.inst.Drums {
		known[d] = true
	}
	for n := range pl.inputs {
		known[n] = true
	}
	for n, v := range pl.s.values {
		known[n] = v.Kind.Text == "note" || v.Kind.Text == "notes"
		if !known[n] {
			delete(known, n)
		}
	}
	for w := range strings.FieldsSeq("rest chord each pluck same repeat staccato accent tenuto legato tremolo trill pizzicato tie bowed hold cresc dim pedal ppp pp p mp mf f ff fff") {
		known[w] = true
	}
	if message, help := syntax.Missing(text); message != "" {
		pl.fail(name.Span, "E105", message, help)
		return
	}
	help := "Check the spelling."
	if note := syntax.NoteFor(text); note != "" && !pl.inst.Unpitched() {
		help = "Did you mean " + note + "?"
	} else if c := syntax.Closest(text, known); c != "" {
		help = "Did you mean " + c + "?"
	} else if len(pl.inst.Drums) > 0 {
		help = drumList(pl.inst)
	}
	pl.fail(name.Span, "E105", fmt.Sprintf("Musica does not know the word %q.", text), help)
}

func drumList(i *instrument.Instrument) string {
	return "The drums are: " + strings.Join(i.Drums, ", ") + "."
}

func columnBytes(f *source.File, at int) int {
	return at - (strings.LastIndexByte(f.Text[:at], '\n') + 1)
}

// ---- Guitar chords ----

// shape looks up how to hold a chord. All chords of a file share one limit.
func (c *compiler) shape(open []int, frets int, chord []int) []int {
	const most = 10_000_000
	name := fmt.Sprint(open, frets, chord)
	if s, ok := c.shapes[name]; ok {
		return s
	}
	left := most - c.looked
	s := instrument.Shape(open, frets, chord, &left)
	c.looked = most - left
	if c.shapes == nil {
		c.shapes = map[string][]int{}
	}
	c.shapes[name] = s
	return s
}

// pluck finds the notes of a chord by its name: one for each string in the order written, or
// all of them together.
func (pl *place) pluck(it *syntax.Item) ([]ir.Note, bool) {
	chord := it.Name.Text
	if pl.inst.Kind != instrument.Fretted {
		pl.fail(it.Span, "E603", "Only a guitar can pluck a chord shape.", "Write the notes instead: D4 A4 D5")
		return nil, false
	}
	names, ok := theory.ChordNotes(chord, 4)
	if !ok {
		pl.fail(it.Name.Span, "E602", "Musica does not know the chord "+chord+".", "It knows chords such as D, Dm, D7, Dm7, Dmaj7, Ddim and Dsus4. For others, write the notes.")
		return nil, false
	}
	var open, keys []int
	for _, o := range pl.inst.Open {
		p, _, _ := theory.ParsePitch(o)
		open = append(open, p.MIDI())
	}
	for _, n := range names {
		keys = append(keys, n.MIDI())
	}
	var shape []int
	if known := instrument.Shapes[chord]; known != "" && pl.inst.ChordShapes() {
		for _, f := range known {
			if f == 'x' {
				shape = append(shape, -1)
			} else {
				shape = append(shape, int(f-'0'))
			}
		}
	} else if shape = pl.b.shape(open, pl.inst.Frets, keys); shape == nil {
		pl.fail(it.Name.Span, "E602", "Musica finds no way to hold the chord "+chord+" on this instrument.", chordHelp(chord))
		return nil, false
	}
	on := func(s int) theory.Pitch { // the pitch of a place in shape, spelled as in the chord
		key := open[s] + shape[s]
		for _, n := range names {
			if d := key - n.MIDI(); d%12 == 0 {
				n.Octave += d / 12
				return n
			}
		}
		return theory.Pitch{}
	}
	count := len(shape)
	if len(it.Numbers) == 0 {
		var all ir.Note
		for s, f := range shape {
			if f >= 0 {
				all.Pitches = append(all.Pitches, on(s))
			}
		}
		return []ir.Note{all}, true
	}
	var out []ir.Note
	for _, s := range it.Numbers {
		if s < 1 || s > count || shape[count-s] < 0 {
			var played []string
			for k := count; k >= 1; k-- {
				if shape[count-k] >= 0 {
					played = append(played, strconv.Itoa(k))
				}
			}
			article := "A"
			if strings.ContainsRune("AEF", rune(chord[0])) {
				article = "An"
			}
			n := len(played)
			pl.fail(it.Span, "E601", fmt.Sprintf("String %d is not played in %s %s chord.", s, strings.ToLower(article), chord),
				fmt.Sprintf("%s %s chord uses strings %s and %s.", article, chord, strings.Join(played[:n-1], ", "), played[n-1]))
			return nil, false
		}
		out = append(out, ir.Note{Pitches: []theory.Pitch{on(count - s)}, String: s})
	}
	return out, true
}

// chordHelp writes out a chord that Musica knows: the root low, the rest an octave higher.
func chordHelp(chord string) string {
	notes, _ := theory.ChordNotes(chord, 2)
	if notes[0].MIDI() < 40 { // below the lowest string
		notes, _ = theory.ChordNotes(chord, 3)
	}
	var out strings.Builder
	out.WriteString("Write the notes instead: chord " + notes[0].String())
	for _, p := range notes[1:] {
		p.Octave++
		out.WriteString(" " + p.String())
	}
	return out.String()
}

// ---- Patterns ----

func (pl *place) call(it *syntax.Item, origin ir.Origin) (ir.Node, bool) {
	name := it.Name.Text
	from := pl.s.patterns
	if n := len(it.Prefix); n > 0 {
		if f, file := pl.s.files[it.Prefix[n-1].Text]; file {
			if f == nil {
				return nil, false // the file could not be read, and that was reported
			}
			from = f.patterns
		}
	}
	p := from[name]
	if p == nil {
		known := map[string]bool{}
		for n := range from {
			known[n] = true
		}
		help := "Write pattern " + name + " { }, or check the spelling."
		first, second, joined := syntax.Split(name)
		if small := syntax.SmallWord(name); small != "" {
			help = "Did you mean " + small + "?"
		} else if n := syntax.Closest(name, known); n != "" {
			help = "Did you mean " + n + "?"
		} else if joined {
			help = "Leave a space: " + first + " " + second
		} else if notes := theory.WrittenChord(name); notes != "" {
			help = "Write the notes of this chord: chord " + notes
			if pl.inst.Kind == instrument.Fretted {
				help = "Write pluck " + name + " to play this chord."
			}
		}
		d := pl.fail(it.Name.Span, "E206", "There is no pattern called "+name+".", help)
		if strings.HasPrefix(help, "Leave a space") {
			d.Correct("Add a space", it.Name.Span, first+" "+second)
		}
		return nil, false
	}
	if p.lost {
		return nil, false
	}
	if p.open {
		pl.fail(it.Name.Span, "E251", fmt.Sprintf("The pattern %s uses itself, so it would never end.", name), "Use repeat 4 { } to play something several times.")
		return nil, false
	}
	least := 0
	for _, x := range p.Params {
		if x.Default == nil {
			least++
		}
	}
	if len(it.Args) < least || len(it.Args) > len(p.Params) {
		given := map[int]string{0: "none"}[len(it.Args)]
		if given == "" {
			given = strconv.Itoa(len(it.Args))
		}
		inputs := "input"
		if p.onlyNotes() {
			inputs = "note"
		}
		if len(p.Params) != 1 {
			inputs += "s"
		}
		help := "Write " + name + "."
		if n := len(p.Params); n > 0 {
			var names []string
			for _, x := range p.Params {
				names = append(names, x.Name.Text)
			}
			help = fmt.Sprintf("Write %s(%s).", name, strings.Join(names, ", "))
			if n == 1 {
				help = "Write " + name + "(C4)."
			}
		}
		pl.fail(it.Span, "E252", fmt.Sprintf("%s needs %d %s, but was given %s.", name, len(p.Params), inputs, given), help)
		return nil, false
	}
	inputs := map[string]input{}
	key := []string{pl.inst.Name, pl.b.meter.String(), pl.b.key.String(), pl.b.last[pl.who].String()}
	var args []string
	for i, x := range p.Params {
		at, given := pl, x.Default
		if i < len(it.Args) {
			given = &it.Args[i]
		} else {
			at = &place{b: pl.b, s: p.scope}
		}
		v := input{Value: *given}
		if !given.Text {
			known, found, ok := at.find(given.From, given.Name) // an input to pass on, or a value
			if !ok {
				return nil, false
			}
			if found {
				v = known
			}
		}
		inputs[x.Name.Text] = v
		args = append(args, x.Name.Text+"="+v.Name.Text)
		if v.of != nil {
			key = append(key, v.of.scope.file.Name)
		}
	}
	id := fmt.Sprintf("%q", slices.Concat(key, args))
	body, known := p.done[id]
	if !known {
		p.open = true
		inner := &place{b: pl.b, s: p.scope, inst: pl.inst, who: pl.who, inputs: inputs, octave: startOctave(pl.inst)}
		if len(p.Params) > 0 { // otherwise it is wrong wherever it is used
			pl.b.calls = append(pl.b.calls, diag.Place{File: pl.s.file, Span: it.Span})
		}
		body = inner.body(p)
		if len(p.Params) > 0 {
			pl.b.calls = slices.Clone(pl.b.calls[:len(pl.b.calls)-1])
		}
		p.open = false
		p.done[id] = body
	}
	if body == nil {
		return nil, false // reported in the pattern
	}
	changes := []string{}
	for _, c := range it.Changes {
		if !pl.room(copies(body, c), it.Span, name) {
			return nil, false
		}
		var ok bool
		if body, ok = pl.change(body, c); !ok {
			return nil, false
		}
		changes = append(changes, strings.TrimSpace(c.Word.Text+" "+c.Value.Text))
	}
	return &ir.Instance{Pattern: name, Args: args, Changes: changes, Body: body, Origin: origin}, true
}

// onlyNotes reports whether every input is used as a note, for a clearer message.
func (p *pattern) onlyNotes() bool {
	used := map[string]bool{}
	var look func([]syntax.Item)
	look = func(items []syntax.Item) {
		for _, it := range items {
			for _, x := range it.Pitches {
				used[x.Name.Text] = true
			}
			look(it.Items)
		}
	}
	for _, s := range p.Body {
		if l, ok := s.(*syntax.Line); ok {
			look(l.Items)
		}
	}
	for _, x := range p.Params {
		if !used[x.Name.Text] {
			return false
		}
	}
	return len(p.Params) > 0
}

// body works out the notes of a pattern. It returns nil after a mistake.
func (pl *place) body(p *pattern) ir.Node {
	var nodes []ir.Node
	ok := true
	fail := func(at source.Span, code, message, help string) *diag.Diagnostic {
		return pl.fail(at, code, message, help)
	}
	for _, s := range p.Body {
		switch s := s.(type) {
		case *syntax.Line:
			if s.Bad {
				ok = false
				continue
			}
			if s.Join != "" {
				pl.fail(s.Span, "E403", fmt.Sprintf("%q needs a measure around it.", s.Join), "Write measure { } around both lines.")
				ok = false
				continue
			}
			if !pl.noPlayer(s.Items) {
				ok = false
				continue
			}
			units, okay := pl.units(s.Items)
			if !okay {
				ok = false
				continue
			}
			for _, u := range units {
				if u.length == nil && !u.zero {
					pl.fail(u.at, "E253", "Notes in a pattern need a length.", "Add one for all of them: each eighth")
					ok = false
					break
				}
			}
			if ok {
				nodes = append(nodes, sequence(units, timing.Rat{}))
			}
		case *syntax.Measure:
			m := pl.b.meter
			var voices []ir.Node
			var last []unit
			flush := func() {
				if last == nil || !ok {
					return
				}
				if _, okay := fill(last, m.Length(), m, nil, fail, -1, "the pattern"); !okay {
					ok = false
					return
				}
				voices = append(voices, sequence(last, m.Length()))
				last = nil
			}
			for _, x := range s.Body {
				l, isLine := x.(*syntax.Line)
				if !isLine {
					pl.fail(x.Where(), "E110", "Only notes can be in the measures of a pattern.", "Write this where the pattern is used.")
					ok = false
					continue
				}
				if l.Bad || !pl.noPlayer(l.Items) {
					ok = false
					continue
				}
				units, okay := pl.units(l.Items)
				ok = ok && okay
				switch {
				case last != nil && l.Join == "":
					pl.fail(l.Span, "E401", "This measure has two lines.", `Write "then" if this comes after the line above, or "also" if both sound together.`)
					ok = false
				case l.Join == "then":
					last = append(last, units...)
				default:
					flush()
					last = units
				}
			}
			flush()
			if len(voices) == 1 {
				nodes = append(nodes, voices[0])
			} else if len(voices) > 1 {
				nodes = append(nodes, ir.NewParallel(voices))
			}
		default:
			pl.fail(s.Where(), "E110", "This cannot be inside a pattern.", "Write it in the composition.")
			ok = false
		}
	}
	if !ok {
		return nil
	}
	if len(nodes) == 0 {
		pl.fail(p.Span, "E109", "This pattern has no notes.", "Write notes in it, such as C4 quarter.")
		return nil
	}
	return ir.NewSequence(nodes)
}

// noPlayer checks that a pattern does not name a player: whoever uses it plays it.
func (pl *place) noPlayer(items []syntax.Item) bool {
	for _, it := range items {
		for k, n := range it.Prefix {
			if (it.Kind == syntax.CallItem || valueNote(&it)) && k == len(it.Prefix)-1 {
				if _, file := pl.s.files[n.Text]; file {
					continue
				}
			}
			if pl.s.uses[n.Text] == nil && pl.s.instrument(n.Text) == nil {
				pl.fail(n.Span, "E201", fmt.Sprintf("%q is not known.", n.Text), "Check the spelling.")
			} else {
				pl.fail(n.Span, "E256", "A pattern does not say who plays it.", "Remove "+n.Text+". here, and write it where the pattern is used.")
			}
			return false
		}
		if !pl.noPlayer(it.Items) {
			return false
		}
	}
	return true
}

func (pl *place) change(n ir.Node, c syntax.Change) (ir.Node, bool) {
	text := ""
	if c.Word.Text != "reversed" {
		kind, ok := "number", false
		if c.Word.Text == "mirrored" {
			kind = "note"
		}
		if text, ok = pl.plain(c.From, c.Value, kind); !ok {
			return nil, false
		}
	}
	switch c.Word.Text {
	case "up", "down":
		by, ok := theory.ParseInterval(text)
		if !ok {
			pl.fail(c.Value.Span, "E255", fmt.Sprintf("Musica does not know the distance %q.", text), "Write perfectFifth, P5 or a number of semitones.")
			return nil, false
		}
		return pl.move(n, c, func(p theory.Pitch) theory.Pitch { return p.Up(by, c.Word.Text == "down", pl.b.key) })
	case "mirrored":
		axis, octave, ok := theory.ParsePitch(text)
		if !ok || octave == "" {
			pl.fail(c.Word.Span, "E109", "mirrored needs a note with an octave.", "Write Motif mirrored D4")
			return nil, false
		}
		return pl.move(n, c, func(p theory.Pitch) theory.Pitch { return p.Mirror(axis, pl.b.key) })
	case "stretched":
		r, ok := timing.ParseDecimal(text)
		if !ok || r.Sign() <= 0 {
			pl.fail(c.Word.Span, "E109", "stretched needs a number above 0.", "Write Motif stretched 2")
			return nil, false
		}
		return ir.NewTuplet(r, n), true
	}
	return reversed(n), true
}

func (pl *place) move(n ir.Node, c syntax.Change, to func(theory.Pitch) theory.Pitch) (ir.Node, bool) {
	ok := true
	out := change(n, func(x ir.Note) ir.Note {
		x.Pitches = append([]theory.Pitch(nil), x.Pitches...)
		for i, p := range x.Pitches {
			x.Pitches[i] = to(p)
			if m := x.Pitches[i].MIDI(); m < 0 || m > 127 {
				ok = false
			}
		}
		return x
	})
	if !ok {
		pl.fail(c.Word.Span, "E108", "This moves a note too high or too low to hear.", "Use a smaller distance.")
	}
	return out, ok
}

// change copies a node with other notes.
func change(n ir.Node, note func(ir.Note) ir.Note) ir.Node {
	if n.Count() > maxNotes {
		return n // copying would take too long, and using it is an error in any case
	}
	all := func(from []ir.Node) []ir.Node {
		out := make([]ir.Node, len(from))
		for i, x := range from {
			out[i] = change(x, note)
		}
		return out
	}
	switch n := n.(type) {
	case *ir.Note:
		x := note(*n)
		return &x
	case *ir.Sequence:
		return ir.NewSequence(all(n.Items))
	case *ir.Parallel:
		return ir.NewParallel(all(n.Voices))
	case *ir.Tuplet:
		return ir.NewTuplet(n.Ratio, change(n.Child, note))
	case *ir.Repeat:
		return ir.NewRepeat(n.Times, change(n.Child, note))
	case *ir.Instance:
		x := *n
		x.Body = change(n.Body, note)
		return &x
	}
	return n
}

// checkPattern finds mistakes in a pattern that nothing uses. A pattern with inputs is only
// checked where it is used, because its inputs decide what it means.
func (c *compiler) checkPattern(p *pattern) {
	if p == nil || len(p.Params) > 0 || len(p.done) > 0 {
		return
	}
	b := &builder{compiler: c, s: p.scope, meter: timing.Meter{Beats: 4, Unit: 4}, last: map[string]theory.Pitch{}}
	b.p = &ir.Piece{}
	for _, s := range p.Body {
		if _, ok := s.(*syntax.Measure); ok {
			return // its meter is only known where it is used
		}
	}
	b.safely(p.Span, func() {
		p.open = true
		defer func() { p.open = false }()
		pl := &place{b: b, s: p.scope, inst: instrument.Built["Piano"], octave: 4}
		if kit := drumsOf(p.Body); kit != nil {
			pl.inst = kit
		}
		for _, v := range p.uses() {
			if i := v.scope.instrument(v.For[0].Text); i != nil {
				pl.inst = i
			}
		}
		pl.body(p)
	})
}

// drumsOf finds the instrument that a pattern with names of drums is for: the one that has
// most of them.
func drumsOf(body []syntax.Stmt) *instrument.Instrument {
	var all []syntax.Item
	for _, s := range body {
		if l, ok := s.(*syntax.Line); ok {
			all = append(all, l.Items...)
		}
	}
	return drumsIn(all)
}

func drumsIn(items []syntax.Item) (kit *instrument.Instrument) {
	most := 0
	for _, name := range []string{"DrumKit", "OrchestralPercussion", "LatinPercussion", "HandDrums"} {
		inst, found := instrument.Built[name], 0
		var look func([]syntax.Item)
		look = func(items []syntax.Item) {
			for _, it := range items {
				for _, p := range it.Pitches {
					if slices.Contains(inst.Drums, p.Name.Text) {
						found++
					}
				}
				look(it.Items)
			}
		}
		look(items)
		if found > most {
			kit, most = inst, found
		}
	}
	return kit
}

// ---- Words ----

// split cuts text into syllables. Di-es gives Di- and es; _ holds the one before.
func split(text string) (out []string) {
	for w := range strings.FieldsSeq(text) {
		for w != "" {
			i := strings.IndexByte(w, '-')
			if i < 0 {
				out = append(out, w)
				break
			}
			if i > 0 || len(w) == 1 {
				out = append(out, w[:i+1])
			}
			w = w[i+1:]
		}
	}
	return out
}

// tiedInto reports whether the note before these words is tied to their first note, which
// then only continues it and takes no syllable.
func (b *builder) tiedInto(c *ir.Cell, w ir.Words) bool {
	before := c.Voices[w.Voice].Items[:w.From]
	if w.From == 0 {
		cells := b.p.CellsOf(c.Player)
		i := sort.Search(len(cells), func(i int) bool { return cells[i].Measure >= c.Measure })
		if i == 0 || w.Voice >= len(cells[i-1].Voices) || cells[i-1].Measure+cells[i-1].Covers != c.Measure {
			return false
		}
		before = cells[i-1].Voices[w.Voice].Items
	}
	tie := false
	for _, n := range before {
		ir.Walk(n, timing.Rat{}, timing.Rat{}, n.Length(), func(e ir.Event) bool {
			if e.Word == "" {
				tie = e.Note != nil && e.Note.Tie
			}
			return true
		})
	}
	return tie
}

// syllables checks the words against the notes and gives each syllable its kind.
func (b *builder) syllables() {
	open := map[string]*pendingWords{} // by singer and verse: a word that is not finished
	sort.SliceStable(b.words, func(i, j int) bool { return b.words[i].cell.Measure < b.words[j].cell.Measure })
	for i := range b.words {
		w := &b.words[i]
		voice := w.cell.Voices[w.words.Voice]
		w.words.Continues = b.tiedInto(w.cell, w.words)
		notes, tied := 0, w.words.Continues
		for k := w.words.From; k < w.words.To; k++ {
			ir.Walk(voice.Items[k], timing.Rat{}, timing.Rat{}, voice.Length(), func(e ir.Event) bool {
				if e.Note != nil {
					if !tied {
						notes++
					}
					tied = e.Note.Tie
				}
				return true
			})
		}
		parts := split(w.text)
		if len(parts) != notes {
			help := "Add a note, or remove a syllable."
			if len(parts) < notes && len(parts) > 0 {
				var spread []string
				for k, s := range parts {
					spread = append(spread, s)
					for range notes/len(parts) - 1 {
						spread = append(spread, "_")
					}
					if k < notes%len(parts) {
						spread = append(spread, "_")
					}
				}
				help = "To hold a syllable for one more note, write _: \"" + strings.Join(spread, " ") + "\""
			}
			if len(parts) > notes {
				b.fail(w.at, "E501", fmt.Sprintf("There are %s but only %s.", count(len(parts), "syllable"), count(notes, "note")), help)
			} else {
				b.fail(w.at, "E501", fmt.Sprintf("There are %s but only %s.", count(notes, "note"), count(len(parts), "syllable")), help)
			}
			continue
		}
		id := fmt.Sprint(w.cell.Player, " ", w.words.Verse)
		for _, s := range parts {
			x := ir.Syllable{Text: strings.TrimSuffix(s, "-"), Kind: "single"}
			more := strings.HasSuffix(s, "-")
			switch {
			case s == "_":
				x = ir.Syllable{Kind: "hold"}
				w.words.Syllables = append(w.words.Syllables, x)
				continue
			case open[id] != nil && more:
				x.Kind = "middle"
			case open[id] != nil:
				x.Kind = "end"
			case more:
				x.Kind = "begin"
			}
			open[id] = nil
			if more {
				open[id] = w
				w.where = s
			}
			w.words.Syllables = append(w.words.Syllables, x)
		}
		w.cell.Words = append(w.cell.Words, w.words)
	}
	for _, w := range open {
		if w != nil && !b.wordsLost {
			b.fail(w.at, "E503", fmt.Sprintf("The word %q is never finished.", w.where), "Write the rest of the word, or remove the hyphen.")
		}
	}
}

// ---- Words for messages ----

func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

func upper(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if strings.HasPrefix(s, "the ") {
		return string(unicode.ToUpper(r)) + s[n:]
	}
	return s
}

func lowerFirst(s string) string { return strings.ToLower(s[:1]) + s[1:] }

func ordinal(n int) string {
	if n >= 1 && n <= 5 {
		return [...]string{"first", "second", "third", "fourth", "fifth"}[n-1]
	}
	return strconv.Itoa(n) + "th"
}

// plainBeats writes a length as a number of beats, such as 1.5.
func plainBeats(r timing.Rat, m timing.Meter) string {
	r = r.Times(m.Unit)
	for _, d := range []int64{1, 2, 4, 8} {
		if d%r.Den() == 0 {
			return strconv.FormatFloat(float64(r.Num())/float64(r.Den()), 'f', -1, 64)
		}
	}
	return r.String()
}

func beats(r timing.Rat, m timing.Meter) string {
	s := plainBeats(r, m)
	if !timing.R(1, 1).Less(r.Times(m.Unit)) {
		return s + " beat"
	}
	return s + " beats"
}

// lengthName is the word for a length, or "".
func lengthName(r timing.Rat) string {
	names := map[int64]string{1: "whole", 2: "half", 4: "quarter", 8: "eighth", 16: "sixteenth", 32: "thirtysecond"}
	if r.Num() == 1 {
		return names[r.Den()]
	}
	if r.Num() == 3 && names[r.Den()/2] != "" && r.Den()%2 == 0 {
		return names[r.Den()/2] + "."
	}
	return ""
}

// addRest offers a rest at the end of a line that is too short.
func addRest(d *diag.Diagnostic, after int, left timing.Rat) {
	name := lengthName(left)
	if name == "" || d.Code == "" { // nobody will see it
		return
	}
	depth := 0
	for _, t := range syntax.Lex(d.File, &diag.List{}) {
		switch {
		case t.Span.End <= after:
			continue
		case t.Is("{"):
			depth++
		case t.Is("}"):
			depth--
		}
		if t.Kind == syntax.EOF || depth < 0 || t.Kind == syntax.NewLine && depth == 0 {
			break
		}
		after = t.Span.End
	}
	d.Correct("Add rest "+name, source.Span{Start: after, End: after}, "  rest "+name)
}

// sayMeter shows where the meter of a measure is written.
func (b *builder) sayMeter(d *diag.Diagnostic, i int) *diag.Diagnostic {
	if i < len(b.meters) {
		m := b.p.Timeline.Measures[i]
		if m.Length.Cmp(m.Meter.Length()) == 0 {
			d.See(b.s.file, b.meters[i], beats(m.Length, m.Meter)+" in a measure")
		}
	}
	return d
}

func suggestRest(r timing.Rat) string {
	n := lengthName(r)
	switch {
	case n == "":
		return ""
	case strings.HasSuffix(n, "."):
		return ", such as rest " + n + " (with the dot)" // the one at the end of the sentence is another
	}
	return ", such as rest " + n
}
