// Package musicxml writes a piece as sheet music in MusicXML 4.0, which MuseScore, Dorico,
// Sibelius and Verovio read. Musical decisions that Musica leaves open, such as beams, are made
// here. The layout of the page is left to those programs.
package musicxml

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"musicalang/internal/hands"
	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	xml "musicalang/internal/musicxml"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Options says how to write a piece.
type Options struct {
	Concert bool     // everyone reads the notes that sound
	Only    []string // players to write; empty for all
	Places  string   // give the notes of this file an id with their place in the text, for editors
	Hands   bool     // show how it is played: tablature, strings and fingers
}

// Write writes a piece. notes tells what sheet music cannot hold, or shows in another way.
func Write(w io.Writer, p *ir.Piece, o Options) (notes []string, err error) {
	s := &score{p: p, o: o}
	if o.Hands {
		s.read = func(player string) (*hands.Part, error) { return hands.Build(p, player, o.Places) }
	}
	return s.write(w)
}

func (s *score) write(w io.Writer) (notes []string, err error) {
	tree, err := s.build()
	if err != nil {
		return nil, err
	}
	return s.notes, xml.Write(w, tree)
}

type score struct {
	p      *ir.Piece
	o      Options
	bars   []bar
	own    bool // the measures have numbers of their own, because repeats are written out
	notes  []string
	ids    int
	number int                                      // of the measure, as Musica counts
	read   func(player string) (*hands.Part, error) // how a player plays; nil if nobody asked
}

func (s *score) tell(format string, words ...any) {
	if text := fmt.Sprintf(format, words...); !slices.Contains(s.notes, text) {
		s.notes = append(s.notes, text)
	}
}

func (s *score) build() (*xml.Node, error) {
	var err error
	if s.bars, s.own, err = bars(&s.p.Timeline); err != nil {
		return nil, err
	}
	if s.own {
		s.tell("Some repeats or sections are written out in full, so measures have new numbers.")
	}
	if len(s.bars) == 0 {
		return nil, fmt.Errorf("%s has no measures", s.p.Name)
	}
	root := xml.El("score-partwise", attr("version", "4.0"),
		xml.El("work", xml.El("work-title", strings.Trim(s.p.Name, `"`))), s.credits(), s.top())
	list := xml.El("part-list")
	root.Add(list)
	first := true
	for i, x := range s.p.Players {
		if len(s.o.Only) > 0 && !slices.Contains(s.o.Only, x.ID) {
			continue
		}
		part, err := s.part(i, x, first)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", x.ID, err)
		}
		list.Add(part.head)
		root.Add(part.body)
		first = false
	}
	if first {
		return nil, fmt.Errorf("%s has no players", s.p.Name)
	}
	return root, nil
}

func attr(name string, value any) xml.Attr { return xml.Attr{Name: name, Value: fmt.Sprint(value)} }

// credits writes who made the piece. What MusicXML has no place for goes into named remarks.
func (s *score) credits() *xml.Node {
	id := xml.El("identification")
	var creators, rights, source, more []*xml.Node
	var walk func(list []ir.Credit, inside string)
	walk = func(list []ir.Credit, inside string) {
		for _, c := range list {
			role := inside + c.Role
			switch role {
			case "composer", "arranger":
				creators = append(creators, xml.El("creator", attr("type", role), c.Text))
			case "words":
				creators = append(creators, xml.El("creator", attr("type", "lyricist"), c.Text))
			case "license":
				rights = append(rights, xml.El("rights", c.Text))
			default:
				if role == "source" && source == nil {
					source = append(source, xml.El("source", c.Text))
				} else {
					more = append(more, xml.El("miscellaneous-field", attr("name", role), c.Text))
				}
			}
			walk(c.Entries, role+": ")
		}
	}
	walk(s.p.Credits, "")
	if s.p.Language != "" {
		more = append(more, xml.El("miscellaneous-field", attr("name", "language"), s.p.Language))
	}
	id.Add(creators, rights, xml.El("encoding", xml.El("software", "Musica"),
		xml.El("supports", attr("element", "accidental"), attr("type", "yes")),
		xml.El("supports", attr("element", "beam"), attr("type", "yes"))), source)
	if more != nil {
		id.Add(xml.El("miscellaneous", more))
	}
	return id
}

// top is what is printed above the music.
func (s *score) top() []*xml.Node {
	words := func(kind, side, up, text string) *xml.Node {
		return xml.El("credit", attr("page", 1), xml.El("credit-type", kind),
			xml.El("credit-words", attr("justify", side), attr("valign", up), text))
	}
	out := []*xml.Node{words("title", "center", "top", strings.Trim(s.p.Name, `"`))}
	for _, c := range s.p.Credits {
		switch c.Role {
		case "composer":
			out = append(out, words("composer", "right", "top", c.Text))
		case "arranger":
			out = append(out, words("arranger", "right", "top", "arr. "+c.Text))
		case "words":
			out = append(out, words("lyricist", "left", "top", c.Text))
		}
	}
	return out
}

type part struct{ head, body *xml.Node }

// player is one part while it is written.
type player struct {
	*score
	id        string
	x         *ir.Player
	plays     *instrument.Instrument
	first     bool // of all parts; it carries what is for everyone
	divisions int64
	staves    int
	up        theory.Interval // from sounding to printed notes
	down      bool
	moves     bool // printed notes differ
	eight     bool // a small 8 under the clef
	signs     [][][]*sign
	ownLoud   bool // some line has loudness of its own
	loudness  func(line int) *lineLoudness
	hands     *hands.Part // nil if it is not shown
	held      map[*leaf][]held
	pedals    map[int][]ir.PedalWord // by measure

	// what was printed last
	meter, transposed string
	loud              string         // for all lines
	louder            map[int]string // for a voice, where it differs
	key               *int
	tempo             rat
	style             map[string]string // plucked or bowed, muted or open
	wedges            []wedge           // those that are open
	dashes            bool              // the line after "rit." is open
	pedal             bool              // it is down
}

func (s *score) part(i int, x *ir.Player, first bool) (*part, error) {
	t := &player{score: s, id: fmt.Sprintf("P%d", i+1), x: x, plays: x.Plays(), first: first, staves: 1, ownLoud: s.p.OwnLines(x.ID), louder: map[int]string{}, style: map[string]string{}}
	if t.plays == nil {
		t.plays = &instrument.Instrument{Name: x.Instrument}
	}
	t.loudness = ir.ByLine(s.p, x.ID, t.readLoudness)
	t.readPedal()
	list := leaves(s.p, x.ID)
	for _, l := range list {
		if l.note != nil {
			l.note = x.Played(l.note)
		}
	}
	t.transpose()
	t.split(list)
	var err error
	if t.read != nil && x.Plays() != nil {
		if t.hands, err = t.read(x.ID); err != nil {
			return nil, err
		}
		t.playing(list)
	}
	if t.signs, err = signs(s.p, list); err != nil {
		return nil, err
	}
	if err := t.divide(); err != nil {
		return nil, err
	}
	body := xml.El("part", attr("id", t.id))
	for k := range s.bars {
		body.Add(t.measure(k))
	}
	return &part{t.head(), body}, nil
}

// transpose decides how far printed notes are from those that sound.
func (t *player) transpose() {
	way, size, _ := strings.Cut(t.plays.Written, " ")
	by, ok := theory.ParseInterval(size)
	if !ok {
		return
	}
	if by.Semitones == 12 && way == "up" && t.plays.Clef == "treble" && (t.plays.Voice || t.plays.Kind == instrument.Fretted) {
		t.eight = true // guitars and tenors read a clef with an 8, which says it all
		return
	}
	if t.o.Concert && by.Semitones%12 != 0 {
		return
	}
	t.up, t.down, t.moves = by, way == "down", true
}

// fifths is the printed key at a position.
func (t *player) fifths(at rat) int {
	k := 0
	for _, x := range t.p.Timeline.Keys {
		if !at.Less(x.At) {
			k = x.Key.Fifths
		}
	}
	if t.plays.Unpitched() {
		return 0
	}
	if t.moves {
		k += t.shift()
		if k > 7 {
			k -= 12
		} else if k < -7 {
			k += 12
		}
	}
	return k
}

// shift is how many sharps the transposition adds to a key.
func (t *player) shift() int {
	c := theory.Pitch{Octave: 4}.Up(t.up, t.down, theory.Key{})
	return []int{0, 2, 4, -1, 1, 3, 5}[c.Step] + 7*c.Alter
}

// printed gives the pitch as the player reads it.
func (t *player) printed(at rat) func(theory.Pitch) theory.Pitch {
	if !t.moves {
		return func(p theory.Pitch) theory.Pitch { return p }
	}
	key := 0
	for _, x := range t.p.Timeline.Keys {
		if !at.Less(x.At) {
			key = x.Key.Fifths
		}
	}
	other := t.fifths(at) - key - t.shift() // 12 less: Gb major in place of F# major
	return func(p theory.Pitch) theory.Pitch {
		q := p.Up(t.up, t.down, theory.Key{})
		if other != 0 {
			step := 1
			if other > 0 {
				step = -1
			}
			n := q.MIDI()
			q.Step += step
			if q.Step > 6 {
				q.Step, q.Octave = 0, q.Octave+1
			} else if q.Step < 0 {
				q.Step, q.Octave = 6, q.Octave-1
			}
			q.Alter = 0
			q.Alter = n - q.MIDI()
		}
		if q.Alter > 2 || q.Alter < -2 {
			q = theory.Key{}.Spell(q.MIDI())
		}
		return q
	}
}

// split decides whether a keyboard needs two staves, and which voices go on which.
func (t *player) split(list []*leaf) {
	low, high := 127, 0
	for _, l := range list {
		if l.note != nil {
			for _, p := range l.note.Pitches {
				low, high = min(low, p.MIDI()), max(high, p.MIDI())
			}
		}
	}
	both := t.plays.Kind == instrument.Keyboard
	if t.plays.Kind == instrument.Fixed && t.plays.Low != "" { // organ, harp, marimba
		p, _, _ := theory.ParsePitch(t.plays.Low)
		both = p.MIDI() <= 41
	}
	if both && t.plays.Clef != "bass" && low < 57 && high >= 60 {
		t.staves = 2
	} else if both && high > 0 && high < 60 {
		t.plays = clone(t.plays, "bass")
	}
	if t.plays.Clef == "" {
		clef := "treble"
		if high > 0 && low+high < 116 {
			clef = "bass"
		}
		t.plays = clone(t.plays, clef)
	}
}

func clone(i *instrument.Instrument, clef string) *instrument.Instrument {
	c := *i
	c.Clef = clef
	return &c
}

// divide finds a unit of time that every note of the part is a whole number of.
func (t *player) divide() error {
	d := int64(1)
	add := func(r rat) {
		n := r.Times(4).Den()
		a, b := d, n
		for b != 0 {
			a, b = b, a%b
		}
		if d <= 1<<30 {
			d = d / a * n
		}
	}
	for _, m := range t.p.Timeline.Measures {
		add(m.Length)
	}
	for _, m := range t.signs {
		for _, v := range m {
			for _, s := range v {
				add(s.at)
				add(s.length)
			}
		}
	}
	for _, l := range t.p.Loudness {
		add(l.From)
		add(l.To)
	}
	for _, x := range t.p.Timeline.Tempos {
		add(x.At)
	}
	for _, list := range t.pedals {
		for _, x := range list {
			add(x.Into)
		}
	}
	if d > 1<<24 {
		return fmt.Errorf("the notes have too many different kinds of tuplets to print")
	}
	if d > 16383 {
		t.tell("%s has unusual tuplets, which some programs may not read.", t.x.ID)
	}
	t.divisions = d
	return nil
}

func (t *player) units(r rat) int64 { return r.Times(4 * t.divisions).Floor() }

func (t *player) name() string {
	if t.x.Label != "" {
		return t.x.Label
	}
	if t.x.Instrument != "" {
		return spaced(t.x.Instrument)
	}
	return t.x.ID
}

// spaced writes TenorSax as Tenor Sax.
func spaced(name string) string {
	var b strings.Builder
	small := false
	for _, r := range name {
		if small && unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		small = unicode.IsLower(r)
		b.WriteRune(r)
	}
	return b.String()
}

// head describes the player, also for programs that play the score.
func (t *player) head() *xml.Node {
	h := xml.El("score-part", attr("id", t.id), xml.El("part-name", t.name()))
	volume, pan := 80.0, 0.0
	if v, err := strconv.ParseFloat(strings.TrimSuffix(t.x.Volume, "%"), 64); err == nil {
		volume = 0.8 * v
	}
	if way, size, _ := strings.Cut(t.x.Pan, " "); way == "left" || way == "right" {
		v, err := strconv.ParseFloat(strings.TrimSuffix(size, "%"), 64)
		if err != nil {
			v = 100
		}
		if pan = 0.9 * v; way == "left" {
			pan = -pan
		}
	}
	program := max(1, t.plays.Midi)
	sound := func(id string, more ...any) *xml.Node {
		return xml.El("midi-instrument", attr("id", id)).Add(more...).Add(
			xml.El("volume", strconv.FormatFloat(math.Round(volume), 'f', -1, 64)), xml.El("pan", strconv.FormatFloat(math.Round(pan), 'f', -1, 64)))
	}
	if !t.plays.Unpitched() {
		id := t.id + "-I1"
		return h.Add(xml.El("score-instrument", attr("id", id), xml.El("instrument-name", t.x.Instrument)),
			sound(id, xml.El("midi-program", program)))
	}
	var sounds []*xml.Node
	for _, d := range t.plays.Drums {
		id := t.id + "-" + d
		h.Add(xml.El("score-instrument", attr("id", id), xml.El("instrument-name", d)))
		sounds = append(sounds, sound(id, xml.El("midi-channel", 10), xml.El("midi-program", program), xml.El("midi-unpitched", instrument.DrumKey(d)+1)))
	}
	return h.Add(sounds)
}

func (t *player) clef(staff int) *xml.Node {
	name := t.plays.Clef
	if t.staves == 2 {
		name = []string{"treble", "bass"}[staff-1]
	}
	c := xml.El("clef")
	if t.lines() > 1 {
		c.Add(attr("number", staff))
	}
	switch name {
	case "bass":
		c.Add(xml.El("sign", "F"), xml.El("line", 4))
	case "alto":
		c.Add(xml.El("sign", "C"), xml.El("line", 3))
	case "tenor":
		c.Add(xml.El("sign", "C"), xml.El("line", 4))
	case "percussion":
		c.Add(xml.El("sign", "percussion"))
	default:
		c.Add(xml.El("sign", "G"), xml.El("line", 2))
	}
	if t.eight {
		c.Add(xml.El("clef-octave-change", -1))
	}
	return c
}

func (t *player) measure(k int) *xml.Node {
	b := t.bars[k]
	m := t.p.Timeline.Measures[b.measure]
	t.number = m.Number
	number := m.Number
	if t.own {
		number = k + 1
	}
	out := xml.El("measure", attr("number", number))
	if m.Length.Less(m.Meter.Length()) {
		out.Add(attr("implicit", "yes"))
	}
	if b.begin || b.ending != nil {
		line := xml.El("barline", attr("location", "left"))
		if b.begin {
			line.Add(xml.El("bar-style", "heavy-light"))
		}
		if b.ending != nil {
			line.Add(xml.El("ending", attr("number", times(b.ending)), attr("type", "start"), times(b.ending)+"."))
		}
		if b.begin {
			line.Add(xml.El("repeat", attr("direction", "forward")))
		}
		out.Add(line)
	}
	out.Add(t.attributes(k, m))

	voices := t.signs[b.measure]
	staff := t.staffs(voices)
	printed := t.printed(m.Start)
	for n := 1; n <= t.staves; n++ {
		var all []*sign
		for v, list := range voices {
			if staff[v] == n {
				all = append(all, list...)
			}
		}
		accidentals(all, t.fifths(m.Start), printed)
	}
	numbers := t.numbers(voices, staff)
	todo := t.directions(k, m, voices, staff, numbers)
	written := false
	voice := func(list []*sign, n, number int) {
		if written {
			out.Add(xml.El("backup", xml.El("duration", t.units(m.Length))))
		}
		for _, x := range list {
			for len(todo) > 0 && !x.at.Less(todo[0].at) {
				out.Add(t.direction(todo[0], x.at))
				todo = todo[1:]
			}
			out.Add(t.note(x, number, n, printed))
		}
		for _, d := range todo {
			out.Add(t.direction(d, m.Length))
		}
		todo, written = nil, true
	}
	silent := []*sign{{leaf: &leaf{}, length: m.Length, scale: timing.R(1, 1), whole: true}}
	for n := 1; n <= t.staves; n++ {
		found := false
		for v, list := range voices {
			if staff[v] == n {
				if !beamed(list) {
					beam(list, m)
				}
				voice(list, n, numbers[v])
				found = true
			}
		}
		if !found {
			voice(silent, n, (n-1)*4+1)
		}
	}
	if t.tab() {
		if len(voices) == 0 {
			voices = [][]*sign{silent}
		}
		for v, list := range voices {
			out.Add(xml.El("backup", xml.El("duration", t.units(m.Length))))
			for _, x := range list {
				out.Add(t.fret(x, 4*t.staves+1+v, printed))
			}
		}
	}

	if b.again > 0 || b.closes != nil || k == len(t.bars)-1 {
		line := xml.El("barline", attr("location", "right"))
		if b.again > 0 || k == len(t.bars)-1 {
			line.Add(xml.El("bar-style", "light-heavy"))
		}
		if b.closes != nil {
			kind := "stop"
			if b.last {
				kind = "discontinue"
			}
			line.Add(xml.El("ending", attr("number", times(b.closes)), attr("type", kind)))
		}
		if b.again > 0 {
			line.Add(xml.El("repeat", attr("direction", "backward"), attr("times", b.again)))
		}
		out.Add(line)
	}
	return out
}

// numbers gives each line its voice in the file. Voice 1 stands for the whole player when the
// file is read again, so a line with loudness of its own, other than the top line, has another.
func (t *player) numbers(voices [][]*sign, staff []int) []int {
	out, used := make([]int, len(voices)), map[int]int{}
	for v, list := range voices {
		n := staff[v]
		if t.ownLoud && n == 1 && used[n] == 0 && len(list) > 0 && list[0].own > 0 {
			used[n]++
		}
		out[v] = (n-1)*4 + 1 + used[n]
		used[n]++
	}
	return out
}

// beamed reports whether a measure that is printed twice has its beams already.
func beamed(list []*sign) bool {
	return slices.ContainsFunc(list, func(s *sign) bool { return s.beams != nil })
}

func times(list []int) string {
	var out []string
	for _, n := range list {
		out = append(out, strconv.Itoa(n))
	}
	return strings.Join(out, ", ")
}

// staffs gives each voice a staff. The hands on a keyboard follow the same rule.
func (t *player) staffs(voices [][]*sign) []int {
	middle := make([]float64, len(voices)) // the height of each voice
	for v, list := range voices {
		sum, count := 0, 0
		for _, s := range list {
			if s.note != nil {
				for _, p := range s.note.Pitches {
					sum += p.MIDI()
					count++
				}
			}
		}
		if count > 0 {
			middle[v] = float64(sum) / float64(count)
		}
	}
	if t.staves == 2 {
		return hands.Staffs(middle)
	}
	return slices.Repeat([]int{1}, len(voices))
}

func (t *player) attributes(k int, m ir.Measure) *xml.Node {
	a := xml.El("attributes")
	if k == 0 {
		a.Add(xml.El("divisions", t.divisions))
	}
	if f := t.fifths(m.Start); t.key == nil || *t.key != f {
		mode := "" // no key was written
		for _, x := range t.p.Timeline.Keys {
			if !m.Start.Less(x.At) && x.Key.Minor {
				mode = "minor"
			} else if !m.Start.Less(x.At) {
				mode = "major"
			}
		}
		key := xml.El("key", xml.El("fifths", f))
		if mode != "" {
			key.Add(xml.El("mode", mode))
		}
		a.Add(key)
		t.key = &f
	}
	if now := m.Meter.String(); now != t.meter {
		a.Add(xml.El("time", xml.El("beats", m.Meter.Beats), xml.El("beat-type", m.Meter.Unit)))
		t.meter = now
	}
	if k == 0 {
		if n := t.lines(); n > 1 {
			a.Add(xml.El("staves", n))
		}
		for n := 1; n <= t.staves; n++ {
			a.Add(t.clef(n))
		}
		if t.tab() {
			a.Add(t.tabClef(), t.strung())
		}
	}
	if t.moves {
		// It says how to come from the printed note to the one that sounds.
		c := theory.Pitch{Octave: 4}
		q := t.printed(m.Start)(c)
		half := c.MIDI() - q.MIDI()
		octaves := half / 12
		steps := c.Step - q.Step + 7*(c.Octave-q.Octave) - 7*octaves
		if now := fmt.Sprint(half, steps); now != t.transposed {
			x := xml.El("transpose", xml.El("diatonic", steps), xml.El("chromatic", half-12*octaves))
			if octaves != 0 {
				x.Add(xml.El("octave-change", octaves))
			}
			a.Add(x)
			t.transposed = now
		}
	}
	if len(a.Kids) == 0 {
		return nil
	}
	return a
}
