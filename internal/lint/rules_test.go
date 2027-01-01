package lint

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/samples"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

const root = "../../"

func compile(t *testing.T, name, text string) *ir.Music {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New(name, text), diags), samples.Load(root), diags)
	if diags.Errors() > 0 {
		t.Fatal(text, diags.Sorted())
	}
	return m
}

// Passages that people can play give nothing, and those that nobody can play are found.
// Those marked "likely" are too hard for most, which is never called certain.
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
			text := "composition X {\n    instrument " + p.Instrument + "\n    meter " + p.Meter + "\n    tempo " + strconv.Itoa(max(p.Tempo, 90*(1-min(p.Tempo, 1)))) + "\n"
			for _, m := range p.Measures {
				text += "    measure {\n" + m + "\n}\n"
			}
			found := Piece(compile(t, "x.muse", text+"}\n").Pieces[0], Options{})
			certain := len(found) > 0 && found[0].Certainty == Certain
			if certain != (p.Expect == "proven") || (p.Expect == "ok") != (len(found) == 0) ||
				(p.Expect == "hint") != (len(found) > 0 && found[0].Certainty == Hint) {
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
	files = append(files, root+"examples/revolutionary/song.muse")
	if len(files) < 10 {
		t.Fatal("examples not found")
	}
	for _, f := range files {
		text, _ := os.ReadFile(f)
		options := Options{}
		if strings.Contains(f, "revolutionary") {
			options.Profile = "professional" // as its muse.toml says
		}
		for _, p := range compile(t, strings.TrimPrefix(filepath.ToSlash(f), root), string(text)).Pieces {
			for _, x := range Piece(p, options) {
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
		for _, f := range Piece(compile(t, "x.muse", patterns+"composition X {\n"+c.body+"\n}\n").Pieces[0], Options{}) {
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

// Rules that look at time, at several players, or at taste.
func TestMoreRules(t *testing.T) {
	voices := "use Soprano as so\nuse Alto as al\n"
	for _, c := range []struct{ sets, body, want string }{
		{"playability", "instrument Flute\ntempo 60\nmeasure 1 { C5 whole tie }\nmeasure 2 { C5 whole tie }\nmeasure 3 { C5 whole tie }\nmeasure 4 { C5 whole }", "P207"},
		{"playability", "instrument Flute\ntempo 60\nmeasure 1 { C5 half D5 half }\nmeasure 2 { C5 half D5 half }\nmeasure 3 { C5 half D5 half }\nmeasure 4 { C5 half D5 half }", ""},
		{"playability", "instrument Flute\ntempo 200\nmeasure 1 { { C5 D5 E5 F5 } eighth  { C5 D5 E5 F5 } eighth  { C5 D5 E5 F5 } eighth  { C5 D5 E5 F5 } eighth  rest half }", "P206"},
		{"playability", "instrument DrumKit\ntempo 60\nmeasure 1 { snare x16 each sixteenth }", ""},
		{"playability", "instrument DrumKit\ntempo 240\nmeasure 1 { snare x32 each thirtysecond }", "P206"},
		{"playability", "instrument Violin\nmeasure 1 { chord G#3 D#6 whole }", "P204"},
		{"playability", "instrument Piano\nmeasure 1 {\nrest half chord C4 C7 half\nalso C1 whole\n}", "P208"},
		{"playability", "instrument Piano\nmeasure 1 {\nrest half chord C4 C7 half\nalso pedal C1 whole\n}", ""},
		{"playability", "instrument Piano\nmeasure 1 {\nrest half pedal chord C4 C7 half\nalso C1 whole\n}", "P208"},
		{"playability", "instrument Violin\nmeasure 1 { pedal C5 half pedal up D5 half }", "P209 P209"},
		{"theory", "instrument Piano\nkey D major\nmeasure 1 { D4 F#4 A4 F4 }", "T102"},
		{"theory", "instrument Piano\nkey A minor\nmeasure 1 { E4 F#4 G#4 A4 }", ""},
		{"theory", "instrument Soprano\nmeasure 1 { C4 half E5 half }", "T103"},
		{"theory", voices + "measure 1 {\nso. G4 half A4 half\nal. C4 half D4 half\n}", "T101"},
		{"theory", voices + "measure 1 {\nso. G4 A4 B4 C5\nal. C4 D4 E4 F4\n}", ""},
		{"theory", voices + "measure 1 {\nso. A4 half G4 half\nal. F4 half C5 half\n}", "T104"},
		{"arrangement", "instrument Piano\nmeasure 1 { chord C2 E2 G2 whole }", "A101"},
		{"arrangement", "instrument Piano\nmeasure 1 { chord C2 G2 C4 E4 whole }", ""},
	} {
		head, body := "", c.body
		if rest, ok := strings.CutPrefix(body, voices); ok {
			head, body = voices, rest
		}
		var got []string
		for _, f := range Piece(compile(t, "x.muse", head+"composition X {\n"+body+"\n}\n").Pieces[0], Options{Sets: []string{c.sets}}) {
			t.Log(f.Code, f.Message)
			got = append(got, f.Code)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s\ngot %q, want %q", c.body, s, c.want)
		}
	}
}

// A word that the instrument does not have gives one warning for each line that has it.
func TestWaysOfPlaying(t *testing.T) {
	const own = "instrument Pluck like Piano { technique pizzicato \"pluck.sfz\" }\n"
	for _, c := range []struct{ inst, notes, message, help string }{
		{"Violin", "pedal D5 whole", "pedal does nothing on a violin, so Musica ignores this word.", "Leave it out. To join the notes, write legato."},
		{"Piano", "D4 F4 A4 D5 each quarter pizzicato", "pizzicato does nothing on a piano, so Musica ignores this word.", "For short notes, write staccato."},
		{"Flute", "D5 whole pizzicato", "pizzicato does nothing on a flute, so Musica ignores this word.", "For short notes, write staccato."},
		{"Soprano", "D5 whole pizzicato", "pizzicato does nothing on a soprano, so Musica ignores this word.", "For short notes, write staccato."},
		{"Guitar", "D4 whole pizzicato", "pizzicato does nothing on a guitar, so Musica ignores this word.", "Leave it out. A guitar is always plucked."},
		{"Harp", "D4 whole pizzicato", "pizzicato does nothing on a harp, so Musica ignores this word.", "Leave it out. A harp is always plucked."},
		{"DrumKit", "snare whole pizzicato", "pizzicato does nothing on a drum kit, so Musica ignores this word.", "Leave it out."},
		{"Violin", "chord G3 D4 whole strum", "strum does nothing on a violin, so Musica ignores this word.", "To strum the strings with the fingers, write pizzicato strum."},
		{"Cello", "chord C2 G2 whole strum", "strum does nothing on a cello, so Musica ignores this word.", "To strum the strings with the fingers, write pizzicato strum."},
		{"Flute", "D5 whole strum", "strum does nothing on a flute, so Musica ignores this word.", "Leave it out."},
		{"DrumKit", "snare whole strum", "strum does nothing on a drum kit, so Musica ignores this word.", "Leave it out."},
		{"Piano", "D4 whole bowed", "bowed does nothing on a piano, so Musica ignores this word.", "Leave it out."},
		{"Guitar", "D4 whole bowed", "bowed does nothing on a guitar, so Musica ignores this word.", "Leave it out."},
		{"Trumpet", "D4 whole bowed", "bowed does nothing on a trumpet, so Musica ignores this word.", "Leave it out."},
		// These words mean something here.
		{"Violin", "D4 half pizzicato  D4 half bowed", "", ""},
		{"Violin", "chord G3 D4 whole pizzicato strum", "", ""},
		{"Guitar", "chord E2 B2 E3 whole strum", "", ""},
		{"Piano", "chord C4 E4 G4 whole strum", "", ""},
		{"Harp", "chord C4 E4 G4 whole strum", "", ""},
		{"Vibraphone", "F4 whole bowed", "", ""},
		{"Trumpet", "D4 whole muted", "", ""},
	} {
		var got, help string
		for _, f := range Piece(compile(t, "x.muse", "composition X {\n    instrument "+c.inst+"\n    measure 1 { "+c.notes+" }\n}\n").Pieces[0], Options{}) {
			if f.Code != "P209" || f.Certainty != Certain {
				t.Errorf("%s: %s: unexpected %s %s", c.inst, c.notes, f.Code, f.Message)
			}
			got, help = got+f.Message, help+f.Help
		}
		if got != c.message || help != c.help {
			t.Errorf("%s: %s\ngot  %q %q\nwant %q %q", c.inst, c.notes, got, help, c.message, c.help)
		}
	}
	allowed := "composition X {\n    instrument Piano\n    allow P209 \"for the harpsichord\"\n    measure 1 { D4 whole pizzicato }\n}\n"
	if f := Piece(compile(t, "x.muse", allowed).Pieces[0], Options{}); len(f) > 0 {
		t.Error("allow did not help:", f[0].Message)
	}
	if f := Piece(compile(t, "x.muse", own+"composition X {\n    instrument Pluck\n    measure 1 { D4 whole pizzicato }\n}\n").Pieces[0], Options{}); len(f) > 0 {
		t.Error("an instrument with its own sound for it:", f[0].Message)
	}
}

// An instrument can have any number of strings. That must not take forever.
func TestManyStrings(t *testing.T) {
	keys := ""
	for i := range 24 {
		keys += fmt.Sprintf(" %s%d", []string{"C", "D", "E", "F", "G", "A"}[i%6], 2+i/12)
	}
	text := "instrument Wall like Guitar { strings" + keys + " }\ncomposition X {\n    instrument Wall\n"
	for i, chord := range []string{"C", "Dm7", "F#maj7", "Bbdim"} {
		text += fmt.Sprintf("    measure %d { pluck %s half  chord C2 C#2 D2 D#2 E2 F2 F#2 G2 G#2 A2 A#2 B2 C3 C#3 D3 D#3 E3 half }\n", i+1, chord)
	}
	start := time.Now()
	Piece(compile(t, "x.muse", text+"}\n").Pieces[0], Options{})
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	} else {
		t.Log(d)
	}
}
