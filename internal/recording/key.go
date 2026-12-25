package recording

import (
	"math"
	"strings"

	"muselang/internal/theory"
)

// key is the key of a piece.
type key struct {
	tonic  string
	minor  bool
	fifths int // sharps, or flats as a negative number
}

func (k *key) String() string {
	if k.minor {
		return k.tonic + " minor"
	}
	return k.tonic + " major"
}

// lowest is the tonic as a number from 0, which is C, to 11.
func (k *key) lowest() int {
	p, _, _ := theory.ParsePitch(k.tonic)
	p.Octave = 4
	return p.MIDI() % 12
}

// allKeys has each of the 24 keys once, written with few signs.
var allKeys = func() (out []key) {
	for i, tonic := range strings.Fields("Db Ab Eb Bb F C G D A E B F#") {
		out = append(out, key{tonic, false, i - 5})
	}
	for i, tonic := range strings.Fields("Bb F C G D A E B F# C# G# D#") {
		out = append(out, key{tonic, true, i - 5})
	}
	return out
}()

// How well each of the twelve notes fits into a key, counted from its tonic. Carol Krumhansl and
// Edward Kessler asked listeners (1982).
var (
	inMajor = [12]float64{6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88}
	inMinor = [12]float64{6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17}
)

// findKey compares how long each note sounds with what is usual in the 24 keys. It returns nil
// if the music is too short or fits no key.
func findKey(notes []note) *key {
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
	best, closest := 0.6, (*key)(nil)
	for _, k := range allKeys {
		usual := inMajor
		if k.minor {
			usual = inMinor
		}
		if c := alike(sounds, usual, k.lowest()); c > best {
			best, closest = c, &k
		}
	}
	return closest
}

// alike is the correlation of two lists, from -1 to 1. The second begins at a note.
func alike(a, b [12]float64, from int) float64 {
	var ma, mb float64
	for i := range 12 {
		ma += a[i] / 12
		mb += b[i] / 12
	}
	var ab, aa, bb float64
	for i := range 12 {
		x, y := a[(from+i)%12]-ma, b[i]-mb
		ab, aa, bb = ab+x*y, aa+x*x, bb+y*y
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return ab / math.Sqrt(aa*bb)
}
