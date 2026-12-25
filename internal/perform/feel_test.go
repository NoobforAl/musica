package perform

import (
	"fmt"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

func music(t *testing.T, text string) *ir.Music {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New("x.muse", text), diags), nil, diags)
	for _, d := range diags.Sorted() {
		t.Fatal(d.Code, d.Message)
	}
	return m
}

func planOf(t *testing.T, body string) *plan.Plan {
	t.Helper()
	before, body, found := strings.Cut(body, "\n\n") // what stands above the composition
	if !found {
		before, body = "", before
	}
	p, err := Piece(music(t, before+"\ncomposition X {\n"+body+"\n}\n").Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func starts(p *plan.Plan) string {
	var out []string
	for _, n := range p.Notes {
		out = append(out, n.At.String())
	}
	return strings.Join(out, " ")
}

func TestSwing(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{"measure 1 { C4 D4 E4 F4 each eighth  G4 half }", "0 1/6 1/4 5/12 1/2"},
		{"measure 1 { C4 D4 E4 F4 each sixteenth  C4 D4 each eighth  G4 half }", "0 1/16 1/8 3/16 1/4 5/12 1/2"}, // sixteenths stay straight
		{"measure 1 { { C4 D4 E4 } quarter  F4 quarter  G4 half }", "0 1/12 1/6 1/4 1/2"},
		{"meter 6/8\nmeasure 1 { C4 D4 E4 F4 G4 A4 each eighth }", "0 1/8 1/4 3/8 1/2 5/8"},
		{"pickup eighth\nmeasure 0 { C4 eighth }\nmeasure 1 { D4 whole }", "1/24 1/8"},
	} {
		if got := starts(planOf(t, "instrument Piano\nfeel swing\n"+c.body)); got != c.want {
			t.Errorf("%s: %s, not %s", c.body, got, c.want)
		}
	}
}

const tune = "tempo 60\nmeasure 1 { C4 E4 G4 E4 }\nmeasure 2 { F4 A4 C5 A4 }\nmeasure 3 { G4 B4 D5 rest }\nmeasure 4 { D4 E4 F4 G4 }\nmeasure 5 { E4 D4 C4 half }\n"

func TestNatural(t *testing.T) {
	body := "instrument Piano\nfeel natural\n" + tune
	a, plain := planOf(t, body), planOf(t, "instrument Piano\n"+tune)
	if b := planOf(t, body); fmt.Sprint(a.Notes) != fmt.Sprint(b.Notes) || a.Length != b.Length {
		t.Error("the same piece sounds different the second time")
	}
	if len(a.Notes) != len(plain.Notes) {
		t.Fatal(len(a.Notes), len(plain.Notes))
	}
	// The gaps between notes, in seconds. As written, each is 1.
	gap := func(i int) float64 { return (a.Notes[i+1].Start - a.Notes[i].Start).Seconds() }
	for i := range 9 {
		if g := gap(i); g < 0.95 || g > 1.05 {
			t.Errorf("note %d: %.3f s", i, g)
		}
	}
	if g := gap(10); g < 2.05 || g > 2.2 { // a note and a silence of one beat each
		t.Errorf("before the silence: %.3f s", g)
	}
	if n := len(a.Notes); gap(n-2) < 1.2 || gap(n-3) < 1.05 {
		t.Errorf("the end: %.3f and %.3f s", gap(n-3), gap(n-2))
	}
	for i := range a.Notes {
		if d := a.Notes[i].At.Sub(plain.Notes[i].At); d.Sign() < 0 || d.Times(50).Floor() > 0 {
			t.Errorf("note %d is late by %s", i, d)
		}
	}
	if a.Measures[2].Start <= plain.Measures[2].Start-1 || a.Length <= plain.Length {
		t.Error("the measures do not follow the tempo")
	}
}

// The melody of a piano is always louder than the rest of a chord, and comes first on average,
// as with real pianists: not every time.
func TestMelody(t *testing.T) {
	const chords = 40
	text := "instrument Piano\nfeel natural\ntempo 60\n"
	for i := range chords {
		text += fmt.Sprintf("measure %d { chord C4 E4 G4 whole }\n", i+1)
	}
	p := planOf(t, text)
	at, loud := map[int]float64{}, map[int]float64{}
	for i := 0; i < len(p.Notes); i += 3 {
		now := map[int]int{}
		for _, n := range p.Notes[i : i+3] {
			now[n.Key] = n.Velocity
			at[n.Key] += n.Start.Seconds() * 1000 / chords
			loud[n.Key] += float64(n.Velocity) / chords
		}
		if now[67] <= now[60] || now[67] <= now[64] {
			t.Error("the melody is hidden:", now)
		}
	}
	for _, key := range []int{60, 64} {
		if lead := at[key] - at[67]; lead < 3 || lead > 9 {
			t.Errorf("the melody is %.1f ms before key %d", lead, key)
		}
		if more := loud[67] - loud[key]; more < 8 {
			t.Errorf("the melody is only %.1f steps louder than key %d", more, key)
		}
	}
}

// What the composer writes wins, and drums keep the beat.
func TestSteady(t *testing.T) {
	for name, body := range map[string]string{
		"drums":  "use Piano as pf\nuse DrumKit as dr\n\nfeel natural\n" + strings.NewReplacer("{ C4 E4 G4 E4 }", "{\npf. C4 E4 G4 E4\ndr. kick snare kick snare\n}", "{ F", "{ pf. F", "{ G", "{ pf. G", "{ D", "{ pf. D", "{ E4 D", "{ pf. E4 D").Replace(tune),
		"rhythm": "instrument Piano\nfeel natural\ntempo 60\nmeasure 1 { C4 rest C4 rest }\nmeasure 2 { C4 rest C4 rest }\nmeasure 3 { C4 rest C4 rest }",
	} {
		steps := planOf(t, body).Tempos
		for _, s := range steps {
			if s.QPM != 60 {
				t.Errorf("%s: %v", name, steps)
				break
			}
		}
	}
	p := planOf(t, "instrument Piano\nfeel natural\n"+tune+"at measure 4 tempo 60 to 40")
	if last := p.Tempos[len(p.Tempos)-1]; last.QPM != 40 {
		t.Error("the written end was changed:", last)
	}
}

// In main, everyone follows the same tempo, so pieces stay together.
func TestNaturalInMain(t *testing.T) {
	text := "composition A {\ninstrument Piano\nfeel natural\n" + tune + "}\ncomposition B {\ninstrument Cello\nfeel natural\n" +
		"tempo 60\nmeasure 1 { C3 whole }\nmeasure 2 { C3 whole }\nmeasure 3 { C3 whole }\nmeasure 4 { C3 whole }\nmeasure 5 { C3 whole }\n}\nmain {\nplay A\nplay B\n}\n"
	p, err := Main(music(t, text).Main, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Free) > 0 {
		t.Error("not together:", p.Free)
	}
	at := map[string]map[int]float64{"0": {}, "1": {}}
	for _, n := range p.Notes {
		if whole := n.At.Floor(); n.At.Sub(timing.R(whole, 1)).Less(timing.R(1, 8)) {
			track := at[fmt.Sprint(n.Track)]
			if _, ok := track[int(whole)]; !ok {
				track[int(whole)] = n.Start.Seconds()
			}
		}
	}
	for m, x := range at["0"] {
		if d := x - at["1"][m]; d < -0.05 || d > 0.05 {
			t.Errorf("measure %d: %.3f s apart", m+1, d)
		}
	}
}
