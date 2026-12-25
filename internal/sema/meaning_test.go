package sema

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"musicalang/internal/diag"
	"musicalang/internal/format"
	"musicalang/internal/ir"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

var update = flag.Bool("update", false, "write the golden files again")

// piece compiles the inside of one composition that must have no mistakes.
func piece(t *testing.T, body string) *ir.Piece {
	t.Helper()
	m, l := compile("test.muse", "use Violin as vi\nuse Cello as vc\nuse Piano as pf\nuse Soprano as so\ncomposition Test {\n"+body+"\n}\n")
	if l.Errors() > 0 {
		t.Fatal(show(l))
	}
	return m.Pieces[0]
}

// notes writes what a player plays as start:length:pitches.
func notes(p *ir.Piece, player string, more func(ir.Event) string) string {
	var out []string
	p.Events(player, timing.Rat{}, p.End(), func(e ir.Event) bool {
		if e.Note == nil {
			return true
		}
		var names []string
		for _, x := range e.Note.Pitches {
			names = append(names, x.String())
		}
		s := fmt.Sprintf("%v:%v:%s", e.At, e.Length, strings.Join(names, "+")+e.Note.Drum)
		if more != nil {
			s += more(e)
		}
		out = append(out, s)
		return true
	})
	return strings.Join(out, " ")
}

func TestNotes(t *testing.T) {
	for _, c := range []struct{ name, body, player, want string }{
		{"share", "measure 1 { vi.C4 C4 G4 half }", "vi", "0:1/4:C4 1/4:1/4:C4 1/2:1/2:G4"},
		{"dots", "measure 1 { vi.C4 quarter.. D4 sixteenth E4 half }", "vi", "0:7/16:C4 7/16:1/16:D4 1/2:1/2:E4"},
		{"triplet", "measure 1 { vi.{ C5 D5 E5 } quarter F5 half. }", "vi", "0:1/12:C5 1/12:1/12:D5 1/6:1/12:E5 1/4:3/4:F5"},
		{"septuplet", "meter 1/4\nmeasure 1 { vi.{ C5 D5 E5 F5 G5 A5 B5 } quarter }", "vi",
			"0:1/28:C5 1/28:1/28:D5 1/14:1/28:E5 3/28:1/28:F5 1/7:1/28:G5 5/28:1/28:A5 3/14:1/28:B5"},
		{"nested tuplets", "meter 1/4\nmeasure 1 { vi.{ C5 { D5 E5 F5 G5 A5 } E5 } quarter }", "vi",
			"0:1/12:C5 1/12:1/60:D5 1/10:1/60:E5 7/60:1/60:F5 2/15:1/60:G5 3/20:1/60:A5 1/6:1/12:E5"},
		{"octave carries", "measure 1 { vi.D5 F A D }", "vi", "0:1/4:D5 1/4:1/4:F5 1/2:1/4:A5 3/4:1/4:D5"},
		{"chord by name", "instrument Guitar\nmeasure 1 { pluck Em half strum  pluck F#m7 half }", "Guitar", "0:1/2:E2+B2+E3+G3+B3+E4 1/2:1/2:F#2+C#3+E3+A3+C#4+E4"},
		{"low instrument", "measure 1 { vc.D whole }", "vc", "0:1:D3"},
		{"key does not change notes", "key G major\nmeasure 1 { vi.F4 whole }", "vi", "0:1:F4"},
		{"then and also", "measure 1 {\npf.C4 half\nthen pf.D4 half\nalso pf.C3 whole\n}", "pf", "0:1/2:C4 1/2:1/2:D4 0:1:C3"},
		{"same", "measure 1 { vi.C4 whole }\nmeasure 3 { vi. same as measure 1 }", "vi", "0:1:C4 2:1:C4"},
		{"pickup", "pickup quarter\nmeasure 0 { vi.G4 }\nmeasure 1 { vi.C5 whole }", "vi", "0:1/4:G4 1/4:1:C5"},
		{"beats in 6/8", "meter 6/8\nmeasure 1 { vi.C4 3 D4 1 x3 }", "vi", "0:3/8:C4 3/8:1/8:D4 1/2:1/8:D4 5/8:1/8:D4"},
		{"loose notes", "part vi {\nC4 half D4 half\nE4 half. F4 quarter\n}", "vi", "0:1/2:C4 1/2:1/2:D4 1:3/4:E4 7/4:1/4:F4"},
		{"repeat in a part", "part vi {\nrepeat 2 { measure 1 { C4 whole } }\nmeasure 3 { D4 whole }\n}", "vi", "0:1:C4 1:1:C4 2:1:D4"},
		{"each part has its own meter", "part vi {\nmeasure 1 { C4 4 }\nmeasure 2 { D4 6 }\n}\npart vc {\nmeasure 1 { C3 4 }\nmeasure 2 { D3 6 }\n}\nat measure 2 meter 6/8", "vc", "0:1:C3 1:3/4:D3"},
		{"loose notes over a meter change", "part vi { C4 4 D4 6 }\npart vc {\nC3 4\nD3 6\n}\nat measure 2 meter 6/8", "vc", "0:1:C3 1:3/4:D3"},
		{"repeat of notes", "measure 1 { vi.repeat 4 { C4 eighth D4 eighth } }", "vi",
			"0:1/8:C4 1/8:1/8:D4 1/4:1/8:C4 3/8:1/8:D4 1/2:1/8:C4 5/8:1/8:D4 3/4:1/8:C4 7/8:1/8:D4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := notes(piece(t, c.body), c.player, nil); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestPatterns(t *testing.T) {
	m, l := compile("test.muse", `
pattern Motif(root) { root quarter  root + perfectFifth quarter }
pattern Turn { C4 quarter D4 eighth E4 eighth }
composition Test {
    instrument Piano
    measure 1 { Motif(B4) Motif(C4) up P8 }
    measure 2 { Turn reversed  Turn mirrored D4 }
    measure 3 { Turn stretched 2 }
}`)
	if l.Errors() > 0 {
		t.Fatal(show(l))
	}
	want := "0:1/4:B4 1/4:1/4:F#5 1/2:1/4:C5 3/4:1/4:G5 " +
		"1:1/8:E4 9/8:1/8:D4 5/4:1/4:C4 3/2:1/4:E4 7/4:1/8:D4 15/8:1/8:C4 " +
		"2:1/2:C4 5/2:1/4:D4 11/4:1/4:E4"
	if got := notes(m.Pieces[0], "Piano", nil); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestLoudness(t *testing.T) {
	p := piece(t, `
section A {
    p
    measure 1 { vi.C4 D4 ff E4 F4 with pp }
    measure 2 {
        f
        vi.G4 whole
        vc.C3 whole
    }
    measure 3 {
        vi.G4 whole
        vc.C3 whole
    }
}
section B {
    measure 4 { vi.G4 whole }
}`)
	var got []string
	p.Events("vi", timing.Rat{}, p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			got = append(got, e.Loud)
		}
		return true
	})
	// The player's ff goes on after measure 2, whose f is only for that measure.
	if s := strings.Join(got, " "); s != "p p ff pp f ff mf" {
		t.Error(s)
	}
	loudOf := func(e ir.Event) string { return " " + e.Loud }
	if s := notes(p, "vc", loudOf); s != "1:1:C3 f 2:1:C3 p" {
		t.Error(s)
	}
}

// What stands below parts comes after them, and settings in an ending count.
func TestBelowParts(t *testing.T) {
	p := piece(t, `
part vi { measure 1 { C5 whole } measure 2 { C5 whole } }
p
tempo 60
part vc { measure 1 { C3 whole } }
measure { vi.D5 whole }
repeat 2 {
    measure 4 { vi.E5 whole }
    ending 1 { measure 5 { vi.F5 whole } }
    ending 2 {
        at measure 6 meter 3/4
        measure 6 { vi.G5 half. }
    }
}`)
	loudOf := func(e ir.Event) string { return " " + e.Loud }
	if s := notes(p, "vi", loudOf); s != "0:1:C5 mf 1:1:C5 mf 2:1:D5 p 3:1:E5 p 4:1:F5 p 5:3/4:G5 p" {
		t.Error(s)
	}
	if s := notes(p, "vc", loudOf); s != "0:1:C3 mf" {
		t.Error(s)
	}
	if n := len(p.Timeline.Tempos); n != 1 || p.Timeline.Tempos[0].At != timing.R(2, 1) {
		t.Error(p.Timeline.Tempos)
	}
}

func TestSinging(t *testing.T) {
	p := piece(t, `
measure 1 {
    so.C5 D5 E5 F5 tie
    sings "Di-es _ i-"
}
measure 2 {
    so.F5 half G5 quarter A5 quarter
    sings "rae _"
}`)
	got := notes(p, "so", func(e ir.Event) string {
		if e.Syllable == nil {
			return "="
		}
		return "=" + e.Syllable.Text + "/" + e.Syllable.Kind
	})
	if got != "0:1/4:C5=Di/begin 1/4:1/4:D5=es/end 1/2:1/4:E5=/hold 3/4:1/4:F5=i/begin 1:1/2:F5= 3/2:1/4:G5=rae/end 7/4:1/4:A5=/hold" {
		t.Error(got)
	}
}

func TestPlayOrder(t *testing.T) {
	order := func(body string) string {
		p := piece(t, body)
		played, _ := p.Timeline.Play()
		var out []string
		for _, x := range played {
			out = append(out, fmt.Sprint(p.Timeline.Measures[x.Measure].Number))
		}
		return strings.Join(out, " ")
	}
	m := func(n int) string { return fmt.Sprintf("measure %d { vi.C4 whole }\n", n) }
	for _, c := range [][2]string{
		{"repeat 2 {\n" + m(1) + m(2) + "}\n" + m(3), "1 2 1 2 3"},
		{"repeat 4 {\n" + m(1) + "ending 1 {\n" + m(2) + "}\nending 2 {\n" + m(3) + "}\n}\n" + m(4), "1 2 1 3 1 3 1 3 4"},
		{m(1) + "repeat 2 {\n" + m(2) + "repeat 2 {\n" + m(3) + "}\n}", "1 2 3 3 2 3 3"},
		{m(1) + m(4), "1 2 3 4"},
		{"order A, B, A\nsection A {\n" + m(1) + "}\nsection B {\n" + m(2) + "}", "1 2 1"},
	} {
		if got := order(c[0]); got != c[1] {
			t.Errorf("%s\ngot  %s\nwant %s", c[0], got, c[1])
		}
	}
}

func TestTempo(t *testing.T) {
	p := piece(t, "tempo 60\nrepeat 2 {\nmeasure 1 { vi.C4 whole }\ntempo 120\nmeasure 2 { vi.C4 whole }\n}")
	played, _ := p.Timeline.Play()
	m := p.Timeline.TempoMap(played)
	for i, want := range []float64{0, 4, 6, 10} {
		if got := m.Time(played[i].Start).Seconds(); got != want {
			t.Errorf("played measure %d starts at %v s, want %v", i, got, want)
		}
	}
}

// A mistake in one measure does not hide or cause mistakes in others.
func TestManyMistakes(t *testing.T) {
	_, l := compile("test.muse", `composition Test {
    instrument Piano
    measure 1 { C4 D4 E4 }
    measure 2 { C4 whole }
    measure 3 { C4 whole D4 quarter }
    measure 4 { X4 }
    measure 5 { C4 half }
    mesure 6 { C4 whole }
    measure 7 { C4 quater }
}`)
	var got []string
	for _, d := range l.Sorted() {
		got = append(got, fmt.Sprint(d.Code, ":", d.Line()))
	}
	if s := strings.Join(got, " "); s != "E303:3 E301:5 E106:6 E302:7 E105:8 E107:9" {
		t.Error(s, "\n", show(l))
	}
}

func files(t testing.TB) map[string]string {
	out := map[string]string{}
	for _, g := range []string{"examples/*.muse", "examples/patterns/*.muse", "examples/revolutionary/song.muse"} {
		names, _ := filepath.Glob(root + g)
		for _, f := range names {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out[strings.TrimPrefix(filepath.ToSlash(f), root)] = string(b)
		}
	}
	if len(out) < 11 {
		t.Fatal("examples not found")
	}
	return out
}

func dump(t testing.TB, m *ir.Music) string {
	b, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

// golden is the name of a stored result. A project is called after its folder.
func golden(name string) string {
	name = strings.TrimSuffix(name, "/song.muse")
	return root + "testdata/golden/" + strings.TrimSuffix(filepath.Base(name), ".muse")
}

// same compares a result with the stored one.
func same(t *testing.T, name, got string) {
	t.Helper()
	file := root + "testdata/golden/" + name
	if *update {
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s changed. If that is right, run: go test ./internal/sema -update", name)
	}
}

func TestGolden(t *testing.T) {
	for name, text := range files(t) {
		m, _ := compile(name, text)
		file := golden(name) + ".json"
		got := dump(t, m)
		if *update {
			if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s changed. If that is right, run: go test ./internal/sema -run Golden -update", name)
		}
	}
}

var lineOf = regexp.MustCompile(`"line": \d+`)

// checkFormat formats a file twice and compares its music.
func checkFormat(t *testing.T, name, text string) {
	diags := &diag.List{}
	f := syntax.Parse(source.New(name, text), diags)
	if diags.Errors() > 0 {
		return
	}
	once := format.File(f)
	again := &diag.List{}
	g := syntax.Parse(source.New(name, once), again)
	if again.Errors() > 0 {
		t.Fatalf("formatting broke\n%q\ninto\n%q\n%s", text, once, show(again))
	}
	if twice := format.File(g); twice != once {
		t.Fatalf("formatting %q\nonce:\n%s\ntwice:\n%s", text, once, twice)
	}
	comments := func(f *syntax.File) (n int) {
		for _, k := range f.Tokens {
			if k.Kind == syntax.Comment {
				n++
			}
		}
		return n
	}
	if comments(f) != comments(g) {
		t.Fatalf("a comment was lost in %q", text)
	}
	a, la := compile(name, text)
	if la.Errors() > 0 {
		return
	}
	b, _ := compile(name, once)
	if lineOf.ReplaceAllString(dump(t, a), "") != lineOf.ReplaceAllString(dump(t, b), "") {
		t.Fatalf("formatting changed the music of %q", text)
	}
}

func TestFormat(t *testing.T) {
	for name, text := range files(t) {
		checkFormat(t, name, text)
		if got := format.File(syntax.Parse(source.New(name, text), &diag.List{})); got != text {
			t.Errorf("%s is not laid out as musica fmt does it", name)
		}
	}
	const messy = "\n\ncomposition A{ // first\n\n\ninstrument Piano\n\tmeasure 1 {C4 whole}\n\n\n\nmeasure 2 { C4   whole\n}}"
	const want = `composition A { // first
    instrument Piano
    measure 1 { C4 whole }

    measure 2 {
        C4   whole
    }
}
`
	if got := format.File(syntax.Parse(source.New("a", messy), &diag.List{})); got != want {
		t.Errorf("got\n%s", got)
	}
}

// Every measure of every voice is exactly full, and reading a part of the music gives the
// same as reading all of it and leaving out the rest.
func TestCursorAndMeasures(t *testing.T) {
	for name, text := range files(t) {
		m, _ := compile(name, text)
		for _, p := range m.Pieces {
			for _, c := range p.Cells {
				var room timing.Rat
				for k := range c.Covers {
					room = room.Add(p.Timeline.Measures[c.Measure+k].Length)
				}
				for _, v := range c.Voices {
					if v.Length().Cmp(room) != 0 {
						t.Errorf("%s: %s in measure %d has length %v, not %v", name, c.Player, c.Measure, v.Length(), room)
					}
				}
			}
			for _, x := range p.Players {
				var all []ir.Event
				p.Events(x.ID, timing.Rat{}, p.End(), func(e ir.Event) bool { all = append(all, e); return true })
				step := timing.R(5, 12)
				for from := (timing.Rat{}); from.Less(p.End()); from = from.Add(step) {
					to := from.Add(timing.R(7, 8))
					var want, got []string
					for _, e := range all {
						end := e.At.Add(e.Length)
						if e.At.Less(to) && (from.Less(end) || e.Length.IsZero() && e.At.Cmp(from) == 0) {
							want = append(want, line(e))
						}
					}
					p.Events(x.ID, from, to, func(e ir.Event) bool { got = append(got, line(e)); return true })
					if strings.Join(want, "\n") != strings.Join(got, "\n") {
						t.Fatalf("%s, %s from %v:\ngot %v\nwant %v", name, x.ID, from, got, want)
					}
				}
			}
		}
	}
}

func line(e ir.Event) string {
	return fmt.Sprint(e.At, e.Length, e.Voice, e.Item, e.Note != nil, e.Word, e.Loud, e.Syllable)
}

// long is a piece of n measures with 8 notes for each of two players.
func long(n int) string {
	var b strings.Builder
	b.WriteString("use Violin as vi\nuse Cello as vc\ncomposition Long {\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "measure %d {\nvi.D5 E5 F#5 G5 A5 G5 F#5 E5\nvc.{ D3 E3 F3 } quarter D3 x3 each quarter\n}\n", i)
	}
	return b.String() + "}\n"
}

func TestSpeed(t *testing.T) {
	text := long(720) // 10,080 notes
	start := time.Now()
	m, l := compile("long.muse", text)
	took := time.Since(start)
	if l.Errors() > 0 {
		t.Fatal(show(l))
	}
	n := int64(0)
	for _, c := range m.Pieces[0].Cells {
		n += c.Voices[0].Count()
	}
	t.Logf("%d notes in %v", n, took)
	if n < 10_000 || took > time.Second { // the goal is 200 ms; this allows for a busy machine
		t.Errorf("%d notes took %v", n, took)
	}
}

// Text made to be slow is refused quickly.
func TestLimits(t *testing.T) {
	wrap := func(s string) string { return "composition A {\ninstrument Piano\n" + s + "\n}" }
	for name, text := range map[string]string{
		"copies of copies": wrap("measure 1 { { { { C4 x1000 } x1000 } x1000 } whole }"),
		"marks on copies":  wrap("measure 1 { { { { C4 x1000 } x1000 } x1000 } whole staccato }"),
		"repeats":          wrap("part Piano { " + strings.Repeat("repeat 1000000 { ", 8) + "measure { C4 whole }" + strings.Repeat(" }", 8) + " }"),
		"empty repeats":    wrap("part Piano { " + strings.Repeat("repeat 1000000 { ", 8) + strings.Repeat(" }", 8) + " }"),
		"played repeats":   wrap(strings.Repeat("repeat 1000000 {\n", 8) + "measure { C4 whole }" + strings.Repeat("\n}", 8)),
		"far away":         wrap("measure 999999 { C4 whole }"),
		"deep":             wrap("measure 1 { " + strings.Repeat("{ ", 100_000) + "C4" + strings.Repeat(" }", 100_000) + " }"),
		"tuplets":          wrap("measure 1 { { C4 x3 } half { C4 x5 } 0.1 { C4 x7 } 0.01 { C4 x11 } 0.001 { C4 x13 } 0.0001 { C4 x17 } 0.00001 { C4 x19 } 0.000001 { C4 x23 } 0.0000001 { C4 x29 } 0.00000001 C4 }"),
	} {
		start := time.Now()
		if _, l := compile("a.muse", text); l.Errors() == 0 {
			t.Errorf("%s: no message", name)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}

func FuzzCompile(f *testing.F) {
	for _, text := range files(f) {
		f.Add(text)
	}
	f.Add("composition A { instrument Piano\nmeasure 1 { C4 {")
	f.Add("composition A {\npart Violin {\nrepeat 2 { C4 h D4 h\nending 1 { E4 w }\nending 2 { F4 w } } } }")
	f.Add("use Cello as vc { bass up 5% effects { lowpass 3 kHz sharp 4% as a delay quarter 3% feedback 2% compressor -3 dB ratio 2 boost 50 Hz -2 dB } }\ncomposition S {\n at measure 1 to 2 vc. a 30 Hz to 50 Hz\n at measure 1 vc. bass down 3% to up 4%\n at measure 1 vc. room 3%\n measure 1 { vc. C3 whole }\n}")
	f.Add("instrument Pad { range C2 to C7 synth { wave saw 5% octave -1 detune 3 cents attack 3 ms sustain 5% vibrato 5 Hz 3 cents lowpass 300 Hz } }\nmain { effects { chorus 3% } play S { effects { distortion 3% } } }")
	f.Add("note n = D4\nnotes t for Guitar = n F4 rest up octave\nchord c = C4 E4\nrhythm r = 1 rest 0.5 q. x3\nnumber f = 90%\nuse a, B from \"x\"\ncomposition S { tempo f\n instrument Guitar\n measure 1 { t each r chord c each r { t } half n + n } }")
	f.Fuzz(func(t *testing.T, text string) {
		m, l := compile("fuzz.muse", text)
		_ = show(l)
		if l.Errors() > 0 {
			return
		}
		for _, p := range m.Pieces {
			if played, ok := p.Timeline.Play(); ok {
				p.Timeline.TempoMap(played).Time(p.End())
			}
			for _, x := range p.Players {
				p.Events(x.ID, timing.Rat{}, p.End(), func(ir.Event) bool { return true })
			}
		}
		if len(text) < 5000 {
			checkFormat(t, "fuzz.muse", text)
		}
	})
}

// A long pattern lasts beyond the measure it is written in, also at the end of a piece, a
// section, a repeat or a part.
func TestLongPatterns(t *testing.T) {
	const top = "use Piano as pf\nuse Violin as vi\npattern Two { measure { C5 whole } measure { D5 whole } }\npattern Three { C3 whole D3 whole E3 whole }\ncomposition A {\n"
	for _, c := range []struct {
		body           string
		played, events int
	}{
		{"measure 1 { pf. Two }", 2, 2},
		{"measure 1 {\npf. Two\nalso pf. E3 whole\n}", 2, 3},
		{"measure 1 {\npf. Two\nalso pf. Three\n}", 3, 5},
		{"measure 1 {\npf. Three\nvi. G4 whole\n}\nmeasure 2 { vi. G4 whole }", 3, 5},
		{"section X { measure 1 { pf. Two } }\nsection Y { measure { vi. C5 whole } }", 3, 3},
		{"order Y, X\nsection X { measure 1 { pf. Two } }\nsection Y { measure { vi. C5 whole } }", 3, 3},
		{"repeat 2 { measure { pf. Two } }\nmeasure { pf. C4 whole }", 5, 3},
		{"part pf {\nrepeat 2 { measure { Two } }\nmeasure { C4 whole }\n}\npart vi { measure { C5 whole } }", 5, 6},
		{"part pf { measure { Two } }\nmeasure { vi. C5 whole }", 3, 3},
	} {
		m, l := compile("test.muse", top+c.body+"\n}")
		if l.Errors() > 0 {
			t.Error(c.body, "\n", show(l))
			continue
		}
		p := m.Pieces[0]
		played, _ := p.Timeline.Play()
		events := 0
		for _, x := range p.Players {
			p.Events(x.ID, timing.Rat{}, p.End(), func(e ir.Event) bool {
				if e.Note != nil {
					events++
				}
				return true
			})
		}
		if len(played) != c.played || events != c.events {
			t.Errorf("%s\nplays %d measures with %d notes, not %d with %d", c.body, len(played), events, c.played, c.events)
		}
	}
}

// A tie finds the next note of its line, also when another line stands between them.
func TestTiesInPatterns(t *testing.T) {
	const top = "composition A {\ninstrument Piano\nmeasure 1 { Two }\n}\npattern Two {\n"
	if _, l := compile("test.muse", top+"measure {\nC5 whole tie\nalso E4 half F4 half\n}\nmeasure { C5 whole }\n}"); l.Errors() > 0 {
		t.Error(show(l))
	}
	_, l := compile("test.muse", top+"measure {\nC5 whole tie\nalso E4 half F4 half\n}\nmeasure { D5 whole }\n}")
	if ds := l.Sorted(); len(ds) != 1 || ds[0].Code != "E310" || ds[0].Line() != 7 {
		t.Error(show(l))
	}
}

// These words belong to everyone. After a player they are a mistake, and never a crash.
func TestChangeWithoutValue(t *testing.T) {
	for _, change := range []string{"meter", "key", "tempo", "pickup", "language", "instrument", "bass", "room", "even", "to", "lowpass", "lowpass to", "delay", "volume", "pan"} {
		_, l := compile("song.muse", "use Cello as vc { effects { lowpass 300 Hz  delay eighth 30% } }\ncomposition S {\n    at measure 1 vc. "+change+"\n    measure 1 { vc. C3 whole }\n}\n")
		if l.Errors() == 0 {
			t.Errorf("%s: no mistake was found", change)
		}
	}
}
