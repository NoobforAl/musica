package hands

import (
	"slices"
	"strings"
	"testing"

	"musicalang/internal/instrument"
)

// played is what a player of the library does for one sounding note.
func played(t *testing.T, kind, note string) Touch {
	t.Helper()
	return *windRange(t, kind, note, note)[midi(note)]
}

// windRange is what a player does for every note between two, by its key.
func windRange(t *testing.T, kind, low, high string) map[int]*Touch {
	t.Helper()
	p := windScale(kind, low, high)
	if !p.wind(kind) {
		t.Fatalf("%s is unknown", kind)
	}
	out := map[int]*Touch{}
	for i := range p.Steps {
		x := &p.Steps[i].Touches[0]
		out[x.Key] = x
	}
	return out
}

func windScale(kind, low, high string) *Part {
	p := &Part{Instrument: kind}
	for key := midi(low); key <= midi(high); key++ {
		p.Steps = append(p.Steps, Step{Touches: []Touch{{Key: key}}})
	}
	return p
}

var winds = []string{
	"Trumpet", "Horn", "Tuba", "Euphonium", "Trombone", "BassTrombone",
	"Piccolo", "Flute", "Oboe", "EnglishHorn", "Clarinet", "BassClarinet", "Bassoon", "Contrabassoon",
	"SopranoRecorder", "AltoRecorder", "SopranoSax", "AltoSax", "TenorSax", "BaritoneSax",
}

// These sounding notes are in the range, but no two charts agree on them.
var unknown = map[string][]string{
	"BassTrombone":  {"B1"},
	"Oboe":          {"F#6", "G6"},
	"Clarinet":      {"G#6", "A6", "A#6"},
	"BassClarinet":  {"E5"},
	"Contrabassoon": {"D#2", "C#3", "D#3", "G3", "G#3", "A3", "A#3"},
}

func TestWindRanges(t *testing.T) {
	for _, kind := range winds {
		inst := instrument.Built[kind]
		if inst == nil {
			t.Fatalf("%s is not in the library", kind)
		}
		var missing []string
		notes := windRange(t, kind, inst.Low, inst.High)
		for key := midi(inst.Low); key <= midi(inst.High); key++ {
			if x := notes[key]; !x.Known {
				missing = append(missing, noteName(key))
				if x.Press != nil || x.Slide != 0 {
					t.Errorf("%s: %s is unknown, but has %+v", kind, noteName(key), x)
				}
			}
		}
		if !slices.Equal(missing, unknown[kind]) {
			t.Errorf("%s: %v are unknown, not %v", kind, missing, unknown[kind])
		}
	}
	if p := (&Part{}); p.wind("Piano") || p.Picture != "" {
		t.Error("a piano is no wind instrument")
	}
}

func TestWindNames(t *testing.T) {
	for kind, w := range woodwinds {
		used := map[string]bool{}
		for _, table := range []map[string]string{w.table, w.also} {
			for note, entry := range table {
				if noteName(midi(note)) != note {
					t.Errorf("%s: %s is no name of the tables", kind, note)
				}
				if entry == "?" {
					continue
				}
				last := map[string]bool{}
				for _, key := range keysOf(entry) {
					key = strings.TrimPrefix(key, "half ")
					if !slices.Contains(w.parts, key) || last[key] {
						t.Errorf("%s %s: %q", kind, note, key)
					}
					used[key], last[key] = true, true
				}
			}
		}
		for _, part := range w.parts {
			if !used[part] {
				t.Errorf("%s: no note uses %s", kind, part)
			}
		}
	}
}

// Two neighbours cannot have the same keys, valves or position: players have no other way to
// tell the instrument which of the two they want.
func TestWindNeighbours(t *testing.T) {
	for _, kind := range winds {
		inst := instrument.Built[kind]
		notes := windRange(t, kind, inst.Low, inst.High)
		for key := midi(inst.Low); key < midi(inst.High); key++ {
			a, b := notes[key], notes[key+1]
			if a.Known && b.Known && a.Slide == b.Slide && slices.Equal(a.Press, b.Press) {
				t.Errorf("%s: %s and the next note are both %v %d", kind, noteName(key), a.Press, a.Slide)
			}
		}
	}
}

func TestBrass(t *testing.T) {
	for _, x := range []struct{ kind, note, press string }{
		{"Trumpet", "E3", "1 2 3"}, // written F#3
		{"Trumpet", "Bb3", ""},     // C4
		{"Trumpet", "C4", "1 3"},   // D4
		{"Trumpet", "G4", "1 2"},   // A4
		{"Trumpet", "B4", "1 2"},   // C#5
		{"Trumpet", "D5", ""},      // E5
		{"Trumpet", "F#5", "2 3"},  // G#5
		{"Trumpet", "A5", "2"},     // B5
		{"Horn", "B1", "1 2 3"},    // F#2
		{"Horn", "F3", ""},         // C4
		{"Horn", "B3", "2"},        // F#4
		{"Horn", "C4", ""},         // G4
		{"Horn", "C#4", "thumb 2 3"},
		{"Horn", "D4", "thumb 1 2"}, // A4
		{"Horn", "F4", "thumb"},     // C5
		{"Horn", "B4", "thumb 2"},   // F#5
		{"Horn", "F5", "thumb"},     // C6
		{"Euphonium", "E2", "2 4"},
		{"Euphonium", "F2", "4"},
		{"Euphonium", "Bb2", ""},
		{"Euphonium", "C#4", "2"},
		{"Euphonium", "D4", ""},
		{"Euphonium", "Bb4", ""},
		{"Tuba", "D1", "1 2 4"},
		{"Tuba", "Eb1", "1 4"},
		{"Tuba", "Bb1", ""},
		{"Tuba", "C2", "4"},
		{"Tuba", "G2", "1 2"},
		{"Tuba", "D3", ""},
	} {
		if got := played(t, x.kind, x.note); strings.Join(got.Press, " ") != x.press || !got.Known {
			t.Errorf("%s %s: %+v", x.kind, x.note, got)
		}
	}
	for kind, low := range map[string]string{"Trumpet": "D#3", "Tuba": "C#1", "Horn": "A#1"} {
		if played(t, kind, low).Known {
			t.Errorf("%s cannot play %s", kind, low)
		}
	}
}

func TestTrombone(t *testing.T) {
	for _, x := range []struct {
		kind, note string
		slide      int
		thumb      bool
	}{
		{"Trombone", "E2", 7, false},
		{"Trombone", "Bb2", 1, false},
		{"Trombone", "B2", 7, false},
		{"Trombone", "F#3", 5, false},
		{"Trombone", "C4", 3, false},
		{"Trombone", "D4", 1, false},
		{"Trombone", "F#4", 3, false},
		{"Trombone", "G4", 2, false},
		{"Trombone", "Bb4", 1, false},
		{"BassTrombone", "Bb1", 1, false},
		{"BassTrombone", "C2", 7, true},
		{"BassTrombone", "Eb2", 3, true},
		{"BassTrombone", "F2", 1, true},
		{"BassTrombone", "G2", 4, false},
		{"BassTrombone", "G4", 2, false},
	} {
		got := played(t, x.kind, x.note)
		if got.Slide != x.slide || slices.Contains(got.Press, "thumb") != x.thumb || !got.Known {
			t.Errorf("%s %s: %+v", x.kind, x.note, got)
		}
	}
}

func TestWoodwinds(t *testing.T) {
	for _, x := range []struct{ kind, note, press string }{
		{"Flute", "F4", "thumb 1 2 3 4 Eb key"},
		{"Flute", "D5", "thumb 2 3 4 5 6"},
		{"Piccolo", "D5", "thumb 1 2 3 4 5 6"}, // written D4
		{"Oboe", "D5", "half 1 2 3 4 5 6"},
		{"EnglishHorn", "G4", "half 1 2 3 4 5 6"},                   // D5
		{"Clarinet", "F4", ""},                                      // G4
		{"Clarinet", "Bb4", "register key thumb 1 2 3 4 5 6 F key"}, // C5
		{"BassClarinet", "Db2", "thumb 1 2 3 4 5 6 low Eb key"},     // Eb3
		{"BassClarinet", "F3", ""},                                  // G4
		{"Bassoon", "F3", "whisper key"},
		{"Bassoon", "C4", "1 2 3"},
		{"Contrabassoon", "C2", "1 2 3"}, // C3
		{"SopranoRecorder", "G5", "thumb 1 2 3"},
		{"SopranoRecorder", "E6", "half thumb 1 2 3 4 5"},
		{"AltoRecorder", "F4", "thumb 1 2 3 4 5 6 7"},
		{"AltoRecorder", "C5", "thumb 1 2 3"},
		{"SopranoSax", "F4", "1 2 3"},       // G4
		{"AltoSax", "Bb3", "1 2 3"},         // G4
		{"TenorSax", "F3", "1 2 3"},         // G4
		{"BaritoneSax", "Bb2", "1 2 3"},     // G4
		{"AltoSax", "C5", "octave key 1 2"}, // A5
	} {
		if got := played(t, x.kind, x.note); strings.Join(got.Press, " ") != x.press || !got.Known {
			t.Errorf("%s %s: %+v", x.kind, x.note, got)
		}
	}
}

// The whole way from a text to the keys.
func TestWindPart(t *testing.T) {
	p := part(t, `use Flute as fl
composition T {
    measure 1 { fl. G4 whole }
}`, "fl")
	if p.Picture != Holes || p.Chart != "flute" || !slices.Contains(p.Parts, "thumb") {
		t.Errorf("%+v", p)
	}
	if x := p.Steps[0].Touches[0]; !x.Known || !slices.Equal(x.Press, []string{"thumb", "1", "2", "3", "Eb key"}) {
		t.Errorf("%+v", x)
	}
	for kind, valves := range map[string]int{"Trumpet": 3, "Horn": 3, "Tuba": 4, "Euphonium": 4} {
		if p := windScale(kind, "F3", "F3"); !p.wind(kind) || p.Picture != Valves || p.Valves != valves {
			t.Errorf("%s: %+v", kind, p)
		}
	}
	if p := windScale("Tuba", "F2", "F2"); !p.wind("Tuba") || !strings.Contains(p.Notes[0], "BBb") {
		t.Errorf("%+v", p.Notes)
	}
}
