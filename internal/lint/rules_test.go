package lint

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"muselang/internal/diag"
	"muselang/internal/ir"
	"muselang/internal/sema"
	"muselang/internal/source"
	"muselang/internal/syntax"
)

const root = "../../"

func compile(t *testing.T, name, text string) *ir.Music {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New(name, text), diags), func(n string) (string, error) {
		b, err := os.ReadFile(root + n)
		return string(b), err
	}, diags)
	if diags.Errors() > 0 {
		t.Fatal(text, diags.Sorted())
	}
	return m
}

// Passages that people can play give nothing, and those that nobody can play are found.
// Those marked "likely" need fingering, which comes in phase 6, so they may not be called
// certain.
func TestPassages(t *testing.T) {
	var file struct {
		Passage []struct {
			Name, Instrument, Expect, Meter string
			Tempo                           int
			Measures                        []string
		}
	}
	if _, err := toml.DecodeFile(root+"testdata/playability/passages.toml", &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Passage) < 38 {
		t.Fatal(len(file.Passage))
	}
	for _, p := range file.Passage {
		t.Run(p.Name, func(t *testing.T) {
			if p.Meter == "" {
				p.Meter = "4/4"
			}
			text := "composition X {\n    instrument " + p.Instrument + "\n    meter " + p.Meter + "\n"
			for _, m := range p.Measures {
				text += "    measure {\n" + m + "\n}\n"
			}
			found := Piece(compile(t, "x.muse", text+"}\n").Pieces[0])
			certain := len(found) > 0 && found[0].Certainty == Certain
			if certain != (p.Expect == "proven") || p.Expect == "ok" && len(found) > 0 {
				t.Errorf("want %s, got %d findings", p.Expect, len(found))
			}
			for _, f := range found {
				t.Log(f.Code, f.Message, f.Why)
			}
		})
	}
}

// Published music must not be called impossible.
func TestExamplesArePlayable(t *testing.T) {
	files, _ := filepath.Glob(root + "examples/*.muse")
	if len(files) < 10 {
		t.Fatal("examples not found")
	}
	for _, f := range files {
		text, _ := os.ReadFile(f)
		for _, p := range compile(t, path.Join("examples", filepath.Base(f)), string(text)).Pieces {
			for _, x := range Piece(p) {
				t.Errorf("%s measure %d %s: %s %s", filepath.Base(f), x.Measure, x.Player, x.Code, x.Message)
			}
		}
	}
}

func TestRules(t *testing.T) {
	const patterns = "pattern Low(root) { root quarter  root - 3 quarter }\n"
	for _, c := range []struct{ body, want string }{
		{"instrument Guitar\nmeasure 1 { chord E2 F2 B3 half  chord E2 B2 E3 G3 B3 E4 half }", "P201 m1 b1 x1 E2 and F2 cannot sound together on a guitar: both need the same string."},
		{"instrument Guitar\nallow P201 \"two guitarists\"\nmeasure 1 { chord E2 F2 }\nmeasure 2 { rest half chord E2 F2 half }", "P201 m2 b3 x1 E2 and F2 cannot sound together on a guitar: both need the same string."},
		{"instrument Guitar\nallow P101 \"other rule\"\nmeasure 1 { chord E2 F2 }", "P201 m1 b1 x1 E2 and F2 cannot sound together on a guitar: both need the same string."},
		{"instrument Guitar\nmeasure 1 { repeat 8 { Low(F2) eighth } }", "P101 m1 b1.25 x8 D2 is too low for a guitar."},
		{"instrument Violin\nmeasure 1 { chord G3 A3 half  chord G3 D4 A4 E5 half }", "P201 m1 b1 x1 G3 and A3 cannot sound together on a violin: both need the same string."},
		{"instrument Violin\nmeasure 1 {\nG3 whole\nalso A3 whole\n}", "P201 m1 b1 x1 G3 and A3 cannot sound together on a violin: both need the same string."},
		{"instrument Violin\nmeasure 1 { B7 whole }", "P101 m1 b1 x1 B7 is too high for a violin. (likely)"},
		{"instrument Flute\nmeasure 1 {\nC5 whole\nalso rest half E5 half\n}", "P202 m1 b3 x1 A flute plays one note at a time, but here are C5 and E5."},
		{"instrument Flute\nmeasure 1 {\nC5 whole\nalso C5 half E5 half\n}", "P202 m1 b3 x1 A flute plays one note at a time, but here are C5 and E5."},
		{"instrument Flute\nmeasure 1 { C5 D5 E5 F5 tie }\nmeasure 2 { F5 whole }", ""},
		{"instrument DrumKit\nmeasure 1 {\nkick kick\nalso hihat hihat\nalso snare snare\nalso crash crash\n}", ""},
		{"instrument DrumKit\nmeasure 1 {\nsnare rest rest rest\nalso tom1 rest rest rest\nalso crash rest rest rest\n}", "P203 m1 b1 x1 A drummer has two hands, but here are snare, tom1 and crash."},
		{"instrument Piano\nmeasure 1 { chord C1 C4 C7 whole strum }", ""},
		{"instrument Ukulele\nmeasure 1 { chord G4 C4 E4 A4 whole }", ""},
		{"instrument Banjo\nmeasure 1 { chord G4 D3 G3 B3 D4 whole }", ""},
	} {
		var got []string
		for _, f := range Piece(compile(t, "x.muse", patterns+"composition X {\n"+c.body+"\n}\n").Pieces[0]) {
			s := fmt.Sprintf("%s m%d b%s x%d %s", f.Code, f.Measure, f.Beat, f.Count, f.Message)
			if f.Certainty == Likely {
				s += " (likely)"
			}
			got = append(got, s)
			if strings.Contains(c.body, "Low(") && (f.Call == nil || f.Call.Pattern != "Low") {
				t.Error("the use of the pattern is missing")
			}
		}
		if s := strings.Join(got, "\n"); s != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.body, s, c.want)
		}
	}
}
