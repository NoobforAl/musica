package sema

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// sounds lists every note, rest and tempo of all pieces, with exact times.
func sounds(m *ir.Music) string {
	var out strings.Builder
	for _, p := range m.Pieces {
		fmt.Fprintln(&out, "piece", p.Timeline.Tempos)
		for _, x := range p.Players {
			fmt.Fprintln(&out, x.ID, x.Volume, x.Sound)
			p.Events(x.ID, timing.Rat{}, p.End(), func(e ir.Event) bool {
				if e.Note != nil {
					fmt.Fprintln(&out, e.At, e.Length, e.Note.Pitches, e.Note.Drum, e.Note.Marks, e.Note.With, e.Note.Text, e.Note.Tie)
				} else {
					fmt.Fprintln(&out, e.At, e.Length, e.Word)
				}
				return true
			})
		}
	}
	return out.String()
}

// compileWith compiles a piece with other files beside it.
func compileWith(text string, files map[string]string) (*ir.Music, *diag.List) {
	diags := &diag.List{}
	f := syntax.Parse(source.New("song.muse", text), diags)
	m := Compile(f, func(n string) (string, error) {
		if text, ok := files[n]; ok {
			return text, nil
		}
		return "", os.ErrNotExist
	}, diags)
	return m, diags
}

const parts = `
note home = D3
notes theme = D4 F4 A4 D5
notes tune = D4 quarter F A each eighth  rest half
chord bright = D4 F#4 A4
rhythm tap = 1 1 1 1
rhythm gallop = eighth rest eighth quarter
rhythm late = rest quarter quarter
number fast = 140
number quiet = 40%
number step = 7
notes beat for DrumKit = kick hihat snare hihat
notes riff for Guitar = E2 G2 A2 E2
pattern Low(root, r) { root + step quarter  root E G each r }
`

// Each name means exactly what it stands for.
func TestNamedValues(t *testing.T) {
	const head = "instrument Mine like Guitar { volume 90% }\nuse Piano as pf\nuse Violin as vi\nuse Guitar as gt\nuse ElectricGuitar as el\nuse DrumKit as dr\nuse Mine as me\n"
	for _, c := range []struct{ short, long string }{
		{"pf. theme", "pf. D4 F4 A4 D5"},
		{"pf. theme each tap", "pf. D4 F4 A4 D5 each quarter"},
		{"pf. theme each quarter staccato", "pf. D4 F4 A4 D5 each quarter staccato"},
		{"pf. theme staccato", "pf. D4 staccato F4 staccato A4 staccato D5 staccato"},
		{"pf. theme each tap accent", "pf. D4 F4 A4 D5 each quarter accent"},
		{"pf. theme x2 each eighth", "pf. D4 F4 A4 D5 D4 F4 A4 D5 each eighth"},
		{"pf. theme up octave", "pf. D5 F5 A5 D6"},
		{"pf. theme reversed each tap", "pf. D5 A4 F4 D4 each quarter"},
		{"pf. theme mirrored home each tap", "pf. D2 B1 G1 D1 each quarter"},
		{"pf. theme down step", "pf. G3 Bb3 D4 G4"},
		{"pf. tune", "pf. D4 quarter F4 A4 each eighth rest half"},
		{"pf. tune up octave", "pf. D5 quarter F5 A5 each eighth rest half"},
		{"pf. { theme } half  rest half", "pf. { D4 F4 A4 D5 } half  rest half"},
		{"pf. repeat 2 { theme } ", "pf. repeat 2 { D4 F4 A4 D5 }"},
		{"pf. home half  home + perfectFifth half", "pf. D3 half  A3 half"},
		{"pf. home + step half  home - step half", "pf. A3 half  G2 half"},
		{`pf. home "Ha" whole`, `pf. D3 "Ha" whole`},
		{"pf. chord bright half  chord home bright half", "pf. chord D4 F#4 A4 half  chord D3 D4 F#4 A4 half"},
		{"pf. C4 D4 E4 each gallop  rest quarter", "pf. C4 eighth rest eighth D4 quarter E4 eighth rest eighth  rest quarter"},
		{"pf. C4 D4 each late", "pf. rest quarter C4 quarter rest quarter D4 quarter"},
		{"pf. C4 p D4 each late", "pf. rest quarter C4 quarter p rest quarter D4 quarter"},
		{"pf. Low(home, tap)", "pf. A3 quarter D3 E G each quarter"},
		{"pf. Low(D3, quarter)", "pf. A3 quarter D3 E G each quarter"},
		{"dr. beat each tap", "dr. kick hihat snare hihat each quarter"},
		{"gt. riff each tap", "gt. E2 G2 A2 E2 each quarter"},
		{"el. riff each tap", "el. E2 G2 A2 E2 each quarter"},
		{"me. riff each tap", "me. E2 G2 A2 E2 each quarter"},
	} {
		body := "composition S {\nmeasure 1 {\n%s\n}\n}"
		a, l := compileWith(head+parts+fmt.Sprintf(body, c.short), nil)
		b, k := compileWith(head+parts+fmt.Sprintf(body, c.long), nil)
		if len(l.Sorted())+len(k.Sorted()) > 0 {
			t.Errorf("%s\n%s%s", c.short, show(l), show(k))
		} else if x, y := sounds(a), sounds(b); x != y {
			t.Errorf("%s gives\n%swant\n%s", c.short, x, y)
		}
	}
	for _, c := range []struct{ short, long string }{
		{"tempo fast", "tempo 140"}, {"tempo half = fast", "tempo half = 140"}, {"tempo fast to 60 meter 3/4", "tempo 140 to 60 meter 3/4"},
		{"pf. volume quiet", "pf. volume 40%"}, {"meter 6/8", "meter 6/8"},
	} {
		body := "composition S {\n%s\nmeasure 1 {\npf. C4 D4 E4 each tap\n}\n}"
		if strings.Contains(c.short, "6/8") {
			body = strings.Replace(body, "C4 D4 E4 each tap", "C4 D4 E4 C4 D4 E4 each tap", 1)
		} else if !strings.Contains(c.short, "3/4") {
			body = strings.Replace(body, "C4 D4 E4 each tap", "C4 D4 E4 F4 each tap", 1)
		}
		a, l := compileWith(head+parts+fmt.Sprintf(body, c.short), nil)
		b, k := compileWith(head+parts+strings.Replace(fmt.Sprintf(body, c.long), "tap", map[bool]string{true: "eighth", false: "quarter"}[strings.Contains(c.short, "6/8")], 1), nil)
		if len(l.Sorted())+len(k.Sorted()) > 0 {
			t.Errorf("%s\n%s%s", c.short, show(l), show(k))
		} else if x, y := sounds(a), sounds(b); x != y || fmt.Sprint(a.Pieces[0].Changes) != fmt.Sprint(b.Pieces[0].Changes) {
			t.Errorf("%s gives\n%swant\n%s", c.short, x, y)
		}
	}
}

// Values of another file need its short name.
func TestNamedValuesOfFiles(t *testing.T) {
	files := map[string]string{"lib/ideas.muse": parts}
	const body = "composition S {\ntempo te.fast\nmeasure 1 { pf.te.theme each te.tap }\nmeasure 2 { pf. chord te.bright half te.home + te.step half }\nmeasure 3 { dr. te.beat }\nmeasure 4 { pf.te.Low(te.home, te.tap) }\n}"
	const long = "composition S {\ntempo 140\nmeasure 1 { pf. D4 F4 A4 D5 each quarter }\nmeasure 2 { pf. chord D4 F#4 A4 half A3 half }\nmeasure 3 { dr. kick hihat snare hihat }\nmeasure 4 { pf. A3 D3 E3 G3 }\n}"
	const head = "use \"lib/ideas\" as te\nuse Piano as pf\nuse DrumKit as dr\n"
	a, l := compileWith(head+body, files)
	b, k := compileWith(head+long, files)
	if len(l.Sorted())+len(k.Sorted()) > 0 {
		t.Fatal(show(l), show(k))
	}
	if x, y := sounds(a), sounds(b); x != y {
		t.Errorf("got\n%swant\n%s", x, y)
	}
	// A note says where it was made, and where that was used.
	a.Pieces[0].Events("pf", timing.Rat{}, timing.R(1, 4), func(e ir.Event) bool {
		if e.Note != nil && (e.Note.Origin.File != "lib/ideas.muse" || e.Call == nil || e.Call.Origin.Line != 6) {
			t.Error("the origin is wrong:", e.Note.Origin, e.Call)
		}
		return true
	})
}

// Values that use each other must not take forever.
func TestNamedValuesStop(t *testing.T) {
	for _, first := range []string{"C4 D4", "C4 quarter"} {
		quickly(t, func() {
			var text strings.Builder
			fmt.Fprintln(&text, "notes a0 =", first)
			for i := range 60 {
				fmt.Fprintf(&text, "notes a%d = a%d a%d\n", i+1, i, i)
			}
			text.WriteString("chord c0 = C4\n")
			for i := range 60 {
				fmt.Fprintf(&text, "chord c%d = c%d c%d\n", i+1, i, i)
			}
			text.WriteString("use Piano as pf\ncomposition S { measure 1 { pf. a60 } }")
			_, l := compileWith(text.String(), nil)
			if l.Errors() == 0 {
				t.Error("no mistake found")
			}
		})
	}
	// Short files that stand for a very large number of notes.
	many := "C4 " + strings.Repeat("a ", 20_000)
	for _, text := range []string{
		"notes a = C4 x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. " + many + " } }",
		"notes a = C4 quarter x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. " + many + " } }",
		"notes a = C4 quarter x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("a up 1 ", 20_000) + " } }",
		"notes a = C4 quarter x1000\nnotes b = " + strings.Repeat("a staccato ", 100) + "\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("b accent ", 100) + " } }",
		"notes a = C4 x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. a " + strings.Repeat("up 1 down 1 ", 2_000) + " each quarter } }",
		"notes a = { C4 x1000 } whole D4\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("a up 1 each quarter accent ", 900) + " } }",
		"notes a = C4 quarter x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("a staccato accent ", 900) + " } }",
		"chord c = " + strings.Repeat("C4 E4 ", 40) + "\nnotes a = chord c quarter x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("a up 1 ", 300) + " } }",
		"notes b = C4 quarter x99\nnotes a = " + strings.Repeat("b ", 9_000) + "\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("a up 1 ", 200) + " } }",
		"notes a = C4 x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("a reversed ", 900) + " } }",
		"notes a = C4 quarter x1000\nuse Piano as pf\ncomposition S { measure 1 { pf. " + strings.Repeat("a reversed ", 900) + " } }",
		"notes a = C4 quarter tie " + strings.Repeat("repeat 2 { D4 quarter ", 24) + strings.Repeat("} ", 24) + "\nuse Piano as pf\ncomposition S { measure 1 { pf. a reversed } }",
		"notes a = C4 x1000\nrhythm r = " + strings.Repeat("rest quarter ", 9_000) + "quarter\nuse Piano as pf\ncomposition S { measure 1 { pf. a each r } }",
	} {
		quickly(t, func() {
			if _, l := compileWith(text, nil); len(l.Sorted()) != 1 || !strings.Contains(l.Sorted()[0].Message, "the piece has too many notes") {
				t.Errorf("%.900s", show(l))
			}
		})
	}
	// Patterns that double the one before, turned around again and again.
	double := "pattern Pat0 { C4 quarter D4 quarter }\n"
	for i := range 17 {
		double += fmt.Sprintf("pattern Pat%d { Pat%d Pat%d }\n", i+1, i, i)
	}
	quickly(t, func() {
		_, l := compileWith(double+"use Piano as pf\ncomposition S { part pf { Pat17"+strings.Repeat(" reversed", 200)+" } }", nil)
		if len(l.Sorted()) != 1 || !strings.Contains(l.Sorted()[0].Message, "the piece has too many notes") {
			t.Errorf("%.900s", show(l))
		}
	})
	quickly(t, func() { // a long chain of changes is not a mistake, and not slow
		_, l := compileWith("notes a = C4 tie C4 p D4 E4\nuse Piano as pf\ncomposition S { measure 1 { pf. a"+strings.Repeat(" reversed", 3_000)+" } }", nil)
		if l.Errors() > 0 {
			t.Errorf("%.900s", show(l))
		}
	})
	quickly(t, func() {
		_, l := compileWith("use Piano as pf\ncomposition S { measure 1 {\npf. p C4 whole\n"+strings.Repeat("also pf. p C4 whole\n", 3_000)+"} }", nil)
		if len(l.Sorted()) != 1 || !strings.Contains(l.Sorted()[0].Message, "loudness words in too many lines") {
			t.Errorf("%.900s", show(l))
		}
	})
	_, l := compileWith("notes a = b\nnotes b = a C4\nnote x = y\nnote y = x", nil)
	if l.Errors() == 0 || len(l.Sorted()) > 4 {
		t.Error(show(l))
	}
}

// A folder gives every file its own name, and single names need none.
func TestFolders(t *testing.T) {
	files := map[string]string{
		"ideas/basic.muse":   "pattern Arp(root) { root + majorThird half root half }\nrhythm tap = 1 1 1 1\nnotes theme = C4 E4 G4 C5\n",
		"ideas/drums.muse":   "notes beat for DrumKit = kick snare\ninstrument Soft like Piano { volume 50% }\n",
		"ideas/my-tune.muse": "notes theme = D4 E4\n",
		"ideas/":             "basic.muse\ndrums.muse\nmy-tune.muse",
		"broken/a.muse":      "notes theme = C4 (\n",
		"broken/":            "a.muse",
		"both.muse":          "notes theme = C4 E4\n",
		"both/":              "a.muse",
		"both/a.muse":        "notes theme = C4\n",
		"circle/a.muse":      "use \"../circle\"",
		"other.muse":         "rhythm tap = 2 2\n",
		"through.muse":       "use \"ideas\"\npattern Twin { basic.Arp(C4) }\n",
	}
	fine := func(short, long string) {
		t.Helper()
		a, l := compileWith(short, files)
		b, k := compileWith(long, files)
		if l.Errors()+len(k.Sorted()) > 0 {
			t.Errorf("%s\n%s%s", short, show(l), show(k))
		} else if x, y := sounds(a), sounds(b); x != y {
			t.Errorf("%s gives\n%swant\n%s", short, x, y)
		}
	}
	body := func(notes string) string { return "use Piano as pf\ncomposition S { measure 1 { " + notes + " } }" }
	want := body("pf. E4 half C4 half")
	fine("use \"ideas\"\n"+body("pf.basic.Arp(C4)"), want)
	fine("use Arp from \"ideas/basic\"\n"+body("pf. Arp(C4)"), want)
	fine("use Twin from \"through\"\n"+body("pf. Twin"), want)
	fine("use theme, tap from \"ideas/basic\"\n"+body("pf. theme each tap"), body("pf. C4 E4 G4 C5 each quarter"))
	fine("use \"ideas\"\nuse \"other\" as basic\n"+body("pf. C4 D4 each basic.tap"), body("pf. C4 D4 each half"))
	fine("use \"ideas\"\n"+body("pf. basic.theme each basic.tap"), body("pf. C4 E4 G4 C5 each quarter"))
	fine("use \"both\"\n"+body("pf. both.theme"), body("pf. C4 E4"))
	fine("use Soft from \"ideas/drums\"\nuse Soft as so\ncomposition S { measure 1 { so. C4 } }", "instrument Soft like Piano { volume 50% }\nuse Soft as so\ncomposition S { measure 1 { so. C4 } }")
	for _, c := range []struct{ text, codes string }{
		{"use \"ideas\" as te\n" + body("pf. te.theme"), "E230"},
		{"use Arp from \"ideas\"\n" + body("pf. Arp(C4)"), "E230"},
		{"use Arpp from \"ideas/basic\"\n" + body("pf. Arpp(C4)"), "E225"},
		{"use Arp from \"nowhere\"\n" + body("pf. Arp(C4)"), "E205"},
		{"use Arp from \"../ideas\"\n" + body("pf. Arp(C4)"), "E209"},
		{"use \"../ideas\"\n" + body("pf. C4"), "E209"},
		{"use tap from \"ideas/basic\"\nuse tap from \"other\"\n" + body("pf. C4"), "E202"},
		{"use tap from \"other\"\nrhythm tap = 4\n" + body("pf. C4"), "E202"},
		{"use \"broken\"\n" + body("pf. C4"), "E110"},
		{"use \"ideas\"\n" + body("pf. tune.theme"), "E201"},
		{"use \"both\"\n" + body("pf. C4"), "I103"},
		{"use \"ideas\"\n" + body("pf. basic.them"), "E225"},
	} {
		_, l := compileWith(c.text, files)
		var got []string
		for _, d := range l.Sorted() {
			got = append(got, d.Code)
		}
		if strings.Join(got, " ") != c.codes {
			t.Errorf("%s\nwant %s, got\n%s", c.text, c.codes, show(l))
		}
	}
}
