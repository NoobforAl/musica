package perform

import (
	"fmt"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// Three pieces: A lasts 2 measures of 4/4, B one measure of 3/4, and Slow has a tempo.
const pieces = `use Violin as vi { pan left 40% }
pattern Three(root) { root quarter  root + 4 quarter  root + 7 quarter }
composition A {
    instrument Piano
    measure 1 { C4 whole tenuto }
    measure 2 { D4 whole tenuto }
}
composition B {
    meter 3/4
    measure 1 { vi.E4 half. tenuto }
}
composition Slow {
    instrument Flute
    tempo 60
    measure 1 { C5 half tenuto  D5 half tenuto }
}
`

func mainPlan(t *testing.T, body string) (*plan.Plan, *diag.List) {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New("test.muse", pieces+"main {\n"+body+"\n}\n"), diags), nil, diags)
	if diags.Errors() > 0 {
		return nil, diags
	}
	p, err := Main(m.Main, "test")
	if err != nil {
		t.Fatal(err)
	}
	return p, diags
}

func TestMain(t *testing.T) {
	// Each note as track:key start-end, in seconds. At tempo 120 a whole note lasts 2 seconds.
	for _, c := range []struct{ name, body, want, length string }{
		{"together", "play A\nplay B", "0:60 0-2 1:64 0-1.5 0:62 2-4", "4"},
		{"tempo of main", "tempo 60\nplay A\nplay Slow", "0:60 0-4 1:72 0-2 1:74 2-4 0:62 4-8", "8"},
		{"own tempo", "tempo 120\nplay A\nplay Slow { own tempo }", "0:60 0-2 1:72 0-2 0:62 2-4 1:74 2-4", "4"},
		{"no tempo in main", "play A\nplay Slow", "0:60 0-2 1:72 0-2 0:62 2-4 1:74 2-4", "4"},
		{"start measure", "tempo 60\nplay A\nplay B { start measure 2 }", "0:60 0-4 0:62 4-8 1:64 4-7", "8"},
		{"start after the end", "play A\nplay B { start measure 4 }", "0:60 0-2 0:62 2-4 1:64 6-7.5", "7.5"},
		{"start time", "tempo 100\nplay A\nplay B { start 2.5 seconds }", "0:60 0-2.4 0:62 2.4-4.8 1:64 2.5-4.3", "4.8"},
		{"after", "play B\nplay Slow { after B }\nplay A { after Slow }", "0:64 0-1.5 1:72 1.5-3.5 1:74 3.5-5.5 2:60 5.5-7.5 2:62 7.5-9.5", "9.5"},
		{"after a piece below", "play B { after A }\nplay A", "1:60 0-2 1:62 2-4 0:64 4-5.5", "5.5"},
		{"after the same piece", "play B\nplay B { after B }\nplay B { after B }", "0:64 0-1.5 1:64 1.5-3 2:64 3-4.5", "4.5"},
		{"repeat", "play B { repeat 3 }", "0:64 0-1.5 0:64 1.5-3 0:64 3-4.5", "4.5"},
		{"for just enough", "play B { for 3 seconds }", "0:64 0-1.5 0:64 1.5-3", "3"},
		{"for just too little", "play B { for 2.999 seconds }", "0:64 0-1.5", "1.5"},
		{"for just more", "play B { for 3001 ms }", "0:64 0-1.5 0:64 1.5-3", "3"},
		{"for with cut", "play B { for 4 seconds cut }", "0:64 0-1.5 0:64 1.5-3 0:64 3-4", "4"},
		{"for with cut that fits", "play B { for 3 seconds cut }", "0:64 0-1.5 0:64 1.5-3", "3"},
		{"for shorter than once, cut", "play A { for 1 seconds cut }", "0:60 0-1", "1"},
		{"for in the tempo of main", "tempo 60\nplay B { for 6 seconds }", "0:64 0-3 0:64 3-6", "6"},
		{"for in its own tempo", "tempo 60\nplay B { for 3 seconds  own tempo }", "0:64 0-1.5 0:64 1.5-3", "3"},
		{"for measures", "play A { for 5 measures }", "0:60 0-2 0:62 2-4 0:60 4-6 0:62 6-8", "8"},
		{"for measures, cut", "play A { for 3 measures cut }", "0:60 0-2 0:62 2-4 0:60 4-6", "6"},
		{"after a cut piece", "play A { for 3 seconds cut }\nplay B { after A }", "0:60 0-2 0:62 2-3 1:64 3-4.5", "4.5"},
		{"a pattern", "play Three(C4) on Piano { repeat 2 }", "0:60 0-0.475 0:64 0.5-0.975 0:67 1-1.475 0:60 1.5-1.975 0:64 2-2.475 0:67 2.5-2.975", "3"},
		{"a changed pattern", "tempo 60\nplay Three(C4) up octave on Violin", "0:72 0-0.95 0:76 1-1.95 0:79 2-2.95", "3"},
		{"a pattern by a named player", "play vi.Three(C4)", "0:60 0-0.475 0:64 0.5-0.975 0:67 1-1.475", "1.5"},
		{"two instruments", "play A on Flute\nplay A on Oboe { start 1 seconds }", "0:60 0-2 1:60 1-3 0:62 2-4 1:62 3-5", "5"},
		{"meter of main", "meter 3/4\nplay A\nplay B { start measure 2 }", "0:60 0-2 1:64 1.5-3 0:62 2-4", "4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, diags := mainPlan(t, c.body)
			if p == nil {
				t.Fatal(diags.Sorted())
			}
			var got []string
			show := func(f timing.Flicks) string {
				return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.6f", f.Seconds()), "0"), ".")
			}
			for _, n := range p.Notes {
				got = append(got, fmt.Sprintf("%d:%d %s-%s", n.Track, n.Key, show(n.Start), show(n.Start+n.Length)))
			}
			if s := strings.Join(got, " "); s != c.want || show(p.Length) != c.length {
				t.Errorf("got  %s, length %s\nwant %s, length %s", s, show(p.Length), c.want, c.length)
			}
		})
	}
}

// A piece alone sounds the same as in main at the same tempo.
func TestAloneAndInMain(t *testing.T) {
	const body = "tempo 90\nkey D major\nmeasure 1 { vi.D4 half trill  { F4 G4 A4 } half staccato }\nrepeat 2 {\nmeasure 2 { vi.D4 tremolo tie }\nmeasure 3 { vi.D4 }\n}"
	diags := &diag.List{}
	text := "use Violin as vi\ncomposition Test {\n" + body + "\n}\nmain { play Test { start measure 3  volume 50%  pan right } }\n"
	m := sema.Compile(syntax.Parse(source.New("test.muse", text), diags), nil, diags)
	if diags.Errors() > 0 {
		t.Fatal(diags.Sorted())
	}
	alone, err := Piece(m.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	inMain, err := Main(m.Main, "")
	if err != nil {
		t.Fatal(err)
	}
	late := timing.Flicks(2 * 4 * 60 * timing.PerSecond / 90)
	if len(alone.Notes) != len(inMain.Notes) || len(alone.Notes) < 20 {
		t.Fatal(len(alone.Notes), len(inMain.Notes))
	}
	for i, a := range alone.Notes {
		b := inMain.Notes[i]
		if d := b.Start - a.Start - late; d < -1 || d > 1 || b.Key != a.Key || b.Velocity != a.Velocity || max(a.Length-b.Length, b.Length-a.Length) > 1 {
			t.Fatalf("note %d: %+v became %+v", i, a, b)
		}
	}
	if x := inMain.Tracks[0]; x.Gain != 0.5 || x.Pan != 0.5 || x.Name != "Test" {
		t.Errorf("%+v", x)
	}
}

func TestFade(t *testing.T) {
	p, _ := mainPlan(t, "play A { start 1 seconds  fade in 1 seconds  fade out 500 ms }\nplay B { fade in 3 seconds  fade out 3 seconds }")
	const s = timing.PerSecond
	if got, want := fmt.Sprint(p.Tracks[0].Fades), fmt.Sprint([][]plan.Point{{{At: s, Value: 0}, {At: 2 * s, Value: 1}, {At: 5*s - s/2, Value: 1}, {At: 5 * s, Value: 0}}}); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if f := p.Tracks[1].Fades[0]; len(f) != 4 || f[1].At != f[2].At || f[3].At != s*3/2 {
		t.Error("two long fades:", f)
	}
}

func TestMainMistakes(t *testing.T) {
	for _, c := range []struct{ body, code, message string }{
		{"play A { for 3 seconds }", "E708", "A is longer than 3 seconds, so it does not fit once."},
		{"play A { for 1 measures }", "E708", "A is longer than 1 measure, so it does not fit once."},
		{"play A { after Z }", "E211", "main plays no other piece called Z."},
		{"play A { after A }", "E211", "main plays no other piece called A."},
		{"play A { after B }\nplay B { after A }", "E212", "A waits for itself, so it would never start."},
		{"play A { start measure 1  after B }\nplay B", "E214", "start and after cannot be used together."},
		{"play A { volume 50%  volume 60% }", "E214", "volume is written twice."},
		{"play A { volume 120% }", "E109", "volume needs a percentage from 0% to 100%."},
		{"play A { repeat 0 }", "E109", "repeat needs a number of times."},
		{"play A { start 99999999999 seconds }", "E109", "start needs a measure or a time."},
		{"play A { start measure 100000 }", "E802", "main plays too long."},
		{"play A { repeat 100000 }", "E802", "main plays too long."},
		{strings.Repeat("play A { repeat 20000 }\n", 3), "E802", "main plays too long."},
		{strings.Repeat("play A\n", 257), "E802", "main plays too many pieces."},
		{"play A { for 12 parsecs }", "E109", "for needs a time or a number of measures."},
		{"play Three(C4)", "E404", "Who plays this?"},
		{"play Three on Piano", "E252", "Three needs 1 note, but was given none."},
		{"play B on Piano", "E210", `B says in each line who plays, so "on Piano" changes nothing.`},
		{"play \"rain.wav\"", "E213", "There is no sound file \"rain.wav\"."},
		{"play A(C4)", "E110", "A is a composition, so it takes no inputs or changes."},
		{"key D minor\nplay A", "E110", `"key" does not belong in main.`},
		{"", "E109", "main plays nothing."},
		{"play A }\nmain {\nplay B", "E202", "There is already a main, on line 17."},
	} {
		_, diags := mainPlan(t, c.body)
		if d := diags.Sorted(); len(d) != 1 || d[0].Code != c.code || d[0].Message != c.message {
			t.Errorf("%q gave %v", c.body, d)
		}
	}
	_, diags := mainPlan(t, "tempo 60\nplay Fast\n}\ncomposition Fast {\ninstrument Piano\ntempo 60 to 120\nmeasure 1 { C4 whole }")
	if d := diags.Sorted(); len(d) != 1 || d[0].Code != "I102" {
		t.Error(d)
	}
}

// Whatever is written in main, the plan must be one that the engine accepts.
func FuzzMain(f *testing.F) {
	for _, s := range []string{
		"tempo 60\nplay A\nplay B { start measure 2 }", "play B { for 4 seconds cut  fade in 2 seconds }\nplay Slow { after B  own tempo }",
		"tempo 60 to 200\nmeter 7/8\nplay A { repeat 3 }\nplay Slow { start 2.5 seconds  fade out 500 ms }", "play Three(C4) up P5 on Piano { for 7 measures cut }\nplay A { after Three }",
		"play A on Flute { pan left 30% }\nplay A { after A  volume 20% }",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, body string) {
		diags := &diag.List{}
		m := sema.Compile(syntax.Parse(source.New("test.muse", pieces+"main {\n"+body+"\n}\n"), diags), nil, diags)
		if diags.Errors() > 0 || m.Main == nil {
			return
		}
		p, err := Main(m.Main, "")
		if err != nil {
			return // too many notes or players
		}
		for _, n := range p.Notes {
			if n.Start < 0 || n.Start >= p.Length || n.Length <= 0 || n.Key < 0 || n.Key > 127 || n.Velocity < 1 || n.Velocity > 127 || n.Track >= len(p.Tracks) {
				t.Fatalf("%+v in %v", n, p.Length)
			}
		}
		for _, x := range p.Tracks {
			for _, points := range append(x.Fades, x.Pans) {
				for i := 1; i < len(points); i++ {
					if points[i].At < points[i-1].At {
						t.Fatal(points)
					}
				}
			}
		}
	})
}
