package sema

import (
	"fmt"
	"path"
	"slices"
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

// builder makes one piece.
type builder struct {
	*compiler
	places  *Places
	waiting []func(int) // for the next measure
	s       *scope
	p       *ir.Piece
	// The meter and key of the measure being read, and those for new measures.
	meter, newMeter timing.Meter
	key, newKey     theory.Key
	measureKeys     []theory.Key
	pickup          timing.Rat
	short           []short
	otherMeter      bool // a part has a wrong meter, so its measures have other lengths
	hidden          int  // mistakes that were not told because of it
	// From "at measure 9 meter 3/4", by measure number.
	laterMeter map[int]timing.Meter
	laterKey   map[int]theory.Key
	// Where the meters were written, for messages: now, later, and of each measure.
	meterAt      source.Span
	laterMeterAt map[int]source.Span
	onlyMeters   []onlyIn[timing.Meter] // from "at measure 5 to 6 meter 3/4", as written
	onlyKeys     []onlyIn[theory.Key]
	meters       []source.Span
	where        map[*ir.Cell]source.Span
	lastMeasure  source.Span
	steps        int    // times a repeat in a part was read
	deflt        string // the player for lines without a name
	chosen       bool   // main chose that player
	members      map[string]*syntax.Use
	taken        map[string]map[int]*ir.Cell
	reach        int                     // the measure after the last one that has music
	last         map[string]theory.Pitch // for text without a note
	notes        int64
	loud         []loud
	words        []pendingWords
	// Some words were left out because of a mistake, so an unfinished word may be finished there.
	wordsLost bool
	full      bool // the limit on measures was reported
	tempos    []tempoAt
	keys      []keyAt
	wanted    []wantedMeasure
	changes   []changeAt
}

// These wait until every measure has its position.
type (
	tempoAt struct {
		reach
		from, to timing.Rat
		unit     timing.Rat
		at       source.Span
	}
	keyAt struct {
		reach
		key theory.Key
	}
	// onlyIn is a meter or key for a few measures, by their numbers. The last is one of them.
	onlyIn[T any] struct {
		from, last int
		is         T
		at         source.Span
	}
	wantedMeasure struct {
		number, index int
		at            source.Span
	}
)

// loud is a loudness word before its measures have a final position.
type loud struct {
	word, player string
	from, to     int // measures
	at           timing.Rat
	narrow       int
	line         int // of the player, if it is only for one below the top line
	origin       ir.Origin
	cell         *ir.Cell // that it stands in, or nil
}

type pendingWords struct {
	cell  *ir.Cell
	words ir.Words
	text  string
	at    source.Span
	where string
}

const maxNotes = 1_000_000

// maxLoud is how much loudness all lines together may have to look through. An orchestra with
// its own words in every line needs far less.
const maxLoud = 1_000_000

func (b *builder) fail(at source.Span, code, message, help string) *diag.Diagnostic {
	if b.otherMeter && slices.Contains([]string{"E301", "E302", "E303", "E304", "E306"}, code) {
		b.hidden++
		return &diag.Diagnostic{File: b.s.file} // one mistake is enough
	}
	return b.s.fail(b.compiler, at, code, message, help)
}

// safely reports a calculation that does not fit in 64 bits.
func (b *builder) safely(at source.Span, do func()) {
	defer func() {
		if x := recover(); x != nil {
			if _, ok := x.(timing.Overflow); !ok {
				panic(x)
			}
			b.fail(at, "E801", "The lengths here are too complicated to calculate exactly.", "Use smaller repeats, or fewer different tuplets in one line.")
		}
	}()
	do()
}

func (c *compiler) piece(s *scope, x *syntax.Composition, on string) *ir.Piece {
	b := newBuilder(c, s, x.Name.Text)
	if on != "" {
		b.playOn(on)
	}
	if c.places != nil && c.places[x] == nil {
		b.places = &Places{Piece: b.p, At: map[syntax.Stmt]int{}, End: map[syntax.Stmt]int{}}
		c.places[x] = b.places
	}
	b.safely(x.Span, func() {
		b.before(x.Body)
		flow, end := b.walk(x.Body, 0, 0, true)
		b.p.Timeline.Flow = flow
		if b.places != nil {
			b.places.Pickup = !b.pickup.IsZero()
		}
		b.order(x.Body, end)
		b.finish(x)
	})
	return b.p
}

// before looks for things that must be known before the first measure.
func (b *builder) before(body []syntax.Stmt) {
	for _, s := range body {
		switch s := s.(type) {
		case *syntax.At:
			x, ok := s.Do.(*syntax.Setting)
			if !ok || x.At.End > 0 { // of one player
				continue
			}
			switch x.Word {
			case "meter":
				if m, ok := b.readMeter(x); ok && s.Ranged {
					b.onlyMeters = append(b.onlyMeters, onlyIn[timing.Meter]{s.From, s.To, m, x.Span})
				} else if ok {
					b.laterMeter[s.From] = m
					b.laterMeterAt[s.From] = x.Span
				}
			case "key":
				if k, ok := b.readKey(x); ok && s.Ranged {
					b.onlyKeys = append(b.onlyKeys, onlyIn[theory.Key]{s.From, s.To, k, x.Span})
				} else if ok {
					b.laterKey[s.From] = k
				}
			}
		case *syntax.Section:
			b.before(s.Body)
		case *syntax.Repeat:
			b.before(s.Body)
			for _, e := range s.Ending {
				b.before(e.Body)
			}
		}
	}
}

// only finds what counts for a few measures around this one: the latest start wins, then the
// one written later.
func only[T any](list []onlyIn[T], number int) *onlyIn[T] {
	var now *onlyIn[T]
	for i := range list {
		if x := &list[i]; x.from <= number && number <= x.last && (now == nil || now.from <= x.from) {
			now = x
		}
	}
	return now
}

// ---- Measures ----

func (b *builder) number(i int) int {
	if b.pickup.IsZero() {
		return i + 1
	}
	return i
}

func (b *builder) index(number int) int {
	if b.pickup.IsZero() {
		return number - 1
	}
	return number
}

func (b *builder) tooMany(at source.Span) {
	if !b.full {
		b.fail(at, "E802", "This composition has too many measures.", fmt.Sprintf("Musica allows %d. Check the numbers and repeats.", ir.MaxPlayed))
	}
	b.full = true
}

// ensure makes measures up to and including index i. It reports false when there are too many.
func (b *builder) ensure(i int, at source.Span) bool {
	t := &b.p.Timeline
	if i >= ir.MaxPlayed {
		b.tooMany(at)
		return false
	}
	for n := len(t.Measures); n <= i; n++ {
		if m, ok := b.laterMeter[b.number(n)]; ok {
			b.newMeter, b.meterAt = m, b.laterMeterAt[b.number(n)]
		}
		if k, ok := b.laterKey[b.number(n)]; ok {
			b.newKey = k
		}
		meter, at, key := b.newMeter, b.meterAt, b.newKey
		if x := only(b.onlyMeters, b.number(n)); x != nil {
			meter, at = x.is, x.at
		}
		if x := only(b.onlyKeys, b.number(n)); x != nil {
			key = x.is
		}
		b.measureKeys = append(b.measureKeys, key)
		m := ir.Measure{Number: b.number(n), Meter: meter, Length: meter.Length()}
		if n == 0 && !b.pickup.IsZero() {
			m.Length = b.pickup
		}
		t.Measures = append(t.Measures, m)
		b.meters = append(b.meters, at)
	}
	return true
}

// enter makes the meter and key those of a measure. Parts go back to the first measure, so
// the newest meter is often not the right one.
func (b *builder) enter(i int) {
	b.meter, b.key = b.p.Timeline.Measures[i].Meter, b.measureKeys[i]
}

// walk reads the contents of a composition or section, starting at measure start.
// depth is 0 for a composition and 1 for a section. section is false inside a repeat, where
// a player's own loudness goes on after it.
func (b *builder) walk(body []syntax.Stmt, start, depth int, section bool) (flow []ir.Flow, end int) {
	pos, partEnd, from := start, start, start
	first := map[string]source.Span{} // sections
	straight := func(to int) {
		if to > from {
			flow = append(flow, ir.Flow{From: from, To: to})
		}
		from = to
	}
	firstLoud := len(b.loud)
	var open []int
	for _, s := range body {
		// Parts begin together. What stands below them comes after them.
		below := max(pos, partEnd)
		switch s.(type) {
		case *syntax.Section, *syntax.Repeat:
			below = max(below, b.reach)
		}
		b.placed(s, below)
		switch s := s.(type) {
		case *syntax.Setting:
			b.setting(s, below)
		case *syntax.Loud:
			who := ""
			if s.Player.Text != "" {
				p := b.resolve(s.Player)
				if p == nil {
					continue
				}
				who = p.ID
			}
			narrow := depth
			if who != "" {
				narrow = 2
			}
			open = append(open, len(b.loud))
			b.loud = append(b.loud, loud{s.Word, who, below, -1, timing.Rat{}, narrow, 0, ir.Origin{}, nil})
		case *syntax.At:
			b.at(s)
		case *syntax.Allow:
			b.allow(s, below, "")
		case *syntax.Credits:
			b.p.Credits = append(b.p.Credits, credits(s.Entries)...)
		case *syntax.Order:
			// read by order, when all sections are known
		case *syntax.Section:
			pos = below
			for _, old := range b.p.Timeline.Sections {
				if old.Name == s.Name.Text {
					b.fail(s.Name.Span, "E202", fmt.Sprintf("There are two sections called %s.", s.Name.Text), "Choose another name for one of them.").Mark("the second").See(b.s.file, first[s.Name.Text], "the first")
				}
			}
			first[s.Name.Text] = s.Name.Span
			straight(pos)
			f, to := b.walk(s.Body, pos, 1, true)
			b.ended(s, to)
			flow = append(flow, f...)
			b.p.Timeline.Sections = append(b.p.Timeline.Sections, ir.Section{Name: s.Name.Text, From: pos, To: to})
			pos, from = to, to
		case *syntax.Part:
			partEnd = max(partEnd, b.part(s, pos))
		case *syntax.Measure:
			if !s.HasNumber {
				pos = below
			}
			if i, ok := b.measureIndex(s, pos, 0); ok {
				b.measure(s, i, nil)
				pos = i + 1
			}
		case *syntax.Repeat:
			if s.Count == 0 {
				b.fail(s.Span, "E701", "A repeat needs a number of times, 1 or more.", "Write repeat 2 { }.")
				continue
			}
			pos = below
			straight(pos)
			r := ir.Flow{From: pos, Count: s.Count}
			r.Body, pos = b.walk(s.Body, pos, depth, false)
			for _, e := range s.Ending {
				if !b.ending(e, s) {
					continue
				}
				x := ir.Ending{Number: e.Number}
				b.placed(e, pos)
				x.Body, pos = b.walk(e.Body, pos, depth, false)
				b.ended(e, pos)
				r.Ending = append(r.Ending, x)
			}
			b.ended(s, pos)
			r.To, from = pos, pos
			flow = append(flow, r)
		case *syntax.Line:
			b.homeless(s)
		case *syntax.Sings:
			b.fail(s.Span, "E502", "These words have no notes above them.", "Write the singer's notes first, then sings.")
		case *syntax.Ending:
			b.fail(s.Span, "E110", `"ending" must be inside a repeat.`, "Write repeat 2 { } around it.")
		}
	}
	pos = max(pos, partEnd, b.reach) // a long pattern lasts beyond the measure it is written in
	straight(pos)
	for _, i := range open {
		b.loud[i].to = pos
	}
	if section {
		// A player's own word lasts until the end of the section.
		for i := firstLoud; i < len(b.loud); i++ {
			if b.loud[i].to < 0 {
				b.loud[i].to = pos
			}
		}
	}
	return flow, pos
}

// ending checks the number of an ending.
func (b *builder) ending(e *syntax.Ending, r *syntax.Repeat) bool {
	if e.Number >= 1 && e.Number <= r.Count {
		return true
	}
	times := "times"
	if r.Count == 1 {
		times = "time"
	}
	b.fail(e.Span, "E702", fmt.Sprintf("There is no %s time: this repeat plays %d %s.", ordinal(e.Number), r.Count, times),
		fmt.Sprintf("Write repeat %d, or ending %d.", max(e.Number, 1), r.Count))
	return false
}

// homeless reports notes that stand outside a measure.
func (b *builder) homeless(l *syntax.Line) {
	if l.Bad {
		return
	}
	notes := strings.TrimSpace(b.s.file.LineText(b.s.file.Line(l.Span.Start)))
	if i := strings.Index(notes, "//"); i >= 0 {
		notes = strings.TrimSpace(notes[:i])
	}
	help := "Write measure 1 { } around them."
	if len(notes) < 50 && !strings.ContainsAny(notes, "{}") {
		help = "Write measure 1 { " + notes + " }."
	}
	b.fail(l.Span, "E308", "These notes are not in a measure.", help)
}

func (b *builder) measureIndex(m *syntax.Measure, pos, shift int) (int, bool) {
	i := pos
	if m.HasNumber {
		i = b.index(m.Number) + shift
		if i < pos {
			if m.Number < b.number(0) {
				b.fail(m.Span, "E305", fmt.Sprintf("There is no measure %d. The first is measure %d.", m.Number, b.number(0)), "Correct the number.")
			} else if last := b.number(pos-1) - shift; m.Number == last {
				b.fail(m.Span, "E305", fmt.Sprintf("Measure %d is written twice.", last), "Put all its players in one block, or change the number.").Mark("the second").See(b.s.file, b.lastMeasure, "the first")
			} else {
				b.fail(m.Span, "E305", fmt.Sprintf("Measure %d comes after measure %d.", m.Number, b.number(pos-1)-shift), "Put the measures in order.").See(b.s.file, b.lastMeasure, "the measure before")
			}
			return 0, false
		}
	}
	b.next(i)
	b.lastMeasure = m.Span
	return i, b.ensure(i, m.Span)
}

// allow accepts a warning in the next measure that is written, whatever its number.
func (b *builder) allow(s *syntax.Allow, pos int, player string) {
	if !slices.Contains(Rules, s.Code) {
		b.fail(s.Span, "E231", "There is no rule "+s.Code+".", "Write the code of the message that you accept, such as P201.")
		return
	}
	n, entry := len(b.p.Allows), -1
	b.p.Allows = append(b.p.Allows, ir.Allow{Code: s.Code, Reason: s.Reason, Measure: pos})
	if player != "" && b.places != nil {
		entry = len(b.places.Entries)
		b.entry(Entry{Player: player, Measure: pos, Stmt: s})
	}
	b.waiting = append(b.waiting, func(i int) {
		b.p.Allows[n].Measure = i
		if entry >= 0 {
			b.places.Entries[entry].Measure = i
		} else {
			b.placed(s, i)
		}
	})
}

// next tells those who wait for it that a measure begins.
func (b *builder) next(i int) {
	for _, tell := range b.waiting {
		tell(i)
	}
	b.waiting = nil
}

// part reads what one player does. The measures inside a repeat count every time.
func (b *builder) part(x *syntax.Part, start int) int {
	p := b.resolve(x.Name)
	if p == nil {
		return start
	}
	first, entries := len(b.loud), 0
	if b.places != nil {
		entries = len(b.places.Entries)
	}
	r := &partReader{b: b, p: p, name: x.Name.Text}
	end := r.walk(x.Body, start, 0)
	end = r.flush(end)
	b.otherMeter = false
	for i := first; i < len(b.loud); i++ {
		if l := &b.loud[i]; l.to < 0 && l.narrow == 2 {
			l.to = end
		}
	}
	if b.places != nil {
		for i := entries; i < len(b.places.Entries); i++ {
			b.places.Entries[i].End = end
		}
	}
	return end
}

// partReader joins lines without measures and cuts them into measures.
type partReader struct {
	b     *builder
	p     *ir.Player
	name  string
	units []unit
	words []lineWords
	lines []source.Span
	line  int // units before the last line
	place Entry
	bad   bool
	// The measure that the next loose note is in, and how much of it is used.
	now  int
	used timing.Rat
}

func (r *partReader) walk(body []syntax.Stmt, pos, shift int) int {
	b, start := r.b, pos
	for _, s := range body {
		if _, loose := s.(*syntax.Line); !loose {
			if _, words := s.(*syntax.Sings); !words {
				pos = r.flush(pos)
			}
		}
		switch s := s.(type) {
		case *syntax.Setting:
			if s.Word == "volume" || s.Word == "pan" {
				b.fail(s.Span, "E405", s.Word+" cannot be inside a part.", fmt.Sprintf("Write it outside of part %s: at measure %d %s. %s", r.name, b.number(pos), r.name, examples[s.Word][1]))
				continue
			}
			help := "Move it out of part " + r.name + "."
			if s.Word == "meter" {
				help += " For notes that do not fit the bar lines, write them in the part without measure { }."
			}
			b.fail(s.Span, "E405", s.Word+" is for everyone, so it cannot be inside a part.", help)
			b.otherMeter = b.otherMeter || s.Word == "meter" // the notes were written for it
		case *syntax.At:
			b.fail(s.Span, "E405", "at measure is for everyone, so it cannot be inside a part.", "Move it out of part "+r.name+".")
		case *syntax.Loud:
			b.loud = append(b.loud, loud{s.Word, r.p.ID, pos, -1, timing.Rat{}, 2, 0, ir.Origin{}, nil})
			b.entry(Entry{Player: r.p.ID, Measure: pos, Stmt: s})
		case *syntax.Allow:
			b.allow(s, pos, r.p.ID)
		case *syntax.Measure:
			if i, ok := b.measureIndex(s, pos, shift); ok {
				b.measure(s, i, r.p)
				pos = i + 1
			}
		case *syntax.Repeat:
			if s.Count == 0 {
				b.fail(s.Span, "E701", "A repeat needs a number of times, 1 or more.", "Write repeat 2 { }.")
				continue
			}
			var endings []*syntax.Ending
			for _, e := range s.Ending {
				if b.ending(e, s) {
					endings = append(endings, e)
				}
			}
			first := pos
			mistakes := b.diags.Errors() + b.hidden
			for k := 1; k <= s.Count && !b.full && b.diags.Errors()+b.hidden == mistakes; k++ {
				if b.steps++; b.steps > ir.MaxPlayed {
					b.tooMany(s.Span)
					break
				}
				before := pos
				pos = r.flush(r.walk(s.Body, pos, shift+before-first))
				var now *syntax.Ending
				for _, e := range endings {
					if e.Number <= k {
						now = e
					}
				}
				if now != nil {
					pos = r.flush(r.walk(now.Body, pos, shift+before-first))
				}
			}
		case *syntax.Line:
			r.loose(s, pos)
		case *syntax.Sings:
			if len(r.lines) == 0 {
				b.fail(s.Span, "E502", "These words have no notes above them.", "Write the singer's notes first, then sings.")
				continue
			}
			r.words = append(r.words, lineWords{s, r.line, len(r.units)})
			last := r.place
			last.Stmt = s
			b.entry(last)
		}
	}
	// A long pattern lasts beyond the measure it is written in. Without a measure here, the notes
	// are from another part of the same player, and that is a mistake.
	for pos > start && b.taken[r.p.ID][pos] != nil {
		pos++
	}
	return pos
}

// loose adds a line that is not in a measure.
func (r *partReader) loose(l *syntax.Line, pos int) {
	b := r.b
	if l.Bad {
		r.bad = true
		return
	}
	if l.Join == "also" {
		b.fail(l.Span, "E403", `"also" needs a measure around it.`, "Write measure 1 { } around both lines.")
		r.bad = true
		return
	}
	if len(r.units) == 0 {
		r.now, r.used = pos, timing.Rat{}
	}
	if !b.ensure(r.now, l.Span) {
		r.bad = true
		return
	}
	b.enter(r.now)
	_, units, ok := b.line(l, r.p)
	if ok {
		for _, u := range units {
			if u.length == nil && !u.zero {
				b.fail(u.at, "E307", "Notes outside a measure need a length.", "Write "+u.text+" quarter, or put the notes in measure { }.")
				ok = false
				break
			}
		}
	}
	if !ok {
		r.bad = true
		return
	}
	b.next(r.now)
	r.place = Entry{Player: r.p.ID, Measure: r.now, Stmt: l, Offset: r.used}
	for _, u := range units {
		var length timing.Rat
		if u.length != nil {
			length = *u.length
		}
		r.place.Lengths = append(r.place.Lengths, length)
	}
	b.entry(r.place)
	b.safely(l.Span, func() {
		for _, u := range units {
			if u.length != nil {
				r.used = r.used.Add(*u.length)
			}
		}
		// A new measure begins only when there are more notes, so do not make it here.
		for r.now < len(b.p.Timeline.Measures) && !r.used.Less(b.p.Timeline.Measures[r.now].Length) {
			r.used = r.used.Sub(b.p.Timeline.Measures[r.now].Length)
			if r.now++; !r.used.IsZero() && !b.ensure(r.now, l.Span) {
				return
			}
		}
	})
	r.line = len(r.units)
	r.units = append(r.units, units...)
	r.lines = append(r.lines, l.Span)
}

// flush turns the loose lines so far into a cell and returns the measure after it.
func (r *partReader) flush(pos int) int {
	b := r.b
	units, words, lines, bad := r.units, r.words, r.lines, r.bad
	r.units, r.words, r.lines, r.bad = nil, nil, nil, false
	if len(units) == 0 {
		return pos
	}
	end := pos
	b.safely(lines[0], func() {
		var total, room timing.Rat
		for _, u := range units {
			if u.length != nil {
				total = total.Add(*u.length)
			}
		}
		for room.Less(total) {
			if !b.ensure(end, lines[0]) {
				return
			}
			room = room.Add(b.p.Timeline.Measures[end].Length)
			end++
		}
		if bad || end == pos {
			return
		}
		m, left := b.p.Timeline.Measures[end-1], room.Sub(total)
		missing := func() {
			d := b.fail(lines[len(lines)-1], "E306", fmt.Sprintf("The last measure of this part has %s, but %s has %s.", beats(m.Length.Sub(left), m.Meter), m.Meter, plainBeats(m.Length, m.Meter)),
				"Add "+beats(left, m.Meter)+suggestRest(left)+".")
			b.sayMeter(d.Mark(beats(left, m.Meter)+" missing"), end-1)
			addRest(d, lines[len(lines)-1].End, left)
		}
		if left.Sign() > 0 && !b.mayBeShort(r.p, end-1, left, missing) {
			missing()
			return
		}
		v := voice{units: units, words: words}
		b.cell(r.p, pos, end-pos, []voice{v}, lines[0])
	})
	return end
}

// ---- The last measure after a pickup ----

// short is a line that lacks what the pickup has. That is right in the last measure, as in all
// printed music, and a mistake in any other.
type short struct {
	player  *ir.Player
	measure int
	mistake func() // reports it
}

// mayBeShort keeps a line that lacks exactly the pickup until the piece is complete.
func (b *builder) mayBeShort(p *ir.Player, i int, left timing.Rat, mistake func()) bool {
	m := b.p.Timeline.Measures[i]
	if b.pickup.IsZero() || i == 0 || left.Cmp(b.pickup) != 0 || !b.pickup.Less(m.Length) {
		return false
	}
	b.short = append(b.short, short{p, i, mistake})
	return true
}

// shorten makes the last measure as long as its notes, if all who play there lack the pickup. It
// must be the end of the music, and not of a repeat.
func (b *builder) shorten() {
	if len(b.short) == 0 {
		return
	}
	t := &b.p.Timeline
	last := len(t.Measures) - 1
	played, ok := t.Play()
	ok = ok && len(played) > 0
	for i, m := range played {
		ok = ok && (m.Measure == last) == (i == len(played)-1)
	}
	for _, c := range b.p.Cells {
		if c.Measure+c.Covers-1 != last {
			continue
		}
		var room timing.Rat
		for _, m := range t.Measures[c.Measure:] {
			room = room.Add(m.Length)
		}
		for _, v := range c.Voices {
			ok = ok && room.Sub(v.Length()).Cmp(b.pickup) == 0
		}
	}
	wrong := map[*ir.Cell]bool{}
	for _, s := range b.short {
		if !ok || s.measure != last {
			b.safely(source.Span{}, s.mistake)
			wrong[b.taken[s.player.ID][s.measure]] = true
		}
	}
	if ok {
		t.Measures[last].Length = t.Measures[last].Length.Sub(b.pickup)
	}
	if len(wrong) > 0 { // as if they were not written, so that one mistake does not lead to others
		b.p.Cells = slices.DeleteFunc(b.p.Cells, func(c *ir.Cell) bool { return wrong[c] })
		b.words = slices.DeleteFunc(b.words, func(w pendingWords) bool { return wrong[w.cell] })
		b.loud = slices.DeleteFunc(b.loud, func(l loud) bool { return l.cell != nil && wrong[l.cell] })
		b.wordsLost = true
	}
}

// ---- Settings ----

func (b *builder) readMeter(s *syntax.Setting) (timing.Meter, bool) {
	n, _ := strconv.Atoi(s.Values[0].Text)
	d, _ := strconv.Atoi(s.Values[2].Text)
	shown := s.Values[0].Text + "/" + s.Values[2].Text
	if d < 1 || d > 32 || d&(d-1) != 0 {
		b.fail(s.Span, "E703", shown+" is not a meter.", "The second number is 1, 2, 4, 8, 16 or 32.")
		return timing.Meter{}, false
	}
	if n < 1 || n > 64 {
		b.fail(s.Span, "E703", shown+" is not a meter.", "The first number is 1 to 64.")
		return timing.Meter{}, false
	}
	return timing.Meter{Beats: int64(n), Unit: int64(d)}, true
}

func (b *builder) readKey(s *syntax.Setting) (theory.Key, bool) {
	p, _, ok := theory.ParsePitch(s.Values[0].Text)
	if !ok {
		b.fail(s.Values[0].Span, "E109", "key needs a note and major or minor.", "Write key D minor")
	}
	return theory.NewKey(p, s.Values[1].Is("minor")), ok
}

func (b *builder) at(s *syntax.At) {
	from, to := b.index(s.From), b.index(s.To)
	if from < 0 || to < from {
		b.fail(s.Span, "E305", "These measure numbers are not possible.", "Write the first measure, then the last: at measure 3 to 5 ff")
		return
	}
	switch x := s.Do.(type) {
	case *syntax.Loud:
		who, narrow := "", 3
		if x.Player.Text != "" {
			p := b.resolve(x.Player)
			if p == nil {
				return
			}
			who = p.ID
		}
		b.loud = append(b.loud, loud{x.Word, who, from, to + 1, timing.Rat{}, narrow, 0, ir.Origin{}, nil})
	case *syntax.Setting:
		if x.At.End > 0 {
			b.changeSound(x, from, to+1, s.Ranged)
			break
		}
		if x.Word == "volume" || x.Word == "pan" {
			b.change(x, from, to+1, s.Ranged)
			break
		}
		if x.Word != "tempo" && x.Word != "meter" && x.Word != "key" {
			b.fail(x.Span, "E110", fmt.Sprintf("%q is for the whole composition.", x.Word), "Write it without at measure.")
			return
		}
		switch x.Word {
		case "tempo":
			b.tempo(x, reach{from, to + 1, s.Ranged})
		case "key": // before has read it, and any mistake in it
			if k, ok := b.readKey(x); ok {
				b.keys = append(b.keys, keyAt{reach{from, to + 1, s.Ranged}, k})
			}
		}
	}
	b.wanted = append(b.wanted, wantedMeasure{s.To, to, s.Span})
}

func (b *builder) setting(s *syntax.Setting, pos int) {
	t := &b.p.Timeline
	switch s.Word {
	case "instrument":
		if b.chosen {
			return
		}
		name := s.Values[0].Text
		if b.s.instrument(name) == nil {
			b.noInstrument(b.s, syntax.Name{Text: name, Span: s.Values[0].Span})
			b.deflt = "?" // so that its notes are not reported too
			return
		}
		b.player(name, name, nil)
		b.deflt = name
	case "players":
		e := b.s.ensembles[s.Values[0].Text]
		if e == nil {
			e = instrument.Ensembles[s.Values[0].Text]
		}
		if e == nil {
			b.fail(s.Values[0].Span, "E208", "There is no ensemble called "+s.Values[0].Text+".", "Write ensemble "+s.Values[0].Text+" { }, or use the file that has it.")
			return
		}
		for _, m := range e.Members {
			name := m.As.Text
			if name == "" {
				name = m.What.Text
			}
			b.members[name] = m
		}
	case "language":
		b.p.Language = s.Values[0].Text
	case "feel":
		switch s.Values[0].Text {
		case "natural":
			b.p.Natural = true
		case "swing":
			b.p.Swing = true
		default:
			b.fail(s.Values[0].Span, "E109", "Musica does not know this feel.", "Write feel natural, feel swing, or both on two lines.")
		}
	case "by":
		b.p.Credits = append(b.p.Credits, ir.Credit{Role: "composer", Text: s.Values[0].Text})
	case "meter":
		m, ok := b.readMeter(s)
		if !ok {
			return
		}
		b.meter, b.newMeter, b.meterAt = m, m, s.Span
		for i := pos; i < len(t.Measures); i++ {
			if (i > 0 || b.pickup.IsZero()) && only(b.onlyMeters, b.number(i)) == nil {
				t.Measures[i].Meter, t.Measures[i].Length = m, m.Length()
			}
		}
	case "key":
		k, ok := b.readKey(s)
		if !ok {
			return
		}
		b.key, b.newKey = k, k
		for i := pos; i < len(b.measureKeys); i++ {
			if only(b.onlyKeys, b.number(i)) == nil {
				b.measureKeys[i] = k
			}
		}
		b.keys = append(b.keys, keyAt{reach{pos, pos + 1, false}, k})
	case "pickup":
		if len(t.Measures) > 0 || pos > 0 {
			b.fail(s.Span, "E706", "pickup must come before the first measure.", "Move it to the top of the composition.")
			return
		}
		b.pickup, _ = b.length(&syntax.Length{Text: s.Values[0].Text, Number: s.Values[0].Kind == syntax.Number})
		if b.pickup.Sign() <= 0 {
			b.pickup = timing.Rat{}
			b.fail(s.Span, "E109", "pickup needs a length.", "Write pickup quarter")
		}
	case "tempo":
		b.tempo(s, reach{pos, pos + 1, false})
	case "volume", "pan":
		b.change(s, pos, pos+1, false)
	case "room", "fade":
		b.roomAndFade(b.s, s, &b.p.Room, &b.p.FadeIn, &b.p.FadeOut)
	}
}

func (b *builder) tempo(s *syntax.Setting, where reach) {
	v, unit := b.numbers(b.s, s.Values), timing.R(1, 4)
	if len(v) > 1 && v[1].Is("=") {
		unit, _ = b.length(&syntax.Length{Text: v[0].Text, Number: v[0].Kind == syntax.Number})
		v = v[2:]
	}
	read := func(t syntax.Token) (timing.Rat, bool) {
		if t.Kind != syntax.Number {
			help := "Write tempo 90"
			if t.Kind == syntax.Word {
				if c := b.s.similar(t.Text, "number"); c != "Check the spelling." {
					help = c
				}
				b.fail(t.Span, "E109", "tempo needs a number.", help)
			} else {
				b.fail(t.Span, "E109", "tempo needs a number without %.", help)
			}
			return timing.Rat{}, false
		}
		n, ok := timing.ParseDecimal(t.Text)
		if ok && n.Sign() > 0 && unit.Sign() > 0 && n.Less(timing.R(10000, 1)) {
			return n.Mul(unit).Times(4), true
		}
		if ok && n.IsZero() {
			b.fail(s.Span, "E704", "The tempo must be more than 0.", "A calm piece is around 70, a lively one around 130.")
		} else {
			b.fail(s.Span, "E704", "Musica cannot play a tempo of "+t.Text+".", "A calm piece is around 70, a lively one around 130.")
		}
		return n, false
	}
	from, ok := read(v[0])
	to := from
	if ok && len(v) > 2 {
		to, ok = read(v[2])
	}
	if ok {
		b.tempos = append(b.tempos, tempoAt{where, from, to, unit, s.Span})
	}
}

func credits(from []syntax.Credit) (out []ir.Credit) {
	for _, c := range from {
		out = append(out, ir.Credit{Role: c.Word, Text: c.Text, Entries: credits(c.Entries)})
	}
	return out
}

// ---- Players ----

func (b *builder) player(id, inst string, u *syntax.Use) *ir.Player {
	if p := b.p.Player(id); p != nil {
		return p
	}
	p := &ir.Player{ID: id, Instrument: inst}
	if i := b.s.instrument(inst); i != nil {
		p.Like = i.Like
		if i != instrument.Built[inst] {
			p.Made = i
		}
	}
	if u != nil {
		p.Label, p.Volume, p.Pan = u.Setup.Label, b.volumeOf(u), strings.Join(u.Setup.Pan, " ")
		p.Sound = b.setup(u)
	}
	b.p.Players = append(b.p.Players, p)
	return p
}

// resolve finds the player of a short name or an instrument.
func (b *builder) resolve(name syntax.Name) *ir.Player {
	for _, names := range []map[string]*syntax.Use{b.members, b.s.uses} {
		if u := names[name.Text]; u != nil {
			return b.player(name.Text, u.What.Text, u)
		}
	}
	if b.s.instrument(name.Text) != nil {
		return b.player(name.Text, name.Text, nil)
	}
	if r, _ := utf8.DecodeRuneInString(name.Text); unicode.IsUpper(r) {
		b.noInstrument(b.s, name)
		return nil
	}
	b.unknownName(name)
	return nil
}

func (b *builder) unknownName(name syntax.Name) {
	known := map[string]bool{}
	for n := range b.s.uses {
		known[n] = true
	}
	help := "Add this line at the top: use Violin as " + name.Text
	for _, file := range b.s.nameless {
		if strings.Contains(strings.ToLower(path.Base(file)), strings.ToLower(name.Text)) {
			b.fail(name.Span, "E201", fmt.Sprintf("%q is not known.", name.Text), fmt.Sprintf("Add this line at the top: use %q as %s", file, name.Text))
			return
		}
	}
	if inst := shortNames[name.Text]; inst != "" {
		help = "Add this line at the top: use " + inst + " as " + name.Text
	} else if n := syntax.Closest(name.Text, known); n != "" {
		help = "Did you mean " + n + "?"
	}
	b.fail(name.Span, "E201", fmt.Sprintf("%q is not known.", name.Text), help)
}

func (b *builder) instrumentOf(p *ir.Player) *instrument.Instrument {
	if i := b.s.instrument(p.Instrument); i != nil {
		return i
	}
	return &instrument.Instrument{Name: p.Instrument}
}

// called is how messages name a player: "the piano", or its short name if there are
// several with the same instrument.
func (b *builder) called(p *ir.Player) string {
	n := 0
	for _, names := range []map[string]*syntax.Use{b.members, b.s.uses} {
		for _, u := range names {
			if u.What.Text == p.Instrument {
				n++
			}
		}
	}
	if n > 1 {
		return p.ID
	}
	var out strings.Builder
	for i, r := range p.Instrument {
		if unicode.IsUpper(r) && i > 0 {
			out.WriteByte(' ')
		}
		out.WriteRune(unicode.ToLower(r))
	}
	return "the " + out.String()
}

// ---- The end of a piece ----

func (b *builder) order(body []syntax.Stmt, end int) {
	for _, s := range body {
		o, ok := s.(*syntax.Order)
		if !ok {
			continue
		}
		t := &b.p.Timeline
		var names []string
		covered := 0
		for _, x := range t.Sections {
			names = append(names, x.Name)
			covered += x.To - x.From
		}
		if covered < end && len(names) > 0 {
			b.fail(o.Span, "E707", "Some measures are in no section, so this order would leave them out.", "Put every measure in a section.")
			return
		}
		var flow []ir.Flow
		for _, name := range o.Names {
			found := false
			for _, x := range t.Sections {
				if x.Name != name.Text {
					continue
				}
				found = true
				for _, f := range t.Flow {
					if f.From >= x.From && f.To <= x.To {
						flow = append(flow, f)
					}
				}
			}
			if !found {
				help := "This composition has: " + strings.Join(names, ", ") + "."
				if len(names) == 0 {
					help = "Write section " + name.Text + " { }."
				}
				b.fail(name.Span, "E705", "There is no section called "+name.Text+".", help)
			}
		}
		t.Flow = flow
	}
}

func (b *builder) finish(x *syntax.Composition) {
	t := &b.p.Timeline
	if t.Measures == nil {
		t.Measures = []ir.Measure{}
	}
	if t.Flow == nil {
		t.Flow = []ir.Flow{}
	}
	b.shorten()
	var at timing.Rat
	for i := range t.Measures {
		t.Measures[i].Start = at
		at = at.Add(t.Measures[i].Length)
	}
	start := func(i int) timing.Rat {
		if i < len(t.Measures) {
			return t.Measures[i].Start
		}
		return at
	}
	for _, w := range b.wanted {
		if w.index >= len(t.Measures) && !b.full {
			b.fail(w.at, "E312", fmt.Sprintf("There is no measure %d.", w.number), fmt.Sprintf("The last one is measure %d.", b.number(len(t.Measures)-1)))
		}
	}
	b.placeTempos(start)
	for _, c := range counts(len(t.Measures), b.keys, func(x keyAt) (reach, bool) { return x.reach, x.only }) {
		x := ir.KeyAt{At: start(c.measure)}
		if c.which >= 0 {
			x.Key = b.keys[c.which].key
		}
		t.Keys = append(t.Keys, x)
	}
	b.placeChanges(start)
	b.p.Seal()
	b.syllables()
	for _, p := range b.p.Players {
		b.ties(p)
	}
	for _, l := range b.loud {
		x := ir.Loudness{Word: l.word, Player: l.player, Line: l.line, From: start(l.from).Add(l.at), To: start(l.to), Narrow: l.narrow}
		if x.From.Less(x.To) {
			b.p.Loudness = append(b.p.Loudness, x)
		}
	}
	ir.SortLoudness(b.p.Loudness)
	b.p.Loudness = ir.EndChanges(b.p.Loudness)
	if b.p.LoudnessOfLines() > maxLoud {
		b.fail(x.Span, "E802", "This composition has loudness words in too many lines.", "Write them in the top line. There they are for all lines.")
		b.p.Loudness = slices.DeleteFunc(b.p.Loudness, func(l ir.Loudness) bool { return l.Line > 0 })
	}
	b.endless(start)
	for _, p := range b.p.Players {
		b.fewerLines(p)
		b.onePedal(p)
	}
	if played, ok := t.Play(); !ok && !b.full {
		b.fail(x.Span, "E802", "This composition plays too many measures.", fmt.Sprintf("Musica allows %d, repeats included.", ir.MaxPlayed))
	} else if ok && !b.full && len(t.Measures) > 0 {
		if n := b.notes * int64(len(played)) / int64(len(t.Measures)); n > maxNotes || b.notes > maxNotes {
			b.fail(x.Span, "E802", "This composition plays too many notes.", fmt.Sprintf("Musica allows %d, repeats included.", maxNotes))
		}
	}
}

// endless says where a cresc or dim goes on to the end of a section or of the piece, because
// nothing tells where it leads.
func (b *builder) endless(start func(int) timing.Rat) {
	type line struct {
		player string
		line   int
	}
	type change struct {
		line
		from timing.Rat
		word string
	}
	written := map[change]loud{}
	for _, l := range b.loud {
		if l.cell != nil {
			written[change{line{l.player, l.line}, start(l.from).Add(l.at), l.word}] = l
		}
	}
	ends := map[string]map[timing.Rat][]int{} // where the words of a player begin, and their lines
	for _, l := range b.p.Loudness {
		if ends[l.Player] == nil {
			ends[l.Player] = map[timing.Rat][]int{}
		}
		ends[l.Player][l.From] = append(ends[l.Player][l.From], l.Line)
	}
	told := map[line]timing.Rat{} // where the last one ends; the same word again only continues
	for _, l := range b.p.Loudness {
		x, ok := written[change{line{l.Player, l.Line}, l.From, l.Word}]
		if !l.IsChange() || !ok || l.To.Less(start(x.to)) {
			continue
		}
		who := line{l.Player, l.Line}
		if at, ok := told[who]; ok && at.Cmp(l.To) == 0 {
			continue
		}
		if len(ends[""][l.To]) > 0 || slices.ContainsFunc(ends[l.Player][l.To], func(n int) bool { return n == 0 || l.Line == 0 || n == l.Line }) {
			continue // it leads to what begins there
		}
		told[who] = l.To
		where := "piece"
		if slices.ContainsFunc(b.p.Timeline.Sections, func(s ir.Section) bool { return s.To == x.to && s.From < s.To }) {
			where = "section"
		}
		grows, such := "grows", "f"
		if l.Word == "dim" {
			grows, such = "fades", "p"
		}
		file, at := b.s.file, b.where[x.cell]
		if x.origin.File != "" {
			file, at = b.sources[x.origin.File], x.origin.Span
		}
		b.report(diag.Info, file, at, "I104", fmt.Sprintf("This %s has no end, so it %s until the end of the %s.", l.Word, grows, where), "Write where it leads, such as "+such+".")
	}
}

// onePedal finds lines of a player that want different things of the pedal at the same moment.
func (b *builder) onePedal(p *ir.Player) {
	words := b.p.PedalWords(p.ID)
	for i := 0; i < len(words); {
		here := map[int]ir.PedalWord{} // by line; of several, the last one counts
		var lines []int
		first := words[i]
		for ; i < len(words) && words[i].At.Cmp(first.At) == 0; i++ {
			if _, ok := here[words[i].Line]; !ok {
				lines = append(lines, words[i].Line)
			}
			here[words[i].Line] = words[i]
		}
		down := slices.IndexFunc(lines, func(l int) bool { return !here[l].Up })
		up := slices.IndexFunc(lines, func(l int) bool { return here[l].Up })
		if down < 0 || up < 0 {
			continue
		}
		x, y := here[lines[down]].Origin, here[lines[up]].Origin
		b.report(diag.Error, b.sources[x.File], x.Span, "E410",
			fmt.Sprintf("Here one line presses the pedal of %s, and another line lets it go at the same moment, in measure %d.", p.ID, b.number(words[i-1].Measure)),
			"There is one pedal for all lines. Keep only one of the two words.").Mark("pressed").See(b.sources[y.File], y.Span, "let go")
	}
}

// fewerLines says where a player goes on with fewer lines, and a line still has its own loudness.
// Lines are known by their order, so that loudness may now belong to other music. Once is enough.
func (b *builder) fewerLines(p *ir.Player) {
	if !b.p.OwnLines(p.ID) {
		return
	}
	level := ir.ByLine(b.p, p.ID, func(line int) func(timing.Rat) string { return b.p.Level(p.ID, line) })
	before := 0
	for _, c := range b.p.CellsOf(p.ID) {
		lines := c.Lines()
		if lines > 1 && lines < before {
			same := true // as long as all lower lines are alike, it does not matter which is which
			for line := 2; line < min(before, 64); line++ {
				same = same && level(line)(c.Start) == level(1)(c.Start)
			}
			if !same && !b.begins(p.ID, c.Start) {
				b.report(diag.Info, b.s.file, b.where[c], "I105", fmt.Sprintf("Here %s has %d lines, and before there were %d. Loudness stays with the order of the lines.", p.ID, lines, before), "If a line has another place now, write its loudness here again.")
				return
			}
		}
		before = lines
	}
}

// begins reports whether a lower line of a player gets its own loudness word at a place.
func (b *builder) begins(player string, at timing.Rat) bool {
	return slices.ContainsFunc(b.p.Loudness, func(l ir.Loudness) bool {
		return l.Player == player && l.Line > 0 && !l.IsChange() && l.From.Cmp(at) == 0
	})
}

// placeTempos gives every tempo its position, and goes back after one that is only for a few
// measures. A gradual change stays one change, however many measures it lasts.
func (b *builder) placeTempos(start func(int) timing.Rat) {
	t := &b.p.Timeline
	b.crossing()
	for _, c := range counts(len(t.Measures), b.tempos, func(x tempoAt) (reach, bool) { return x.reach, x.only && !x.gradual() }) {
		n := ir.Tempo{At: start(c.measure), From: timing.R(120, 1), To: timing.R(120, 1)}
		if c.which >= 0 {
			x := b.tempos[c.which]
			n.From, n.To = x.to, x.to
			if x.unit.Cmp(timing.R(1, 4)) != 0 {
				n.Unit = x.unit
			}
			if x.gradual() && c.measure == x.first {
				n.From, n.Length = x.from, start(x.end).Sub(n.At)
				for i := x.first; i < min(x.end, len(t.Measures)); i++ {
					n.Value(start(i)) // too complicated to calculate is a mistake here, not while playing
				}
			}
		}
		t.Tempos = append(t.Tempos, n)
	}
}

// ties checks that every tie leads to the same note. Lines inside a pattern are read one after
// the other, so the note that follows is found by its time, not by its place in the list.
func (b *builder) ties(p *ir.Player) {
	type place struct {
		voice int
		at    timing.Rat
	}
	var open []ir.Event
	next := map[place][]*ir.Note{} // what begins where a tie ends
	const any = -1                 // in any line
	read := func(fn func(ir.Event)) {
		b.p.Events(p.ID, timing.Rat{}, b.p.End(), func(e ir.Event) bool {
			if e.Note != nil {
				fn(e)
			}
			return true
		})
	}
	read(func(e ir.Event) {
		if e.Note.Tie {
			open = append(open, e)
			next[place{e.Voice, e.At.Add(e.Length)}] = nil
			next[place{any, e.At.Add(e.Length)}] = nil
		}
	})
	if len(open) == 0 {
		return
	}
	read(func(e ir.Event) {
		for _, here := range []place{{e.Voice, e.At}, {any, e.At}} {
			if list, ok := next[here]; ok {
				next[here] = append(list, e.Note)
			}
		}
	})
	for _, e := range open {
		what, label := "This tie leads to a different note.", "the tie begins here"
		list := next[place{e.Voice, e.At.Add(e.Length)}]
		if slices.ContainsFunc(next[place{any, e.At.Add(e.Length)}], func(n *ir.Note) bool { return shares(e.Note, n) }) {
			continue // also in another line of the same player
		}
		if len(list) == 0 {
			what, label = "This tie leads to no note.", "nothing follows"
		}
		from := e.Note.Origin // perhaps in another file, inside a pattern
		help := "A tie joins two notes of the same pitch. For a smooth change, write legato."
		if e.Call != nil && slices.Contains(e.Call.Changes, "reversed") {
			help = "In reversed music, a tie needs both of its notes inside " + e.Call.Pattern + "."
		}
		d := b.report(diag.Error, b.sources[from.File], from.Span, "E310", what, help).Mark(label)
		if len(list) > 0 {
			d.See(b.sources[list[0].Origin.File], list[0].Origin.Span, "this comes next")
		}
	}
}

func shares(a, c *ir.Note) bool {
	if a.Drum != "" {
		return a.Drum == c.Drum
	}
	for _, x := range a.Pitches {
		if slices.Contains(c.Pitches, x) {
			return true
		}
	}
	return false
}
