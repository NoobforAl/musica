package theory

import (
	"math"
	"strings"
)

// Keys has each of the 24 keys once, written with few signs: first the major ones, then the minor
// ones, both from many flats to many sharps.
var Keys = func() (out []Key) {
	for i, minor := range []bool{false, true} {
		for tonic := range strings.FieldsSeq([]string{"Db Ab Eb Bb F C G D A E B F#", "Bb F C G D A E B F# C# G# D#"}[i]) {
			p, _, _ := ParsePitch(tonic)
			out = append(out, NewKey(p, minor))
		}
	}
	return out
}()

// tonics are the usual ones as numbers. The deep check asks for them very often.
var tonics = func() map[string]int {
	out := map[string]int{}
	for step := range semitones {
		for alter := -1; alter <= 1; alter++ {
			p := Pitch{Step: step, Alter: alter, Octave: 4}
			out[p.Class()] = p.MIDI() % 12
		}
	}
	return out
}()

// Lowest is the tonic as a number from 0, which is C, to 11.
func (k Key) Lowest() int {
	if low, usual := tonics[k.Tonic]; usual || k.Tonic == "" {
		return low
	}
	p, _, _ := ParsePitch(k.Tonic)
	p.Octave = 4
	return p.MIDI() % 12
}

// Has reports whether a note belongs to the key. In minor, the raised sixth and seventh do too.
func (k Key) Has(p Pitch) bool {
	// On the circle of fifths the notes of a key stand together, from F to B in C major.
	place := [7]int{0, 2, 4, -1, 1, 3, 5}[p.Step] + 7*p.Alter - k.Fifths
	return place >= -1 && place <= 5 || k.Minor && (place == 6 || place == 8) // F# and G# in A minor
}

// How well each of the twelve notes fits into a key, counted from its tonic. Carol Krumhansl and
// Edward Kessler asked listeners (1982).
var (
	inMajor = [12]float64{6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88}
	inMinor = [12]float64{6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17}
)

// Fit compares how much each of the twelve notes sounds, counted from C, with what is usual in a
// key. It is a correlation, from -1 to 1.
func (k Key) Fit(sounds [12]float64) float64 {
	usual, from := inMajor, k.Lowest()
	if k.Minor {
		usual = inMinor
	}
	var ma, mb float64
	for i := range 12 {
		ma += sounds[i] / 12
		mb += usual[i] / 12
	}
	var ab, aa, bb float64
	for i := range 12 {
		x, y := sounds[(from+i)%12]-ma, usual[i]-mb
		ab, aa, bb = ab+x*y, aa+x*x, bb+y*y
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return ab / math.Sqrt(aa*bb)
}
