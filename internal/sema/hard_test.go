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

// keys writes what sounds, without the names of the notes.
func keys(p *ir.Piece) string {
	var out strings.Builder
	p.Events("Piano", timing.Rat{}, p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			fmt.Fprint(&out, e.At, ":", e.Length)
			for _, x := range e.Note.Pitches {
				fmt.Fprint(&out, ":", x.MIDI())
			}
			out.WriteByte(' ')
		}
		return true
	})
	return out.String()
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
		if a, b := keys(plain), keys(changed(t, text, "mirrored E4 mirrored E4")); a != b {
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
