package theory

import "testing"

func pitch(t *testing.T, s string) Pitch {
	p, octave, ok := ParsePitch(s)
	if !ok || octave == "" {
		t.Fatalf("%s is not a pitch", s)
	}
	return p
}

func TestMIDI(t *testing.T) {
	for s, want := range map[string]int{"C4": 60, "A4": 69, "B3": 59, "Cb4": 59, "B#3": 60, "Sol4": 67, "Si3": 59, "F##4": 67, "A0": 21, "C8": 108} {
		if got := pitch(t, s).MIDI(); got != want {
			t.Errorf("%s = %d, want %d", s, got, want)
		}
	}
}

func TestUp(t *testing.T) {
	d := NewKey(Pitch{Step: 1}, true)
	for _, c := range []struct {
		from, by string
		down     bool
		want     string
	}{
		{"B4", "perfectFifth", false, "F#5"}, {"C4", "m2", true, "B3"}, {"C4", "P8", false, "C5"},
		{"Bb3", "M3", false, "D4"}, {"D4", "4", false, "F#4"}, {"D4", "8", false, "Bb4"}, {"C4", "12", true, "C3"},
		{"F4", "aug4", false, "B4"}, {"C4", "M9", false, "D5"}, {"C4", "P5", true, "F3"},
	} {
		by, ok := ParseInterval(c.by)
		if !ok {
			t.Fatal(c.by)
		}
		if got := pitch(t, c.from).Up(by, c.down, d); got.String() != c.want {
			t.Errorf("%s by %s = %s, want %s", c.from, c.by, got, c.want)
		}
	}
	for _, bad := range []string{"m5", "P3", "M4", "P0", "x"} {
		if _, ok := ParseInterval(bad); ok {
			t.Errorf("%s should not be an interval", bad)
		}
	}
}

func TestSpellKeepsTheSound(t *testing.T) {
	for fifths := -7; fifths <= 7; fifths++ {
		for m := range 128 {
			if got := (Key{Fifths: fifths}).Spell(m).MIDI(); got != m {
				t.Fatalf("key %d: %d became %d", fifths, m, got)
			}
		}
	}
}

func TestLowest(t *testing.T) {
	for tonic, want := range map[string]int{"": 0, "C": 0, "Cb": 11, "B#": 0, "F#": 6, "Bb": 10, "A": 9, "F##": 7, "Sol": 7} {
		if got := (Key{Tonic: tonic}).Lowest(); got != want {
			t.Errorf("%s = %d, want %d", tonic, got, want)
		}
	}
}
