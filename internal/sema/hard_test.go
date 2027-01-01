package sema

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"musicalang/internal/ir"
	"musicalang/internal/timing"
)

// Passages that are hard to write down, with notes worked out by hand.
func TestHardPassages(t *testing.T) {
	for _, c := range []struct{ name, body, player, want string }{
		{"5 against 3", "meter 3/4\nmeasure 1 {\npf.{ C5 D5 E5 F5 G5 } half.\nalso pf.C3 D3 E3\n}", "pf",
			"0:3/20:C5 3/20:3/20:D5 3/10:3/20:E5 9/20:3/20:F5 3/5:3/20:G5 0:1/4:C3 1/4:1/4:D3 1/2:1/4:E3"},
		{"a changing meter", "meter 5/16\nmeasure 1 { vi.C5 eighth D5 eighth. }\nat measure 2 meter 7/8\nmeasure 2 { vi.E5 half F5 quarter. }", "vi",
			"0:1/8:C5 1/8:3/16:D5 5/16:1/2:E5 13/16:3/8:F5"},
		{"a tie over the bar", "measure 1 { vi.C5 half D5 half tie }\nmeasure 2 { vi.D5 whole }", "vi",
			"0:1/2:C5 1/2:1/2:D5 1:1:D5"},
		{"a triplet over the bar", "part vi { C5 half. { D5 E5 F5 } half G5 half. }", "vi",
			"0:3/4:C5 3/4:1/6:D5 11/12:1/6:E5 13/12:1/6:F5 5/4:3/4:G5"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := notes(piece(t, c.body), c.player, nil); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// randomNotes writes a line of music that is whole sixteenths long, and its length.
func randomNotes(r *rand.Rand) (string, timing.Rat) {
	var out []string
	var total timing.Rat
	pitch := func() string { return string("CDEFGAB"[r.IntN(7)]) + []string{"", "#", "b"}[r.IntN(3)] + "4" }
	group := func(n int) string {
		all := make([]string, n)
		for i := range all {
			all[i] = pitch()
		}
		return "{ " + strings.Join(all, " ") + " }"
	}
	for range 2 + r.IntN(6) {
		n := []int64{1, 2, 4, 8}[r.IntN(4)]
		length := map[int64]string{1: "sixteenth", 2: "eighth", 4: "quarter", 8: "half"}[n]
		switch r.IntN(6) {
		case 0:
			out = append(out, "rest "+length)
		case 1:
			out = append(out, group(3+r.IntN(5))+" "+length)
		case 2:
			out = append(out, "{ "+pitch()+" "+group(3+r.IntN(3))+" "+pitch()+" } "+length)
		case 3:
			out = append(out, "chord C4 E4 "+length)
		default:
			out = append(out, pitch()+" "+length)
		}
		total = total.Add(timing.R(n, 16))
	}
	return strings.Join(out, "  "), total
}

// changed plays a random pattern with changes. The meter is so short that every length fits.
func changed(t *testing.T, pattern, changes string) *ir.Piece {
	t.Helper()
	m, l := compile("test.muse", "pattern Motif { "+pattern+" }\ncomposition T {\ninstrument Piano\nmeter 1/16\npart Piano { Motif "+changes+" }\n}\n")
	if l.Errors() > 0 {
		t.Fatalf("%s\n%s", pattern, show(l))
	}
	return m.Pieces[0]
}

// What must be true of every pattern, whatever stands in it.
func TestChangesOfAnyPattern(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 60 {
		text, total := randomNotes(r)
		plain := changed(t, text, "")
		if plain.End() != total {
			t.Fatalf("%s\nlasts %v, want %v", text, plain.End(), total)
		}
		if a, b := notes(plain, "Piano", nil), notes(changed(t, text, "reversed reversed"), "Piano", nil); a != b {
			t.Errorf("reversed twice\ngot  %s\nwant %s", b, a)
		}
		// The same with loudness and slurs, if the first word stands before the first note.
		rich := "mp"
		for _, x := range strings.Split(text, "  ") {
			if word := strings.Fields("- - - p f cresc dim")[r.IntN(7)]; word != "-" {
				rich += " " + word
			}
			if rich += " " + x; !strings.HasPrefix(x, "rest") && r.IntN(3) == 0 {
				rich += " legato"
			}
		}
		one, two := changed(t, rich, ""), changed(t, rich, "reversed reversed")
		if a, b := written(one, 0)+fmt.Sprint(one.Loudness), written(two, 0)+fmt.Sprint(two.Loudness); a != b {
			t.Errorf("%s\nreversed twice\ngot  %s\nwant %s", rich, b, a)
		}
		if a, b := notes(plain, "Piano", nil), notes(changed(t, text, "mirrored E4 mirrored E4"), "Piano", nil); a != b {
			t.Errorf("mirrored twice\ngot  %s\nwant %s", b, a)
		}
		if got := changed(t, text, "stretched 3").End(); got != total.Times(3) {
			t.Errorf("%s\nstretched 3 lasts %v, want %v", text, got, total.Times(3))
		}
	}
}

// tempos writes the tempo at the start of every measure, and how fast it is at its end.
func tempos(p *ir.Piece) string {
	var out []string
	for _, x := range p.Timeline.Tempos {
		s := fmt.Sprintf("%d:%v", p.Timeline.Measures[p.At(x.At)].Number, x.From)
		if x.From != x.To {
			s += fmt.Sprintf("-%v/%v", x.To, x.Length)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

const eight = "measure 1 { vi.C4 whole }\nmeasure 8 { vi.C4 whole }\n"

// "to" is the last measure, for the tempo as for the volume.
func TestTempoInSomeMeasures(t *testing.T) {
	for _, c := range [][2]string{
		{"at measure 1 to 3 tempo 90 to 60", "1:90-60/3"},
		{"at measure 3 tempo 90 to 60", "3:90-60/1"},
		{"tempo 90\nat measure 5 to 6 tempo 60", "1:90 5:60 7:90"},
		{"at measure 5 to 6 tempo 60", "5:60 7:120"},
		{"at measure 5 to 8 tempo 60", "5:60"},
		{"at measure 5 to 5 tempo 60", "5:60 6:120"},
		{"tempo 90\nat measure 2 to 6 tempo 60\nat measure 4 to 5 tempo 70", "1:90 2:60 4:70 6:60 7:90"},
		{"tempo 90\nat measure 2 to 4 tempo 60\nat measure 4 to 5 tempo 70", "1:90 2:60 4:70 6:90"},
		{"tempo 90\nat measure 2 to 4 tempo 60\nat measure 2 to 3 tempo 70", "1:90 2:70 4:60 5:90"},
		{"tempo 90\nat measure 2 to 4 tempo 60\nat measure 3 tempo 80", "1:90 2:60 5:80"},
		{"at measure 1 to 3 tempo 90 to 60\ntempo 90", "1:90-60/3"},
		{"tempo 90\nat measure 1 to 3 tempo 90 to 60\nat measure 4 tempo 90", "1:90-60/3 4:90"},
		{"at measure 1 to 2 tempo 90 to 60\nat measure 3 to 4 tempo 60 to 90", "1:90-60/2 3:60-90/2"},
		{"at measure 2 tempo 60\nat measure 2 tempo 70", "2:70"},
	} {
		if got := tempos(piece(t, c[0]+"\n"+eight)); got != c[1] {
			t.Errorf("%s\ngot  %s\nwant %s", c[0], got, c[1])
		}
	}
}

func TestTemposThatCross(t *testing.T) {
	for _, body := range []string{
		"at measure 1 to 3 tempo 90 to 60\nat measure 2 tempo 100",
		"at measure 1 to 3 tempo 90 to 60\nat measure 3 to 5 tempo 100",
		"at measure 1 to 3 tempo 90 to 60\nat measure 3 to 5 tempo 60 to 90",
		"at measure 1 to 5 tempo 90\nat measure 2 to 3 tempo 90 to 60",
		"at measure 1 to 5 tempo 90\nat measure 2 tempo 90 to 60",
	} {
		_, l := compile("test.muse", "use Violin as vi\ncomposition T {\n"+body+"\n"+eight+"}\n")
		if ds := l.Sorted(); len(ds) != 1 || ds[0].Code != "E709" {
			t.Errorf("%s\n%s", body, show(l))
		}
	}
}

// A slow change over many measures is as long as the formula in docs/spec/meaning.md says, and a
// repeat plays its own part of it again.
func TestSlowChangeOverMeasures(t *testing.T) {
	seconds := func(quarters, from, to float64) float64 {
		return 60 * quarters / (to - from) * math.Log(to/from)
	}
	for _, c := range []struct {
		body string
		want []float64 // where each played measure begins
	}{
		{"at measure 1 to 5 tempo 90 to 60\n" + eight, []float64{0, seconds(4, 90, 84), seconds(8, 90, 78), seconds(12, 90, 72), seconds(16, 90, 66), seconds(20, 90, 60), seconds(20, 90, 60) + 4}},
		{"at measure 1 to 2 tempo 90 to 60\nrepeat 2 { measure 1 { vi.C4 whole } }\nmeasure 2 { vi.C4 whole }", []float64{0, seconds(4, 90, 75), 2 * seconds(4, 90, 75)}},
		{"at measure 1 to 2 tempo 90 to 60\nmeasure 1 { vi.C4 whole }\nrepeat 2 { measure 2 { vi.C4 whole } }\nmeasure 3 { vi.C4 whole }", []float64{0, seconds(4, 90, 75), seconds(8, 90, 60), seconds(8, 90, 60) + seconds(4, 75, 60)}},
	} {
		p := piece(t, c.body)
		played, _ := p.Timeline.Play()
		m := p.Timeline.TempoMap(played)
		for i, want := range c.want {
			if got := m.Time(played[i].Start).Seconds(); math.Abs(got-want) > 1e-8 {
				t.Errorf("%s\nplayed measure %d starts at %v s, want %v", c.body, i, got, want)
			}
		}
	}
}

// Time never goes back or stands still, however the tempos lie.
func TestTimeGoesOn(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 200 {
		body := ""
		for m := 1; m < 8; m += 1 + r.IntN(3) {
			end := m + r.IntN(2)
			switch r.IntN(4) {
			case 0:
				body += fmt.Sprintf("at measure %d to %d tempo %d to %d\n", m, end, 40+r.IntN(100), 40+r.IntN(100))
				m = end
			case 1:
				body += fmt.Sprintf("at measure %d to %d tempo %d\n", m, end, 40+r.IntN(100))
				m = end
			case 2:
				body += fmt.Sprintf("at measure %d tempo %d\n", m, 40+r.IntN(100))
			}
		}
		p := piece(t, body+"repeat 2 {\nmeasure 1 { vi.C4 whole }\nmeasure 3 { vi.C4 whole }\n}\nmeasure 9 { vi.C4 whole }")
		played, _ := p.Timeline.Play()
		m := p.Timeline.TempoMap(played)
		last := timing.Flicks(-1)
		for i := range int64(len(played) * 8) {
			now := m.Time(timing.R(i, 8))
			if now <= last {
				t.Fatalf("%s\nthe time stops at %v", body, timing.R(i, 8))
			}
			last = now
		}
	}
}

func TestMeterAndKeyInSomeMeasures(t *testing.T) {
	p := piece(t, `
at measure 2 to 3 meter 3/4
at measure 2 to 3 key G major
measure 1 { vi.C4 whole }
measure 2 { vi.C4 half. }
measure 3 { vi.C4 half. }
measure 4 { vi.C4 whole }`)
	if got := notes(p, "vi", nil); got != "0:1:C4 1:3/4:C4 7/4:3/4:C4 5/2:1:C4" {
		t.Error(got)
	}
	if got := fmt.Sprint(p.Timeline.Keys); got != "[{1 G major} {5/2 C major}]" {
		t.Error(got)
	}
	// The same in parts, with a meter that goes on. The part was read before the last meter.
	p = piece(t, `
meter 2/4
at measure 2 to 3 meter 3/4
at measure 3 meter 4/4
part vi { measure 1 { C4 half } measure 2 { C4 half. } measure 3 { C4 half. } measure 4 { C4 whole } }
part vc { measure 1 { C3 half } measure 2 { C3 half. } measure 3 { C3 half. } measure 4 { C3 whole } }`)
	if got := notes(p, "vc", nil); got != "0:1/2:C3 1/2:3/4:C3 5/4:3/4:C3 2:1:C3" {
		t.Error(got)
	}
	m, l := compile("test.muse", "composition T {\ninstrument Piano\nat measure 1 to 2 meter 3/4\nmeasure 1 { C4 half. }\nmeasure 2 { C4 half. }\nmeasure 3 { C4 half. }\n}\n")
	if ds := l.Sorted(); len(ds) != 1 || ds[0].Code != "E302" || ds[0].Line() != 6 {
		t.Error(m, show(l))
	}
}

// written gives a line the way it is written in Musica: words, notes, ties and slurs.
func written(p *ir.Piece, voice int) string {
	var out []string
	p.Events("Piano", timing.Rat{}, p.End().Add(timing.R(1, 1)), func(e ir.Event) bool {
		if e.Voice != voice {
			return true
		}
		if e.Word != "" {
			out = append(out, e.Word)
		}
		if e.Note == nil {
			return true
		}
		out = append(out, e.Note.Pitches[0].Class())
		if e.Note.Tie {
			out = append(out, "tie")
		}
		out = append(out, e.Note.Marks...)
		return true
	})
	return strings.Join(out, " ")
}

// Reversed music has the same loudness on the same notes, and what joins two notes still does.
func TestReversed(t *testing.T) {
	for _, c := range [][2]string{
		{"p C4 D4 f E4 F4", "f F E p D C"},
		{"p C4 cresc D4 E4 f F4", "f F dim E D p C"},
		{"p cresc C4 D4 f E4 F4", "f F E dim D C"}, // then p, which dim leads to
		{"C4 D4 f E4 F4", "f F E D C"},
		{"C4 D4 E4 F4 p", "p F E D C"},
		{"C4 D4 tie D4 E4", "E D tie D C"},
		{"C4 legato D4 E4 F4", "F E D legato C"},
		{"C4 legato D4 legato E4 F4", "F E legato D legato C"},
		{"C4 accent D4 staccato E4 F4", "F E D staccato C accent"},
	} {
		for _, text := range []string{
			"pattern Motif { " + c[0] + " each quarter }\ncomposition T {\ninstrument Piano\nmeasure 1 { Motif reversed }\n}\n",
			"notes theme = " + c[0] + "\ncomposition T {\ninstrument Piano\nmeasure 1 { theme reversed }\n}\n",
			"notes theme = " + c[0] + " each quarter\ncomposition T {\ninstrument Piano\nmeasure 1 { theme reversed }\n}\n",
		} {
			m, l := compile("test.muse", text)
			if len(m.Pieces) == 0 || l.Errors() > 0 {
				t.Errorf("%s\n%s", text, show(l))
			} else if got := written(m.Pieces[0], 0); got != c[1] {
				t.Errorf("%s\ngot  %s\nwant %s", text, got, c[1])
			}
		}
	}
}

// Repeats, tuplets, patterns in patterns and more than one line are turned around as they sound.
func TestReversedInside(t *testing.T) {
	for _, c := range []struct{ name, pattern, want, second string }{
		{"a tuplet", "p C4 quarter  { D4 tie D4 f E4 } quarter  F4 half", "f F E p D tie D C", ""},
		{"a repeat", "p C4 quarter  repeat 2 { mf D4 eighth f E4 eighth }  F4 quarter", "f F E mf D f E mf D p C", ""},
		{"a repeated tie", "C4 quarter  D4 quarter tie x2  D4 quarter", "D tie D tie D C", ""},
		{"a pattern in a pattern", "p C4 quarter  Inner  f F4 half", "f F dim E D p C", ""},
		{"two lines", "measure {\nC4 half D4 half tie\nalso p C3 whole tie\n}\nmeasure {\nD4 half E4 half\nalso C3 half f G2 half\n}", "E D tie D C", "f G p C tie C"},
	} {
		text := "pattern Inner { cresc D4 eighth E4 eighth }\npattern Outer {\n" + c.pattern + "\n}\ncomposition T {\ninstrument Piano\npart Piano { Outer reversed }\n}\n"
		m, l := compile("test.muse", text)
		if l.Errors() > 0 {
			t.Errorf("%s\n%s", c.name, show(l))
			continue
		}
		both := written(m.Pieces[0], 0)
		if want := strings.TrimSpace(c.want + " " + c.second); c.second == "" && both != want {
			t.Errorf("%s\ngot  %s\nwant %s", c.name, both, want)
		} else if c.second != "" {
			// Lines of a pattern come measure by measure, so compare them by their notes.
			var top, low []string
			m.Pieces[0].Events("Piano", timing.Rat{}, m.Pieces[0].End().Add(timing.R(1, 1)), func(e ir.Event) bool {
				s := e.Word
				if e.Note != nil {
					s = e.Note.Pitches[0].Class()
				}
				if e.Note != nil && e.Note.Tie {
					s += " tie"
				}
				if e.Note != nil && e.Note.Pitches[0].Octave >= 4 {
					top = append(top, s)
				} else {
					low = append(low, s)
				}
				return true
			})
			if a, b := strings.Join(top, " "), strings.Join(low, " "); a != c.want || b != c.second {
				t.Errorf("%s\ngot  %s | %s\nwant %s | %s", c.name, a, b, c.want, c.second)
			}
		}
	}
}

// A tie that leads out of a pattern has no second note when the pattern is reversed.
func TestReversedTieOutside(t *testing.T) {
	const top = "pattern Open { C4 half D4 half tie }\ncomposition T {\ninstrument Piano\n"
	if _, l := compile("test.muse", top+"measure 1 { Open reversed reversed }\nmeasure 2 { D4 whole }\n}\n"); len(l.Sorted()) > 0 {
		t.Error(show(l))
	}
	_, l := compile("test.muse", top+"measure 1 { Open reversed }\nmeasure 2 { D4 whole }\n}\n")
	if ds := l.Sorted(); len(ds) != 1 || ds[0].Code != "E310" || !strings.Contains(ds[0].Help, "reversed") {
		t.Error(show(l))
	}
}

// A word at the end of a measure counts from the next one.
func TestLoudnessAtTheEnd(t *testing.T) {
	p := piece(t, "measure 1 { vi.C4 D4 E4 F4 p }\nmeasure 2 { vi.G4 whole }")
	if got := p.Level("vi", 0)(timing.R(1, 1)); got != "p" {
		t.Errorf("measure 2 is %q, want p", got)
	}
	m, _ := compile("test.muse", "pattern Swell { p cresc C4 half f D4 half }\ncomposition T {\ninstrument Piano\nmeasure 1 { Swell reversed }\nmeasure 2 { C4 whole }\n}\n")
	if got := fmt.Sprint(m.Pieces[0].Loudness); got != "[{f Piano 0 0 2 4} {dim Piano 0 1/2 1 4} {p Piano 0 1 2 4}]" {
		t.Error(got)
	}
}

// A pattern may have a short name, such as M for a motif.
func TestShortNamesOfPatterns(t *testing.T) {
	for _, use := range []string{"M", "M()", "V1", "V1(G4)", "vi.M", "vi.V1(G4)", "M reversed", "H4"} {
		m, l := compile("test.muse", "use Violin as vi\ncomposition T {\ninstrument Violin\nmeasure 1 { "+use+" }\n}\npattern M { C4 whole }\npattern V1(x = G4) { x whole }\npattern H4 { D4 whole }\n")
		if len(l.Sorted()) > 0 || len(m.Pieces[0].Cells) != 1 {
			t.Errorf("%s\n%s", use, show(l))
		}
	}
	for _, use := range []string{"M", "H4", "H", "V1"} {
		_, l := compile("test.muse", "composition T {\ninstrument Violin\nmeasure 1 { "+use+" whole }\n}\n")
		if ds := l.Sorted(); len(ds) != 1 || ds[0].Code != "E106" {
			t.Errorf("%s\n%s", use, show(l))
		}
	}
}

// A tie finds its pitch in any line of its player, its own line first.
func TestTiesBetweenLines(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"three lines, then two", "measure 1 {\nC6 whole\nalso E5 whole\nalso C3 whole tie\n}\nmeasure 2 {\nD6 whole\nalso C3 whole\n}", ""},
		{"another order", "measure 1 {\nC5 whole tie\nalso E4 whole tie\n}\nmeasure 2 {\nE4 whole\nalso C5 whole\n}", ""},
		{"out of a pattern", "measure 1 { Two }\nmeasure 2 {\nE5 whole\nalso G3 whole\nalso D5 whole\n}", ""},
		{"inside a measure", "measure 1 {\nC5 half  E4 half\nalso E4 half tie  C4 half\n}", ""},
		{"no partner", "measure 1 {\nC5 whole tie\nalso E4 whole\n}\nmeasure 2 {\nE4 whole\nalso D5 whole\n}", "E310"},
		{"a partner that comes later", "measure 1 {\nC5 whole tie\nalso E4 whole\n}\nmeasure 2 {\nE4 whole\nalso D5 half  C5 half\n}", "E310"},
	} {
		_, l := compile("test.muse", "pattern Two { measure {\nC5 whole\nalso D5 whole tie\n} }\ncomposition T {\ninstrument Piano\n"+c.body+"\n}\n")
		got := ""
		for _, d := range l.Sorted() {
			got += d.Code
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q\n%s", c.name, got, c.want, show(l))
		}
	}
}

// A line has the same number in every measure of a pattern, after the lines of the measure.
func TestLineNumbers(t *testing.T) {
	const patterns = "pattern Two {\nmeasure {\nC5 whole\nalso D5 whole\n}\nmeasure {\nC5 whole\nalso D5 whole\n}\n}\npattern Deep { measure {\nE5 whole\nalso One\nalso G5 whole\n} }\npattern One { measure {\nA5 whole\nalso B5 whole\n} }\n"
	for _, c := range []struct{ name, body, want string }{
		{"alone", "measure 1 { Two }", "C0 D1 C0 D1"},
		{"above a line", "part Piano {\nmeasure 1 {\nDeep\nalso C4 whole\n}\n}", "E0 A2 B4 G3 C1"},
		{"below a line", "measure 1 {\nC4 whole\nalso One\n}", "C0 A1 B2"},
		{"two of them", "measure 1 {\nOne\nalso One\n}", "A0 B2 A1 B3"},
	} {
		m, l := compile("test.muse", patterns+"composition T {\ninstrument Piano\n"+c.body+"\n}\n")
		if l.Errors() > 0 {
			t.Errorf("%s\n%s", c.name, show(l))
			continue
		}
		var got []string
		m.Pieces[0].Events("Piano", timing.Rat{}, m.Pieces[0].End(), func(e ir.Event) bool {
			if e.Note != nil {
				got = append(got, fmt.Sprint(e.Note.Pitches[0].Class(), e.Line))
			}
			return true
		})
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.name, s, c.want)
		}
	}
}

// Musica says where cresc has no end, and where lines may have changed places. Both are only notes.
func TestNotesAboutLoudness(t *testing.T) {
	three := "measure 1 {\nf C5 whole\nalso E4 whole\nalso p C3 whole\n}\n"
	for _, c := range []struct{ name, body, want string }{
		{"no end", "measure 1 { p cresc C4 whole }\nmeasure 2 { D4 whole }", "I104 6: grows until the end of the piece"},
		{"dim", "measure 1 { dim C4 whole }", "I104 6: fades until the end of the piece"},
		{"in a section", "section A { measure 1 { cresc C4 whole } }\nsection B { measure 2 { D4 whole } }", "I104 6: grows until the end of the section"},
		{"the next section", "section A { measure 1 { cresc C4 whole } }\nsection B { measure 2 { f D4 whole } }", ""},
		{"one hand goes on", "section A { measure 1 {\ndim C5 whole\nalso C3 whole\n} }\nsection B { measure 2 {\nC5 whole\nalso f C3 whole\n} }", ""},
		{"an end", "measure 1 { p cresc C4 half f D4 half }", ""},
		{"a swell", "measure 1 { p cresc C4 half dim D4 half }\nmeasure 2 { p C4 whole }", ""},
		{"a sudden p", "measure 1 { f cresc C4 whole }\nmeasure 2 { p C4 whole }", ""},
		{"twice is once", "measure 1 { cresc C4 half cresc D4 half }", "I104 6: grows until the end of the piece"},
		{"one line", "measure 1 {\nC5 whole\nalso cresc C3 whole\n}", "I104 8: grows until the end of the piece"},
		{"in a pattern", "measure 1 { Grow }", "I104 3: grows until the end of the piece"},
		{"fewer lines", three + "measure 2 {\nC5 whole\nalso C3 whole\n}", "I105 12: Here Piano has 2 lines, and before there were 3."},
		{"written again", three + "measure 2 {\nC5 whole\nalso p C3 whole\n}", ""},
		{"for all again", three + "measure 2 {\nf C5 whole\nalso C3 whole\n}", ""},
		{"more lines", three + "measure 2 {\nC5 whole\nalso E4 whole\nalso C3 whole\nalso C2 whole\n}", ""},
		{"one line is left", three + "measure 2 { C5 whole }", ""},
	} {
		_, l := compile("test.muse", "pattern Grow {\nmeasure {\ncresc C4 whole\n} }\ncomposition T { instrument Piano\n"+c.body+"\n}\n")
		var got []string
		for _, d := range l.Sorted() {
			got = append(got, fmt.Sprintf("%s %d: %s", d.Code, d.Line(), d.Message))
		}
		s := strings.Join(got, " ")
		if c.want == "" && s != "" || c.want != "" && (len(got) != 1 || !strings.HasPrefix(s, c.want[:8]) || !strings.Contains(s, strings.SplitN(c.want, ": ", 2)[1])) {
			t.Errorf("%s: %q, want %q", c.name, s, c.want)
		}
	}
}

// After a pickup, the last measure may lack what the pickup has.
func TestShortLastMeasure(t *testing.T) {
	const head = "use Violin as vi\nuse Cello as ce\ncomposition T {\nmeter 4/4\npickup quarter\nmeasure 0 { vi.G4 }\nmeasure 1 { vi.C5 whole }\n"
	for _, c := range []struct{ name, body, want, end string }{
		{"one player", "measure 2 { vi.C5 half. }", "", "2"},
		{"two players", "measure 2 {\nvi.C5 half.\nce.C3 half  D3 quarter\n}", "", "2"},
		{"two lines", "measure 2 {\nvi.C5 half.\nalso vi.E4 D4 E4 each quarter\n}", "", "2"},
		{"a full one", "measure 2 { vi.C5 whole }", "", "9/4"},
		{"shared", "measure 2 { vi.C5 D5 }", "", "9/4"},
		{"one is full", "measure 2 {\nvi.C5 half.\nce.C3 whole\n}", "E302 9", ""},
		{"not the last", "measure 2 { vi.C5 half. tie }\nmeasure 3 { vi.D5 whole }", "E302 8", ""},
		{"another length", "measure 2 { vi.C5 half }", "E302 8", ""},
		{"the end of a repeat", "repeat 2 { measure 2 { vi.C5 half. } }", "E302 8", ""},
		{"with words", "measure 2 {\nvi.C5 half.\nce.C3 whole\n}\nmeasure 3 { vi.f C5 whole tie }", "E302 9 E310 12", ""},
	} {
		m, l := compile("test.muse", head+c.body+"\n}\n")
		var got []string
		for _, d := range l.Sorted() {
			got = append(got, fmt.Sprintf("%s %d", d.Code, d.Line()))
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, want %q\n%s", c.name, s, c.want, show(l))
		} else if c.end != "" && m.Pieces[0].End().String() != c.end {
			t.Errorf("%s: it ends at %s, want %s", c.name, m.Pieces[0].End(), c.end)
		}
	}
	// A part without measures ends in the same way.
	m, l := compile("test.muse", "composition T {\nmeter 4/4\npickup quarter\npart Violin { G4 quarter  C5 whole  D5 half. }\n}\n")
	if l.Errors() > 0 || m.Pieces[0].End().String() != "2" {
		t.Errorf("%s\n%s", m.Pieces[0].End(), show(l))
	}
}

// The notes of a part with a meter of its own were written for that meter: one mistake is enough.
func TestOneMistakeForAMeter(t *testing.T) {
	for body, want := range map[string]string{
		"part vi {\nmeter 3/4\nmeasure 1 { C4 half. }\nmeasure 2 { D4 half. }\n}":            "E405",
		"part vi {\nmeter 3/4\nC4 half. D4 half.\n}":                                         "E405",
		"part vi {\nmeter 3/4\nmeasure 1 { C4 half. }\n}\nmeasure 1 { ce. C3 half. }":        "E405 E302",
		"part vi {\nmeter 3/4\nmeasure 1 { C4 half. }\n}\npart ce { measure 1 { C3 half } }": "E405 E302",
		"meter 2+3+2/8\nmeasure 1 { vi. C4 x7 each eighth }":                                 "E109",
		"meter 2+3\nmeasure 1 { vi. C4 whole }":                                              "E109",
		"meter 99999999999999999999+1/8\nmeasure 1 { vi. C4 whole }":                         "E109",
	} {
		_, l := compile("test.muse", "use Violin as vi\nuse Cello as ce\ncomposition T {\n"+body+"\n}\n")
		var got []string
		for _, d := range l.Sorted() {
			got = append(got, d.Code)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%s: %q, want %q\n%s", body, s, want, show(l))
		}
	}
}

// A mistake that is not told must still stop a repeat, or a short file could take very long.
func TestHiddenMistakeStopsRepeats(t *testing.T) {
	_, l := compile("test.muse", "use Violin as vi\ncomposition T {\npart vi {\nmeter 3/4\nrepeat 1000 { repeat 1000 { measure { C4 half. } } }\n}\n}\n")
	if l.Errors() != 1 { // without the stop, a second one says that there are too many measures
		t.Error(show(l))
	}
}

// What the messages advise must be music without a mistake.
func TestAdviceWorks(t *testing.T) {
	for _, line := range []string{
		"C4 quarter accent  rest half.", "p C4 half with f  D4 half", "C4 quarter staccato  rest half.",
		"chord C4 E4 G4 half strum  rest half", "{ C4 D4 C4 } eighth  rest eighth  rest half.", "{ D4 C4 B3 C4 } quarter  rest half.",
		"C4 x64 each 0.0625", "C4 quarter  rest half.", "tune up octave  rest half",
	} {
		if _, l := compile("test.muse", "notes tune = C4 quarter D4 quarter\ncomposition T {\ninstrument Piano\nmeter 4/4\nmeasure 1 { "+line+" }\n}\n"); len(l.Sorted()) > 0 {
			t.Errorf("%s\n%s", line, show(l))
		}
	}
}
