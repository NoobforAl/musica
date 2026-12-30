package analysis

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/lint"
	"musicalang/internal/theory"
)

// shape is a kind of chord. The tones are semitones above the root, and letters says which letter
// each one is written with. Rare chords need better evidence.
type shape struct {
	name    string
	tones   []int
	letters []int
	rare    float64
	minor   bool // it has a minor third
}

var shapes = []shape{
	{"", []int{0, 4, 7}, []int{0, 2, 4}, 0, false},
	{"m", []int{0, 3, 7}, []int{0, 2, 4}, 0, true},
	{"7", []int{0, 4, 7, 10}, []int{0, 2, 4, 6}, 0.3, false},
	{"m7", []int{0, 3, 7, 10}, []int{0, 2, 4, 6}, 0.45, true},
	{"maj7", []int{0, 4, 7, 11}, []int{0, 2, 4, 6}, 0.45, false},
	{"dim", []int{0, 3, 6}, []int{0, 2, 4}, 0.45, true},
	{"m7b5", []int{0, 3, 6, 10}, []int{0, 2, 4, 6}, 0.6, true},
	{"dim7", []int{0, 3, 6, 9}, []int{0, 2, 4, 6}, 0.6, true},
	{"aug", []int{0, 4, 8}, []int{0, 2, 4}, 0.9, false},
	{"5", []int{0, 7}, []int{0, 4}, 0.1, false},
	{"sus4", []int{0, 5, 7}, []int{0, 3, 4}, 0.9, false},
	{"sus2", []int{0, 2, 7}, []int{0, 1, 4}, 1.05, false},
}

// chord is a chord and the slices that it covers.
type chord struct {
	from, to int
	root     int    // from 0, which is C
	shape    *shape // nil if the notes make no chord
	bass     int
	name     string
	fits     float64 // the share of the sound that belongs to it
}

func (c *chord) has(key int) bool {
	return c.shape != nil && slices.Contains(c.shape.tones, ((key-c.root)%12+12)%12)
}

// leads reports whether the chord wants to go to the tonic.
func (c *chord) leads(tonic int) bool {
	if c.shape == nil {
		return false
	}
	switch (c.root - tonic + 12) % 12 {
	case 7:
		return !c.shape.minor
	case 11:
		return strings.HasPrefix(c.shape.name, "dim") || c.shape.name == "m7b5"
	}
	return false
}

// Costs of the search for chords. A slice counts at most as much as a quarter note. With them, 93%
// of the roots are those that musicians wrote down for twelve chorales by Bach; see
// docs/deep-check.md. Small changes make little difference.
const (
	missing   = 0.4  // for each tone of the chord that is not heard
	newChord  = 0.1  // for each chord
	inBeat    = 0.3  // more, if it begins inside a beat
	noChord   = 0.6  // the share of the sound that is lost without a chord
	clearRoot = 0.05 // for a bass that is not the root
	farthest  = 32   // slices in one step of the search; equal chords are joined afterwards
)

// findChords divides the music into chords. For each time between two slices it finds the best
// way to get there, so the whole division is the best one (after Pardo and Birmingham, 2002).
func (a *analyzer) findChords(ctx context.Context) error {
	n := len(a.slices)
	if a.single {
		a.chords, a.chordAt = []*chord{{to: n, bass: -1, name: "no chord"}}, make([]int, n)
		return nil
	}
	sum := make([][12]float64, n+1) // how much each note sounded before a slice
	low := make([]int, n)           // the lowest note, or -1
	letters := make([][12]int, n)   // the letter of each note, counted from 1
	costs := make([]float64, n)     // of a chord that begins here
	for i, x := range a.slices {
		sum[i+1] = sum[i]
		low[i], costs[i] = -1, newChord+a.weak(i)
		weight := min(1, max(0.25, x.quarters))
		seen := 0
		for _, t := range x.tones {
			if low[i] < 0 {
				low[i] = t.key
			}
			if c := t.key % 12; seen&(1<<c) == 0 {
				seen |= 1 << c
				sum[i+1][c] += weight
				letters[i][c] = t.pitch.Step + 1
			}
		}
	}
	type step struct {
		score float64
		from  int
		root  int
		shape int // -1 for no chord
	}
	best := make([]step, n+1)
	for j := 1; j <= n; j++ {
		if j%1024 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		best[j].score = math.Inf(-1)
		for i := j - 1; i >= 0 && i >= j-farthest && a.slices[j-1].bar-a.slices[i].bar < 2; i-- {
			var w [24]float64 // two octaves, so that a tone above any root is in it
			var top [4]float64
			all := 0.0
			for c := range 12 {
				x := sum[j][c] - sum[i][c]
				if x < 1e-9 {
					x = 0
				}
				w[c], w[c+12] = x, x
				all += x
				for k := range top {
					if x > top[k] {
						x, top[k] = top[k], x
					}
				}
			}
			before := best[i].score - costs[i]
			better := func(score float64) bool { return score+before > best[j].score+1e-9 }
			if score := -noChord * all; better(score) {
				best[j] = step{score + before, i, 0, -1}
			}
			// A chord has at most four tones, so none can be better than the four that sound most.
			// The rest is for rounding.
			if most := top[0] + top[1] + top[2] + top[3]; all == 0 || !better(most-(all-most)+1e-6) {
				continue
			}
			for root := range 12 {
				if w[root] == 0 {
					continue
				}
				for k := range shapes {
					h := &shapes[k]
					in, lost := 0.0, 0.0
					for _, t := range h.tones {
						if x := w[root+t]; x > 0 {
							in += x
						} else {
							lost += missing
						}
					}
					if len(h.tones) == 4 && w[root+h.tones[3]] == 0 {
						continue // a seventh chord needs its seventh
					}
					score := in - (all - in) - lost - h.rare
					if !better(score) {
						continue
					}
					// The spelling decides between chords with the same keys, and so does the bass.
					written := 0.0
					for m, t := range h.tones {
						r, x := letters[i][root], letters[i][(root+t)%12]
						if r > 0 && x > 0 && (x-r+7)%7 != h.letters[m] {
							written += 0.1
						}
					}
					if low[i] >= 0 && low[i]%12 != root {
						written += clearRoot
					}
					if score -= written; better(score) {
						best[j] = step{score + before, i, root, k}
					}
				}
			}
		}
	}
	var out []*chord
	for j := n; j > 0; j = best[j].from {
		c := &chord{from: best[j].from, to: j, root: best[j].root, bass: -1}
		if best[j].shape >= 0 {
			c.shape = &shapes[best[j].shape]
		}
		out = append(out, c)
	}
	slices.Reverse(out)
	for _, c := range out {
		empty := true
		for _, x := range a.slices[c.from:c.to] {
			empty = empty && len(x.tones) == 0
		}
		if n := len(a.chords); n > 0 && (empty || a.chords[n-1].root == c.root && a.chords[n-1].shape == c.shape) {
			a.chords[n-1].to = c.to // the same chord goes on, also through a rest
			continue
		}
		a.chords = append(a.chords, c)
	}
	a.chordAt = make([]int, n)
	for i, c := range a.chords {
		a.name(c)
		for k := c.from; k < c.to; k++ {
			a.chordAt[k] = i
		}
	}
	return nil
}

// weak is the cost of a chord that begins at a weak place.
func (a *analyzer) weak(i int) float64 {
	b := &a.bars[a.slices[i].bar]
	at := a.times[i].Sub(b.Start)
	if at.Div(beatOf(b.Meter)).Den() == 1 {
		return 0
	}
	return inBeat
}

// name writes the chord as musicians do, such as F#m7/A.
func (a *analyzer) name(c *chord) {
	var in, all float64
	low, root := 1000, ""
	bass := ""
	for _, x := range a.slices[c.from:c.to] {
		for _, t := range x.tones {
			all += x.quarters
			if c.has(t.key) {
				in += x.quarters
			}
			if t.key%12 == c.root && root == "" {
				root = t.pitch.Class()
			}
			if t.key < low {
				low, bass = t.key, t.pitch.Class()
			}
		}
	}
	if all > 0 {
		c.fits = in / all
	}
	if low < 1000 {
		c.bass = low % 12
	}
	if c.shape == nil || root == "" {
		c.name = "no chord"
		return
	}
	c.name = root + c.shape.name
	if c.bass != c.root && c.has(low) {
		c.name += "/" + bass
	}
}

// region is a part of the piece in one key.
type region struct {
	from, to   int // bars
	key        theory.Key
	confidence float64
}

const (
	moving = 0.3  // the cost of another key, in correlations of one measure
	sharp  = 0.08 // how quickly the confidence falls when another key fits nearly as well
)

// findKeys finds the key of the piece, and the measures that are in another one.
func (a *analyzer) findKeys() {
	n := len(a.bars)
	sounds := make([][12]float64, n)
	var whole [12]float64
	for _, x := range a.slices {
		for _, t := range x.tones {
			sounds[x.bar][t.key%12] += min(x.quarters, 2)
			whole[t.key%12] += min(x.quarters, 2)
		}
	}
	a.fits = fitting(whole)
	a.home = a.fits[0].Key
	if a.bars[0].written {
		a.home = a.bars[0].key
		// Files from other programs often say major for every key, and old music often writes one
		// flat less. The notes of the piece and its last bass note decide.
		best := a.fits[0]
		written := 0.0
		for _, f := range a.fits {
			if f.Lowest() == a.home.Lowest() && f.Minor == a.home.Minor {
				written = f.fit
			}
		}
		if last := a.chords[len(a.chords)-1]; best.fit > written+0.03 && last.bass == best.Lowest() {
			a.home, a.other = best.Key, a.home
		}
	}
	// The best key for each measure, when a change costs something.
	keys := theory.Keys
	score := make([][24]float64, n)
	from := make([][24]int, n)
	for i := range n {
		var near [12]float64
		for k := max(0, i-1); k < min(n, i+2); k++ {
			for c := range near {
				near[c] += sounds[k][c]
			}
		}
		for c := range near {
			near[c] = math.Sqrt(near[c])
		}
		best := 0
		if i > 0 {
			for k := range keys {
				if score[i-1][k] > score[i-1][best] {
					best = k
				}
			}
		}
		for k, key := range keys {
			fit := key.Fit(near)
			if key.Lowest() == a.home.Lowest() && key.Minor == a.home.Minor {
				fit += 0.1 // the music stays at home unless something speaks against it
			}
			if score[i][k], from[i][k] = fit, k; i > 0 {
				score[i][k] += score[i-1][k]
				if x := score[i-1][best] - moving; x > score[i-1][k] {
					score[i][k], from[i][k] = fit+x, best
				}
			}
		}
	}
	at := 0
	for k := range keys {
		if score[n-1][k] > score[n-1][at] {
			at = k
		}
	}
	for i := n - 1; i >= 0; i-- {
		if m := len(a.regions); m > 0 && a.regions[m-1].key == keys[at] {
			a.regions[m-1].from = i
		} else {
			a.regions = append(a.regions, region{from: i, to: i + 1, key: keys[at]})
		}
		at = from[i][at]
	}
	slices.Reverse(a.regions)
	a.keyOf = make([]theory.Key, n)
	for i := range a.regions {
		r := &a.regions[i]
		var here [12]float64
		for k := r.from; k < r.to; k++ {
			for c := range here {
				here[c] += sounds[k][c]
			}
		}
		for _, x := range fitting(here) {
			if x.Key == r.key {
				r.confidence = x.sure
			}
		}
		for k := r.from; k < r.to; k++ {
			a.keyOf[k] = r.key
		}
	}
}

// sameNotes reports whether two keys have the same signature on a keyboard.
func sameNotes(a, b theory.Key) bool { return ((a.Fifths-b.Fifths)%12+12)%12 == 0 }

type fitted struct {
	theory.Key
	fit  float64
	sure float64
}

// fitting puts all keys in order, the best one first. The sum of all sure is 1.
func fitting(sounds [12]float64) []fitted {
	for i := range sounds { // one long note must not decide alone
		sounds[i] = math.Sqrt(sounds[i])
	}
	var out []fitted
	all := 0.0
	for _, k := range theory.Keys {
		x := fitted{Key: k, fit: k.Fit(sounds)}
		x.sure = math.Exp(x.fit / sharp)
		all += x.sure
		out = append(out, x)
	}
	for i := range out {
		out[i].sure /= all
	}
	slices.SortStableFunc(out, func(a, b fitted) int {
		switch {
		case a.fit > b.fit:
			return -1
		case a.fit < b.fit:
			return 1
		}
		return 0
	})
	return out
}

// foreign is how the notes outside a chord are called, from their neighbours in the same line.
type foreign string

const (
	passing      foreign = "passing note"
	neighbour    foreign = "neighbour note"
	suspension   foreign = "suspension"
	anticipation foreign = "anticipation"
	leaning      foreign = "note that leans on the next one" // comes by leap and goes by step
	escaping     foreign = "note that escapes"               // comes by step and goes by leap
	staying      foreign = "held note"
	loose        foreign = "leap"
)

// classify names a note that does not belong to its chord.
func (a *analyzer) classify(l *line, i int, q theory.Pitch) foreign {
	e := &l.events[i]
	key := q.MIDI()
	// The nearest note of the event before and after counts, so that chords have lines too.
	near := func(k int) (int, bool) {
		if k < 0 || k >= len(l.events) || len(l.events[k].pitches) == 0 {
			return 0, false
		}
		x := &l.events[k]
		gap := x.start - e.start - e.quarters
		if k < i {
			gap = e.start - x.start - x.quarters
		}
		if gap > 1 {
			return 0, false // after a longer rest, the ear begins again
		}
		best := x.pitches[0].MIDI()
		for _, p := range x.pitches {
			if d := p.MIDI(); max(d-key, key-d) < max(best-key, key-best) {
				best = d
			}
		}
		return best, true
	}
	before, was := near(i - 1)
	after, is := near(i + 1)
	in, out := key-before, after-key
	step := func(d int) bool { return d != 0 && d >= -2 && d <= 2 }
	switch {
	case e.to-e.from > 1 && a.chords[a.chordAt[e.to-1]].has(key) && !a.chords[a.chordAt[e.from]].has(key):
		return anticipation
	case e.to-e.from > 1 && a.chords[a.chordAt[e.from]].has(key):
		if is && step(out) {
			return suspension
		}
		return staying
	case was && in == 0 && is && step(out):
		return suspension
	case is && out == 0:
		return anticipation
	case was && is && step(in) && step(out) && in*out > 0:
		return passing
	case was && is && step(in) && step(out):
		return neighbour
	case is && step(out):
		return leaning
	case was && step(in):
		return escaping
	}
	return loose
}

// dissonances looks at the notes outside their chord.
func (a *analyzer) dissonances() {
	for _, l := range a.lines {
		for i := range l.events {
			e := &l.events[i]
			for _, q := range e.pitches {
				a.count.notes++
				c := a.chords[a.chordAt[e.from]]
				if c.shape == nil || c.has(q.MIDI()) && e.to-e.from == 1 {
					continue
				}
				outside := false
				for k := e.from; k < e.to; k++ {
					outside = outside || !a.chords[a.chordAt[k]].has(q.MIDI())
				}
				if !outside {
					continue
				}
				kind := a.classify(l, i, q)
				a.outside[kind]++
				if kind != loose || c.fits < 0.6 {
					continue
				}
				// Only a semitone, in any octave, is mentioned.
				for _, t := range a.slices[e.from].tones {
					d := (t.key - q.MIDI() + 120) % 12
					if (d != 1 && d != 11) || t.line == l && t.event == i {
						continue
					}
					if !a.allowed("M101", e.bar) {
						a.count.loose++
					}
					other := &t.line.events[t.event]
					a.add(Finding{Code: "M101", Kind: Observation,
						Message:  fmt.Sprintf("%s does not belong to the chord %s. No step leads to it or away from it, and it rubs against %s.", q, c.name, t.pitch),
						Evidence: []string{fmt.Sprintf("%s sounds with %s in %s", q, t.pitch, t.line.name()), "chord " + c.name, "no step before or after it"},
						Place:    a.at(l, e), Also: []Place{labelled(a.at(t.line, other), t.pitch.String())}})
					break
				}
			}
		}
	}
}

func labelled(p Place, label string) Place {
	p.Label = label
	return p
}

// voices looks at pairs of lines with one note at a time.
func (a *analyzer) voices() {
	alone := func(l *line) (out []ir.Event) {
		for i := range l.events {
			e := l.events[i]
			if len(e.pitches) != 1 || i > 0 && e.At.Less(l.events[i-1].end) {
				return nil
			}
			e.Length = e.end.Sub(e.At)
			out = append(out, e.Event)
		}
		return out
	}
	var lines []*line
	var notes [][]ir.Event
	for _, l := range a.lines {
		// Fifths belong to the sound of a guitar, and a doubled bass is usual.
		if l.role == beat || l.part.inst.Kind == instrument.Fretted {
			continue
		}
		if x := alone(l); len(x) > 0 {
			lines, notes = append(lines, l), append(notes, x)
		}
	}
	bar := func(e *ir.Event) int { return a.p.At(e.At) }
	for i := range lines {
		for j := i + 1; j < len(lines); j++ {
			double := doubled(notes[i], notes[j]) || lines[i].part.inst.Voice != lines[j].part.inst.Voice
			for _, x := range lint.Parallels(notes[i], notes[j]) {
				// An instrument often plays along with a singer, or with another instrument.
				if double && (x.A1.Note.Pitches[0].MIDI()-x.B1.Note.Pitches[0].MIDI())%12 == 0 {
					continue
				}
				if !a.allowed("M103", bar(x.A1)) {
					a.count.parallels++
				}
				first, second := a.placeOf(lines[i], x.A1), a.placeOf(lines[j], x.B1)
				a.add(Finding{Code: "M103", Kind: Observation,
					Message:  fmt.Sprintf("%s and %s move in parallel %s: %s and %s, then %s and %s.", lines[i].name(), lines[j].name(), x.Name, x.A0.Note.Pitches[0], x.B0.Note.Pitches[0], x.A1.Note.Pitches[0], x.B1.Note.Pitches[0]),
					Evidence: []string{fmt.Sprintf("%s to %s", x.A0.Note.Pitches[0], x.A1.Note.Pitches[0]), fmt.Sprintf("%s to %s", x.B0.Note.Pitches[0], x.B1.Note.Pitches[0])},
					Place:    first, Also: []Place{labelled(second, x.B1.Note.Pitches[0].String())}})
			}
			a.crossed(lines[i], lines[j], notes[i], notes[j])
		}
	}
}

// doubled reports whether two lines have the same note, in any octave, for a third of the time that
// they start together, or more.
func doubled(xs, ys []ir.Event) bool {
	same, all := 0, 0
	for i, k := 0, 0; i < len(xs) && k < len(ys); {
		switch c := xs[i].At.Cmp(ys[k].At); {
		case c < 0:
			i++
		case c > 0:
			k++
		default:
			all++
			if (xs[i].Note.Pitches[0].MIDI()-ys[k].Note.Pitches[0].MIDI())%12 == 0 {
				same++
			}
			i, k = i+1, k+1
		}
	}
	return all >= 8 && 3*same >= all
}

func (a *analyzer) placeOf(l *line, e *ir.Event) Place {
	return a.at(l, &event{Event: *e, bar: a.p.At(e.At)})
}

// crossed finds a singer below one with a lower voice.
func (a *analyzer) crossed(x, y *line, xs, ys []ir.Event) {
	low := func(l *line) int {
		p, _, _ := theory.ParsePitch(l.part.inst.Low)
		return p.MIDI()
	}
	if !x.part.inst.Voice || !y.part.inst.Voice || low(x) == low(y) {
		return
	}
	if low(x) < low(y) {
		x, y, xs, ys = y, x, ys, xs
	}
	k, was := 0, false
	for i := range xs {
		e := &xs[i]
		for k+1 < len(ys) && !e.At.Less(ys[k].At.Add(ys[k].Length)) {
			k++
		}
		o := &ys[k]
		now := !e.At.Less(o.At) && e.At.Less(o.At.Add(o.Length)) && e.Note.Pitches[0].MIDI() < o.Note.Pitches[0].MIDI()
		if now && !was {
			a.add(Finding{Code: "M104", Kind: Observation,
				Message:  fmt.Sprintf("%s is below %s here: %s under %s.", x.name(), y.name(), e.Note.Pitches[0], o.Note.Pitches[0]),
				Evidence: []string{x.name() + ": " + e.Note.Pitches[0].String(), y.name() + ": " + o.Note.Pitches[0].String()},
				Place:    a.placeOf(x, e), Also: []Place{labelled(a.placeOf(y, o), o.Note.Pitches[0].String())}})
		}
		was = now
	}
}

// cadence is the end of a phrase, as its last two chords make it.
type cadence struct {
	name string // full, half, plagal or deceptive
	bar  int
	at   int // chord
}

// cadences reads the chords at the ends of phrases and sections.
func (a *analyzer) cadences() {
	ends := map[int]bool{len(a.slices): true}
	for _, ph := range a.phrases {
		ends[ph.line.events[ph.to-1].to] = true
	}
	for _, x := range a.p.Timeline.Sections {
		if x.To > 0 && x.To <= len(a.bars) {
			ends[a.bars[x.To-1].to] = true
		}
	}
	var list []int
	for e := range ends {
		list = append(list, e)
	}
	slices.Sort(list)
	last := -1
	for _, e := range list {
		if e == 0 {
			continue
		}
		i := a.chordAt[e-1]
		if i == 0 || i == last || a.chords[i].shape == nil {
			continue
		}
		last = i
		c, before := a.chords[i], a.chords[i-1]
		bar := a.slices[c.from].bar
		key := a.keyOf[bar]
		tonic := key.Lowest()
		name := ""
		switch up := (c.root - tonic + 12) % 12; {
		case up == 0 && before.leads(tonic):
			name = "full"
		case up == 0 && (before.root-tonic+12)%12 == 5 && before.shape != nil:
			name = "plagal"
		case up == 7 && !c.shape.minor:
			name = "half"
		case before.leads(tonic) && (up == 9 && !key.Minor || up == 8 && key.Minor):
			name = "deceptive"
		default:
			continue
		}
		a.ends = append(a.ends, cadence{name, bar, i})
	}
}

// harmony reports what the chords and keys show.
func (a *analyzer) harmony() {
	a.dissonances()
	a.voices()
	a.cadences()

	// The written key and the notes.
	fit := func(k theory.Key) (x fitted) {
		for _, f := range a.fits {
			if f.Lowest() == k.Lowest() && f.Minor == k.Minor {
				x = f
			}
		}
		return x
	}
	best, home := a.fits[0], fit(a.home)
	if a.other.Tonic != "" {
		a.add(Finding{Code: "M107", Kind: Interpretation, Confidence: round(best.sure),
			Message:  fmt.Sprintf("The key is written as %s, but the notes and the last bass note fit %s better.", a.other, a.home),
			Evidence: []string{fmt.Sprintf("%s fits %.2f of 1", a.home, best.fit), fmt.Sprintf("%s fits %.2f of 1", a.other, fit(a.other).fit)},
			Place:    a.span(0, len(a.bars))})
	}
	same := true // the written key is the same everywhere
	for i := range a.bars {
		same = same && a.bars[i].key == a.bars[0].key
	}
	if a.bars[0].written && same && !sameNotes(best.Key, a.home) && best.fit-home.fit > 0.2 && a.enough("harmony") == "" {
		a.add(Finding{Code: "M107", Kind: Interpretation, Confidence: round(best.sure),
			Message:  fmt.Sprintf("The key is written as %s, but the notes fit %s better.", a.home, best.Key),
			Evidence: []string{fmt.Sprintf("%s fits %.2f of 1", best.Key, best.fit), fmt.Sprintf("%s fits %.2f of 1", a.home, home.fit)},
			Place:    a.span(0, len(a.bars))})
	}
	for _, r := range a.regions {
		// Keys with the same signature are too easy to confuse, and so are the major and the minor
		// key of one tonic.
		if r.to-r.from < 4 || sameNotes(r.key, a.home) || r.key.Lowest() == a.home.Lowest() || r.confidence < 0.5 || a.bars[r.from].written && sameNotes(a.bars[r.from].key, r.key) {
			continue
		}
		a.add(Finding{Code: "M102", Kind: Interpretation, Confidence: round(r.confidence),
			Message:  fmt.Sprintf("The music seems to be in %s here. The key of the piece is %s.", r.key, a.home),
			Evidence: []string{fmt.Sprintf("%d measures fit %s", r.to-r.from, r.key)},
			Place:    a.span(r.from, r.to)})
	}
	for _, c := range a.chords {
		from, to := a.slices[c.from].bar, a.slices[c.to-1].bar+1
		if to-from < 8 || c.shape == nil || a.silent(from, to) {
			continue
		}
		a.add(Finding{Code: "M105", Kind: Observation,
			Message:  fmt.Sprintf("The chord %s lasts for %d measures.", c.name, to-from),
			Evidence: []string{fmt.Sprintf("%.0f%% of the notes belong to %s", 100*c.fits, c.name)},
			Place:    a.span(from, to)})
	}
	if last := a.chords[len(a.chords)-1]; last.shape != nil && len(a.chords) >= 4 && len(a.bars) >= 4 {
		key := a.keyOf[len(a.bars)-1]
		if last.root != key.Lowest() && last.root != a.home.Lowest() {
			e := a.lastNote()
			p := a.span(len(a.bars)-1, len(a.bars))
			if e != nil {
				p.Origin, p.Call = e.Note.Origin, e.Call
			}
			a.add(Finding{Code: "M106", Kind: Interpretation,
				Message:  fmt.Sprintf("The last chord is %s, not the home chord of %s.", last.name, key),
				Evidence: []string{"last chords: " + a.lastChords(3)}, Place: p})
		}
	}
}

func (a *analyzer) lastChords(n int) string {
	var out []string
	for _, c := range a.chords[max(0, len(a.chords)-n):] {
		out = append(out, c.name)
	}
	return strings.Join(out, ", ")
}

func (a *analyzer) lastNote() (last *event) {
	for _, l := range a.lines {
		if l.role == beat || len(l.events) == 0 {
			continue
		}
		if e := &l.events[len(l.events)-1]; last == nil || last.end.Less(e.end) {
			last = e
		}
	}
	return last
}

// silent reports whether a measure in the middle has no notes with a pitch.
func (a *analyzer) silent(from, to int) bool {
	for i := from; i < to; i++ {
		sounds := false
		for _, x := range a.slices[a.bars[i].from:a.bars[i].to] {
			sounds = sounds || len(x.tones) > 0
		}
		if !sounds {
			return true
		}
	}
	return false
}

// How strongly two notes rub, by the semitones between them in one octave.
var rubbing = [12]float64{0, 1, 0.5, 0, 0, 0.1, 0.6, 0, 0, 0, 0.4, 0.8}

// rough is the mean of all pairs of notes, from 0 to 1. Doubled notes count once.
func (x *slice) rough() float64 {
	var keys [12]bool
	low := [12]int{}
	for _, t := range x.tones {
		if c := t.key % 12; !keys[c] {
			keys[c], low[c] = true, t.key
		}
	}
	sum, pairs := 0.0, 0.0
	for i := range 12 {
		for j := i + 1; j < 12; j++ {
			if keys[i] && keys[j] {
				d := low[j] - low[i]
				if d < 0 {
					d = -d
				}
				sum += rubbing[d%12]
				pairs++
			}
		}
	}
	if pairs == 0 {
		return 0
	}
	return sum / pairs
}

func round(x float64) float64 { return math.Round(x*100) / 100 }
