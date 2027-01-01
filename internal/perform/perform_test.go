package perform

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

func piece(t *testing.T, body string) *plan.Plan {
	t.Helper()
	diags := &diag.List{}
	text := "use Violin as vi { volume 50% pan left 30% }\nuse Guitar as gt\ncomposition Test {\n" + body + "\n}\n"
	m := sema.Compile(syntax.Parse(source.New("test.muse", text), diags), nil, diags)
	if diags.Errors() > 0 {
		t.Fatal(diags.Sorted())
	}
	p, err := Piece(m.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlaying(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{ // from-until:key:velocity, in whole notes
		{"plain, short and full", "measure 1 { vi.C4 C4 staccato C4 tenuto C4 accent }", "0-19/80:60:76 1/4-3/8:60:76 1/2-3/4:60:76 3/4-79/80:60:92"},
		{"tie over a measure", "measure 1 { vi.C4 half D4 half tie }\nmeasure 2 { vi.D4 half tie D4 half }", "0-19/40:60:76 1/2-77/40:62:76"},
		{"tie of one chord note", "measure 1 { vi.chord C4 E4 half tie chord C4 F4 half }", "0-19/20:60:76 0-19/40:64:76 1/2-39/40:65:76"},
		{"repeat", "repeat 2 {\nmeasure 1 { vi.C4 whole tenuto }\n}", "0-1:60:76 1-2:60:76"},
		{"tremolo", "measure 1 { vi.C4 quarter tremolo rest half. }", "0-1/16:60:76 1/16-1/8:60:76 1/8-3/16:60:76 3/16-1/4:60:76"},
		{"trill in the key", "key G major\nmeasure 1 { vi.E4 eighth trill rest eighth rest half. }", "0-1/32:64:76 1/32-1/16:66:76 1/16-3/32:64:76 3/32-1/8:66:76"},
		{"strum", "measure 1 { gt.chord E3 A3 C4 whole strum tenuto }", "0-1:52:76 1/128-1:57:76 1/64-1:60:76"},
		{"strum on a violin is ignored", "measure 1 { vi.chord G3 D4 whole strum tenuto }", "0-1:55:76 0-1:62:76"},
		{"a violin strummed with the fingers", "measure 1 { vi.chord G3 D4 whole pizzicato strum tenuto }", "0-1:55:76 1/128-1:62:76"},
		{"crescendo to a word", "measure 1 { vi.p C4 tenuto cresc C4 tenuto C4 tenuto f C4 tenuto }", "0-1/4:60:48 1/4-1/2:60:48 1/2-3/4:60:70 3/4-1:60:92"},
		{"a swell", "measure 1 { vi.p cresc C4 tenuto C4 tenuto dim C4 tenuto C4 tenuto }", "0-1/4:60:48 1/4-1/2:60:63 1/2-3/4:60:78 3/4-1:60:63"},
		{"the same word again goes on", "measure 1 { vi.p cresc C4 tenuto C4 tenuto cresc C4 tenuto f C4 tenuto }", "0-1/4:60:48 1/4-1/2:60:62 1/2-3/4:60:77 3/4-1:60:92"},
		{"it leads to the first of two words", "measure 1 { vi.p cresc C4 half tenuto f p C4 half tenuto }", "0-1/2:60:48 1/2-1:60:48"},
		{"sung", "measure 1 {\nvi. C4 D4 E4 half\nsings \"A-men _\"\n}", "0-7/32:60:76 1/4-1/2:62:76 1/2-31/32:64:76"},
		{"one loud note", "p\nmeasure 1 { vi.C4 tenuto C4 tenuto with ff C4 tenuto C4 tenuto }", "0-1/4:60:48 1/4-1/2:60:108 1/2-3/4:60:48 3/4-1:60:48"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, n := range piece(t, c.body).Notes {
				got = append(got, fmt.Sprintf("%v-%v:%d:%d", n.At, n.Until, n.Key, n.Velocity))
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("got  %s\nwant %s", s, c.want)
			}
		})
	}
}

func TestTimeAndTracks(t *testing.T) {
	p := piece(t, "tempo 60\npickup quarter\nmeasure 0 { vi.C4 }\nrepeat 2 {\nmeasure 1 { vi.C4 whole }\n}")
	if p.Length != 9*timing.PerSecond {
		t.Errorf("length %v s", p.Length.Seconds())
	}
	if p.Notes[1].Start != timing.PerSecond || p.Measures[2].Time != 2 || p.Measures[2].Start != 5*timing.PerSecond {
		t.Errorf("%+v", p.Measures)
	}
	if v := p.Tracks[0]; v.Gain != 0.5 || v.Pan != -0.3 || v.Synth != "bowed" {
		t.Errorf("%+v", v)
	}
}

func TestLayers(t *testing.T) {
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New("songs/song.muse", `instrument Both {
    volume 50%
    layer Violin { volume 80%  octave -1 }
    layer Trumpet { loudness mf to fff }
    layer Mine { sound "a/b.sfz"  technique muted "palm.sfz" }
}
composition A {
    instrument Both
    measure 1 { mp C4 half  mf C4 half muted }
}
`), diags), nil, diags)
	for _, d := range diags.Sorted() {
		t.Fatal(d.Message)
	}
	p, err := Piece(m.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range p.Notes {
		got = append(got, fmt.Sprintf("%s:%v:%d", p.Tracks[n.Track].Instrument, n.At, n.Key))
	}
	// Muted notes are softer, but still nearer to mp than the trumpet plays.
	if s := strings.Join(got, " "); s != "Violin:0:48 Mine:0:60 Violin:1/2:48 Mine:1/2:60" {
		t.Error(s)
	}
	if g := p.Tracks[0].Gain; g < 0.399 || g > 0.401 {
		t.Error("gain", g)
	}
	if x := p.Tracks[2]; x.Own != "songs/a/b.sfz" || x.Techniques["muted"] != "songs/palm.sfz" {
		t.Errorf("%+v", x)
	}
}

func TestLoudEnough(t *testing.T) {
	soft := &instrument.Instrument{Softest: "ppp", Loudest: "mp"}
	loud := &instrument.Instrument{Softest: "mf", Loudest: "fff"}
	for v := 1; v <= 127; v++ {
		// 69 is halfway from mp (62) to mf (76).
		if loudEnough(soft, v) != (v < 69) || loudEnough(loud, v) != (v >= 69) {
			t.Errorf("strength %d: %v %v", v, loudEnough(soft, v), loudEnough(loud, v))
		}
	}
}

// Each line of a player has its own loudness. A later word in the top line is for all again.
func TestLoudnessOfLines(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{ // key:velocity, by time and then by key
		{"two hands", "measure 1 {\nf C5 half D5 half\nalso p C3 whole\n}\nmeasure 2 {\nC5 whole\nalso C3 whole\n}\nmeasure 3 {\nff C5 whole\nalso C3 whole\n}", "48:48 72:92 74:92 48:48 72:92 48:108 72:108"},
		{"the top line is for all", "measure 1 {\nf C5 whole\nalso C3 whole\n}", "48:92 72:92"},
		{"cresc in one hand", "measure 1 {\np C5 half C5 half\nalso p cresc C3 half C3 half\n}\nmeasure 2 {\nC5 whole\nalso f C3 whole\n}", "48:48 72:48 48:70 72:48 48:92 72:48"},
		{"cresc in both", "measure 1 {\np cresc C5 half C5 half\nalso ff dim C3 half C3 half\n}\nmeasure 2 {\nf C5 whole\nalso p C3 whole\n}", "48:108 72:48 48:78 72:70 48:48 72:92"},
		{"one grows, the other stays", "measure 1 {\np cresc C5 half C5 half\nalso C3 half p C3 half\n}\nmeasure 2 {\nf C5 whole\nalso C3 whole\n}", "48:48 72:48 48:48 72:70 48:92 72:92"},
		{"in a pattern", "measure 1 { Two }\nmeasure 2 { Two }", "48:48 72:92 48:48 72:92"},
		{"a pattern beside a line", "measure 1 {\nTwo\nalso pp C2 whole\n}", "36:34 48:48 72:92"},
		{"everyone in a measure", "measure 1 {\nff\nC5 whole\nalso p C3 whole\n}\nmeasure 2 {\nC5 whole\nalso C3 whole\n}", "48:48 72:108 48:48 72:76"},
		{"the end of a section", "section A { measure 1 {\nC5 whole\nalso p C3 whole\n} }\nsection B { measure 2 {\nC5 whole\nalso C3 whole\n} }", "48:48 72:76 48:76 72:76"},
	} {
		t.Run(c.name, func(t *testing.T) {
			diags := &diag.List{}
			text := "pattern Two { measure {\nf C5 whole\nalso p C3 whole\n} }\ncomposition Test {\ninstrument Piano\n" + c.body + "\n}\n"
			m := sema.Compile(syntax.Parse(source.New("test.muse", text), diags), nil, diags)
			if diags.Errors() > 0 {
				t.Fatal(diags.Sorted())
			}
			p, err := Piece(m.Pieces[0])
			if err != nil {
				t.Fatal(err)
			}
			notes := slices.Clone(p.Notes)
			slices.SortStableFunc(notes, func(a, b plan.Note) int {
				if c := a.At.Cmp(b.At); c != 0 {
					return c
				}
				return a.Key - b.Key
			})
			var got []string
			for _, n := range notes {
				got = append(got, fmt.Sprintf("%d:%d", n.Key, n.Velocity))
			}
			if s := strings.Join(got, " "); s != c.want {
				t.Errorf("got  %s\nwant %s", s, c.want)
			}
		})
	}
}

// A tie into another line makes one sound with the whole length, of which 19/20 is heard.
func TestTiesBetweenLines(t *testing.T) {
	for _, c := range []struct{ body, want string }{ // key:from-until, by time and then by key
		{"measure 1 {\nC6 whole\nalso E5 whole\nalso C3 whole tie\n}\nmeasure 2 {\nD6 whole\nalso C3 whole\n}", "48:0-19/10 76:0-19/20 84:0-19/20 86:1-39/20"},
		{"measure 1 {\nC5 whole tie\nalso E4 whole tie\n}\nmeasure 2 {\nE4 whole\nalso C5 whole\n}", "64:0-19/10 72:0-19/10"},
		{"measure 1 {\nC5 half  E4 half tie\nalso E4 half tie  C4 half\n}\nmeasure 2 {\nC4 whole\nalso E4 half C4 half\n}", "64:0-57/40 72:0-19/40 60:1/2-39/40 60:1-3/2 60:3/2-79/40"},
		{"measure 1 {\nC4 whole tie\nalso C4 whole tie\n}\nmeasure 2 {\nC4 whole\nalso C4 half  D4 half\n}", "60:0-19/10 62:3/2-79/40"},
	} {
		diags := &diag.List{}
		m := sema.Compile(syntax.Parse(source.New("test.muse", "composition Test {\ninstrument Piano\n"+c.body+"\n}\n"), diags), nil, diags)
		if diags.Errors() > 0 {
			t.Fatal(diags.Sorted())
		}
		p, err := Piece(m.Pieces[0])
		if err != nil {
			t.Fatal(err)
		}
		notes := slices.Clone(p.Notes)
		slices.SortStableFunc(notes, func(a, b plan.Note) int {
			if c := a.At.Cmp(b.At); c != 0 {
				return c
			}
			return a.Key - b.Key
		})
		var got []string
		for _, n := range notes {
			got = append(got, fmt.Sprintf("%d:%v-%v", n.Key, n.At, n.Until))
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.body, s, c.want)
		}
	}
}

// Many lines without loudness of their own share what the top line says. Else one word in one of
// them, and many words above, would fill the memory.
func TestManyLines(t *testing.T) {
	text := "composition T {\ninstrument Piano\nmeasure 1 {\nf C5 whole\nalso p C3 whole\n" + strings.Repeat("also E4 whole\n", 500) + "}\n}\n"
	diags := &diag.List{}
	p := sema.Compile(syntax.Parse(source.New("test.muse", text), diags), nil, diags).Pieces[0]
	if diags.Errors() > 0 {
		t.Fatal(diags.Sorted())
	}
	var asked []int
	words := ir.ByLine(p, p.Players[0].ID, func(line int) []ir.Loudness {
		asked = append(asked, line)
		return p.LoudnessFor(p.Players[0].ID, line)
	})
	for line := 1; line <= 502; line++ {
		if got, want := fmt.Sprint(words(line)), fmt.Sprint(p.LoudnessFor(p.Players[0].ID, line)); got != want {
			t.Fatalf("line %d: got %s, want %s", line, got, want)
		}
	}
	if len(asked) != 2 {
		t.Errorf("worked out %d times, want 2", len(asked))
	}
}
