package instrument

import (
	"math"
	"slices"
)

// Fingers counts the fingers of the left hand for a fret on each string: 0 is an open string
// and -1 is not played. The first finger can lie across several strings, if none of them must
// sound open.
func Fingers(frets []int) int {
	low, pressed := math.MaxInt, 0
	for _, f := range frets {
		if f > 0 {
			pressed++
			low = min(low, f)
		}
	}
	from := slices.Index(frets, low)
	if from < 0 {
		return 0
	}
	to, lying := from, 0
	for s := from; s < len(frets); s++ {
		if frets[s] == low {
			to = s
			lying++
		}
	}
	if slices.Contains(frets[from:to], 0) {
		return pressed
	}
	return pressed - lying + 1
}

// Shape finds a way to hold a chord on a fretted instrument: a fret for each string, or -1.
// open are the keys of the open strings. chord are the notes of the chord as semitones above
// the lowest C, with the root first. It is nil if there is none. steps is how long it may search: a guitar needs
// some thousands, but an instrument with very many strings would never end.
func Shape(open []int, frets int, chord []int, steps *int) []int {
	const highest, wide = 12, 4
	var best []int
	least := math.MaxInt
	root := chord[0] % 12
	rising := slices.IsSorted(open) // on a ukulele the first string is not the lowest
	at := make([]int, len(open))
	// ended says that a string after the played ones is silent. A hand cannot strum past it,
	// so all later ones are silent too.
	var try func(s, first int, begun, ended bool)
	try = func(s, first int, begun, ended bool) {
		if *steps--; *steps < 0 || Fingers(at[:s]) > 4 {
			return
		}
		if s < len(open) {
			for f := range min(frets, highest) + 1 {
				if ended || f > 0 && (f < first || f >= first+wide) || !slices.ContainsFunc(chord, func(c int) bool { return (open[s]+f-c)%12 == 0 }) {
					continue
				}
				at[s] = f
				try(s+1, first, true, false)
			}
			at[s] = -1
			try(s+1, first, begun, begun)
			return
		}
		from, to, found := -1, -1, map[int]bool{}
		for i, f := range at {
			if f >= 0 {
				if from < 0 {
					from = i
				}
				to = i
				found[(open[i]+f)%12] = true
			}
		}
		if len(found) < len(chord) {
			return
		}
		cost := 3*(from+len(at)-1-to) + 3*Fingers(at)
		if rising && (open[from]+at[from])%12 != root {
			cost += 20
		}
		high := 0
		for _, f := range at {
			high = max(high, f)
		}
		if cost += 2 * high; cost < least {
			least, best = cost, slices.Clone(at)
		}
	}
	for first := 1; first <= min(frets, highest); first++ {
		try(0, first, false, false)
	}
	return best
}
