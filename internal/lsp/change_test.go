package lsp

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
)

type changeMade struct {
	Edits    []textEdit
	From, To int
	Range    textRange
}

// selection finds [ and ] in a text, or ^ for a cursor, and takes them away.
func selection(text string) (string, int, int) {
	if i := strings.Index(text, "^"); i >= 0 {
		return text[:i] + text[i+1:], i, i
	}
	i, j := strings.Index(text, "["), strings.Index(text, "]")
	return text[:i] + text[i+1:j] + text[j+1:], i, j - 1
}

// inMeasure puts notes into a small piece.
func inMeasure(notes string) string {
	return "use Cello as vc\nuse DrumKit as dr\nnote home = D4\ncomposition A {\n    instrument Piano\n    key D major\n    measure 1 { " + notes + " }\n}\n"
}

func (e *editor) makeChange(text string, from, to int, action string) (string, *changeMade, *problem) {
	uri := e.open(filepath.Join(e.t.TempDir(), "a.muse"), text)
	src := source.New("", text)
	var got changeMade
	p := e.try("musica/change", object{"textDocument": object{"uri": uri}, "range": rangeOf(src, source.Span{Start: from, End: to}), "action": action}, &got)
	if p != nil {
		return "", nil, p
	}
	return apply(text, got.Edits), &got, nil
}

func TestChangeNotes(t *testing.T) {
	e := start(t, t.TempDir())
	for name, c := range map[string]struct{ text, action, want string }{
		"a step in the key":             {"D4 ^E4 D4 D4", "up", "D4 F#4 D4 D4"},
		"a step down":                   {"^D4 whole", "down", "C#4 whole"},
		"over the octave":               {"^B4 whole", "up", "C#5 whole"},
		"down over the octave":          {"^C#5 whole", "down", "B4 whole"},
		"half a step":                   {"^D4 whole", "halfUp", "D#4 whole"},
		"half a step down":              {"^D4 whole", "halfDown", "C#4 whole"},
		"octave":                        {"^D4 whole", "octaveUp", "D5 whole"},
		"the next note keeps its place": {"D5 ^F# A D5", "octaveUp", "D5 F#6 A5 D5"},
		"without a number, near":        {"D5 ^F# A D5", "up", "D5 G A D5"},
		"the first of several":          {"^D5 F# A D", "octaveDown", "D4 F#5 A D"},
		"several together":              {"[D5 F#] A D", "octaveDown", "D4 F# A5 D"},
		"all of them":                   {"[D5 F# A D]", "octaveDown", "D4 F# A D"},
		"a first note without a number": {"^D F# A D", "octaveUp", "D5 F#4 A D"},
		"a chord":                       {"chord ^D4 F# A whole", "up", "chord E4 G B whole"},
		"Do Re Mi":                      {"^Re4 whole", "up", "Mi4 whole"},
		"longer":                        {"^D4 quarter E4 half.", "longer", "D4 quarter. E4 half."},
		"shorter":                       {"^D4 half E4 half", "shorter", "D4 quarter. E4 half"},
		"short names of lengths":        {"^D4 q E4 h.", "longer", "D4 q. E4 h."},
		"lengths as numbers":            {"^D4 1 E4 3", "longer", "D4 1.5 E4 3"},
		"a rest gets longer":            {"^rest quarter E4 half.", "longer", "rest quarter. E4 half."},
		"lengths that are shared":       {"^D4 E4 F#4 G4", "longer", "D4 quarter. E4 quarter F#4 quarter G4 quarter"},
		"lengths after each":            {"^D4 E4 each half", "shorter", "D4 quarter. E4 each half"},
		"marks after each stay":         {"^D4 E4 F#4 each quarter staccato  D4 quarter", "longer", "D4 quarter. staccato E4 F#4 each quarter staccato  D4 quarter"},
		"all notes before each":         {"[D4 E4] each half staccato", "shorter", "D4 E4 each quarter. staccato"},
		"only one before each":          {"^D4 x2 each half", "shorter", "D4 x2 each quarter."},
		"the length of a group":         {"{ D4 E4 F#4 } ^half D4 half", "shorter", "{ D4 E4 F#4 } quarter. D4 half"},
		"louder":                        {"^D4 whole", "louder", "D4 whole with f"},
		"louder than the others":        {"p D4 half ^E4 half", "louder", "p D4 half E4 half with mp"},
		"louder again":                  {"^D4 whole with f", "louder", "D4 whole with ff"},
		"as loud as the others":         {"^D4 whole with f", "softer", "D4 whole"},
		"a mark":                        {"^D4 whole", "staccato", "D4 whole staccato"},
		"a second mark":                 {"^D4 whole accent with f", "staccato", "D4 whole accent staccato with f"},
		"a mark goes away":              {"^D4 whole accent staccato", "accent", "D4 whole staccato"},
		"a mark for all":                {"[D4 half accent E4 half]", "accent", "D4 half accent E4 half accent"},
		"a mark without a length":       {"^D4 E4", "accent", "D4 accent E4"},
		"a mark before x4":              {"^D4 quarter x4", "accent", "D4 quarter accent x4"},
		"a rest":                        {"D5 half ^F# half accent with f", "rest", "D5 half rest half"},
		"a rest before others":          {"D5 ^F#4 A D", "rest", "D5 rest A4 D"},
		"a rest from a chord":           {"chord D4 ^F#4 half E4 half", "rest", "rest half E4 half"},
		"a rest from a name":            {"^home half E4 half", "rest", "rest half E4 half"},
		"a player in front":             {"vc. ^D3 half E3 half", "up", "vc. E3 half E3 half"},
		"a drum":                        {"dr. ^kick half snare half", "accent", "dr. kick half accent snare half"},
	} {
		text, from, to := selection(inMeasure(c.text))
		got, r, p := e.makeChange(text, from, to, c.action)
		if p != nil {
			t.Errorf("%s: %s", name, p.Message)
		} else if got != inMeasure(c.want) {
			t.Errorf("%s: %s", name, strings.Split(got, "\n")[6])
		} else if now := source.New("", got); offset(now, r.Range.Start) != r.From || offset(now, r.Range.End) != r.To || r.From >= r.To {
			t.Errorf("%s: the selection is %+v", name, r)
		}
	}
}

func TestChangeIsRefused(t *testing.T) {
	e := start(t, t.TempDir())
	for name, c := range map[string]struct{ text, action, want string }{
		"no note":           {"D4 whole^ }  // x\n measure 2 { ", "nothing", "unknown action"},
		"a rest":            {"^rest whole", "up", "no height"},
		"a distance":        {"^home + 7 whole", "up", "made from home"},
		"a name":            {"^home whole", "up", "home is a name"},
		"a drum":            {"dr. ^kick whole", "up", "drum has no height"},
		"too high":          {"^G9 whole", "octaveUp", "no note beyond"},
		"the longest":       {"^D4 whole.", "longer", "no longer length"},
		"a shared group":    {"{ ^D4 E4 F#4 } whole", "longer", "share one length"},
		"a text after it":   {`^D4 half "Ha" half`, "up", "would also change"},
		"a tie":             {"^D4 half tie D4 half", "up", ""},
		"a mark after each": {"^D4 E4 each half staccato", "staccato", "several notes together"},
	} {
		text, from, to := selection(inMeasure(c.text))
		if got, _, p := e.makeChange(text, from, to, c.action); p == nil || !strings.Contains(p.Message, c.want) {
			t.Errorf("%s: %v\n%s", name, p, got)
		}
	}
	const piece = "pattern Up(a) { a half  D4 half }\ncomposition A {\n    instrument Piano\n    measure 1 { C4 whole }\n    measure 2 { same as measure 1 }\n    measure 3 { Up(C4) }\n}\n"
	for _, c := range []struct{ at, want string }{{"same as", "measure 1"}, {"Up(C4)", "pattern Up"}, {"composition", "no note here"}, {"a half", "a is a name"}} {
		i := strings.Index(piece, c.at)
		if _, _, p := e.makeChange(piece, i, i, "up"); p == nil || !strings.Contains(p.Message, c.want) {
			t.Errorf("%s: %v", c.at, p)
		}
	}
	// On the paper, the notes of measure 2 are those of measure 1.
	uri := e.open(filepath.Join(t.TempDir(), "a.muse"), piece)
	at := rangeOf(source.New("", piece), source.Span{Start: strings.Index(piece, "C4 whole"), End: strings.Index(piece, "C4 whole") + 8})
	for measure, fine := range map[int]bool{1: true, 2: false} {
		p := e.try("musica/change", object{"textDocument": object{"uri": uri}, "range": at, "measure": measure, "action": "up"}, nil)
		if (p == nil) != fine {
			t.Errorf("measure %d: %v", measure, p)
		}
	}
}

func TestNoteSaysWhatIsPossible(t *testing.T) {
	e := start(t, t.TempDir())
	look := func(text string) (got struct {
		Title, Hint, Pitch, Loud string
		Marks                    []markOf
		Rest                     bool
	}) {
		text, from, to := selection(text)
		uri := e.open(filepath.Join(t.TempDir(), "a.muse"), text)
		e.ask("musica/note", object{"textDocument": object{"uri": uri}, "range": rangeOf(source.New("", text), source.Span{Start: from, End: to})}, &got)
		return got
	}
	has := func(list []markOf, mark string) bool {
		return slices.ContainsFunc(list, func(m markOf) bool { return m.Mark == mark })
	}
	if got := look(inMeasure("p ^D4   half accent E4 half")); got.Title != "D4 half accent" || got.Loud != "p" || got.Pitch != "" || !got.Rest || !slices.Contains(got.Marks, markOf{"accent", true}) || has(got.Marks, "pizzicato") || has(got.Marks, "strum") {
		t.Errorf("%+v", got)
	}
	if got := look(inMeasure("vc. [D3 half E3 half]")); got.Title != "2 notes" || !has(got.Marks, "pizzicato") {
		t.Errorf("%+v", got)
	}
	if got := look(inMeasure("^rest whole")); got.Rest || got.Pitch == "" || len(got.Marks) > 0 {
		t.Errorf("%+v", got)
	}
	if got := look("pattern Up(a) { a half  ^D4 half }\n"); !strings.Contains(got.Hint, "pattern Up") {
		t.Errorf("%+v", got)
	}
}

// In all examples, a change of one note changes only this note, and the way back gives the same
// music. The server itself compares the music, so here the notes are compared in another way: by
// what is heard.
func TestChangeInExamples(t *testing.T) {
	list, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.muse"))
	if err != nil || len(list) == 0 {
		t.Fatal("no examples", err)
	}
	back := map[string]string{"up": "down", "octaveUp": "octaveDown", "octaveDown": "octaveUp", "staccato": "staccato", "louder": "softer", "longer": "shorter"}
	var done atomic.Int64
	t.Cleanup(func() {
		if n := done.Load(); n < 300 {
			t.Errorf("only %d changes were possible", n)
		}
	})
	for _, name := range list {
		t.Run(filepath.Base(name), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			full, err := filepath.Abs(name)
			if err != nil {
				t.Fatal(err)
			}
			full = filepath.ToSlash(full)
			s := newServer()
			open := func(text string) *file {
				f := &file{uri: s.address(full), name: full, saved: true, text: text}
				s.files = map[string]*file{f.uri: f}
				return f
			}
			random := rand.New(rand.NewPCG(7, uint64(len(data)))) //nolint:gosec // only for a test
			f := open(strings.ReplaceAll(string(data), "\r\n", "\n"))
			w := s.writingOf(f)
			before := heard(w.c.Music)
			for range 12 {
				x := w.all[random.IntN(len(w.all))]
				for _, action := range sortedKeys(back) {
					ask := func(f *file, src *source.File, from, to int, action string) (*changeMade, error) {
						params, _ := json.Marshal(object{"range": rangeOf(src, source.Span{Start: from, End: to}), "action": action})
						r, err := s.change(f, params)
						if err != nil {
							return nil, err
						}
						m := r.(object)
						return &changeMade{Edits: m["edits"].([]textEdit), From: m["from"].(int), To: m["to"].(int)}, nil
					}
					f := open(w.src.Text)
					r, err := ask(f, w.src, x.start, x.start, action)
					if err != nil {
						continue // it says why
					}
					done.Add(1)
					text := apply(w.src.Text, r.Edits)
					if text == w.src.Text {
						t.Errorf("line %d, %s: nothing changed", w.src.Line(x.start), action)
					}
					f = open(text)
					c := s.check(f)
					if action != "longer" {
						if !c.Fine() {
							t.Fatalf("line %d, %s: %s", w.src.Line(x.start), action, c.Diags.Sorted()[0].Message)
						}
						if x.it.Kind == syntax.NoteItem && len(heard(c.Music)) > len(before) { // fewer, if two lines meet on one key
							t.Errorf("line %d, %s: another number of notes, %d and %d\n%s", w.src.Line(x.start), action, len(before), len(heard(c.Music)), c.File.Source.LineText(w.src.Line(x.start)))
						}
					}
					r, err = ask(f, c.File.Source, r.From, r.To, back[action])
					if err != nil {
						t.Errorf("line %d, %s and back: %v", w.src.Line(x.start), action, err)
						continue
					}
					again := s.check(open(apply(text, r.Edits)))
					if !slices.Equal(heard(again.Music), before) && !w.outside(x) {
						t.Errorf("line %d, %s and back: the music is not the same\n%s", w.src.Line(x.start), action, again.File.Source.LineText(w.src.Line(x.start)))
					}
				}
			}
		})
	}
}

// outside reports whether a note is not in the key. A step up from it goes into the key, and the
// way back does not leave it again.
func (w *writing) outside(x *written) bool {
	at := w.played(x)
	if at == nil {
		return false
	}
	return slices.ContainsFunc(at.note.Pitches, func(p theory.Pitch) bool { return at.key.Below(at.key.Above(p)) != p })
}
