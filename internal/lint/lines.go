package lint

import (
	"fmt"
	"slices"
	"sort"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// These rules look at more than one player, or at taste. They are off until muse.toml asks.

// sounding are the notes of a player that has one at a time.
type sounding struct {
	c     *checker
	notes []ir.Event
}

// at finds the note at a time, or nil in a rest.
func (s *sounding) at(t timing.Rat) *ir.Event {
	i := sort.Search(len(s.notes), func(i int) bool { return t.Less(s.notes[i].At) }) - 1
	if i < 0 || !t.Less(s.notes[i].At.Add(s.notes[i].Length)) {
		return nil
	}
	return &s.notes[i]
}

func key(e *ir.Event) int { return e.Note.Pitches[0].MIDI() }

// single collects the players whose notes make one line.
func single(all []*checker) (out []*sounding) {
	for _, c := range all {
		s := &sounding{c: c}
		alone := true
		var end timing.Rat
		for _, e := range c.events {
			if len(e.Note.Pitches) == 0 {
				continue
			}
			if len(e.Note.Pitches) > 1 || e.At.Less(end) {
				alone = false
				break
			}
			end = e.At.Add(e.Length)
			s.notes = append(s.notes, e)
		}
		if alone && len(s.notes) > 0 {
			out = append(out, s)
		}
	}
	return out
}

func theoryRules(p *ir.Piece, all []*checker) {
	lines := single(all)
	for i, a := range lines {
		for _, b := range lines[i+1:] {
			parallels(a, b)
		}
		if a.c.inst.Voice {
			leaps(a)
		}
	}
	crossings(lines)
	for _, c := range all {
		outOfKey(p, c)
	}
}

// Parallel is a place where two lines move in the same direction and stay a fifth, an octave or
// nothing apart.
type Parallel struct {
	Name           string // fifths, octaves or unison
	A0, B0, A1, B1 *ir.Event
}

// Parallels finds the places where two lines move in fifths or octaves. When they keep doing so,
// one doubles the other on purpose, and there is no place. Each line has one note at a time, in
// order.
func Parallels(one, two []ir.Event) (out []Parallel) {
	a, b := &sounding{notes: one}, &sounding{notes: two}
	var times []timing.Rat
	for _, s := range []*sounding{a, b} {
		for _, e := range s.notes {
			times = append(times, e.At)
		}
	}
	slices.SortFunc(times, timing.Rat.Cmp)
	times = slices.CompactFunc(times, func(x, y timing.Rat) bool { return x.Cmp(y) == 0 })
	var run []Parallel
	flush := func() {
		if len(run) > 0 && len(run) <= 2 {
			out = append(out, run[0])
		}
		run = nil
	}
	var x0, y0 *ir.Event
	for _, t := range times {
		x, y := a.at(t), b.at(t)
		if x == nil || y == nil {
			flush()
			x0, y0 = nil, nil
			continue
		}
		if x0 != nil && y0 != nil {
			dx, dy := key(x)-key(x0), key(y)-key(y0)
			was, is := key(x0)-key(y0), key(x)-key(y)
			size := max(is, -is) % 12
			switch {
			case dx == 0 && dy == 0:
				continue
			case dx*dy > 0 && was == is && (size == 0 || size == 7):
				name := "fifths"
				if size == 0 {
					name = "octaves"
				}
				if is == 0 {
					name = "unison"
				}
				run = append(run, Parallel{name, x0, y0, x, y})
			default:
				flush()
			}
		}
		x0, y0 = x, y
	}
	flush()
	return out
}

func parallels(a, b *sounding) {
	for _, x := range Parallels(a.notes, b.notes) {
		a.c.report("T101", *x.A1, Hint, x.Says(a.c.player, b.c.player), "Move one of them in the other direction.", "")
	}
}

// Says describes the place in words.
func (x Parallel) Says(a, b *ir.Player) string {
	return fmt.Sprintf("%s and %s move in parallel %s: %s and %s, then %s and %s.", Called(a), Called(b), x.Name,
		x.A0.Note.Pitches[0], x.B0.Note.Pitches[0], x.A1.Note.Pitches[0], x.B1.Note.Pitches[0])
}

func leaps(s *sounding) {
	for i := 1; i < len(s.notes); i++ {
		x, y := &s.notes[i-1], &s.notes[i]
		if x.At.Add(x.Length).Cmp(y.At) != 0 {
			continue
		}
		if d := key(y) - key(x); d > 12 || d < -12 {
			s.c.report("T103", *y, Hint, fmt.Sprintf("The leap from %s to %s is wider than an octave, which is hard to sing.", x.Note.Pitches[0], y.Note.Pitches[0]), "Use a note between them, or another octave.", "")
		}
	}
}

// crossings finds a high voice below a lower one.
func crossings(lines []*sounding) {
	var voices []*sounding
	low := func(s *sounding) int {
		p, _, _ := theory.ParsePitch(s.c.inst.Low)
		return p.MIDI()
	}
	for _, s := range lines {
		if s.c.inst.Voice {
			voices = append(voices, s)
		}
	}
	slices.SortStableFunc(voices, func(a, b *sounding) int { return low(b) - low(a) })
	for i := 1; i < len(voices); i++ {
		a, b := voices[i-1], voices[i]
		if low(a) == low(b) {
			continue
		}
		crossed := false
		for j := range a.notes {
			x := &a.notes[j]
			y := b.at(x.At)
			now := y != nil && key(x) < key(y)
			if now && !crossed {
				a.c.report("T104", *x, Hint, fmt.Sprintf("%s is below %s here: %s under %s.", a.c.called(), b.c.called(), x.Note.Pitches[0], y.Note.Pitches[0]), "Exchange their notes, unless the crossing is meant.", "")
			}
			crossed = now
		}
	}
}

func outOfKey(p *ir.Piece, c *checker) {
	keys := p.Timeline.Keys
	for _, e := range c.events {
		i := sort.Search(len(keys), func(i int) bool { return e.At.Less(keys[i].At) }) - 1
		if i < 0 {
			continue
		}
		k := keys[i].Key
		for _, q := range e.Note.Pitches {
			if k.Has(q) {
				continue
			}
			c.report("T102", e, Hint, fmt.Sprintf("%s does not belong to %s.", q.Class(), k), "Keep it if you like the sound.", "")
		}
	}
}

// low are keys below which close notes blur: C3.
const low = 48

// crowded finds chords that are close together in the bass, whoever plays them.
func crowded(all []*checker) {
	type struck struct {
		c *checker
		e ir.Event
		t theory.Pitch
	}
	at := map[timing.Rat][]struck{}
	for _, c := range all {
		if c.inst.Kind == instrument.Kit {
			continue
		}
		for _, e := range c.events {
			for _, q := range e.Note.Pitches {
				if q.MIDI() < low {
					at[e.At] = append(at[e.At], struck{c, e, q})
				}
			}
		}
	}
	var times []timing.Rat
	for t := range at {
		times = append(times, t)
	}
	slices.SortFunc(times, timing.Rat.Cmp)
	last := -1
	for _, t := range times {
		list := at[t]
		slices.SortStableFunc(list, func(a, b struck) int { return a.t.MIDI() - b.t.MIDI() })
		for i := 1; i < len(list); i++ {
			d := list[i].t.MIDI() - list[i-1].t.MIDI()
			m := list[i].c.p.At(t)
			if d == 0 || d > 4 || m == last { // once in a measure is enough
				continue
			}
			last = m
			list[i].c.report("A101", list[i].e, Hint, fmt.Sprintf("%s and %s are close together and very low, which can sound unclear.", list[i-1].t, list[i].t), "Move the upper one up by an octave.", "")
		}
	}
}
