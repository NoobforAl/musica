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
// the lowest C, with the root first. It is nil if there is none.
func Shape(open []int, frets int, chord []int) []int {
	const highest, wide = 12, 4
	var best []int
	least := math.MaxInt
	root := chord[0] % 12
	rising := slices.IsSorted(open) // on a ukulele the first string is not the lowest
	at := make([]int, len(open))
	var try func(s, first int)
	try = func(s, first int) {
		if s < len(open) {
			for f := range min(frets, highest) + 1 {
				if f > 0 && (f < first || f >= first+wide) || !slices.ContainsFunc(chord, func(c int) bool { return (open[s]+f-c)%12 == 0 }) {
					continue
				}
				at[s] = f
				try(s+1, first)
			}
			at[s] = -1
			try(s+1, first)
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
		if from < 0 || slices.Contains(at[from:to+1], -1) || len(found) < len(chord) || Fingers(at) > 4 {
			return // a hand cannot strum past a silent string in the middle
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
		try(0, first)
	}
	return best
}
