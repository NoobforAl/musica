package playability

import (
	"math"

	"musicalang/internal/instrument"
)

// Neck is an instrument with strings.
type Neck struct {
	Open  []int // the keys of the open strings, in the order they are strung
	Frets int   // 0 for a violin
	steps *int  // how many the search may still take; nil has no limit
}

// maxSteps is for one player in one piece. When it is used up, everything counts as playable:
// an instrument with twenty strings and huge chords could otherwise take years.
const maxSteps = 20_000_000

// out uses a step, and reports whether there are none left.
func (n Neck) out() bool {
	if n.steps == nil {
		return false
	}
	*n.steps--
	return *n.steps < 0
}

// reach is how many frets the hand covers when the first finger is at one. They get narrower
// towards the body.
func (n Neck) reach(first int, l Limits) int {
	switch {
	case n.Frets == 0 && n.Open[0] < 33: // a contrabass is large
		return max(3, l.Frame-2)
	case n.Frets == 0:
		return l.Frame
	case first >= 9:
		return l.Frets + 1
	}
	return l.Frets
}

func (n Neck) last() int {
	if n.Frets > 0 {
		return n.Frets
	}
	return 48
}

// shape looks for a string for each note, with the hand covering wide frets from first.
// A guitarist has four fingers, and the first can lie across several strings.
func (n Neck) shape(m Moment, first, wide, fingers int) bool {
	at := make([]int, len(n.Open)) // the fret on each string; -1 is not played
	for i := range at {
		at[i] = -1
	}
	var try func(i int) bool
	try = func(i int) bool {
		if n.out() {
			return true
		}
		if i == len(m.Notes) {
			return n.holds(at, fingers, m.Pizz)
		}
		x := m.Notes[i]
		for s, open := range n.Open {
			fret := x.Key - open
			if at[s] >= 0 || x.Line >= 0 && x.Line != s || fret < 0 || fret > n.last() || fret > 0 && (fret < first || fret >= first+wide) {
				continue
			}
			at[s] = fret
			if try(i + 1) {
				return true
			}
			at[s] = -1
		}
		return false
	}
	return try(0)
}

func (n Neck) holds(at []int, fingers int, pizz bool) bool {
	if n.Frets == 0 { // a bow reaches only strings beside each other
		if pizz {
			return true
		}
		from, to, count := len(at), -1, 0
		for s, f := range at {
			if f >= 0 {
				from, to, count = min(from, s), s, count+1
			}
		}
		return to-from < count
	}
	return instrument.Fingers(at) <= fingers
}

// pressed reports whether some note cannot be an open string.
func (n Neck) pressed(m Moment) bool { return !n.shape(m, 1, 0, 0) }

// Strings follows every place where the left hand can be. Moments that need two notes on one
// string are left out: another rule finds them.
func Strings(n Neck, moments []Moment, l Limits) (out []Problem) {
	const fingers = 4
	steps := maxSteps
	n.steps = &steps
	last := n.last()
	at := make([]float64, last+1) // when the hand was last busy with its first finger here
	reset := func(to float64) {
		for p := range at {
			at[p] = to
		}
	}
	reset(math.Inf(-1))
	step := perFret
	if n.Frets == 0 {
		step = perBow
	}
	before, quick := math.Inf(-1), 0
	for i, m := range moments {
		gap := m.Time - before
		before = m.Time
		if gap >= stroke*l.Slow {
			quick = 0
		} else if quick++; quick > burst {
			out = append(out, Problem{At: i, Kind: Fast, Time: gap})
		}
		if !n.pressed(m) {
			continue
		}
		can := make([]bool, last+1)
		any := false
		for p := 1; p <= last; p++ {
			can[p] = n.shape(m, p, n.reach(p, l), fingers)
			any = any || can[p]
		}
		if !any {
			if x, ok := n.stretch(m); ok {
				x.At = i
				out = append(out, x)
			}
			reset(math.Inf(-1))
			continue
		}
		next := make([]float64, last+1)
		near, reached := math.MaxInt, false
		for p := range next {
			next[p] = math.Inf(1) // the hand cannot be here
			if !can[p] {
				continue
			}
			for q := 1; q <= last; q++ {
				if math.IsInf(at[q], 1) {
					continue
				}
				d := max(p-q, q-p)
				if d == 0 || m.Time-at[q] >= (jump+step*float64(d))*l.Slow {
					next[p], reached = m.Time, true
				} else {
					near = min(near, d)
				}
			}
		}
		if !reached {
			out = append(out, Problem{At: i, Kind: Move, Far: near, Time: gap})
			for p := range next {
				if can[p] {
					next[p] = m.Time
				}
			}
		}
		at = next
	}
	return out
}

// stretch explains why no hand holds these notes.
func (n Neck) stretch(m Moment) (Problem, bool) {
	for wide := 1; wide <= n.last(); wide++ {
		for p := 1; p <= n.last(); p++ {
			if n.shape(m, p, wide, len(n.Open)) {
				if n.out() {
					return Problem{}, false
				}
				if wide <= 4 {
					return Problem{Kind: Fingers}, true
				}
				return Problem{Kind: Stretch, Far: wide}, true
			}
		}
	}
	return Problem{}, false
}
