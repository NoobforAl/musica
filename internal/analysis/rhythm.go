package analysis

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"musicalang/internal/timing"
)

// beatOf is the beat that people count: a dotted quarter in 6/8, a quarter in 3/4.
func beatOf(m timing.Meter) timing.Rat {
	if m.Unit >= 8 && m.Beats%3 == 0 && m.Beats > 3 {
		return timing.R(3, m.Unit)
	}
	return timing.R(1, m.Unit)
}

// levels are the distances between places of the same weight, from the whole measure to a
// sixty-fourth note.
func levels(m timing.Meter) []timing.Rat {
	out := []timing.Rat{m.Length()}
	b := beatOf(m)
	if n := m.Length().Div(b); n.Den() == 1 && n.Num()%2 == 0 && n.Num() > 2 {
		out = append(out, m.Length().Div(timing.R(2, 1)))
	}
	if m.Length() != b {
		out = append(out, b)
	}
	if b.Num() == 3 {
		b = timing.R(1, m.Unit)
		out = append(out, b)
	}
	for timing.R(1, 64).Less(b) {
		b = b.Div(timing.R(2, 1))
		out = append(out, b)
	}
	return out
}

// weight is the level of a position in the measure: 0 for the first beat, and more for weaker
// places.
func weight(at timing.Rat, from []timing.Rat) int {
	for i, l := range from {
		if at.Div(l).Den() == 1 {
			return i
		}
	}
	return len(from)
}

// syncopation says how much stronger the strongest place is that a note lasts over than the place
// where it starts (Longuet-Higgins and Lee, 1984). It is 0 for a usual note.
func syncopation(at, end timing.Rat, from []timing.Rat) int {
	w := weight(at, from)
	for i := range min(w, len(from)) {
		next := from[i].Times(at.Div(from[i]).Floor() + 1)
		if next.Less(end) {
			return w - i
		}
	}
	return 0
}

// pulse is what the measurements of rhythm collect in one measure.
type pulse struct {
	starts     int     // different places where notes start
	density    float64 // starts in a second
	syncopated float64 // the mean of all notes that are not drums
	off        float64 // the share of notes that are syncopated
	cell       string  // the starts of all lines with a pitch, if they share one rhythm
	three      *event  // a note that divides the beat in three, while another divides it in two
	threeLine  *line
	two        *event
	twoLine    *line
}

func (a *analyzer) rhythm() {
	n := len(a.bars)
	a.pulses = make([]pulse, n)
	starts := make([]map[timing.Rat]bool, n)
	cells := make([][]string, n)
	type split struct {
		e *event
		l *line
	}
	type place struct{ bar, beat int }
	threes, twos := map[place]split{}, map[place]split{}
	var order []place
	grids := map[timing.Meter][]timing.Rat{}
	counted := make([]int, n)
	lengths := map[float64]int{}
	for _, l := range a.lines {
		var cell strings.Builder
		at := -1
		flush := func() {
			if at >= 0 && l.role != beat {
				cells[at] = append(cells[at], cell.String())
			}
			cell.Reset()
		}
		for i := range l.events {
			e := &l.events[i]
			b := &a.bars[e.bar]
			if e.bar != at {
				flush()
				at = e.bar
			}
			in := e.At.Sub(b.Start)
			fmt.Fprint(&cell, in, "+", e.end.Sub(e.At), " ")
			if starts[e.bar] == nil {
				starts[e.bar] = map[timing.Rat]bool{}
			}
			starts[e.bar][in] = true
			if l.role == melody || l.role == between {
				lengths[e.quarters]++
			}
			grid := grids[b.Meter]
			if grid == nil {
				grid = levels(b.Meter)
				grids[b.Meter] = grid
			}
			if l.role != beat {
				// The next start counts, not the end: a short note with a rest fills its time too.
				until := e.end
				if i+1 < len(l.events) && e.At.Less(l.events[i+1].At) {
					until = l.events[i+1].At
				}
				if top := b.End(); top.Less(until) && !top.Less(e.end) {
					until = top
				}
				if s := syncopation(in, until.Sub(b.Start), grid); s > 0 && in.Div(grid[len(grid)-1]).Den() == 1 {
					a.pulses[e.bar].syncopated += float64(s)
					a.pulses[e.bar].off++
				}
				counted[e.bar]++
			}
			// Where the note divides its beat.
			whole := in.Div(beatOf(b.Meter))
			p := place{e.bar, int(whole.Floor())}
			switch d := whole.Sub(timing.R(whole.Floor(), 1)).Den(); {
			case d%3 == 0:
				if _, ok := threes[p]; !ok {
					threes[p] = split{e, l}
					order = append(order, p)
				}
			case d%2 == 0:
				if _, ok := twos[p]; !ok {
					twos[p] = split{e, l}
				}
			}
		}
		flush()
	}
	for i := range a.pulses {
		p := &a.pulses[i]
		p.starts = len(starts[i])
		if s := a.bars[i].seconds(); s > 0 {
			p.density = float64(p.starts) / s
		}
		if counted[i] > 0 {
			p.syncopated /= float64(counted[i])
			p.off /= float64(counted[i])
		}
		if len(cells[i]) > 0 && !slices.ContainsFunc(cells[i], func(c string) bool { return c != cells[i][0] }) {
			p.cell = cells[i][0]
		}
	}
	for _, p := range order {
		x := threes[p]
		y, both := twos[p]
		if both && x.l != y.l && a.pulses[p.bar].three == nil {
			q := &a.pulses[p.bar]
			q.three, q.threeLine, q.two, q.twoLine = x.e, x.l, y.e, y.l
		}
	}
	a.lengths = entropy(lengths)

	a.runs(func(i int) string { return a.pulses[i].cell }, 8, func(from, to int) {
		what := strings.Count(a.pulses[from].cell, " ")
		a.add(Finding{Code: "M301", Kind: Observation,
			Message:  fmt.Sprintf("Everybody plays the same rhythm in %d measures, one after the other.", to-from),
			Evidence: []string{fmt.Sprintf("%d notes in each measure, always at the same places", what)}, Place: a.span(from, to)})
	})
	a.runs(func(i int) string {
		if p := a.pulses[i]; p.off >= 0.5 && counted[i] >= 3 {
			return "off"
		}
		return ""
	}, 2, func(from, to int) {
		var share float64
		for i := from; i < to; i++ {
			share += a.pulses[i].off / float64(to-from)
		}
		a.add(Finding{Code: "M303", Kind: Observation,
			Message:  "Most notes start on a weak place and last over a stronger one.",
			Evidence: []string{fmt.Sprintf("%.0f%% of the notes", 100*share)}, Place: a.span(from, to)})
	})
	a.against()
	for i := 1; i < n; i++ {
		x, y := a.pulses[i-1], a.pulses[i]
		more := y.density >= 4*x.density
		if min(x.starts, y.starts) == 0 || max(x.starts, y.starts) < 8 || i == n-1 && !more || !more && x.density < 4*y.density {
			continue // the last measure is often one long chord
		}
		word := "fewer"
		if more {
			word = "more"
		}
		a.add(Finding{Code: "M304", Kind: Observation,
			Message:  fmt.Sprintf("Suddenly there are many %s notes than in the measure before.", word),
			Evidence: []string{fmt.Sprintf("%.1f starts in a second before, and %.1f here", x.density, y.density)}, Place: a.span(i, i+1)})
	}
}

// against reports three against two, once for each pair of lines.
func (a *analyzer) against() {
	type pair struct{ three, two *line }
	places := map[pair][]int{}
	var order []pair
	for i := range a.pulses {
		if p := &a.pulses[i]; p.three != nil {
			k := pair{p.threeLine, p.twoLine}
			if places[k] == nil {
				order = append(order, k)
			}
			places[k] = append(places[k], i)
		}
	}
	for _, k := range order {
		list := places[k]
		p := &a.pulses[list[0]]
		also := []Place{labelled(a.at(k.two, p.two), "in two")}
		for _, i := range list[1:min(8, len(list))] {
			also = append(also, labelled(a.at(k.three, a.pulses[i].three), "again"))
		}
		a.add(Finding{Code: "M302", Kind: Fact,
			Message:  fmt.Sprintf("%s divides the beat in three, and %s divides it in two.", k.three.name(), k.two.name()),
			Evidence: []string{"in " + counting(len(list), "measure")}, Place: a.at(k.three, p.three), Also: also})
	}
}

// runs calls fn for measures in a row that have the same word, if there are enough of them.
func (a *analyzer) runs(word func(int) string, least int, fn func(from, to int)) {
	for i := 0; i < len(a.bars); {
		k := i + 1
		for k < len(a.bars) && word(k) == word(i) {
			k++
		}
		if word(i) != "" && k-i >= least {
			fn(i, k)
		}
		i = k
	}
}

// entropy measures variety in bits: 0 if all are equal, 1 for two that are equally common.
func entropy[K comparable](count map[K]int) float64 {
	all := 0
	var list []int
	for _, c := range count {
		all += c
		list = append(list, c)
	}
	slices.Sort(list) // so that the sum is always the same
	out := 0.0
	for _, c := range list {
		p := float64(c) / float64(all)
		out -= p * math.Log2(p)
	}
	return max(0, out)
}

func counting(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
