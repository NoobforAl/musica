package sema

import (
	"fmt"
	"slices"
)

// reach is where a tempo, meter or key was written to count, as indexes of measures.
type reach struct {
	first, end int  // end is the measure after the last one
	only       bool // it has "to"; without it, the setting goes on
}

// begins is a measure where another setting begins to count: an index into the list, or -1 for
// what counts when nothing is written.
type begins struct{ measure, which int }

// counts finds where each setting begins to count, in n measures. A few measures win over what
// goes on. Otherwise the latest start wins, then the one written later. read gives the reach of
// a setting, and whether what counted before comes back after it.
func counts[T any](n int, list []T, read func(T) (reach, bool)) []begins {
	order := make([]int, len(list))
	var cuts []int
	for i, x := range list {
		order[i] = i
		r, back := read(x)
		cuts = append(cuts, r.first)
		if back {
			cuts = append(cuts, r.end)
		}
	}
	first := func(i int) int { r, _ := read(list[i]); return r.first }
	slices.SortStableFunc(order, func(a, b int) int { return first(a) - first(b) })
	slices.Sort(cuts)
	var out []begins
	next, on, now := 0, -1, -1 // on is what goes on
	var open []int             // those for a few measures that have begun, the latest last
	for _, m := range slices.Compact(cuts) {
		if m >= n {
			break
		}
		for ; next < len(order) && first(order[next]) == m; next++ {
			i := order[next]
			r, back := read(list[i])
			if back {
				open = append(open, i)
				continue
			}
			// A change over a few measures goes on after them, so it also wins over what starts with it.
			if on >= 0 && first(on) == m {
				if old, _ := read(list[on]); old.only && !r.only {
					continue
				}
			}
			on = i
		}
		for len(open) > 0 {
			if r, _ := read(list[open[len(open)-1]]); m < r.end {
				break
			}
			open = open[:len(open)-1]
		}
		which := on
		if len(open) > 0 {
			which = open[len(open)-1]
		}
		if which != now || len(out) == 0 {
			out = append(out, begins{m, which})
		}
		now = which
	}
	return out
}

func (x tempoAt) gradual() bool { return x.from.Cmp(x.to) != 0 }

// crossing finds tempos that begin or go on while another one changes slowly. Nobody could say
// how fast the music is there.
func (b *builder) crossing() {
	for i, slow := range b.tempos {
		if !slow.gradual() {
			continue
		}
		for k, x := range b.tempos {
			switch {
			case i == k, !slow.only && !x.only, // each is for one measure, or goes on: the later one wins
				x.gradual() && k < i, // reported at the later one
				!x.only && !x.gradual() && x.first <= slow.first,
				x.first >= slow.end, (x.only || x.gradual()) && x.end <= slow.first:
				continue
			}
			where := fmt.Sprintf("from measure %d to %d", b.number(slow.first), b.number(slow.end-1))
			if slow.end-slow.first == 1 {
				where = fmt.Sprintf("in measure %d", b.number(slow.first))
			}
			help := "Write only one tempo for these measures."
			if slow.end < len(b.p.Timeline.Measures) {
				help = fmt.Sprintf("Write only one tempo for these measures, or start this one at measure %d.", b.number(slow.end))
			}
			b.fail(x.at, "E709", "The tempo already changes slowly "+where+".", help).See(b.s.file, slow.at, "the slow change")
			return
		}
	}
}
