package hands

import (
	"cmp"
	"math"
	"slices"

	"musicalang/internal/instrument"
	"musicalang/internal/theory"
)

// The search is kept small, so that a long piece on an instrument with many strings also ends.
const (
	mostLines  = 24        // no instrument has more strings
	mostShapes = 36        // ways to hold the notes of one step
	mostHands  = 20        // hands that are followed from step to step
	mostTries  = 6_000     // for one chord
	allTries   = 2_000_000 // for one part; after that each chord gets only a few
	fewTries   = 300
	anywhere   = -100 // the place of a hand that presses nothing
)

// digit is a finger, and how far above the place of the hand it presses, in semitones.
type digit struct{ finger, lo, hi int }

// frame is one way to put the hand on the neck. Place 0 is the first position.
type frame struct {
	digits   []digit
	from, to int     // the places where it is used
	back, up int     // how far the first and the other fingers can stretch
	extra    float64 // what it costs to use it
}

func frames(inst *instrument.Instrument, open []int, last int) []frame {
	fifths := len(open) > 1
	for i := range open[1:] {
		fifths = fifths && open[i+1]-open[i] == 7
	}
	low := slices.Min(open)
	// High on the neck of a cello or a contrabass, the thumb lies on the strings too.
	thumb := frame{digits: []digit{{5, 0, 0}, {1, 1, 2}, {2, 3, 4}, {3, 5, 6}}, from: 10, to: last, up: 1, extra: 1}
	switch {
	case inst.Kind == instrument.Bowed && low < 33:
		return []frame{{digits: []digit{{1, 2, 2}, {2, 3, 3}, {4, 4, 4}}, from: -1, to: 8}, thumb}
	case inst.Kind == instrument.Bowed && low < 45:
		return []frame{{digits: []digit{{1, 2, 2}, {2, 3, 3}, {3, 4, 4}, {4, 5, 5}}, from: -1, to: 7, back: 1, up: 1}, thumb}
	case inst.Kind == instrument.Bowed || fifths && low >= 48: // a mandolin is fingered like a violin
		return []frame{{digits: []digit{{1, 1, 2}, {2, 3, 4}, {3, 5, 6}, {4, 7, 7}}, to: last, up: 1}}
	}
	return []frame{{digits: []digit{{1, 1, 1}, {2, 2, 2}, {3, 3, 3}, {4, 4, 4}}, to: last, up: 1}}
}

// stretch is how far a finger reaches above its own frets, which get narrower towards the body.
func (f *frame) stretch(place int) int {
	if place >= 8 && f.up > 0 {
		return f.up + 1
	}
	return f.up
}

// want is a note to play. Voices that share a note play it once.
type want struct {
	key     int
	line    int     // the string that the composer chose, from the first in Open, or -1
	length  float64 // in whole notes
	touches []int
}

// spot is a note on a string.
type spot struct {
	note, line, fret, finger int
}

// shape is one way to play all notes of a step.
type shape struct {
	spots []spot
	lost  []spot // notes that do not fit; line is -1 if there is no string for them
	place int    // of the hand
	cost  float64
	hold  int // shapes that belong to one held chord have the same number; 0 is none
}

type neck struct {
	open    []int
	last    int // the highest fret, or the same in semitones on a violin
	fretted bool
	chords  bool // the known shapes of guitar chords fit
	frames  []frame
	found   map[string][]*shape
	left    int
}

func newNeck(inst *instrument.Instrument) *neck {
	open := openKeys(inst.Open)
	open = open[:min(len(open), mostLines)]
	last := inst.Frets
	if last == 0 {
		last = 24
		if high, _, ok := theory.ParsePitch(inst.High); ok {
			last = max(last, high.MIDI()-slices.Max(open))
		}
	}
	return &neck{
		open: open, last: last, fretted: inst.Kind == instrument.Fretted && inst.Frets > 0,
		chords: inst.ChordShapes(), frames: frames(inst, open, last), found: map[string][]*shape{}, left: allTries,
	}
}

func (n *neck) has(key, line int) bool {
	return line >= 0 && line < len(n.open) && key >= n.open[line] && key-n.open[line] <= n.last
}

// wants collects the notes of a step that some string has.
func (n *neck) wants(s *Step) (out []want) {
	taken := map[int]bool{}
	for i, t := range s.Touches {
		line := -1
		if t.String > 0 && n.has(t.Key, len(n.open)-t.String) {
			line = len(n.open) - t.String
		}
		same := slices.IndexFunc(out, func(w want) bool {
			return w.key == t.Key && (w.line == line || w.line < 0 || line < 0)
		})
		if line >= 0 && taken[line] && (same < 0 || out[same].line != line) {
			line = -1 // the string has only one note at a time
		}
		if same >= 0 {
			out[same].touches = append(out[same].touches, i)
			out[same].length = max(out[same].length, t.Length)
			if line >= 0 {
				out[same].line, taken[line] = line, true
			}
			continue
		}
		able := false
		for l := range n.open {
			able = able || n.has(t.Key, l)
		}
		if able {
			out = append(out, want{t.Key, line, t.Length, []int{i}})
			if line >= 0 {
				taken[line] = true
			}
		}
	}
	return out
}

// shapes finds good ways to hold the notes. There is always one, but it may lose some notes.
func (n *neck) shapes(notes []want, pizz bool) []*shape {
	id := make([]byte, 0, 2*len(notes)+1)
	for _, w := range notes {
		id = append(id, byte(w.key), byte(w.line+1))
	}
	if pizz {
		id = append(id, 1)
	}
	if all, ok := n.found[string(id)]; ok {
		return all
	}
	var all []*shape
	if len(notes) <= len(n.open) {
		all = n.full(notes, pizz)
	}
	if len(all) == 0 {
		all = n.partly(notes, pizz)
	}
	slices.SortStableFunc(all, func(a, b *shape) int { return cmp.Compare(a.cost, b.cost) })
	all = all[:min(len(all), mostShapes)]
	n.found[string(id)] = all
	return all
}

// choices are the strings for each note when the hand is at a place, open strings first.
func (n *neck) choices(notes []want, f *frame, place int) [][]spot {
	first, end := f.digits[0], f.digits[len(f.digits)-1]
	low, high := place+first.lo-f.back, place+end.hi+f.stretch(place)
	out := make([][]spot, len(notes))
	for i, w := range notes {
		for l := range n.open {
			fret := w.key - n.open[l]
			if n.has(w.key, l) && (w.line < 0 || w.line == l) && (fret == 0 || fret >= low && fret <= high) {
				out[i] = append(out[i], spot{note: i, line: l, fret: fret})
			}
		}
		slices.SortStableFunc(out[i], func(a, b spot) int { return a.fret - b.fret })
	}
	return out
}

// full finds the ways to hold all the notes.
func (n *neck) full(notes []want, pizz bool) (all []*shape) {
	usual := n.usual(notes)
	tries := mostTries
	if n.left <= 0 {
		tries = fewTries
	}
	before := tries
	open := map[string]bool{} // ways with open strings only, which are the same at each place
	for i := range n.frames {
		f := &n.frames[i]
		for place := f.from; place <= f.to && tries > 0; place++ {
			choices := n.choices(notes, f, place)
			// The notes with the fewest strings come first, so that dead ends show early.
			slices.SortStableFunc(choices, func(a, b []spot) int { return len(a) - len(b) })
			if len(choices[0]) == 0 {
				continue
			}
			var here []*shape
			at := make([]spot, 0, len(notes))
			var used [mostLines]bool
			// One place may not use up everything, or the later ones would never be seen.
			some := max(tries/8, 50)
			var try func(i int)
			try = func(i int) {
				if some--; some < 0 {
					return
				}
				if i < len(choices) {
					for _, c := range choices[i] {
						if !used[c.line] {
							used[c.line] = true
							at = append(at, c)
							try(i + 1)
							at = at[:i]
							used[c.line] = false
						}
					}
					return
				}
				some -= 5
				if !n.bow(at, pizz) {
					return
				}
				for _, s := range n.finger(at, f, place) {
					if s.place == anywhere {
						name := make([]byte, len(notes))
						for _, x := range s.spots {
							name[x.note] = byte(x.line)
						}
						if open[string(name)] {
							continue
						}
						open[string(name)] = true
					}
					if usual != nil && !slices.ContainsFunc(s.spots, func(x spot) bool { return usual[x.line] != x.fret }) {
						s.cost -= 8
					}
					here = append(here, s)
				}
			}
			given := some
			try(0)
			tries -= given - max(some, 0)
			slices.SortStableFunc(here, func(a, b *shape) int { return cmp.Compare(a.cost, b.cost) })
			all = append(all, here[:min(len(here), 5)]...)
		}
	}
	n.left -= before - tries
	return all
}

// partly holds as many notes as it can. The melody and the bass matter most.
func (n *neck) partly(notes []want, pizz bool) (all []*shape) {
	order := make([]int, 0, len(notes))
	for i, w := range notes {
		if w.line >= 0 {
			order = append(order, i)
		}
	}
	for k := range notes {
		i := len(notes) - k // the bass comes after the highest note
		switch k {
		case 0:
			i = len(notes) - 1
		case 1:
			i = 0
		}
		if !n.fretted { // a bow needs strings beside each other
			i = len(notes) - 1 - k
		}
		if notes[i].line < 0 {
			order = append(order, i)
		}
	}
	most := 0
	for i := range n.frames {
		f := &n.frames[i]
		for place := f.from; place <= f.to; place++ {
			choices := n.choices(notes, f, place)
			var at []spot
			var used [mostLines]bool
			var best []*shape
			for _, i := range order {
				for _, c := range choices[i] {
					if used[c.line] {
						continue
					}
					with := append(slices.Clone(at), c)
					if !n.bow(with, pizz) {
						continue
					}
					if s := n.finger(with, f, place); len(s) > 0 {
						at, best, used[c.line] = with, s, true
						break
					}
				}
			}
			if len(at) < most || len(at) == 0 {
				continue
			}
			if len(at) > most {
				most, all = len(at), nil
			}
			var lost []spot
			for _, i := range order {
				if slices.ContainsFunc(at, func(s spot) bool { return s.note == i }) {
					continue
				}
				x, far := spot{note: i, line: -1}, math.MaxInt
				for l := range n.open {
					fret := notes[i].key - n.open[l]
					if d := max(fret-place, place-fret); !used[l] && n.has(notes[i].key, l) && (notes[i].line < 0 || notes[i].line == l) && d < far {
						x, far = spot{note: i, line: l, fret: fret}, d
					}
				}
				if x.line >= 0 {
					used[x.line] = true
				}
				lost = append(lost, x)
			}
			best[0].lost = lost
			all = append(all, best[0])
		}
	}
	return all
}

// usual is the known guitar chord with exactly these notes, as a fret for each string.
func (n *neck) usual(notes []want) []int {
	if !n.chords || len(notes) < 4 {
		return nil
	}
	for _, text := range instrument.Shapes {
		at, count, same := make([]int, len(text)), 0, true
		for l, c := range text {
			at[l] = -1
			if c != 'x' {
				at[l] = int(c - '0')
				count++
				same = same && slices.ContainsFunc(notes, func(w want) bool { return w.key == n.open[l]+at[l] })
			}
		}
		if same && count == len(notes) {
			return at
		}
	}
	return nil
}

// bow reports whether a bow reaches all the strings: they must lie beside each other.
func (n *neck) bow(at []spot, pizz bool) bool {
	if n.fretted || pizz {
		return true
	}
	from, to := mostLines, -1
	for _, s := range at {
		from, to = min(from, s.line), max(to, s.line)
	}
	return to-from < len(at)
}

// finger finds the fingers for notes on strings, with the hand at a place.
func (n *neck) finger(at []spot, f *frame, place int) (out []*shape) {
	var pressed []spot
	var used, sounds [mostLines]bool // sounds: open strings
	base := 0.0
	from, to := mostLines, -1
	for _, s := range at {
		used[s.line] = true
		from, to = min(from, s.line), max(to, s.line)
		if s.fret == 0 {
			sounds[s.line] = true
			continue
		}
		pressed = append(pressed, s)
		base += 0.25 + 0.02*float64(s.fret)
		if n.fretted && s.line == 0 && len(n.open) > 1 && n.open[0]-n.open[1] > 12 {
			base += 3 // the short string of a banjo is meant to be open
		}
	}
	if n.fretted && len(at) > 2 {
		for l := from; l <= to; l++ {
			if !used[l] {
				base += 0.15 // the other hand cannot simply strum
			}
		}
	}
	if len(pressed) == 0 {
		return []*shape{{spots: slices.Clone(at), place: anywhere, cost: base}}
	}
	base += f.extra
	if n.fretted {
		base += 0.12 * float64(place)
	} else if place != 0 {
		base += 0.3 + 0.06*math.Abs(float64(place))
	}
	slices.SortFunc(pressed, func(a, b spot) int { return cmp.Or(a.fret-b.fret, a.line-b.line) })

	// give gives each group of notes a finger. size is how many notes the first group has; in
	// others, one finger takes two strings only on a violin.
	give := func(size int, cost float64) {
		ends := []int{size}
		for i := size; i < len(pressed); i++ {
			if a, b := pressed[i-1], pressed[i]; !n.fretted && a.fret == b.fret && b.line == a.line+1 && (len(ends) < 2 && size > 1 || i-start(ends) < 2) {
				ends[len(ends)-1] = i + 1
				continue
			}
			ends = append(ends, i+1)
		}
		if len(ends) > len(f.digits) {
			return
		}
		fingers := make([]int, len(ends))
		var next func(g, d int, cost float64)
		next = func(g, d int, cost float64) {
			if g == len(ends) {
				s := &shape{place: place, cost: cost}
				for _, x := range at {
					if x.fret == 0 {
						s.spots = append(s.spots, x)
					}
				}
				i := 0
				for g, end := range ends {
					for ; i < end; i++ {
						x := pressed[i]
						x.finger = f.digits[fingers[g]].finger
						s.spots = append(s.spots, x)
					}
				}
				out = append(out, s)
				return
			}
			fret := pressed[ends[g]-1].fret
			beside := g > 0 && pressed[ends[g-1]-1].fret == fret || g+1 < len(ends) && pressed[ends[g]].fret == fret
			for ; d <= len(f.digits)-(len(ends)-g); d++ {
				if n.fretted && g == 0 && size > 1 && d > 0 {
					return // only the first finger lies across the strings
				}
				x := f.digits[d]
				more := 0.0
				switch lo, hi := place+x.lo, place+x.hi; {
				case fret > hi+f.stretch(place):
					continue
				case fret > hi:
					more = float64(fret - hi)
				case fret < lo && d == 0 && lo-fret > f.back:
					continue
				case fret < lo && beside:
					more = 0.15 * float64(lo-fret)
				case fret < lo:
					more = 0.8 * float64(lo-fret)
				}
				if x.finger == 4 {
					more += 0.15
				}
				fingers[g] = d
				next(g+1, d+1, cost+more)
			}
		}
		next(0, 0, cost)
	}
	give(1, base)
	if n.fretted {
		lying := 1
		for lying < len(pressed) && pressed[lying].fret == pressed[0].fret {
			lying++
		}
		if lying > 1 && !slices.Contains(sounds[pressed[0].line:pressed[lying-1].line], true) {
			give(lying, base+1.5)
		}
	}
	return out
}

// start is where the last group begins.
func start(ends []int) int {
	if len(ends) < 2 {
		return 0
	}
	return ends[len(ends)-2]
}

// moment is a step with the ways to play it.
type moment struct {
	step   *Step
	notes  []want
	shapes []*shape
}

// cut finds where the chord that starts at i makes room for the next one, which must begin at j
// or before. The first notes of a new chord often fit the old one too, so a new measure is a
// better place to change.
func cut(all []moment, i, j int) int {
	if j >= len(all) {
		return j
	}
	next := map[int]int{} // the key on each string
	for m := j; m > i; m-- {
		for _, w := range all[m].notes {
			if key, ok := next[w.line]; w.line < 0 || ok && key != w.key {
				return j
			}
			next[w.line] = w.key
		}
		if all[m].step.Measure != all[m-1].step.Measure {
			return m
		}
	}
	return j
}

// held finds chords that are plucked string by string, as the composer wrote them. The hand
// takes the whole chord once and stays.
func (n *neck) held(all []moment) {
	hold := 0
	for i := 0; i < len(all); {
		var chord []want
		var shapes []*shape
		j := i
		for ; j < len(all); j++ {
			with, ok := slices.Clone(chord), true
			for _, w := range all[j].notes {
				k := slices.IndexFunc(with, func(x want) bool { return x.line == w.line })
				ok = ok && w.line >= 0 && (k < 0 || with[k].key == w.key)
				if ok && k < 0 {
					with = append(with, want{key: w.key, line: w.line})
				}
			}
			if !ok {
				break
			}
			if len(with) > len(chord) {
				slices.SortFunc(with, func(a, b want) int { return a.line - b.line })
				s := n.shapes(with, true)
				if len(s[0].lost) > 0 {
					break
				}
				chord, shapes = with, s
			}
		}
		j = max(cut(all, i, j), i)
		if j-i < 2 || len(chord) < 2 {
			i = max(i+1, j)
			continue
		}
		for m := i; m < j; m++ {
			all[m].shapes = nil
			for k, s := range shapes {
				part := &shape{place: s.place, cost: s.cost / float64(j-i), hold: hold + k + 1}
				for i, w := range all[m].notes {
					for _, x := range s.spots {
						if x.line == w.line {
							x.note = i
							part.spots = append(part.spots, x)
						}
					}
				}
				all[m].shapes = append(all[m].shapes, part)
			}
		}
		hold += len(shapes)
		i = j
	}
}

// hand is where the left hand is after a step, on the best way there.
type hand struct {
	shape *shape
	cost  float64
	place int
	busy  float64 // when it last pressed something, in seconds
	rings [mostLines]ring
}

// ring is a note that still sounds on a string.
type ring struct {
	until        float64
	fret, finger int
}

// move is what it costs to go on from h with s.
func (n *neck) move(h *hand, s *shape, at, seconds float64) float64 {
	cost := s.cost
	moves := s.place != anywhere && h.place != anywhere && s.place != h.place
	if moves {
		// A move is easy with time for it, and hard in quick notes.
		hurry := min(max(0.35/max(seconds-h.busy, 0.01), 0.3), 4)
		far := math.Abs(float64(s.place - h.place))
		way := 0.8 + 0.2*far
		if n.fretted {
			way = min(way, 0.5*far) // on frets, a small move is only a turn of the hand
		}
		cost += way * hurry
	}
	if s.hold > 0 && h.shape.hold > 0 && s.hold != h.shape.hold {
		cost += 4 // another way to hold the same chord
	}
	for i := range h.rings[:len(n.open)] {
		r := &h.rings[i]
		if r.until <= at+1e-9 {
			continue
		}
		for _, x := range s.spots {
			if x.line == i && x.fret != r.fret || x.line != i && x.fret > 0 && r.fret > 0 && x.finger == r.finger && x.fret != r.fret {
				cost += 2
				break
			}
		}
		if moves && r.fret > 0 {
			cost += 1.4
		}
	}
	if s == h.shape {
		return cost
	}
	for _, a := range h.shape.spots {
		for _, b := range s.spots {
			switch {
			case a.fret == 0 || b.fret == 0:
			case a.line == b.line && a.fret == b.fret && a.finger != b.finger:
				if s.hold == h.shape.hold { // for a new chord, all fingers are placed again
					cost += 0.7 // the finger could have stayed
				}
			case a.finger != b.finger || a.line == b.line && a.fret == b.fret:
			case a.fret == b.fret && max(a.line-b.line, b.line-a.line) == 1 && !n.fretted:
				cost += 0.1 // a violinist rolls the finger over
			case a.line == b.line:
				cost += 0.4
			default:
				cost += 1.1 // it hops
			}
		}
	}
	if len(s.spots) == 1 && len(h.shape.spots) == 1 {
		cost += 0.05 * math.Abs(float64(s.spots[0].line-h.shape.spots[0].line))
	}
	return cost
}

// after is the hand when it has played s.
func (n *neck) after(h *hand, s *shape, m *moment, cost float64) hand {
	out := *h
	out.shape, out.cost = s, cost
	if s.place != anywhere {
		out.place, out.busy = s.place, m.step.Seconds
	}
	for _, x := range s.spots {
		out.rings[x.line] = ring{m.step.At + m.notes[x.note].length, x.fret, x.finger}
	}
	return out
}

// strings chooses a string, a fret and a finger for each note.
func (p *Part) strings(inst *instrument.Instrument) {
	n := newNeck(inst)
	var all []moment
	for i := range p.Steps {
		s := &p.Steps[i]
		m := moment{step: s, notes: n.wants(s)}
		if len(m.notes) == 0 {
			for k := range s.Touches {
				s.Touches[k].String = 0
			}
			continue
		}
		pizz := slices.ContainsFunc(s.Touches, func(t Touch) bool { return slices.Contains(t.Marks, "pizzicato") })
		m.shapes = n.shapes(m.notes, pizz)
		all = append(all, m)
	}
	if len(all) == 0 {
		return
	}
	if n.fretted {
		n.held(all)
	}
	for i, s := range n.path(all) {
		all[i].write(s, len(n.open))
	}
}

// path finds the best shape for each moment, by following the best hands through all of them.
func (n *neck) path(all []moment) []*shape {
	type way struct {
		shape *shape
		from  int
		cost  float64
	}
	hands := []hand{{shape: &shape{}, place: anywhere, busy: math.Inf(-1)}}
	ways := make([][]way, len(all))
	costs := make([]way, 0, mostHands)
	for i, m := range all {
		var next []way
		for _, s := range m.shapes {
			costs = costs[:0]
			best := way{cost: math.Inf(1)}
			for k := range hands {
				if s.place != anywhere && hands[k].cost+s.cost >= best.cost {
					break // the hands are sorted, and a move never makes it cheaper
				}
				w := way{s, k, hands[k].cost + n.move(&hands[k], s, m.step.At, m.step.Seconds)}
				if w.cost < best.cost {
					best = w
				}
				costs = append(costs, w)
			}
			if s.place != anywhere {
				next = append(next, best)
				continue
			}
			// Open strings leave the hand where it is, so several places stay possible.
			slices.SortStableFunc(costs, func(a, b way) int { return cmp.Compare(a.cost, b.cost) })
			var places []int
			for _, w := range costs {
				if at := hands[w.from].place; len(places) < 4 && !slices.Contains(places, at) {
					places = append(places, at)
					next = append(next, w)
				}
			}
		}
		slices.SortStableFunc(next, func(a, b way) int { return cmp.Compare(a.cost, b.cost) })
		next = next[:min(len(next), mostHands)]
		moved := make([]hand, len(next))
		for k, w := range next {
			moved[k] = n.after(&hands[w.from], w.shape, &m, w.cost)
		}
		hands, ways[i] = moved, next
	}
	out := make([]*shape, len(all))
	for i, k := len(all)-1, 0; i >= 0; i-- {
		out[i], k = ways[i][k].shape, ways[i][k].from
	}
	return out
}

// write puts the shape into the touches.
func (m *moment) write(s *shape, lines int) {
	for i := range m.step.Touches {
		m.step.Touches[i].String = 0
	}
	put := func(x spot, known bool) {
		if x.line < 0 {
			return
		}
		for _, i := range m.notes[x.note].touches {
			t := &m.step.Touches[i]
			t.String, t.Fret, t.Finger, t.Known = lines-x.line, x.fret, x.finger, known
		}
	}
	for _, x := range s.spots {
		put(x, true)
	}
	for _, x := range s.lost {
		put(x, false)
	}
}
