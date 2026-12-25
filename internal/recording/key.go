package recording

import (
	"math"

	"musicalang/internal/theory"
)

// findKey compares how long each note sounds with what is usual in the 24 keys. It returns nil
// if the music is too short or fits no key.
func findKey(notes []note) *theory.Key {
	var sounds [12]float64
	different := map[int]bool{}
	for _, n := range notes {
		sounds[n.key%12] += min(n.to-n.from, 2) * n.strength
		different[n.key%12] = true
	}
	if len(different) < 4 {
		return nil
	}
	for i := range sounds { // one long note must not decide alone
		sounds[i] = math.Sqrt(sounds[i])
	}
	best, closest := 0.6, (*theory.Key)(nil)
	for _, k := range theory.Keys {
		if c := k.Fit(sounds); c > best {
			best, closest = c, &k
		}
	}
	return closest
}
