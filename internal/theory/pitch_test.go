package theory

import "testing"

func TestMirror(t *testing.T) {
	read := func(s string) Pitch {
		p, octave, ok := ParsePitch(s)
		if !ok || octave == "" {
			t.Fatal(s)
		}
		return p
	}
	for _, c := range [][3]string{
		{"E4", "C4", "Ab3"}, {"D4", "C4", "Bb3"}, {"F4", "C4", "G3"}, {"C4", "C4", "C4"}, {"Bb3", "C4", "D4"},
		{"C4", "D4", "E4"}, {"G4", "F#4", "E#4"}, {"C5", "E4", "G#3"},
	} {
		if got := read(c[0]).Mirror(read(c[1]), Key{}).String(); got != c[2] {
			t.Errorf("%s mirrored %s is %s, want %s", c[0], c[1], got, c[2])
		}
	}
	// It sounds as far below as it was above, and twice is the same note with the same name.
	for _, key := range []Key{{}, NewKey(Pitch{Step: 1, Octave: 4}, false), NewKey(Pitch{Step: 2, Alter: -1, Octave: 4}, true)} {
		for _, axis := range []string{"C4", "F#4"} {
			x := read(axis)
			for step := range 14 {
				for alter := -1; alter <= 1; alter++ {
					p := Pitch{Step: step % 7, Alter: alter, Octave: 3 + step/7}
					q := p.Mirror(x, key)
					if q.MIDI()-x.MIDI() != x.MIDI()-p.MIDI() {
						t.Errorf("%v mirrored %s is %v", p, axis, q)
					}
					letters := func(p Pitch) int { return 7*p.Octave + p.Step }
					if letters(p)+letters(q) != 2*letters(x) {
						if axis != "F#4" || p.Step != 3 || p.Alter != -1 { // Fb would become F with three sharps
							t.Errorf("%v mirrored %s is %v, which has other letters", p, axis, q)
						}
					} else if again := q.Mirror(x, key); again != p {
						t.Errorf("%v mirrored %s twice is %v", p, axis, again)
					}
				}
			}
		}
	}
}
