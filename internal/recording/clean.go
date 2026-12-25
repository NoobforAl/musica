package recording

import (
	"cmp"
	"slices"
)

// together is how far apart notes of one chord can begin, in seconds.
const together = 0.045

// strum is how many notes together are surely a chord that is struck.
const strum = 4

// clean removes what is no note of its own, but only an echo of another. The numbers come from
// comparing the true notes of 63 recordings (Musica, guitars and singers) with what musica-listen heard.
func clean(notes []note) []note {
	slices.SortStableFunc(notes, func(a, b note) int { return cmp.Compare(a.from, b.from) })
	var out []note
	last := map[int]int{} // the place of the last note of each key
	from, to := 0, 0      // the notes that begin together with this one
	for _, n := range notes {
		for notes[from].from < n.from-together {
			from++
		}
		for to < len(notes) && notes[to].from <= n.from+together {
			to++
		}
		// A string that still sounds seems to start again when another one is struck. A real
		// start is much clearer, or many strings are struck.
		if i, ok := last[n.key]; ok && n.from-out[i].to < 0.1 && n.attack < 0.7 && to-from < strum {
			out[i].to = max(out[i].to, n.to)
			continue
		}
		if n.attack < 0.5 && n.strength < 0.4 {
			continue
		}
		last[n.key] = len(out)
		out = append(out, n)
	}
	// Every sound contains quieter, higher ones: an octave above, a twelfth, two octaves.
	all := slices.Clone(out)
	first := 0
	out = slices.DeleteFunc(out, func(n note) bool {
		for first < len(all) && all[first].from < n.from-30 {
			first++
		}
		for _, low := range all[first:] {
			if low.from > n.from+together {
				break
			}
			if d := n.key - low.key; (d == 12 || d == 19 || d == 24) && low.to > n.from+0.03 &&
				(n.strength < 0.65*low.strength || n.attack < 0.5) {
				return true
			}
		}
		return false
	})
	// The notes of a chord begin together.
	for i := 0; i < len(out); {
		k := i + 1
		for k < len(out) && out[k].from-out[i].from < together {
			k++
		}
		for j := i + 1; j < k; j++ {
			out[j].from = out[i].from
		}
		i = k
	}
	return out
}
