package musicxml

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	checker "github.com/go-muse/musicxml"
	"github.com/google/go-cmp/cmp"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	xml "musicalang/internal/musicxml"
	"musicalang/internal/samples"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

func compile(t testing.TB, name, text string) *ir.Music {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New(name, text), diags), samples.Load(""), diags)
	for _, d := range diags.Sorted() {
		if d.Severity == diag.Error {
			t.Fatalf("%s: %s\n%s", name, d.Message, text)
		}
	}
	return m
}

// draw writes a piece, checks the file with another program's rules, and reads it again.
func draw(t testing.TB, p *ir.Piece, o Options) *xml.Node {
	t.Helper()
	var b bytes.Buffer
	if _, err := Write(&b, p, o); err != nil {
		t.Fatal(err)
	}
	doc, err := checker.Decode(bytes.NewReader(b.Bytes()))
	if err == nil {
		err = checker.Validate(doc)
	}
	if err != nil {
		t.Errorf("%s is not valid MusicXML: %v", p.Name, err)
	}
	root, err := xml.Read(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// heard lists the notes of a part as start, length and pitch in quarter notes, with ties
// joined. It also checks that every measure is exactly full.
func heard(part *xml.Node) (out []string, err error) {
	var start, at, divisions int64
	type note struct{ at, end int64 }
	open := map[string]*note{}
	done := func(p string, n *note) {
		out = append(out, fmt.Sprint(timing.R(n.at, 4*divisions), " ", timing.R(n.end-n.at, 4*divisions), " ", p))
	}
	for _, m := range part.All("measure") {
		at = start
		end := start
		before := start
		for _, x := range m.Kids {
			long := int64(x.Int("duration", 0))
			switch x.Name {
			case "attributes":
				divisions = int64(x.Int("divisions", int(divisions)))
			case "backup":
				if at != start+long {
					err = errors.New("a voice does not fill measure " + m.Is("number"))
				}
				at -= long
			case "note":
				if x.Has("chord") {
					at = before
				}
				before = at
				if long == 0 {
					err = errors.New("a note without length")
				}
				if !x.Has("rest") {
					p := x.Say("pitch/step") + x.Say("pitch/alter") + x.Say("pitch/octave")
					if p == "" {
						p = x.Get("instrument").Is("id")
						p = p[strings.Index(p, "-")+1:]
					}
					var stop, begin bool
					for _, t := range x.All("tie") {
						stop = stop || t.Is("type") == "stop"
						begin = begin || t.Is("type") == "start"
					}
					n := open[p]
					if !stop || n == nil || n.end != at {
						if stop {
							err = fmt.Errorf("a tie comes from nowhere in measure %s", m.Is("number"))
						}
						n = &note{at: at}
					}
					n.end = at + long
					delete(open, p)
					if begin {
						open[p] = n
					} else {
						done(p, n)
					}
				}
				at += long
			}
			end = max(end, at)
		}
		start = end
	}
	if len(open) > 0 {
		err = errors.New("a tie leads nowhere")
	}
	sort.Strings(out)
	return out, err
}

// meant is the same list from the compiled piece.
func meant(p *ir.Piece, player string) (out []string) {
	type note struct{ at, end rat }
	open := map[string]*note{}
	var all []ir.Event
	p.Events(player, rat{}, p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			all = append(all, e)
		}
		return true
	})
	sort.SliceStable(all, func(i, j int) bool { return all[i].At.Less(all[j].At) })
	for _, e := range all {
		names := []string{e.Note.Drum}
		if e.Note.Drum == "" {
			names = nil
			for _, x := range e.Note.Pitches {
				alter := ""
				if x.Alter != 0 {
					alter = fmt.Sprint(x.Alter)
				}
				names = append(names, x.Class()[:1]+alter+fmt.Sprint(x.Octave))
			}
		}
		for _, x := range names {
			n := open[x]
			if n == nil || n.end.Cmp(e.At) != 0 {
				if n != nil { // of a chord, only the notes that come again are tied
					out = append(out, fmt.Sprint(n.at, " ", n.end.Sub(n.at), " ", x))
				}
				n = &note{at: e.At}
			}
			n.end = e.At.Add(e.Length)
			delete(open, x)
			if e.Note.Tie {
				open[x] = n
			} else {
				out = append(out, fmt.Sprint(n.at, " ", n.end.Sub(n.at), " ", x))
			}
		}
	}
	for x, n := range open {
		out = append(out, fmt.Sprint(n.at, " ", n.end.Sub(n.at), " ", x))
	}
	sort.Strings(out)
	return out
}

func examples(t testing.TB) map[string]*ir.Music {
	files, _ := filepath.Glob("../../../examples/*.muse")
	files = append(files, "../../../examples/revolutionary/song.muse")
	if len(files) < 14 {
		t.Fatal("the examples are gone")
	}
	out := map[string]*ir.Music{}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = compile(t, filepath.ToSlash(f), string(text))
	}
	return out
}

// signsOf writes what stands in each measure of the first part: loudness, wedges, tempo,
// slurs, and the voices with their notes.
func signsOf(t *testing.T, text string) string {
	t.Helper()
	var out []string
	for _, m := range draw(t, compile(t, "a.muse", text).Pieces[0], Options{}).Get("part").All("measure") {
		row := []string{}
		for _, x := range m.Kids {
			for _, d := range x.All("direction-type") {
				for _, k := range d.Kids {
					switch k.Name {
					case "wedge", "dashes":
						row = append(row, k.Is("type"))
					case "pedal":
						row = append(row, "ped-"+k.Is("type"))
					case "dynamics":
						row = append(row, k.Kids[0].Name)
					case "words":
						row = append(row, k.Text)
					case "metronome":
						row = append(row, k.Say("per-minute"))
					}
				}
			}
			if x.Name == "note" {
				s := x.Say("voice") + x.Say("pitch/step")
				for _, y := range x.Get("notations").All("slur") {
					s += map[string]string{"start": "(", "stop": ")"}[y.Is("type")]
				}
				row = append(row, s)
			}
		}
		out = append(out, strings.Join(row, " "))
	}
	return strings.Join(out, " / ")
}

func TestSigns(t *testing.T) {
	const five = "pattern Run { measure { C4 D4 each half legato } }\ncomposition A {\ninstrument Flute\n"
	for _, c := range []struct{ name, text, want string }{
		{"a wedge ends at the next loudness word", "composition A {\ninstrument Flute\nmeasure 1 { p C4 half cresc D4 half }\nmeasure 2 { f E4 half dim F4 half }\nmeasure 3 { p G4 whole }\n}",
			"p 1C crescendo 1D stop / f 1E diminuendo 1F stop / p 1G"},
		{"a wedge back to the same word", "composition A {\ninstrument Flute\nmeasure 1 { f C4 half cresc D4 half }\nmeasure 2 { f E4 half f F4 half }\n}",
			"f 1C crescendo 1D stop / f 1E 1F"},
		{"swells", "composition A {\ninstrument Flute\nmeasure 1 { p cresc C4 half dim D4 half }\nmeasure 2 { cresc E4 half dim F4 half }\n}",
			"p crescendo 1C stop diminuendo 1D stop / crescendo 1E stop diminuendo 1F stop"},
		{"the first tempo comes back", "composition A {\ninstrument Flute\ntempo 100\nmeasure 1 { C4 whole }\nat measure 2 tempo 100 to 60\nat measure 3 tempo 100\nmeasure 2 { D4 whole }\nmeasure 3 { E4 whole }\n}",
			"100 1C / rit. 1D / 100 1E"},
		{"one rit. over several measures", "composition A {\ninstrument Flute\ntempo 90\nat measure 1 to 3 tempo 90 to 60\nmeasure 1 { C4 whole }\nmeasure 2 { D4 whole }\nmeasure 3 { E4 whole }\nmeasure 4 { F4 whole }\n}",
			"90 rit. start 1C / 1D / 1E stop / 60 1F"},
		{"lines inside a pattern", "pattern Two {\nmeasure {\nE5 half F5 half\nalso C5 whole\n}\n}\ncomposition A {\ninstrument Flute\nmeasure 1 { Two }\n}",
			"1E 1F 2C"},
		{"the pedal", "composition A {\ninstrument Piano\nmeasure 1 { pedal C5 half pedal D5 half }\nmeasure 2 { E5 half pedal up F5 half }\n}",
			"ped-start 1C ped-change 1D / 1E ped-stop 1F"},
		{"the pedal goes up at the end", "composition A {\ninstrument Piano\nmeasure 1 { pedal C5 whole }\nmeasure 2 { pedal up pedal D5 whole }\n}",
			"ped-start 1C / ped-change 1D ped-stop"},
		{"a flute has no pedal", "composition A {\ninstrument Flute\nmeasure 1 { pedal C5 half pedal up D5 half }\n}", "1C 1D"},
		{"a short slur crosses bar lines", five + "measure 1 { Run }\nmeasure 2 { Run }\nmeasure 3 { E4 whole }\n}", "1C( 1D / 1C 1D / 1E)"},
		{"a very long one does not", five + strings.Repeat("measure { Run }\n", 5) + "}", "1C( 1D / 1C)( 1D / 1C)( 1D / 1C)( 1D / 1C)( 1D)"},
	} {
		if got := signsOf(t, c.text); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// The étude in examples/revolutionary has every note of the original, in the right place and
// with the right length.
func TestOriginal(t *testing.T) {
	const name = "../../../examples/revolutionary/song.muse"
	text, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile("../../../testdata/revolutionary-notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for l := range strings.Lines(string(original)) {
		if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
			want = append(want, l)
		}
	}
	sort.Strings(want)
	got, err := heard(draw(t, compile(t, name, string(text)).Pieces[0], Options{}).Get("part"))
	if err != nil {
		t.Error(err)
	}
	if d := cmp.Diff(want, got); d != "" || len(got) < 2000 {
		t.Errorf("%d notes, not %d: %s", len(got), len(want), d)
	}
}

// Every example gives a valid file with exactly the notes of the piece.
func TestExamples(t *testing.T) {
	for name, m := range examples(t) {
		for _, p := range m.Pieces {
			root := draw(t, p, Options{Concert: true})
			parts := root.All("part")
			if len(parts) != len(p.Players) {
				t.Fatal(name, "parts:", len(parts))
			}
			if _, out, _ := bars(&p.Timeline); out {
				continue // its measures are in another order
			}
			for i, x := range p.Players {
				got, err := heard(parts[i])
				if err != nil {
					t.Errorf("%s, %s: %v", name, x.ID, err)
				}
				want := meant(p, x.ID)
				if parts[i].Get("measure/attributes/transpose") != nil {
					if len(got) != len(want) {
						t.Errorf("%s, %s: %d notes, not %d", name, x.ID, len(got), len(want))
					}
					continue
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s, %s:\n got %v\nwant %v", name, x.ID, got, want)
				}
			}
		}
	}
}
