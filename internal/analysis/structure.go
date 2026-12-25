package analysis

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"

	"musicalang/internal/timing"
)

// maxBars is how many measures are compared with each other. The time grows with the square.
const maxBars = 2000

// look is what a measure is compared by.
type look struct {
	exact  uint64 // the same notes of the same players
	moved  uint64 // the same, if all of it is higher or lower
	low    int    // the lowest note
	empty  bool
	notes  [12]float64
	size   float64 // of notes, as a length
	starts []timing.Rat
	roots  []float64 // how long each of the 12 roots is the chord
}

// passage is music that comes back.
type passage struct {
	from, again, length int // bars
	up                  int // semitones
}

// part of the form: a section that was written, or one that was found.
type stretch struct {
	name     string
	from, to int // bars
	written  bool
}

func (a *analyzer) looks() {
	a.looked = make([]look, len(a.bars))
	type item struct {
		text string
		key  int
	}
	all := make([][]item, len(a.bars))
	for _, l := range a.lines {
		for i := range l.events {
			e := &l.events[i]
			b := &a.bars[e.bar]
			x := &a.looked[e.bar]
			in := e.At.Sub(b.Start)
			x.starts = append(x.starts, in)
			where := fmt.Sprint(l.part.index, " ", l.voice, " ", in, " ", e.end.Sub(e.At), " ", e.Note.Drum)
			if len(e.pitches) == 0 {
				all[e.bar] = append(all[e.bar], item{where, -1})
			}
			for _, p := range e.pitches {
				all[e.bar] = append(all[e.bar], item{where, p.MIDI()})
			}
		}
	}
	for i := range all {
		x := &a.looked[i]
		x.empty, x.low, x.roots = len(all[i]) == 0, 1000, make([]float64, 12)
		for _, n := range all[i] {
			if n.key >= 0 {
				x.low = min(x.low, n.key)
			}
		}
		exact, moved := fnv.New64a(), fnv.New64a()
		for _, n := range all[i] {
			fmt.Fprint(exact, n.text, " ", n.key, ";")
			if n.key >= 0 {
				n.key -= x.low
			}
			fmt.Fprint(moved, n.text, " ", n.key, ";")
		}
		x.exact, x.moved = exact.Sum64(), moved.Sum64()
		slices.SortFunc(x.starts, timing.Rat.Cmp)
		x.starts = slices.CompactFunc(x.starts, func(p, q timing.Rat) bool { return p.Cmp(q) == 0 })
	}
	for k, s := range a.slices {
		x := &a.looked[s.bar]
		for _, t := range s.tones {
			x.notes[t.key%12] += s.quarters
		}
		if c := a.chords[a.chordAt[k]]; c.shape != nil {
			x.roots[c.root] += s.quarters
		}
	}
	for i := range a.looked {
		x := &a.looked[i]
		for _, n := range x.notes {
			x.size += n * n
		}
		x.size = math.Sqrt(x.size)
	}
}

// alike compares two measures: their notes, their rhythm and their chords. It gives 0 to 1.
func (a *analyzer) alike(i, k int) float64 {
	x, y := &a.looked[i], &a.looked[k]
	if x.empty || y.empty {
		if x.empty && y.empty {
			return 1
		}
		return 0
	}
	if x.exact == y.exact {
		return 1
	}
	notes := 0.0
	if x.size > 0 && y.size > 0 {
		for c := range 12 {
			notes += x.notes[c] * y.notes[c]
		}
		notes /= x.size * y.size
	} else if x.size == y.size {
		notes = 1 // only drums
	}
	both, p, q := 0, 0, 0
	for p < len(x.starts) && q < len(y.starts) {
		switch c := x.starts[p].Cmp(y.starts[q]); {
		case c == 0:
			both, p, q = both+1, p+1, q+1
		case c < 0:
			p++
		default:
			q++
		}
	}
	rhythm := float64(both) / float64(len(x.starts)+len(y.starts)-both)
	same, all := 0.0, 0.0
	for c := range 12 {
		same += min(x.roots[c], y.roots[c])
		all += max(x.roots[c], y.roots[c])
	}
	if all > 0 {
		return 0.4*notes + 0.4*rhythm + 0.2*same/all
	}
	return (notes + rhythm) / 2 // a melody alone, or drums
}

// structure compares the measures with each other.
func (a *analyzer) structure(ctx context.Context) error {
	n := min(len(a.bars), maxBars)
	if n < len(a.bars) {
		a.limits = append(a.limits, fmt.Sprintf("Only the first %d measures were compared with each other.", maxBars))
	}
	a.looks()
	a.nearest = make([]float64, n)
	returned := make([]bool, n)
	table := make([]float32, n*n)
	for i := range n {
		if i%64 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		table[i*n+i] = 1
		for k := range i {
			s := a.alike(i, k)
			table[i*n+k], table[k*n+i] = float32(s), float32(s)
			if !a.looked[i].empty {
				a.nearest[i] = max(a.nearest[i], s)
			}
		}
	}
	a.table, a.tabled = table, n

	// Passages that return, the longest first.
	same := func(i, k int) (int, bool) {
		x, y := &a.looked[i], &a.looked[k]
		if x.empty || y.empty || x.moved != y.moved || x.low == 1000 && x.exact != y.exact {
			return 0, false
		}
		return y.low - x.low, true
	}
	var found []passage
	for d := 1; d < n; d++ {
		for i := 0; i+d < n; {
			up, ok := same(i, i+d)
			if !ok {
				i++
				continue
			}
			k := i + 1
			for k+d < n && k < i+d { // it must not overlap itself
				if u, ok := same(k, k+d); !ok || u != up {
					break
				}
				k++
			}
			if k-i >= 2 {
				found = append(found, passage{i, i + d, k - i, up})
			}
			i = k
		}
	}
	slices.SortStableFunc(found, func(x, y passage) int {
		if x.length != y.length {
			return y.length - x.length
		}
		if x.again != y.again {
			return x.again - y.again
		}
		return x.from - y.from
	})
	for _, p := range found {
		if slices.Contains(returned[p.again:p.again+p.length], true) {
			continue
		}
		for i := range p.length {
			returned[p.again+i] = true
		}
		a.passages = append(a.passages, p)
	}
	a.tellPassages()
	a.divideForm(n)
	return nil
}

// tellPassages reports passages that return, one finding for each passage and all its places.
func (a *analyzer) tellPassages() {
	type group struct {
		from, length int
		also         []Place
		how          []string
	}
	var groups []*group
	for _, p := range a.passages {
		k := slices.IndexFunc(groups, func(g *group) bool { return g.from == p.from && g.length == p.length })
		if k < 0 {
			k = len(groups)
			groups = append(groups, &group{from: p.from, length: p.length})
		}
		g := groups[k]
		how := "the same"
		if p.up != 0 {
			how = fmt.Sprintf("%d semitones %s", max(p.up, -p.up), map[bool]string{true: "higher", false: "lower"}[p.up > 0])
		}
		if len(g.also) < 8 {
			g.also = append(g.also, labelled(a.span(p.again, p.again+p.length), how))
		}
		g.how = append(g.how, fmt.Sprintf("%s: %s", a.numbers(p.again, p.again+p.length), how))
	}
	for _, g := range groups {
		again := "again"
		if len(g.how) > 1 {
			again = fmt.Sprintf("%d more times", len(g.how))
		}
		come := "come"
		if g.length == 1 {
			come = "comes"
		}
		a.add(Finding{Code: "M401", Kind: Fact,
			Message:  fmt.Sprintf("%s %s %s.", strings.ToUpper(a.numbers(g.from, g.from+g.length)[:1])+a.numbers(g.from, g.from+g.length)[1:], come, again),
			Evidence: g.how[:min(8, len(g.how))], Place: a.span(g.from, g.from+g.length), Also: g.also})
	}
}

func (a *analyzer) numbers(from, to int) string {
	if to-from == 1 {
		return fmt.Sprintf("measure %d", a.bars[from].Number)
	}
	return fmt.Sprintf("measures %d to %d", a.bars[from].Number, a.bars[to-1].Number)
}

func (a *analyzer) like(i, k int) float64 { return float64(a.table[i*a.tabled+k]) }

// divideForm takes the sections that are written. Without any, it looks for places where the
// music before and after differs, and each side is alike in itself (Foote, 2000).
func (a *analyzer) divideForm(n int) {
	for _, s := range a.p.Timeline.Sections {
		if s.From < s.To && s.To <= n && !slices.ContainsFunc(a.form, func(x stretch) bool { return s.From < x.to && x.from < s.To }) {
			a.form = append(a.form, stretch{strings.Trim(s.Name, `"`), s.From, s.To, true})
		}
	}
	if len(a.form) > 0 {
		return
	}
	const wide = 4 // measures on each side
	news := make([]float64, n)
	for i := wide; i+wide <= n; i++ {
		inside, across := 0.0, 0.0
		for p := range wide {
			for q := range wide {
				inside += (a.like(i-1-p, i-1-q) + a.like(i+p, i+q)) / 2
				across += a.like(i-1-p, i+q)
			}
		}
		news[i] = (inside - across) / (wide * wide)
	}
	start := 0
	for i := wide; i+wide <= n; i++ {
		if news[i] < 0.3 || i-start < wide || slices.Max(news[max(0, i-wide+1):min(n, i+wide)]) > news[i] || news[i-1] == news[i] {
			continue
		}
		a.form = append(a.form, stretch{from: start, to: i})
		start = i
		a.add(Finding{Code: "M402", Kind: Interpretation, Confidence: round(min(1, news[i])),
			Message:  "The music changes clearly here, as if a new part begins.",
			Evidence: []string{fmt.Sprintf("the four measures before and after differ by %.0f%%", 100*news[i])}, Place: a.span(i, i+1)})
	}
	if start > 0 {
		a.form = append(a.form, stretch{from: start, to: n})
	}
	// Letters, as musicians use them: A B A.
	for i := range a.form {
		x := &a.form[i]
		for k := range i {
			if a.related(*x, a.form[k]) >= 0.75 {
				x.name = a.form[k].name
				break
			}
		}
		if x.name == "" {
			used := map[string]bool{}
			for _, y := range a.form[:i] {
				used[y.name] = true
			}
			x.name = string(rune('A' + min(len(used), 25)))
		}
	}
}

// related is how much two stretches have in common: for each measure of the shorter one, the
// measure of the other that is most like it.
func (a *analyzer) related(x, y stretch) float64 {
	if x.to-x.from > y.to-y.from {
		x, y = y, x
	}
	sum := 0.0
	for i := x.from; i < x.to; i++ {
		best := 0.0
		for k := y.from; k < y.to; k++ {
			best = max(best, a.like(i, k))
		}
		sum += best
	}
	return sum / float64(x.to-x.from)
}
