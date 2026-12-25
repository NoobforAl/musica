package importer

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"musicalang/internal/instrument"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Grids are the shortest notes that a MIDI file can be rounded to.
var Grids = []string{"quarter", "eighth", "sixteenth", "thirtysecond"}

// key is a note as it was played, in ticks.
type key struct {
	from, to int64
	midi     int
}

// track is the music of one channel in one track.
type track struct {
	name    string
	program int
	channel int
	keys    []key
}

type tempoAt struct {
	at    int64
	tempo float64
}

type meterAt struct {
	at    int64
	meter timing.Meter
}

type played struct {
	ticks  int64 // for a quarter note
	tracks []*track
	tempos []tempoAt
	meters []meterAt
	key    string
	fifths theory.Key
	title  string
	end    int64
}

var errMIDI = errors.New("this MIDI file is damaged")

const (
	maxNotes  = 500_000
	maxTicks  = 1 << 44
	maxBars   = 20_000 // about ten hours
	maxVoices = 4      // of one player
	finer     = 8      // makes a thirtysecond a whole number of ticks in every file
)

// Guessed is the first note of every import from MIDI.
const Guessed = "A MIDI file only says when keys go down and up. Musica guessed the lengths, sharps and flats, so please check them."

// MIDI reads a MIDI file. It holds when keys go down and up, but no note lengths, voices or
// spelling, so those are guessed. grid is the shortest note to round to; "" means sixteenth.
func MIDI(data []byte, grid string) (out *Result, err error) {
	defer calm(&err)
	if grid == "" {
		grid = "sixteenth"
	}
	i := slices.Index(Grids, grid)
	if i < 0 {
		return nil, fmt.Errorf("the grid can be %s", strings.Join(Grids, ", "))
	}
	m, err := listen(data)
	if err != nil {
		return nil, err
	}
	s := &song{title: m.title}
	bars := m.bars(s)
	straight := int64(1) << i // steps in a quarter
	parts := 0
	for _, t := range m.tracks {
		if len(t.keys) > 0 {
			parts++
		}
	}
	if parts > maxParts {
		return nil, errMany
	}
	// Before the notes are cut at every measure.
	if err := s.fits(func(int) int { return parts * maxVoices }); err != nil {
		return nil, err
	}
	for _, t := range m.tracks {
		if len(t.keys) > 0 {
			s.parts = append(s.parts, m.part(s, t, bars, straight))
		}
	}
	s.notes = append([]string{Guessed}, s.notes...)
	s.told[s.notes[0]] = 1
	return finish(s)
}

// chunk reads the bytes of a file one after the other. After the end it gives zeros.
type chunk struct {
	b   []byte
	bad bool
}

func (c *chunk) take(n int) []byte {
	if n < 0 || n > len(c.b) {
		c.bad = true
		c.b = nil
		return nil
	}
	out := c.b[:n]
	c.b = c.b[n:]
	return out
}

func (c *chunk) number(n int) (v int64) {
	for _, b := range c.take(n) {
		v = v<<8 | int64(b)
	}
	return v
}

// long is a number of up to four bytes, seven bits in each.
func (c *chunk) long() (v int64) {
	for range 4 {
		b := c.number(1)
		v = v<<7 | b&0x7f
		if b < 0x80 {
			return v
		}
	}
	c.bad = true
	return 0
}

// listen reads the bytes of a MIDI file.
func listen(data []byte) (*played, error) {
	if bytes.HasPrefix(data, []byte("RIFF")) { // MIDI inside another kind of file
		if i := bytes.Index(data, []byte("MThd")); i > 0 {
			data = data[i:]
		}
	}
	c := &chunk{b: data}
	if string(c.take(4)) != "MThd" {
		return nil, errors.New("this is not a MIDI file")
	}
	h := &chunk{b: c.take(int(c.number(4)))}
	kind := h.number(2)
	_ = h.number(2)
	m := &played{ticks: h.number(2)}
	if h.bad || kind > 1 {
		return nil, errors.New("this kind of MIDI file is not supported: it holds several songs or is damaged")
	}
	if m.ticks == 0 || m.ticks >= 0x8000 {
		return nil, errors.New("this MIDI file counts seconds in place of beats, so it has no measures")
	}
	m.ticks *= finer
	count := 0
	for !c.bad && len(c.b) >= 8 {
		name := string(c.take(4))
		size := int(c.number(4))
		t := &chunk{b: c.take(min(size, len(c.b)))}
		if name != "MTrk" {
			continue
		}
		if err := m.track(t, &count, len(m.tracks) == 0); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(m.tempos, func(a, b tempoAt) int { return cmp.Compare(a.at, b.at) })
	slices.SortStableFunc(m.meters, func(a, b meterAt) int { return cmp.Compare(a.at, b.at) })
	if count == 0 {
		return nil, errors.New("there are no notes in this file")
	}
	return m, nil
}

func (m *played) track(c *chunk, count *int, first bool) error {
	var at int64
	var status byte
	name := ""
	channels := map[int]*track{}
	programs := map[int]int{}
	open := map[[2]int][]int{} // the keys that are down: places in the list
	for !c.bad && len(c.b) > 0 {
		at += c.long() * finer
		if at > maxTicks {
			return errMIDI
		}
		if c.bad || len(c.b) == 0 {
			break
		}
		if c.b[0] >= 0x80 {
			status = c.take(1)[0]
		}
		channel := int(status & 0x0f)
		switch {
		case status == 0xff:
			kind := c.number(1)
			text := c.take(int(c.long()))
			m.meta(kind, text, at, &name)
			status = 0
			if kind == 0x2f {
				c.b = nil
			}
		case status == 0xf0 || status == 0xf7:
			c.take(int(c.long()))
			status = 0
		case status < 0x80 || status > 0xf0:
			return errMIDI
		case status>>4 == 0xc:
			programs[channel] = int(c.number(1)&0x7f) + 1
			if t := channels[channel]; t != nil && len(t.keys) == 0 {
				t.program = programs[channel]
			}
		case status>>4 == 0xd:
			c.take(1)
		default:
			k, v := int(c.number(1)&0x7f), c.number(1)
			if status>>4 != 8 && status>>4 != 9 || c.bad {
				continue
			}
			id := [2]int{channel, k}
			t := channels[channel]
			if status>>4 == 9 && v > 0 {
				if t == nil {
					t = &track{channel: channel, program: programs[channel]}
					channels[channel] = t
				}
				if *count++; *count > maxNotes {
					return errors.New("this file has too many notes")
				}
				open[id] = append(open[id], len(t.keys))
				t.keys = append(t.keys, key{at, at, k})
			} else if list := open[id]; len(list) > 0 {
				t.keys[list[0]].to = at
				open[id] = list[1:]
			}
			m.end = max(m.end, at)
		}
	}
	for channel := range 16 {
		if t := channels[channel]; t != nil {
			t.name = name
			m.tracks = append(m.tracks, t)
		}
	}
	if name != "" && len(channels) == 0 && first && m.title == "" {
		m.title = name
	}
	return nil
}

func (m *played) meta(kind int64, b []byte, at int64, name *string) {
	switch kind {
	case 0x03:
		if *name == "" {
			*name = readable(b)
		}
	case 0x51:
		if c := (&chunk{b: b}).number(3); c > 0 {
			m.tempos = append(m.tempos, tempoAt{at, 6e7 / float64(c)})
		}
	case 0x58:
		if len(b) >= 2 && b[0] > 0 && b[1] <= 5 {
			m.meters = append(m.meters, meterAt{at, timing.Meter{Beats: int64(b[0]), Unit: 1 << b[1]}})
		}
	case 0x59:
		if len(b) >= 2 && m.key == "" {
			f := int(int8(b[0]))
			if f < -7 || f > 7 {
				return
			}
			names, word := majors, " major"
			if b[1] == 1 {
				names, word = minors, " minor"
			}
			tonic, _, _ := theory.ParsePitch(names[f+7])
			m.fifths = theory.NewKey(tonic, b[1] == 1)
			m.key = names[f+7] + word
		}
	}
}

// readable reads text in UTF-8, or in the old alphabet that many files use.
func readable(b []byte) string {
	b = b[:min(len(b), 200)]
	if utf8.Valid(b) {
		return strings.TrimSpace(string(b))
	}
	var s strings.Builder
	for _, c := range b {
		s.WriteRune(rune(c))
	}
	return strings.TrimSpace(s.String())
}

// bars makes the measures. It returns where each begins, in ticks.
func (m *played) bars(s *song) (starts []int64) {
	meter := timing.Meter{Beats: 4, Unit: 4}
	s.told = map[string]int{}
	next, tempo := 0, 0
	now := 0.0
	for at := int64(0); at < m.end || len(starts) == 0; {
		for next < len(m.meters) && m.meters[next].at <= at {
			meter = m.meters[next].meter
			if m.meters[next].at < at {
				s.tell("the meter changes inside a measure, which Musica does not have. It changes at the next one.", len(starts))
			}
			next++
		}
		b := &measure{meter: meter, length: meter.Length()}
		long := m.ticks * 4 * meter.Beats / meter.Unit
		// The closest tempo to the start of the measure. MIDI files often change it all the
		// time, like a person; small changes are left out.
		for ; tempo < len(m.tempos) && m.tempos[tempo].at < at+long/2; tempo++ {
			t := math.Round(m.tempos[tempo].tempo)
			if t >= 5 && t <= 900 && math.Abs(t-now) > now*0.04 {
				b.tempo = timing.R(int64(t), 1)
				now = t
			}
		}
		starts = append(starts, at)
		s.measures = append(s.measures, b)
		at += long
		if len(starts) >= maxBars {
			s.tell("the file is too long, so only the beginning is here.", 0)
			break
		}
	}
	s.measures[0].key = m.key
	return starts
}

// step is a place in the piece: a measure and a position in it.
type step struct {
	bar int
	at  rat
}

func (a step) cmp(b step) int {
	if a.bar != b.bar {
		return a.bar - b.bar
	}
	return a.at.Cmp(b.at)
}

// part rounds the notes of a track and puts them into voices.
func (m *played) part(s *song, t *track, bars []int64, straight int64) *part {
	p := &part{label: t.name, drums: t.channel == 9}
	want := map[int]bool{}
	for _, k := range t.keys {
		want[k.midi] = true
	}
	var names map[int]string
	if p.drums {
		p.instrument, names = drums(want)
	} else {
		p.instrument = known(t.name)
		if by := program(t.program); by != "" && (p.instrument == "" || t.program > 1 && !family(p.instrument, by)) {
			p.instrument = by
		}
		if i := instrument.Built[p.instrument]; i == nil || i.Unpitched() {
			p.instrument = "Piano"
		}
	}

	// Each quarter is even or in three. The notes that begin in it decide.
	quarters := map[int64][]int64{}
	bar := func(at int64) int {
		i, exact := slices.BinarySearch(bars, at)
		if !exact {
			i--
		}
		return max(0, i)
	}
	beat := func(at int64) (i int, n int64) { i = bar(at); return i, (at - bars[i]) / m.ticks }
	for _, k := range t.keys {
		i, n := beat(k.from)
		id := bars[i] + n*m.ticks
		quarters[id] = append(quarters[id], k.from-id)
	}
	three := map[int64]bool{}
	for id, list := range quarters {
		three[id] = m.swings(list, straight)
	}
	round := func(at int64) step {
		i, n := beat(at)
		id := bars[i] + n*m.ticks
		parts := straight
		if three[id] {
			parts = 3
			if straight >= 4 && slices.ContainsFunc(quarters[id], func(x int64) bool { return far(x, m.ticks, 3) > m.ticks/12 }) {
				parts = 6
			}
		}
		k := (2*(at-id)*parts + m.ticks) / (2 * m.ticks)
		x := step{i, timing.R(n, 4).Add(timing.R(k, 4*parts))}
		if l := s.measures[i].length; !x.at.Less(l) {
			x = step{i + 1, rat{}}
		}
		return x
	}

	// Notes that begin together make a chord if they also end together.
	type sound struct {
		from, to step
		keys     []int
	}
	var list []*sound
	for _, k := range t.keys {
		from, to := round(k.from), round(max(k.to, k.from+1))
		if from.bar >= len(s.measures) {
			continue
		}
		if to.cmp(from) <= 0 { // very short: until the next step
			to = step{from.bar, from.at.Add(timing.R(1, 4*straight))}
			if i, n := beat(k.from); three[bars[i]+n*m.ticks] {
				to = step{from.bar, from.at.Add(timing.R(1, 12))}
			}
			if l := s.measures[from.bar].length; !to.at.Less(l) {
				to = step{from.bar + 1, rat{}}
			}
		}
		list = append(list, &sound{from, to, []int{k.midi}})
	}
	slices.SortStableFunc(list, func(a, b *sound) int {
		if c := a.from.cmp(b.from); c != 0 {
			return c
		}
		return b.keys[0] - a.keys[0]
	})
	// People let go early. If the next note comes soon after, the note lasts until then.
	starts := make([]step, 0, len(list))
	for _, x := range list {
		starts = append(starts, x.from)
	}
	begin := []rat{{}}
	for _, b := range s.measures {
		begin = append(begin, begin[len(begin)-1].Add(b.length))
	}
	width := func(a, b step) rat {
		return begin[b.bar].Add(b.at).Sub(begin[a.bar]).Sub(a.at)
	}
	for i, x := range list {
		k := i
		for k < len(starts) && starts[k].cmp(x.from) <= 0 {
			k++
		}
		// The end of its last quarter, if it nearly reaches it.
		if full := (step{x.to.bar, timing.R(-x.to.at.Times(-4).Floor(), 4)}); x.to.bar < len(s.measures) && x.to.at.Times(4).Den() != 1 &&
			full.at.Cmp(s.measures[x.to.bar].length) <= 0 && (k == len(starts) || full.cmp(starts[k]) <= 0) &&
			!width(x.from, x.to).Times(4).Less(width(x.from, full).Times(3)) {
			if x.to = full; full.at.Cmp(s.measures[full.bar].length) == 0 {
				x.to = step{full.bar + 1, rat{}}
			}
		}
		if k == len(starts) || starts[k].cmp(x.to) <= 0 {
			continue
		}
		whole, own := width(x.from, starts[k]), width(x.from, x.to)
		if p.drums && whole.Cmp(timing.R(1, 4)) <= 0 || !own.Times(2).Less(whole) && whole.Cmp(timing.R(1, 2)) <= 0 {
			x.to = starts[k]
		}
	}
	var joined []*sound
	for _, x := range list {
		last := len(joined) - 1
		// Two hands can strike together, so a chord is not wider than one hand.
		if !p.drums && last >= 0 && joined[last].from == x.from && joined[last].to == x.to && joined[last].keys[0]-x.keys[0] <= 14 {
			if !slices.Contains(joined[last].keys, x.keys[0]) {
				joined[last].keys = append(joined[last].keys, x.keys[0])
			}
			continue
		}
		joined = append(joined, x)
	}

	p.music = make([][]*voice, len(s.measures))
	var ends []step // of each voice, and its last key
	var lasts []int
	most, hands := maxVoices, 1
	if i := instrument.Built[p.instrument]; i != nil && i.Kind == instrument.Wind {
		most = 2
	} else if i != nil && (i.Kind == instrument.Keyboard || i.Kind == instrument.Fixed) {
		hands = 2
	}
	for _, x := range joined {
		// The free voice whose last note is closest. Far away is another hand.
		v, near := -1, 1000
		for i, e := range ends {
			d := lasts[i] - x.keys[0]
			if d = max(d, -d); e.cmp(x.from) <= 0 && d < near {
				v, near = i, d
			}
		}
		if (v < 0 || near > 16 && len(ends) < hands) && len(ends) < most {
			v = len(ends)
			ends, lasts = append(ends, step{}), append(lasts, 0)
		}
		if v < 0 {
			s.tell("too many notes sound together for one player, so some are left out.", x.from.bar+1)
			continue
		}
		ends[v], lasts[v] = x.to, x.keys[0]
		n := &note{}
		slices.Sort(x.keys)
		if p.drums {
			n.drum = names[x.keys[0]]
		} else {
			for _, k := range x.keys {
				if q := m.fifths.Spell(k); q.Octave >= 0 && q.Octave <= 9 {
					n.pitches = append(n.pitches, q)
				}
			}
			if n.pitches == nil {
				continue
			}
		}
		m.place(s, p, fmt.Sprint(v), n, x.from, x.to)
	}
	for _, voices := range p.music {
		slices.SortFunc(voices, func(a, b *voice) int { return strings.Compare(a.name, b.name) })
	}
	return p
}

// family reports whether two instruments belong together, so that a name such as "Violin 2"
// is trusted more than a program that is only similar.
func family(a, b string) bool {
	x, y := instrument.Built[a], instrument.Built[b]
	return x != nil && y != nil && (x.Kind == y.Kind || x.Voice)
}

// far is the distance from a place in a quarter to the nearest of some equal parts.
func far(x, ticks, parts int64) int64 {
	k := (2*x*parts + ticks) / (2 * ticks)
	d := x - k*ticks/parts
	return max(d, -d)
}

// swings reports whether the notes in a quarter fit three parts better than even ones.
func (m *played) swings(list []int64, straight int64) bool {
	var even, three int64
	inside := false
	for _, x := range list {
		even += far(x, m.ticks, straight)
		three += min(far(x, m.ticks, 3), far(x, m.ticks, 6)+m.ticks/24)
		inside = inside || far(x, m.ticks, 1) > m.ticks/8
	}
	return inside && three+int64(len(list))*m.ticks/60 < even
}

// place cuts a note at the ends of measures, and into lengths that can be written, and ties
// the pieces together.
func (m *played) place(s *song, p *part, name string, n *note, from, to step) {
	var last *note
	add := func(bar int, at, length rat) {
		x := *n
		x.at, x.length = at, length
		x.pitches = slices.Clone(n.pitches)
		if last != nil && n.drum == "" {
			last.tie, x.tied = true, true
		} else if last != nil {
			return // a drum has no long notes
		}
		last = &x
		var v *voice
		for _, w := range p.music[bar] {
			if w.name == name {
				v = w
			}
		}
		if v == nil {
			v = &voice{name: name}
			p.music[bar] = append(p.music[bar], v)
		}
		v.items = append(v.items, last)
	}
	for bar := from.bar; bar <= to.bar && bar < len(s.measures); bar++ {
		at, end := rat{}, s.measures[bar].length
		if bar == from.bar {
			at = from.at
		}
		if bar == to.bar {
			end = to.at
		}
		for at.Less(end) {
			until := end
			// A part of a triplet ends with its quarter.
			next, whole := timing.R(at.Times(4).Floor()+1, 4), timing.R(end.Times(4).Floor(), 4)
			if next.Less(until) && !even(at) {
				until = next
			} else if at.Less(whole) && whole.Less(end) && !even(end) {
				until = whole
			}
			length := until.Sub(at)
			if word(length) == "" && length.Times(32).Den() == 1 {
				for _, w := range lengths {
					if !length.Less(w.is) {
						length = w.is
						break
					}
				}
			}
			add(bar, at, length)
			at = at.Add(length)
		}
	}
}
