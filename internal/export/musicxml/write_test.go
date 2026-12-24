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

	"muselang/internal/diag"
	"muselang/internal/ir"
	xml "muselang/internal/musicxml"
	"muselang/internal/sema"
	"muselang/internal/source"
	"muselang/internal/syntax"
	"muselang/internal/timing"
)

func compile(t testing.TB, name, text string) *ir.Music {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New(name, text), diags), func(name string) (string, error) {
		if strings.HasSuffix(name, ".ogg") {
			return "12.000", nil // its length, as the studio says it
		}
		b, err := os.ReadFile(name)
		return string(b), err
	}, diags)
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
	sort.Strings(out)
	return out
}

func examples(t testing.TB) map[string]*ir.Music {
	files, _ := filepath.Glob("../../../examples/*.muse")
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
