package analysis

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/theory"
)

// phrase is a group of events of one melody.
type phrase struct {
	line     *line
	from, to int // events
}

const (
	shortest = 4   // notes in a phrase
	peak     = 1.2 // a border is this many times the mean of the line
)

// findPhrases divides each melody where its notes change most (Cambouropoulos, 2001): a wider
// step, a longer note or a rest. Rests of winds and singers, and the end of a sentence, always
// divide.
func (a *analyzer) findPhrases() {
	for _, l := range a.lines {
		if l.role != melody && l.role != between || len(l.events) < shortest {
			continue
		}
		n := len(l.events)
		steps, waits, rests := make([]float64, n-1), make([]float64, n-1), make([]float64, n-1)
		for i := range n - 1 {
			x, y := &l.events[i], &l.events[i+1]
			d := y.top().MIDI() - x.top().MIDI()
			steps[i] = float64(max(d, -d))
			waits[i] = max(0, y.start-x.start)
			rests[i] = max(0, y.start-x.start-x.quarters)
		}
		strength := make([]float64, n-1)
		for k, list := range [][]float64{steps, waits, rests} {
			for i, x := range change(list) {
				strength[i] += [...]float64{0.25, 0.5, 0.25}[k] * x
			}
		}
		mean := 0.0
		for _, x := range strength {
			mean += x / float64(n-1)
		}
		breath := l.part.inst.Kind == instrument.Wind || l.part.inst.Voice
		start := 0
		for i := range n - 1 {
			ends := rests[i] >= 1 || breath && rests[i] >= 0.5 || sentence(&l.events[i])
			rises := i == 0 || strength[i] > strength[i-1]
			falls := i == n-2 || strength[i] >= strength[i+1]
			if !ends && (strength[i] < peak*mean+0.1 || !rises || !falls) {
				continue
			}
			if i+1-start >= shortest && n-1-i >= shortest {
				a.phrases = append(a.phrases, phrase{l, start, i + 1})
				start = i + 1
			}
		}
		a.phrases = append(a.phrases, phrase{l, start, n})
	}
}

// change is how much each distance differs from its neighbours, multiplied by its size, from 0
// to 1.
func change(x []float64) []float64 {
	r := func(i int) float64 {
		if i < 0 || i+1 >= len(x) || x[i]+x[i+1] == 0 {
			return 0
		}
		return math.Abs(x[i]-x[i+1]) / (x[i] + x[i+1])
	}
	out := make([]float64, len(x))
	most := 0.0
	for i := range x {
		out[i] = x[i] * (r(i-1) + r(i))
		most = max(most, out[i])
	}
	for i := range out {
		if most > 0 {
			out[i] /= most
		}
	}
	return out
}

// sentence reports whether a sung text has a pause after a note.
func sentence(e *event) bool {
	return e.Syllable != nil && strings.ContainsAny(e.Syllable.Text, ",.;:!?")
}

// large is the smallest leap that is large for an instrument, in semitones.
func large(l *line) int {
	switch {
	case l.part.inst.Voice:
		return 8
	case l.part.inst.Kind == instrument.Keyboard, l.part.inst.Kind == instrument.Fixed:
		return 13
	}
	return 9
}

// melodies looks at the steps of each melody.
func (a *analyzer) melodies() {
	m := &a.count
	turned, turns := 0, 0
	// The range is that of the highest melody, without its outermost notes.
	most := 0
	for _, l := range a.lines {
		if !l.tune() || len(l.events) < 2 {
			continue
		}
		var keys []int
		var row []int // events that begin a large leap, one after the other
		flush := func() {
			if len(row) >= 3 {
				a.leaps(l, row)
			}
			row = nil
		}
		seen := map[int]int{}
		last := 0
		for i := range l.events {
			key := l.events[i].top().MIDI()
			keys = append(keys, key)
			seen[key]++
			m.tune++
			if i == 0 {
				continue
			}
			x, y := &l.events[i-1], &l.events[i]
			if y.start-x.start-x.quarters > 1 {
				flush() // after a rest a melody starts anew
				last = 0
				continue
			}
			d := key - x.top().MIDI()
			size := max(d, -d)
			if d == 0 {
				m.repeated++
				flush()
				continue
			}
			m.moves++
			if size <= 2 {
				m.steps++
			}
			if last != 0 {
				turns++
				if last*d < 0 {
					turned++
				}
			}
			last = d
			if size < large(l) {
				flush()
				continue
			}
			row = append(row, i-1)
			if size > 12 && i+1 < len(l.events) {
				z := &l.events[i+1]
				next := z.top().MIDI() - key
				if z.start-y.start-y.quarters <= 1 && next*d > 0 {
					if !a.allowed("M202", y.bar) {
						m.unbalanced++
					}
					a.add(Finding{Code: "M202", Kind: Observation,
						Message:  fmt.Sprintf("After the leap from %s to %s, the melody goes on in the same direction, to %s.", x.top(), y.top(), z.top()),
						Evidence: []string{fmt.Sprintf("%s by %d semitones, then %d more", upDown(d), size, max(next, -next))}, Place: a.at(l, x)})
				}
			}
		}
		flush()
		if l == a.main || a.main != nil && !a.main.tune() && len(l.events) > most {
			slices.Sort(keys)
			most, m.reach = len(l.events), keys[len(keys)-1-len(keys)/20]-keys[len(keys)/20]
			m.tones = entropy(seen)
		}
		if l == a.main {
			a.narrow(l)
		}
	}
	if turns > 0 {
		m.turning = float64(turned) / float64(turns)
	}
}

func upDown(d int) string {
	if d < 0 {
		return "down"
	}
	return "up"
}

func (a *analyzer) leaps(l *line, row []int) {
	first, end := &l.events[row[0]], &l.events[row[len(row)-1]+1]
	var parts, notes []string
	for _, i := range row {
		d := l.events[i+1].top().MIDI() - l.events[i].top().MIDI()
		parts = append(parts, fmt.Sprintf("%s %d", upDown(d), max(d, -d)))
		notes = append(notes, l.events[i].top().String())
	}
	if !a.allowed("M201", first.bar) {
		a.count.wild += len(row)
	}
	p := a.at(l, first)
	if end.bar > first.bar {
		p.To = a.bars[end.bar].Number
	}
	a.add(Finding{Code: "M201", Kind: Observation,
		Message:  fmt.Sprintf("%d large leaps follow each other: %s.", len(row), strings.Join(append(notes, end.top().String()), " ")),
		Evidence: []string{strings.Join(parts, ", ") + " semitones"}, Place: p})
}

// narrow finds long stretches within a major third.
func (a *analyzer) narrow(l *line) {
	const least = 16
	for i := 0; i+least <= len(l.events); {
		low, high := 1000, 0
		k, moved := i, 0 // repeated notes do not count
		for ; k < len(l.events); k++ {
			key := l.events[k].top().MIDI()
			if max(high, key)-min(low, key) > 4 {
				break
			}
			low, high = min(low, key), max(high, key)
			if k > i && key != l.events[k-1].top().MIDI() {
				moved++
			}
		}
		if moved < least {
			i++
			continue
		}
		p := a.at(l, &l.events[i])
		if to := l.events[k-1].bar; to > l.events[i].bar {
			p.To = a.bars[to].Number
		}
		a.add(Finding{Code: "M203", Kind: Observation,
			Message:  fmt.Sprintf("%d notes in a row stay within %d semitones.", k-i, high-low),
			Evidence: []string{fmt.Sprintf("from %s to %s", spelled(l, i, k, low), spelled(l, i, k, high))}, Place: p})
		i = k
	}
}

func spelled(l *line, from, to, key int) string {
	for i := from; i < to; i++ {
		if p := l.events[i].top(); p.MIDI() == key {
			return p.String()
		}
	}
	return ""
}

// ---- Ideas that come back ----

// move is the way from one note of a melody to the next.
type move struct {
	letters int // up or down, in letters: D to F is 2, D to F# too
	keys    int
	ratio   int64 // how much longer the next note is, as a fraction
	per     int64
}

// motif is an idea and all places where it comes.
type motif struct {
	line   *line
	from   int // event
	length int // notes
	uses   []use
}

type use struct {
	line *line
	from int
	how  string // "" for the same steps and lengths
}

const (
	shortIdea = 4 // notes
	longIdea  = 12
	mostIdeas = 4
)

func (l *line) moves() []move {
	out := make([]move, max(0, len(l.events)-1))
	for i := range out {
		x, y := &l.events[i], &l.events[i+1]
		p, q := x.top(), y.top()
		m := move{letters: q.Step + 7*q.Octave - p.Step - 7*p.Octave, keys: q.MIDI() - p.MIDI()}
		// The time from start to start, so that a short note with a rest is like a long one.
		if i+2 < len(l.events) {
			if a, b := y.At.Sub(x.At), l.events[i+2].At.Sub(y.At); a.Num() > 0 && b.Num() > 0 {
				r := b.Div(a)
				m.ratio, m.per = r.Num(), r.Den()
			}
		}
		out[i] = m
	}
	return out
}

// findMotifs looks for groups of notes that come back, the ones that cover the most first.
func (a *analyzer) findMotifs(ctx context.Context) error {
	type group struct {
		l     *line
		moves []move
	}
	var all []group
	for _, l := range a.lines {
		if (l.role == melody || l.role == between) && len(l.events) >= shortIdea {
			all = append(all, group{l, l.moves()})
		}
	}
	type found struct {
		first use
		count int
		last  int // the end of the last one that was counted, so that they do not overlap
		line  *line
		order int
	}
	taken := make([][]bool, len(all))
	for i := range all {
		taken[i] = make([]bool, len(all[i].l.events))
	}
	// The key is only good until the next one, because the bytes are used again.
	buffer := make([]byte, 0, 8*longIdea)
	key := func(m []move) []byte {
		b := buffer[:0]
		for i, x := range m {
			b = append(b, byte(x.letters), byte(x.letters>>8))
			if i < len(m)-1 { // how long the last note is does not count
				b = append(b, byte(x.ratio), byte(x.ratio>>8), byte(x.per), byte(x.per>>8))
			}
		}
		return b
	}
	same := func(m []move) bool { // one note again and again is no idea
		moves := 0
		for _, x := range m {
			if x.letters != 0 {
				moves++
			}
		}
		return moves < 2
	}
	best := map[int][]*found{}
	for n := longIdea; n >= shortIdea; n-- {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		seen := map[string]*found{}
		var order []*found
		for _, g := range all {
			for i := 0; i+n <= len(g.l.events); i++ {
				m := g.moves[i : i+n-1]
				if same(m) || g.l.events[i+n-1].start-g.l.events[i].start > 32 {
					continue
				}
				k := key(m)
				f := seen[string(k)]
				if f == nil {
					f = &found{first: use{line: g.l, from: i}, order: len(order)}
					seen[string(k)] = f
					order = append(order, f)
				}
				if f.line != g.l || i >= f.last {
					f.count, f.line, f.last = f.count+1, g.l, i+n
				}
			}
		}
		for _, f := range order {
			if f.count > 1 {
				best[n] = append(best[n], f)
			}
		}
		slices.SortStableFunc(best[n], func(x, y *found) int { return y.count - x.count })
	}
	lineOf := map[*line]int{}
	for i, g := range all {
		lineOf[g.l] = i
	}
	free := func(l *line, from, n int) bool {
		return !slices.Contains(taken[lineOf[l]][from:from+n], true)
	}
	for len(a.motifs) < mostIdeas {
		// Choose the idea that covers the most notes that are still free.
		var pick *motif
		most := 0.0
		for n := longIdea; n >= shortIdea; n-- {
			for _, f := range best[n][:min(20, len(best[n]))] {
				if worth(f.count, n) <= most || !free(f.first.line, f.first.from, n) {
					continue
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				m := &motif{line: f.first.line, from: f.first.from, length: n}
				want := string(key(all[lineOf[m.line]].moves[m.from : m.from+n-1]))
				for gi, g := range all {
					for i := 0; i+n <= len(g.l.events); i++ {
						if !slices.Contains(taken[gi][i:i+n], true) && string(key(g.moves[i:i+n-1])) == want {
							m.uses = append(m.uses, use{line: g.l, from: i})
							i += n - 1
						}
					}
				}
				if len(m.uses) > 1 && worth(len(m.uses), n) > most {
					pick, most = m, worth(len(m.uses), n)
				}
			}
		}
		if pick == nil {
			break
		}
		mark := func(u use) {
			for i := u.from; i < u.from+pick.length; i++ {
				taken[lineOf[u.line]][i] = true
			}
		}
		for _, u := range pick.uses {
			mark(u)
		}
		// The same idea in another form.
		idea := all[lineOf[pick.line]].moves[pick.from : pick.from+pick.length-1]
		for gi, g := range all {
			for i := 0; i+pick.length <= len(g.l.events); i++ {
				if slices.Contains(taken[gi][i:i+pick.length], true) {
					continue
				}
				if how := variant(idea, g.moves[i:i+pick.length-1]); how != "" {
					u := use{g.l, i, how}
					pick.uses = append(pick.uses, u)
					mark(u)
					i += pick.length - 1
				}
			}
		}
		slices.SortStableFunc(pick.uses, func(x, y use) int { return x.line.events[x.from].At.Cmp(y.line.events[y.from].At) })
		a.motifs = append(a.motifs, pick)
	}
	notes, inside := 0, 0
	for i := range all {
		notes += len(taken[i])
		for _, t := range taken[i] {
			if t {
				inside++
			}
		}
	}
	if notes > 0 {
		a.count.ideas = float64(inside) / float64(notes)
	}
	for _, m := range a.motifs {
		a.tellMotif(m)
	}
	return nil
}

// worth prefers long ideas to short ones that cover as many notes.
func worth(count, notes int) float64 { return float64(count) * math.Pow(float64(notes), 1.5) }

// variant compares two groups of the same number of notes.
func variant(x, y []move) string {
	n := len(x)
	rhythm, upside, back, wrong := true, true, true, 0
	flat := true
	for i := range x {
		if i < n-1 && (x[i].ratio != y[i].ratio || x[i].per != y[i].per) {
			rhythm = false
		}
		upside = upside && x[i].letters == -y[i].letters
		back = back && x[i].letters == -y[n-1-i].letters
		flat = flat && x[i].letters == 0
		if x[i].letters != y[i].letters {
			wrong++
		}
	}
	switch {
	case flat:
		return ""
	case rhythm && upside:
		return "upside down"
	case back && n >= 4:
		return "backwards"
	case wrong == 0 && n >= 4:
		return "in another rhythm"
	case rhythm && wrong <= 2 && n >= 5 && oneNote(x, y):
		return "with one note changed"
	}
	return ""
}

// oneNote reports whether changing one note makes two groups the same.
func oneNote(x, y []move) bool {
	at, off, changed := 0, 0, 0
	for i := range x {
		at += y[i].letters - x[i].letters
		if at != 0 {
			changed++
			off = i
		}
	}
	return changed == 1 && off < len(x)
}

func (a *analyzer) tellMotif(m *motif) {
	first := &m.uses[0]
	how := map[string]int{}
	var also []Place
	start := first.line.events[first.from].top()
	for i, u := range m.uses {
		e := &u.line.events[u.from]
		what := u.how
		if what == "" {
			switch d := e.top().MIDI() - start.MIDI(); {
			case d == 0:
				what = "the same"
			case d%12 == 0:
				what = "in another octave"
			default:
				what = "higher or lower"
			}
		}
		if i == 0 {
			continue
		}
		how[what]++
		if len(also) < 8 {
			also = append(also, labelled(a.at(u.line, e), what))
		}
	}
	var parts []string
	for _, w := range []string{"the same", "in another octave", "higher or lower", "upside down", "backwards", "in another rhythm", "with one note changed"} {
		if how[w] > 0 {
			parts = append(parts, fmt.Sprintf("%s: %d", w, how[w]))
		}
	}
	var notes []theory.Pitch
	for i := range m.length {
		notes = append(notes, first.line.events[first.from+i].top())
	}
	a.add(Finding{Code: "M204", Kind: Fact,
		Message:  fmt.Sprintf("The idea %s comes %d times.", joined(notes), len(m.uses)),
		Evidence: parts, Place: a.at(first.line, &first.line.events[first.from]), Also: also})
}

func joined(notes []theory.Pitch) string {
	var out []string
	for _, n := range notes {
		out = append(out, n.String())
	}
	return strings.Join(out, " ")
}
