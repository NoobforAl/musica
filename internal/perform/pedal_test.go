package perform

import (
	"fmt"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// A full measure that repeats, between many empty ones, must not fill the memory. Words that come
// to nothing, because the next one stands at the same place, count too.
func TestTooManyPedals(t *testing.T) {
	for _, words := range []string{strings.Repeat("pedal ", 400) + "C4 whole", strings.Repeat("pedal C4 0.01 ", 400)} {
		diags := &diag.List{}
		text := "composition T {\ninstrument Piano\nrepeat 40000 {\nmeasure 1 { " + words + " }\n}\nmeasure 50000 { C4 whole }\n}\n"
		m := sema.Compile(syntax.Parse(source.New("test.muse", text), diags), nil, diags)
		if diags.Errors() > 0 {
			t.Fatal(diags.Sorted()[0].Message)
		}
		if _, err := Piece(m.Pieces[0]); err == nil || !strings.Contains(err.Error(), "more than") {
			t.Error("16 million words for the pedal were played:", err)
		}
	}
}

// Notes are written as from-until:key, in whole notes. With the pedal they end when it goes up.
func TestPedal(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"down and up", "measure 1 { pedal C4 D4 pedal up E4 half }",
			"0-1/2:60 1/4-1/2:62 1/2-39/40:64"},
		{"again: the old notes stop", "measure 1 { pedal C4 D4 pedal E4 quarter pedal up rest quarter }",
			"0-1/2:60 1/4-1/2:62 1/2-3/4:64"},
		{"forgotten: until the end", "measure 1 { pedal C4 D4 half. }\nmeasure 2 { rest whole }",
			"0-2:60 1/4-2:62"},
		{"staccato rings too", "measure 1 { pedal C4 staccato rest quarter pedal up rest half }",
			"0-1/2:60"},

		// Keys that are still down when the pedal changes or goes up.
		{"up does not cut a held key", "measure 1 {\nC4 whole tenuto\nalso pedal E3 quarter pedal up F3 quarter rest half\n}",
			"0-1:60 0-1/4:52 1/4-39/80:53"},
		{"again does not cut a held key", "measure 1 {\nC4 whole tenuto\nalso pedal E3 quarter pedal F3 quarter pedal up rest half\n}",
			"0-1:60 0-1/4:52 1/4-1/2:53"},
		{"many times do not either", "measure 1 {\nC4 whole tenuto\nalso pedal E3 pedal F3 pedal G3 pedal up A3\n}",
			"0-1:60 0-1/4:52 1/4-1/2:53 1/2-3/4:55 3/4-79/80:57"},
		{"a tie over the bar", "measure 1 {\nC4 whole tie\nalso pedal E3 whole\n}\nmeasure 2 {\nC4 half tenuto rest half\nalso pedal up F3 whole\n}",
			"0-57/40:60 0-1:52 1-39/20:53"},
		{"held over one, caught by the next", "measure 1 {\nC4 half tenuto rest half\nalso pedal E3 quarter pedal F3 half pedal up rest quarter\n}",
			"0-3/4:60 0-1/4:52 1/4-3/4:53"},
		{"let go just as the pedal changes", "measure 1 { pedal C4 half tenuto pedal D4 half tenuto }",
			"0-1/2:60 1/2-1:62"},
		{"pressed while the key is down", "measure 1 {\nC4 half rest half\nalso rest quarter pedal rest half pedal up rest quarter\n}",
			"0-3/4:60"},
		{"let go before the pedal", "measure 1 { C4 quarter pedal D4 quarter pedal up rest half }",
			"0-19/80:60 1/4-1/2:62"},

		{"the same key again", "measure 1 { pedal C4 C4 half pedal up rest quarter }",
			"0-1/4:60 1/4-3/4:60"},
		{"a repeat", "repeat 2 {\nmeasure 1 { pedal C4 half pedal up D4 half tenuto }\n}",
			"0-1/2:60 1/2-1:62 1-3/2:60 3/2-2:62"},
		{"over the end of a repeat", "repeat 2 {\nmeasure 1 { D4 half pedal C4 half }\n}",
			"0-19/40:62 1/2-3/2:60 1-3/2:62 3/2-2:60"},
		{"up at the end of a measure that plays twice", "repeat 2 {\nmeasure 1 { pedal C4 whole pedal up }\n}\nmeasure 2 { D4 whole tenuto }",
			"0-1:60 1-2:60 2-3:62"},
		{"only the piano", "measure 1 {\npedal C4 whole staccato\nvi. G4 whole staccato\n}", "0-1:60 0-1/2:67"},
		{"no pedal on a violin", "measure 1 { vi. pedal C4 whole staccato }", "0-1/2:60"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			p := piece(t, "instrument Piano\n"+c.body)
			for _, n := range p.Notes {
				got = append(got, fmt.Sprintf("%v-%v:%d", n.At, n.Until, n.Key))
				if n.Until.Less(n.Off) || n.Length < n.Keyed {
					t.Errorf("the sound of %d ends before its key goes up", n.Key)
				}
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("got  %s\nwant %s", s, c.want)
			}
		})
	}
}

// The foot is a little before the first note, and a little after it where the pedal changes.
// At tempo 60 a quarter lasts one second.
func TestFoot(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"at the start", "instrument Piano\nmeasure 1 { pedal C4 pedal up D4 half. }", "0-1000"},
		{"later", "instrument Piano\nmeasure 1 { C4 pedal D4 pedal up E4 half }", "900-2000"},
		{"a change", "instrument Piano\nmeasure 1 { pedal C4 pedal D4 pedal up E4 half }", "0-1000 1100-2000"},
		{"a short change", "instrument Piano\nmeasure 1 { pedal C4 quarter pedal D4 0.1 pedal up rest 2.9 }", "0-1000 1050-1100"},
		{"down again soon", "instrument Piano\nmeasure 1 { pedal C4 quarter pedal up rest 0.05 pedal D4 quarter pedal up rest 1.95 }", "0-1000 1000-2050"},
		{"an upright piano", "instrument UprightPiano\nmeasure 1 { pedal C4 whole }", "0-4000"},
		{"bars have no strings", "instrument Vibraphone\nmeasure 1 { pedal C4 whole }", ""},
		{"nor has an electric piano that hums", "instrument ElectricPiano\nmeasure 1 { pedal C4 whole }", ""},
		{"nobody uses it", "instrument Piano\nmeasure 1 { C4 whole }", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, x := range piece(t, "tempo 60\n"+c.body).Tracks[0].Pedals {
				ms := func(f timing.Flicks) int64 { return int64(f) * 1000 / int64(timing.PerSecond) }
				got = append(got, fmt.Sprintf("%d-%d", ms(x.Start), ms(x.Start+x.Length)))
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("got %q, want %q", s, c.want)
			}
		})
	}
}
