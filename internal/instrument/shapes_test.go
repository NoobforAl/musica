package instrument

import (
	"fmt"
	"strings"
	"testing"
)

func TestShape(t *testing.T) {
	kinds := map[string][]int{"": {0, 4, 7}, "m": {0, 3, 7}, "7": {0, 4, 7, 10}, "m7": {0, 3, 7, 10}, "maj7": {0, 4, 7, 11}, "dim": {0, 3, 6}, "sus4": {0, 5, 7}}
	tunings := map[string][]int{
		"guitar": {40, 45, 50, 55, 59, 64}, "drop D": {38, 45, 50, 55, 59, 64}, "open G": {38, 43, 50, 55, 59, 62},
		"ukulele": {67, 60, 64, 69}, "mandolin": {55, 62, 69, 76}, "bass": {28, 33, 38, 43},
	}
	for name, open := range tunings {
		for kind, steps := range kinds {
			for root := range 12 {
				var chord []int
				for _, s := range steps {
					chord = append(chord, root+s)
				}
				left := 200_000
				shape := Shape(open, 15, chord, &left)
				if shape == nil {
					if name != "bass" && name != "mandolin" {
						t.Errorf("%s: no shape for %d%s", name, root, kind)
					}
					continue
				}
				if left < 100_000 {
					t.Errorf("%s: the search took %d steps", name, 200_000-left)
				}
				low, high, notes := 99, 0, map[int]bool{}
				for s, f := range shape {
					if f > 0 {
						low, high = min(low, f), max(high, f)
					}
					if f >= 0 {
						notes[(open[s]+f-root+12)%12] = true
					}
				}
				if Fingers(shape) > 4 || high-low > 3 && high > 0 && low < 99 || len(notes) != len(steps) {
					t.Errorf("%s %d%s: %v", name, root, kind, shape)
				}
			}
		}
	}
	// The search finds the shapes that every guitarist learns first.
	for want, chord := range map[string][]int{"022000": {4, 7, 11}, "022100": {4, 8, 11}, "x02210": {9, 0, 4}, "x32010": {0, 4, 7}, "xx0232": {2, 6, 9}} {
		steps := 10_000
		got := strings.ReplaceAll(strings.Trim(strings.ReplaceAll(fmt.Sprint(Shape(tunings["guitar"], 19, chord, &steps)), " ", ""), "[]"), "-1", "x")
		if got != want {
			t.Errorf("%v: %s, not %s", chord, got, want)
		}
	}
}
