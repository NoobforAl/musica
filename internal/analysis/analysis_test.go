package analysis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/samples"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

const root = "../../"

func compile(t testing.TB, name, text string) *ir.Music {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New(name, text), diags), samples.Load(root), diags)
	if diags.Errors() > 0 {
		t.Fatal(text, diags.Sorted())
	}
	return m
}

func examples(t testing.TB) map[string]*ir.Piece {
	t.Helper()
	files, _ := filepath.Glob(root + "examples/*.muse")
	files = append(files, root+"examples/revolutionary/song.muse")
	out := map[string]*ir.Piece{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(filepath.ToSlash(f), root)
		for _, p := range compile(t, name, string(b)).Pieces {
			out[filepath.Base(name)+" "+p.Name] = p
		}
	}
	return out
}

// judged compiles measures for some players, and judges them.
func judged(t *testing.T, style, text string) *Report {
	t.Helper()
	r, err := Piece(context.Background(), compile(t, "song.muse", text).Pieces[0], Options{Style: style})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func piece(players, body string) string {
	return players + "\ncomposition Song {\n    meter 4/4\n" + body + "\n}\n"
}

func measuresOf(player string, list ...string) string {
	var out strings.Builder
	for i, m := range list {
		fmt.Fprintf(&out, "    measure %d { %s. %s }\n", i+1, player, m)
	}
	return out.String()
}

func codes(r *Report) (out []string) {
	for _, f := range r.Findings {
		out = append(out, f.Code)
	}
	return out
}

func find(r *Report, code string) *Finding {
	for _, f := range r.Findings {
		if f.Code == code {
			return f
		}
	}
	return nil
}

func TestChords(t *testing.T) {
	for music, want := range map[string]string{
		"chord C4 E4 G4 whole":                            "C",
		"chord E4 G4 C5 whole":                            "C/E",
		"chord G3 C4 E4 whole":                            "C/G",
		"chord A3 C4 E4 whole":                            "Am",
		"chord G3 B3 D4 F4 whole":                         "G7",
		"chord F3 G3 B3 D4 whole":                         "G7/F",
		"chord D4 F4 A4 C5 whole":                         "Dm7",
		"chord C4 E4 G4 B4 whole":                         "Cmaj7",
		"chord B3 D4 F4 whole":                            "Bdim",
		"chord B3 D4 F4 Ab4 whole":                        "Bdim7",
		"chord D4 F4 Ab4 B4 whole":                        "Bdim7/D", // the spelling tells which note is the root
		"chord G#3 B3 D4 F4 whole":                        "G#dim7",
		"chord B3 D4 F4 A4 whole":                         "Bm7b5",
		"chord C4 E4 G#4 whole":                           "Caug",
		"chord E4 G#4 B#4 whole":                          "Eaug",
		"chord C3 G3 C4 whole":                            "C5",
		"chord C4 F4 G4 whole":                            "Csus4",
		"chord Gb3 Bb3 Db4 whole":                         "Gb",
		"chord F#3 A#3 C#4 whole":                         "F#",
		"C4 E4 G4 E4 C4 E4 G4 E4":                         "C",
		"C4 E4 G4 E4 each eighth A3 C4 E4 C4 each eighth": "C Am",
	} {
		r := judged(t, "", piece("use Piano as pf", measuresOf("pf", music)))
		var got []string
		for _, c := range r.Chords {
			got = append(got, c.Name)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%s: %s, not %s", music, s, want)
		}
	}
}

// The search skips places where the four notes that sound most are not enough.
func TestChordsHaveFourTones(t *testing.T) {
	for _, h := range shapes {
		if len(h.tones) > 4 || h.rare < 0 {
			t.Errorf("%q does not fit the limit in findChords", h.name)
		}
	}
}

func TestKeysAndCadences(t *testing.T) {
	const inC = "chord C4 E4 G4 whole|chord F4 A4 C5 whole|chord G4 B4 D5 whole|chord C4 E4 G4 whole"
	const inG = "chord G4 B4 D5 whole|chord D4 F#4 A4 whole|chord C4 E4 G4 half chord D4 F#4 A4 half|chord G4 B4 D5 whole"
	list := func(s ...string) []string { return strings.Split(strings.Join(s, "|"), "|") }
	r := judged(t, "", piece("use Piano as pf", measuresOf("pf", list(inC)...)))
	if r.Key.Name != "C major" || r.Key.Written || find(r, "M102") != nil || find(r, "M106") != nil {
		t.Errorf("%+v %v", r.Key, codes(r))
	}
	if n := len(r.Cadences); n == 0 || r.Cadences[n-1].Name != "full" {
		t.Error(r.Cadences)
	}
	for end, want := range map[string]string{
		"chord F4 A4 C5 half chord C4 E4 G4 half":    "plagal",
		"chord C4 E4 G4 half chord G4 B4 D5 half":    "half",
		"chord G3 B3 D4 F4 half chord A3 C4 E4 half": "deceptive",
		"chord G3 B3 D4 F4 half chord C4 E4 G4 half": "full",
		"chord B3 D4 F4 half chord C4 E4 G4 half":    "full",
	} {
		r := judged(t, "", piece("use Piano as pf", "    key C major\n"+measuresOf("pf", append(list(inC), end)...)))
		if n := len(r.Cadences); n == 0 || r.Cadences[n-1].Name != want {
			t.Errorf("%s: %v, not %s", end, r.Cadences, want)
		}
	}
	// To G major and back: the measures are exact at each side, or one off.
	r = judged(t, "", piece("use Piano as pf", "    key C major\n"+measuresOf("pf", list(inC, inC, inG, inG, inC, inC)...)))
	if f := find(r, "M102"); f == nil || !strings.Contains(f.Message, "G major") || f.Place.Measure < 8 || f.Place.Measure > 10 || f.Place.To < 15 || f.Place.To > 17 || f.Confidence < 0.5 {
		t.Errorf("%+v", f)
	}
	// One strange chord is no other key.
	r = judged(t, "", piece("use Piano as pf", "    key C major\n"+measuresOf("pf", list(inC, "chord Ab3 C4 Eb4 whole", inC, inC)...)))
	if f := find(r, "M102"); f != nil {
		t.Error(f.Message)
	}
	// The wrong key is written.
	r = judged(t, "", piece("use Piano as pf", "    key Eb major\n"+measuresOf("pf", list(inG, inG)...)))
	if f := find(r, "M107"); f == nil || !strings.Contains(f.Message, "G major") {
		t.Errorf("%v", codes(r))
	}
}

func TestDissonance(t *testing.T) {
	const under = "    measure %d { pf. chord C3 E3 G3 C4 whole\n vi. %s }\n"
	for music, want := range map[string]foreign{
		"E5 half  F5 quarter  G5 quarter":  passing,
		"E5 half  F5 quarter  E5 quarter":  neighbour,
		"G5 half  D5 quarter  E5 quarter":  leaning,
		"E5 half  F5 quarter  C5 quarter":  escaping,
		"C5 half  F#5 quarter  C5 quarter": loose,
	} {
		p := compile(t, "song.muse", piece("use Piano as pf\nuse Violin as vi", fmt.Sprintf(under, 1, music))).Pieces[0]
		s, _ := read(context.Background(), p)
		a := &analyzer{score: s, style: styles["general"], outside: map[foreign]int{}}
		if err := a.findChords(context.Background()); err != nil {
			t.Fatal(err)
		}
		a.dissonances()
		if a.outside[want] != 1 || len(a.outside) != 1 {
			t.Errorf("%s: %v, not one %s", music, a.outside, want)
		}
	}
	// A suspension: F is at home in F major, stays over G major, and falls to E or D.
	p := compile(t, "song.muse", piece("use Piano as pf\nuse Violin as vi", "    measure 1 { pf. chord F3 A3 C4 whole\n vi. C5 half F5 half tie }\n    measure 2 { pf. chord C3 E3 G3 C4 whole\n vi. F5 half E5 half }\n")).Pieces[0]
	s, _ := read(context.Background(), p)
	a := &analyzer{score: s, style: styles["general"], outside: map[foreign]int{}}
	if err := a.findChords(context.Background()); err != nil {
		t.Fatal(err)
	}
	if a.dissonances(); a.outside[suspension] != 1 {
		t.Error(a.outside)
	}
	loud := piece("use Piano as pf\nuse Violin as vi", fmt.Sprintf(under, 1, "C5 half F#5 quarter C5 quarter"))
	if f := find(judged(t, "", loud), "M101"); f == nil || f.Place.Beat != "3" || f.Place.Player != "vi (Violin)" || f.Kind != Observation || len(f.Also) != 1 {
		t.Errorf("%+v", f)
	}
	for _, s := range []string{"jazz", "contemporary", "experimental"} {
		if find(judged(t, s, loud), "M101") != nil {
			t.Error(s, "speaks about a usual dissonance")
		}
	}
	if find(judged(t, "", strings.Replace(loud, "    measure 1", "    allow M101 \"meant\"\n    measure 1", 1)), "M101") != nil {
		t.Error("an accepted note was reported")
	}
}

// The same notes mean something else for each instrument.
func TestInstruments(t *testing.T) {
	leaps := measuresOf("xx", "C4 A4 C4 A4 C4 A4 C4 D4 each eighth", "E4 F4 G4 F4 E4 D4 E4 C4 each eighth", "D4 E4 F4 E4 D4 C4 D4 E4 each eighth")
	for inst, want := range map[string]bool{"Violin": true, "Flute": true, "Soprano": true, "Piano": false} {
		r := judged(t, "", piece("use "+inst+" as xx", leaps))
		if (find(r, "M201") != nil) != want {
			t.Error(inst, codes(r))
		}
	}
	// A minor sixth is large for a singer only.
	sixths := strings.ReplaceAll(leaps, "A4", "Ab4")
	for inst, want := range map[string]bool{"Violin": false, "Soprano": true} {
		if (find(judged(t, "", piece("use "+inst+" as xx", sixths)), "M201") != nil) != want {
			t.Error(inst, "and minor sixths")
		}
	}
	// Parallel fifths of two voices, of two guitars, and of a doubled line.
	pair := func(a, b string, more string) string {
		return piece("use "+a+" as aa\nuse "+b+" as bb", "    measure 1 { aa. G4 E4 F4 G4 each quarter\n bb. C4 A3 "+more+" each quarter }\n")
	}
	octaves := func(a, b string) string {
		return piece("use "+a+" as aa\nuse "+b+" as bb", "    measure 1 { aa. C5 D5 G4 A4 each quarter\n bb. C4 D4 B3 C4 each quarter }\n")
	}
	for _, c := range []struct {
		text, style string
		want        bool
	}{
		{pair("Soprano", "Alto", "Bb3 E4"), "classical", true},
		{pair("Soprano", "Alto", "Bb3 E4"), "general", false},
		{pair("Guitar", "Guitar", "Bb3 E4"), "classical", false},
		{pair("Soprano", "Violin", "Bb3 E4"), "classical", true},
		{octaves("Soprano", "Alto"), "classical", true},
		{octaves("Soprano", "Violin"), "classical", false}, // it plays along
	} {
		if r := judged(t, c.style, c.text); (find(r, "M103") != nil) != c.want {
			t.Error(c.style, c.text, codes(r))
		}
	}
	// Drums have rhythm, but no melody, chords or key.
	r := judged(t, "", piece("use DrumKit as dr", measuresOf("dr", "kick hihat snare hihat kick hihat snare hihat", "kick hihat snare hihat kick hihat snare hihat", "kick hihat snare hihat kick hihat snare hihat")))
	if r.Key.Name != "" || r.Ratings[0].Value != nil || r.Ratings[1].Value != nil || r.Ratings[2].Value == nil || find(r, "M301") != nil {
		t.Errorf("%+v %v", r.Key, codes(r))
	}
	// Power chords on a guitar are chords, and nothing is wrong with them.
	power := "chord E2 B2 E3 half chord G2 D3 G3 half"
	r = judged(t, "classical", piece("use Guitar as gt", measuresOf("gt", power, "chord A2 E3 A3 half chord E2 B2 E3 half", power)))
	if r.Chords[0].Name != "E5" || slices.Contains(codes(r), "M103") || slices.Contains(codes(r), "M201") {
		t.Error(r.Chords, codes(r))
	}
}

func TestIdeas(t *testing.T) {
	const idea = "C4 quarter. D4 eighth E4 quarter G4 quarter"
	for again, want := range map[string]string{
		idea: "the same",
		"C5 quarter. D5 eighth E5 quarter G5 quarter": "in another octave",
		"D4 quarter. E4 eighth F4 quarter A4 quarter": "higher or lower",
	} {
		r := judged(t, "", piece("use Violin as vi", measuresOf("vi", idea, "A4 half B4 half", again, "A4 whole")))
		f := find(r, "M204")
		if f == nil || !strings.Contains(strings.Join(f.Evidence, " "), want) || f.Kind != Fact || f.Place.Measure != 1 || f.Also[0].Measure != 3 {
			t.Errorf("%s: %+v", again, f)
		}
	}
	moves := func(text string) []move {
		s, _ := read(context.Background(), compile(t, "song.muse", piece("use Violin as vi", measuresOf("vi", text))).Pieces[0])
		return s.lines[0].moves()
	}
	x := moves("C4 D4 E4 G4 F4 D4 each eighth rest quarter")
	for text, want := range map[string]string{
		"C5 B4 A4 F4 G4 B4 each eighth rest quarter":           "upside down",
		"D4 F4 G4 E4 D4 C4 each eighth rest quarter":           "backwards",
		"C4 quarter D4 eighth E4 quarter G4 F4 D4 each eighth": "in another rhythm",
		"C4 D4 A4 G4 F4 D4 each eighth rest quarter":           "with one note changed",
		"C4 C5 C4 B4 A4 D4 each eighth rest quarter":           "",
	} {
		if got := variant(x, moves(text)); got != want {
			t.Errorf("%s: %q, not %q", text, got, want)
		}
	}
	// One note again and again is no idea.
	if r := judged(t, "", piece("use Violin as vi", measuresOf("vi", "A4 A4 A4 A4", "A4 A4 A4 A4", "A4 A4 A4 A4"))); find(r, "M204") != nil {
		t.Error(find(r, "M204").Message)
	}
}

func TestRhythm(t *testing.T) {
	four, six := timing.Meter{Beats: 4, Unit: 4}, timing.Meter{Beats: 6, Unit: 8}
	at := timing.R
	for _, c := range []struct {
		m       timing.Meter
		at, end timing.Rat
		want    int
	}{
		{four, at(0, 1), at(1, 1), 0},
		{four, at(1, 4), at(1, 2), 0},
		{four, at(1, 4), at(3, 4), 1}, // over the third beat
		{four, at(1, 8), at(3, 8), 1}, // over the second beat
		{four, at(3, 8), at(5, 8), 2}, // over the third
		{six, at(3, 8), at(3, 4), 0},
		{six, at(1, 4), at(1, 2), 1}, // over the second beat of 6/8
	} {
		if got := syncopation(c.at, c.end, levels(c.m)); got != c.want {
			t.Errorf("%v from %v to %v: %d, not %d", c.m, c.at, c.end, got, c.want)
		}
	}
	r := judged(t, "", piece("use Violin as vi", measuresOf("vi", "C4 eighth D4 quarter E4 quarter F4 quarter G4 eighth", "C4 eighth D4 quarter E4 quarter F4 quarter G4 eighth")))
	if f := find(r, "M303"); f == nil || f.Place.To != 2 {
		t.Error(codes(r))
	}
	two := func(a, b string) string {
		return piece("use Violin as vi\nuse Cello as vc", "    measure 1 { vi. "+a+"\n vc. "+b+" }\n")
	}
	for _, c := range []struct {
		text string
		want bool
	}{
		{two("{ C5 D5 E5 } half  C5 half", "C3 D3 E3 F3 G3 F3 E3 D3 each eighth"), true},
		{two("{ C5 D5 E5 } half  C5 half", "{ C3 D3 E3 } half  C3 half"), false},
		{two("{ C5 { D5 E5 F5 } G5 } half  C5 half", "C3 D3 E3 F3 G3 F3 E3 D3 each eighth"), true}, // inside each other
	} {
		if r := judged(t, "", c.text); (find(r, "M302") != nil) != c.want {
			t.Error(c.text, codes(r))
		}
	}
	same := strings.Split(strings.Repeat("C4 E4 G4 E4|", 8)+"C4 whole", "|")
	r = judged(t, "", piece("use Violin as vi", measuresOf("vi", same...)))
	if f := find(r, "M301"); f == nil || f.Place.To != 8 {
		t.Error(codes(r))
	}
	if r := judged(t, "minimalist", piece("use Violin as vi", measuresOf("vi", same...))); find(r, "M301") != nil || find(r, "M203") != nil {
		t.Error("minimal music may repeat", codes(r))
	}
}

func TestForm(t *testing.T) {
	a := []string{"C4 D4 E4 F4", "G4 half E4 half", "A4 G4 F4 E4", "D4 whole"}
	up := []string{"D4 E4 F#4 G4", "A4 half F#4 half", "B4 A4 G4 F#4", "E4 whole"}
	fast := []string{"C5 B4 C5 D5 E5 D5 C5 B4 each eighth", "G4 A4 B4 C5 D5 C5 B4 A4 each eighth", "F5 E5 D5 C5 B4 A4 G4 F4 each eighth", "G4 F#4 G4 A4 B4 A4 G4 D4 each eighth"}
	r := judged(t, "", piece("use Violin as vi", measuresOf("vi", slices.Concat(a, fast, a)...)))
	if f := find(r, "M401"); f == nil || f.Place.Measure != 1 || f.Place.To != 4 || f.Also[0].Measure != 9 || f.Also[0].Label != "the same" {
		t.Errorf("%+v", f)
	}
	var form []string
	for _, s := range r.Sections {
		form = append(form, s.Name)
	}
	if strings.Join(form, " ") != "A B A" || r.Sections[1].From != 5 || r.Sections[2].From != 9 || r.Sections[0].Written {
		t.Error(r.Sections)
	}
	if f := find(r, "M402"); f == nil || f.Kind != Interpretation {
		t.Error(codes(r))
	}
	r = judged(t, "", piece("use Violin as vi", measuresOf("vi", slices.Concat(a, up)...)))
	if f := find(r, "M401"); f == nil || f.Also[0].Label != "2 semitones higher" {
		t.Errorf("%+v", f)
	}
}

func TestTensionGrows(t *testing.T) {
	body := measuresOf("vi", "C4 D4 E4 F4", "C4 D4 E4 F4", "C4 D4 E4 F4", "C4 D4 E4 F4", "C4 D4 E4 F4", "C4 D4 E4 F4", "C4 D4 E4 F4", "C4 D4 E4 F4")
	total := func(body string) float64 {
		sum := 0.0
		for _, x := range judged(t, "", piece("use Violin as vi", body)).Tension[4:] {
			sum += x.Total
		}
		return sum
	}
	plain := total(body)
	for what, more := range map[string]string{
		"louder":  strings.Replace(body, "measure 5 { vi. ", "measure 5 { vi. ff ", 1),
		"growing": strings.Replace(body, "measure 3 { vi. ", "measure 3 { vi. cresc ", 1),
		"denser":  strings.ReplaceAll(body, "C4 D4 E4 F4 }", "C4 D4 E4 F4 C4 D4 E4 F4 }"),
	} {
		if what == "denser" {
			more = body[:strings.Index(body, "    measure 5")] + more[strings.Index(more, "    measure 5"):]
		}
		if got := total(more); got <= plain {
			t.Errorf("%s: %.2f, not more than %.2f", what, got, plain)
		}
	}
}

// Small, empty and strange pieces get no numbers, and never an error.
func TestNotEnough(t *testing.T) {
	for _, body := range []string{"", "    measure 1 { rest whole }\n", "    measure 1 { C4 whole }\n"} {
		r := judged(t, "", "composition Song {\n    instrument Piano\n"+body+"}\n")
		for _, x := range r.Ratings {
			if x.Value != nil || x.Why == "" {
				t.Errorf("%q: %+v", body, x)
			}
		}
		if len(r.Findings) != 0 || len(r.Ratings) != len(Subjects) {
			t.Error(body, codes(r))
		}
	}
	if _, err := Piece(context.Background(), compile(t, "song.muse", "composition A { instrument Piano\nmeasure 1 { C4 whole } }").Pieces[0], Options{Style: "polka"}); !errors.Is(err, ErrStyle) {
		t.Error(err)
	}
	stop, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Piece(stop, examples(t)["07-requiem.muse Dies irae"], Options{}); !errors.Is(err, context.Canceled) {
		t.Error("it does not stop:", err)
	}
}

// Long notes sound in every slice of the short ones, so their product has a limit.
func TestTooManyAtOnce(t *testing.T) {
	var text strings.Builder
	low := strings.Fields("C D E F G A B")
	const players = 60
	for i := range players {
		fmt.Fprintf(&text, "use Organ as o%d\n", i)
	}
	text.WriteString("use Violin as vi\ncomposition Large {\n    meter 4/4\n")
	const measures = 400
	for m := range measures {
		fmt.Fprintf(&text, "    measure %d {\n        vi. { %s } whole\n", m+1, strings.Repeat("C5 D5 E5 F5 ", 16))
		for i := range players {
			fmt.Fprintf(&text, "        o%d. chord %s2 %s3 %s4 %s5 whole\n", i, low[i%7], low[i%7], low[i%7], low[i%7])
		}
		text.WriteString("    }\n")
	}
	text.WriteString("}\n")
	p := compile(t, "large.muse", text.String()).Pieces[0]
	if _, err := Piece(context.Background(), p, Options{}); !errors.Is(err, ErrLarge) {
		t.Error(err)
	}
}

// The same piece always gives the same bytes, and stays as it was.
func TestSameEveryTime(t *testing.T) {
	for name, p := range examples(t) {
		before, _ := json.Marshal(p)
		var first []byte
		for i := range 20 {
			r, err := Piece(context.Background(), p, Options{})
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				first = b
			} else if !bytes.Equal(first, b) {
				t.Fatal(name, "gives another result")
			}
			for _, f := range r.Findings {
				if f.Place.Origin.File == "" || f.Place.Origin.Line == 0 || f.Title == "" || len(f.Evidence) == 0 {
					t.Errorf("%s: %+v", name, f)
				}
			}
		}
		if after, _ := json.Marshal(p); !bytes.Equal(before, after) {
			t.Error(name, "was changed")
		}
	}
}

func TestStyles(t *testing.T) {
	for name, s := range styles {
		sum := 0.0
		for _, w := range s.tension {
			sum += w
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Error(name, "has tension weights with the sum", sum)
		}
		for code := range s.quiet {
			if !Known(code) {
				t.Error(name, "names", code)
			}
		}
		for _, list := range []map[string]bool{keysOf(s.usual), keysOf(s.weights)} {
			for m := range list {
				if !slices.Contains(Measurements(), m) {
					t.Error(name, "names", m)
				}
			}
		}
	}
}

func keysOf[V any](m map[string]V) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

// Ten thousand notes for four players.
func long(n int) string {
	var text strings.Builder
	text.WriteString("use Violin as v1\nuse Violin as v2\nuse Viola as va\nuse Cello as vc\ncomposition Long {\n    meter 4/4\n")
	r := rand.New(rand.NewPCG(1, 2))
	scale := strings.Fields("C D E F G A B")
	for i := range n / 32 {
		fmt.Fprintf(&text, "    measure %d {\n", i+1)
		for k, p := range []string{"v1", "v2", "va", "vc"} {
			fmt.Fprintf(&text, "        %s. ", p)
			for range 8 {
				fmt.Fprintf(&text, "%s%d ", scale[r.IntN(7)], []int{5, 4, 4, 3}[k])
			}
			text.WriteString("each eighth\n")
		}
		text.WriteString("    }\n")
	}
	return text.String() + "}\n"
}

func BenchmarkPiece(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		p := compile(b, "long.muse", long(n)).Pieces[0]
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for b.Loop() {
				if _, err := Piece(context.Background(), p, Options{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Chords of any notes give the search for chords the most to do.
func BenchmarkChords(b *testing.B) {
	var text strings.Builder
	text.WriteString("use Piano as pf\ncomposition Long {\n    meter 4/4\n")
	r := rand.New(rand.NewPCG(1, 2))
	note := func() string { return strings.Fields("C D E F G A B")[r.IntN(7)] }
	for i := range 100_000 / 24 {
		fmt.Fprintf(&text, "    measure %d { pf. ", i+1)
		for range 8 {
			fmt.Fprintf(&text, "{ %s3 %s4 %s5 } ", note(), note(), note())
		}
		text.WriteString("each eighth }\n")
	}
	p := compile(b, "long.muse", text.String()+"}\n").Pieces[0]
	for b.Loop() {
		if _, err := Piece(context.Background(), p, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

// Music that repeats all the time has the most groups of notes to compare.
func BenchmarkRepeats(b *testing.B) {
	var text strings.Builder
	text.WriteString("use Violin as vi\ncomposition Long {\n    meter 4/4\n")
	for i := range 100_000 / 16 {
		fmt.Fprintf(&text, "    measure %d { vi. C5 D5 E5 G5 F5 E5 D5 B4 C5 E5 D5 F5 E5 G5 F5 D5 each sixteenth }\n", i+1)
	}
	p := compile(b, "long.muse", text.String()+"}\n").Pieces[0]
	for b.Loop() {
		if _, err := Piece(context.Background(), p, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzPiece(f *testing.F) {
	files, _ := filepath.Glob(root + "examples/*.muse")
	for _, name := range files {
		b, _ := os.ReadFile(name)
		f.Add(string(b), uint8(len(name)))
	}
	f.Add("composition A { instrument Piano\nmeter 5/8\npickup eighth\nmeasure 0 { C4 }\nmeasure 1 { { C4 D4 E4 F4 G4 } half tie rest eighth } }", uint8(3))
	f.Fuzz(func(t *testing.T, text string, style uint8) {
		diags := &diag.List{}
		m := sema.Compile(syntax.Parse(source.New("examples/fuzz.muse", text), diags), samples.Load(root), diags)
		if diags.Errors() > 0 {
			return
		}
		for _, p := range m.Pieces {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			r, err := Piece(ctx, p, Options{Style: Styles()[int(style)%len(styles)]})
			cancel()
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range r.Ratings {
				if x.Value != nil && (*x.Value < 0 || *x.Value > 100) {
					t.Error(x)
				}
			}
			if _, err := json.Marshal(r); err != nil {
				t.Fatal(err) // such as a number that is not one
			}
		}
	})
}
