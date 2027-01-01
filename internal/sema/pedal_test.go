package sema

import (
	"fmt"
	"strings"
	"testing"

	"musicalang/internal/diag"
)

// pedals writes the words for the pedal of the piano pf as measure:place.
func pedals(t *testing.T, text string) string {
	t.Helper()
	m, l := compile("test.muse", text)
	if l.Errors() > 0 {
		t.Fatalf("%s\n%s", text, show(l))
	}
	var out []string
	for _, w := range m.Pieces[0].PedalWords("pf") {
		s := fmt.Sprintf("%d:%v", w.Measure, w.Into)
		if w.Up {
			s += " up"
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func TestPedal(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"down and up", "measure 1 { pf. pedal C4 half pedal up D4 half }", "0:0, 0:1/2 up"},
		{"again", "measure 1 { pf. pedal C4 half pedal D4 half }", "0:0, 0:1/2"},
		{"after the last note", "measure 1 { pf. pedal C4 D4 pedal up }\nmeasure 2 { pf. C4 }", "0:0, 0:1 up"},
		{"notes without a length", "measure 1 { pf. pedal C4 D4 pedal E4 F4 }", "0:0, 0:1/2"},
		{"in another line", "measure 1 {\npf. C4 whole\nalso pf. pedal C3 half pedal up D3 half\n}", "0:0, 0:1/2 up"},
		{"the same in two lines", "measure 1 {\npf. pedal C4 whole\nalso pf. pedal C3 whole\n}", "0:0, 0:0"},
		{"each time a pattern plays", "measure 1 { pf. Two x2 }", "0:0, 0:1/2"},
		{"before a pattern", "measure 1 { pf. pedal Two pedal up Two }", "0:0, 0:0, 0:1/2 up, 0:1/2"},
		{"with loudness", "measure 1 { pf. p pedal C4 half f pedal up D4 half }", "0:0, 0:1/2 up"},
		{"after a chord without a length", "measure 1 { pf. chord C4 E4 pedal chord D4 F4 }", "0:1/2"},
		{"in a tuplet", "measure 1 { pf. { C4 pedal D4 E4 } whole }", "0:1/3"},
		{"up is not a change of notes", "measure 1 { pf. pedal theme up octave pedal up }", "0:0, 0:1 up"},
	} {
		got := pedals(t, "use Piano as pf\nnotes theme = C4 whole\npattern Two { pedal C4 quarter D4 quarter }\ncomposition T {\n"+c.body+"\n}\n")
		if got != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}
}

// The pedal is not loudness: it changes no strength, and a crescendo goes on below it.
func TestPedalIsNotLoudness(t *testing.T) {
	p := piece(t, "measure 1 { pf. p cresc C4 pedal D4 pedal up E4 f F4 }")
	if got := fmt.Sprint(p.Loudness); strings.Contains(got, "pedal") || len(p.Loudness) != 3 {
		t.Error(got)
	}
}

// Two lines that want different things at the same moment. Both places are shown.
func TestPedalOfTwoLines(t *testing.T) {
	const top = "use Piano as pf\npattern Low { pedal up C3 half }\ncomposition T {\n"
	for _, c := range []struct{ name, body, at, also string }{
		{"at the start", "measure 1 {\npf. pedal C4 whole\nalso pf. pedal up C3 whole\n}", "pedal", "pedal up"},
		{"the other way", "measure 1 {\npf. pedal up C4 whole\nalso pf. pedal C3 whole\n}", "pedal", "pedal up"},
		{"later, with other lengths", "measure 1 {\npf. C4 half pedal D4 half\nalso pf. C3 quarter D3 quarter pedal up E3 half\n}", "pedal", "pedal up"},
		{"out of a pattern", "measure 1 {\npf. C4 half pedal D4 half\nalso pf. C3 half Low\n}", "pedal", "pedal up"},
		{"at the bar line", "measure 1 {\npf. C4 whole pedal up\nalso pf. C3 whole\n}\nmeasure 2 {\npf. C4 whole\nalso pf. pedal C3 whole\n}", "pedal", "pedal up"},
		{"the last word of a line counts", "measure 1 {\npf. pedal up pedal C4 whole\nalso pf. pedal C3 whole\n}", "", ""},
		{"one after the other", "measure 1 {\npf. pedal C4 half D4 half\nalso pf. C3 half pedal up D3 half\n}", "", ""},
		{"two players", "measure 1 {\npf. pedal C4 whole\npp2. pedal up C3 whole\n}", "", ""},
	} {
		head := top
		if strings.Contains(c.body, "pp2.") {
			head = "use Piano as pp2\n" + top
		}
		_, l := compile("test.muse", head+c.body+"\n}\n")
		var found []*diag.Diagnostic
		for _, d := range l.Sorted() {
			if d.Severity == diag.Error {
				found = append(found, &d)
			}
		}
		if c.at == "" {
			if len(found) > 0 {
				t.Errorf("%s\n%s", c.name, show(l))
			}
			continue
		}
		if len(found) != 1 || found[0].Code != "E410" || len(found[0].Also) != 1 {
			t.Errorf("%s\n%s", c.name, show(l))
			continue
		}
		d := found[0]
		text := func(from, to int) string { return d.File.Text[from:to] }
		if a, b := text(d.Span.Start, d.Span.End), text(d.Also[0].Span.Start, d.Also[0].Span.End); a != c.at || b != c.also {
			t.Errorf("%s: shown are %q and %q", c.name, a, b)
		}
	}
}

// Before there was a pedal, a piece could use this word as a name. It still can.
func TestPedalAsAName(t *testing.T) {
	const theme = "note pedal = G2\nnotes pedals = C4 half D4 half\npattern Own(pedal) { pedal half }\n"
	for _, c := range []struct{ name, text, want string }{
		{"a note", "note pedal = C2\ncomposition T { measure 1 { pf. pedal half D4 half } }", "0:1/2:C2 1/2:1/2:D4"},
		{"a note, also in a chord", "note pedal = C2\ncomposition T { measure 1 { pf. chord pedal G2 whole } }", "0:1:C2+G2"},
		{"notes", "notes pedal = C4 D4 each half\ncomposition T { measure 1 { pf. pedal } }", "0:1/2:C4 1/2:1/2:D4"},
		{"notes, moved up", "notes pedal = C4 D4 each half\ncomposition T { measure 1 { pf. pedal up octave } }", "0:1/2:C5 1/2:1/2:D5"},
		{"notes for a piano", "notes pedal for Piano = C4 D4 each half\ncomposition T { measure 1 { pf. pedal } }", "0:1/2:C4 1/2:1/2:D4"},
		{"a name below its use", "composition T { measure 1 { pf. pedal whole } }\nnote pedal = C2", "0:1:C2"},
		{"a chord", "chord pedal = C2 G2\ncomposition T { measure 1 { pf. chord pedal whole } }", "0:1:C2+G2"},
		{"a rhythm", "rhythm pedal = half half\ncomposition T { measure 1 { pf. C4 D4 each pedal } }", "0:1/2:C4 1/2:1/2:D4"},
		{"a number", "number pedal = 2\nnotes two = C4 D4 each quarter\ncomposition T { measure 1 { pf. two stretched pedal } }", "0:1/2:C4 1/2:1/2:D4"},
		{"an input", "pattern Bass(pedal, top) { pedal half  top half }\ncomposition T { measure 1 { pf. Bass(C2, G2) } }", "0:1/2:C2 1/2:1/2:G2"},
		{"an input with a value", "pattern Bass(top, pedal = C2) { pedal half  top half }\ncomposition T { measure 1 { pf. Bass(G2) } }", "0:1/2:C2 1/2:1/2:G2"},
		{"a pattern", "pattern Pedal { C2 whole }\ncomposition T { measure 1 { pf. Pedal } }", "0:1:C2"},
		{"from another file", "use \"own\" as te\ncomposition T { measure 1 { pf. te.pedal whole } }", "0:1:G2"},
		{"taken out of another file", "use pedal from \"own\"\ncomposition T { measure 1 { pf. pedal whole } }", "0:1:G2"},
		{"an input in another file", "use \"own\" as te\ncomposition T { measure 1 { pf. te.Own(C2) rest half } }", "0:1/2:C2"},
	} {
		text := "use Piano as pf\n" + c.text + "\n"
		m, l := compileWith(text, map[string]string{"own.muse": theme})
		if len(l.Sorted()) > 0 {
			t.Errorf("%s\n%s", c.name, show(l))
			continue
		}
		p := m.Pieces[0]
		if got := notes(p, "pf", nil); got != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.name, got, c.want)
		}
		if words := p.PedalWords("pf"); len(words) > 0 {
			t.Errorf("%s: there is a pedal: %v", c.name, words)
		}
	}
	// A player can have this name, and press the pedal too.
	p, l := compile("test.muse", "use Piano as pedal\ncomposition T { measure 1 { pedal. C4 half pedal. pedal D4 half } }\n")
	if l.Errors() > 0 || len(p.Pieces[0].PedalWords("pedal")) != 1 {
		t.Error(show(l))
	}
}

// Reversed, the pedal is down for the same notes, and does not stay down behind them. Of the
// words at one place, the last one counts.
func TestReversedPedal(t *testing.T) {
	for _, c := range [][2]string{
		{"pedal C4 D4 pedal E4 F4", "0:0, 0:1/2"},
		{"pedal C4 D4 pedal up E4 F4", "0:0 up, 0:1/2, 0:1 up"},
		{"pedal C4 D4 E4 F4 pedal up", "0:0 up, 0:0, 0:1 up"},
		{"C4 D4 pedal E4 F4 pedal up", "0:0 up, 0:0, 0:1/2 up"},
		{"p pedal C4 D4 f pedal E4 F4", "0:0, 0:1/2"},
	} {
		for _, text := range []string{
			"pattern Motif { " + c[0] + " each quarter }\ncomposition T {\nmeasure 1 { pf. Motif reversed }\n}\n",
			"notes theme = " + c[0] + "\ncomposition T {\nmeasure 1 { pf. theme reversed }\n}\n",
		} {
			if got := pedals(t, "use Piano as pf\n"+text); got != c[1] {
				t.Errorf("%s\ngot  %s\nwant %s", text, got, c[1])
			}
		}
	}
}
