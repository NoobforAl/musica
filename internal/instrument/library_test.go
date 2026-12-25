package instrument

import (
	"strings"
	"testing"

	"musicalang/internal/theory"
)

func TestLibrary(t *testing.T) {
	if len(Built) < 60 || len(Ensembles) < 8 {
		t.Errorf("%d instruments and %d ensembles", len(Built), len(Ensembles))
	}
	count := 0
	for _, g := range Groups {
		count += len(g.Names)
		if g.About == "" {
			t.Errorf("%s says nothing about itself", g.Name)
		}
	}
	if count != len(Built) {
		t.Errorf("%d names for %d instruments: one is there twice", count, len(Built))
	}
	for name, i := range Built {
		if i.Clef == "" && !strings.HasPrefix(name, "Synth") || i.Tone == "" || i.Recorded != name || i.Midi < 1 {
			t.Errorf("%s is not complete: %+v", name, i)
		}
		if i.Unpitched() == (i.Low != "") && !strings.HasPrefix(name, "Synth") {
			t.Errorf("%s needs a range, or drums", name)
		}
		if len(i.Open) > 0 && i.Kind != Fretted && i.Kind != Bowed {
			t.Errorf("%s has strings but is %s", name, i.Kind)
		}
		if i.Kind == Bowed {
			// The range begins at the lowest string.
			low, _, _ := theory.ParsePitch(i.Low)
			if open, _, _ := theory.ParsePitch(i.Open[0]); open.MIDI() != low.MIDI() {
				t.Errorf("%s: range from %s, but the lowest string is %s", name, i.Low, i.Open[0])
			}
		}
	}
	for name, e := range Ensembles {
		for _, m := range e.Members {
			if Built[m.What.Text] == nil {
				t.Errorf("%s: no instrument %s", name, m.What.Text)
			}
		}
	}
}
