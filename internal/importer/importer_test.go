package importer

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"muselang/internal/diag"
	"muselang/internal/export/musicxml"
	"muselang/internal/instrument"
	"muselang/internal/ir"
	"muselang/internal/sema"
	"muselang/internal/source"
	"muselang/internal/syntax"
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
			t.Fatalf("%s, line %d: %s %s\n%s", name, strings.Count(text[:d.Span.Start], "\n")+1, d.Message, d.Help, text)
		}
	}
	return m
}

// facts lists everything that must survive a journey, one line for each note.
func facts(p *ir.Piece, player string) (out []string) {
	type one struct {
		at, end rat
		text    string
	}
	open := map[string]*one{}
	level := p.Level(player)
	var all []ir.Event
	p.Events(player, rat{}, p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			all = append(all, e)
		}
		return true
	})
	sort.SliceStable(all, func(i, j int) bool { return all[i].At.Less(all[j].At) })
	for _, e := range all {
		if e.Note.Text != "" {
			out = append(out, "sings 1 "+e.Note.Text)
		}
		names := []string{e.Note.Drum}
		if e.Note.Drum == "" {
			names = nil
			for _, x := range e.Note.Pitches {
				names = append(names, x.String())
			}
		}
		loud := level(e.At)
		if e.Note.With != "" {
			loud = e.Note.With
		}
		if loud == "" {
			loud = "mf"
		}
		marks := slices.Clone(e.Note.Marks)
		joined := slices.ContainsFunc(all, func(x ir.Event) bool { return x.At.Cmp(e.At.Add(e.Length)) == 0 })
		marks = slices.DeleteFunc(marks, func(m string) bool { return m == "bowed" || m == "legato" && !joined })
		sort.Strings(marks)
		for _, x := range names {
			n := open[x]
			if n == nil || n.end.Cmp(e.At) != 0 {
				n = &one{at: e.At, text: fmt.Sprint(loud, marks)}
			}
			n.end = e.At.Add(e.Length)
			delete(open, x)
			if e.Note.Tie {
				open[x] = n
			} else {
				out = append(out, fmt.Sprint(n.at, " to ", n.end, " ", x, " ", n.text))
			}
		}
	}
	for _, c := range p.CellsOf(player) {
		for _, w := range c.Words {
			for _, s := range w.Syllables {
				if s.Kind == "begin" || s.Kind == "middle" {
					s.Text += "-"
				}
				out = append(out, fmt.Sprint("sings ", w.Verse, " ", s.Text))
			}
		}
	}
	sort.Strings(out)
	return out
}

func shared(p *ir.Piece) string {
	var b strings.Builder
	for _, m := range p.Timeline.Measures {
		fmt.Fprintln(&b, "measure", m.Number, m.Start, m.Length, m.Meter)
	}
	for _, x := range p.Timeline.Tempos {
		fmt.Fprintln(&b, "tempo", x.At, x.From, x.To, x.Length, x.Unit)
	}
	for _, x := range p.Timeline.Keys {
		fmt.Fprintln(&b, "key", x.At, x.Key)
	}
	for _, x := range p.Timeline.Sections {
		fmt.Fprintln(&b, "section", strings.Trim(x.Name, `"`), x.From, x.To)
	}
	order, _ := p.Timeline.Play()
	fmt.Fprintln(&b, "plays", order)
	fmt.Fprintln(&b, "title", strings.Trim(p.Name, `"`), p.Language)
	return b.String()
}

// journey writes a piece as MusicXML and reads it again.
func journey(t testing.TB, p *ir.Piece) (*ir.Piece, string) {
	t.Helper()
	var x bytes.Buffer
	if _, err := musicxml.Write(&x, p, musicxml.Options{}); err != nil {
		t.Fatal(err)
	}
	r, err := MusicXML(x.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range r.Notes {
		t.Logf("%s: %s", p.Name, n)
	}
	return compile(t, p.Name, r.Text).Pieces[0], r.Text
}

func TestExamplesComeBack(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.muse")
	files = append(files, "../../examples/revolutionary/song.muse")
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// MusicXML cannot say how slow a rit. becomes, if another tempo follows at once.
		text = bytes.Replace(text, []byte("at measure 80 tempo 160 to 120"), nil, 1)
		text = bytes.Replace(text, []byte("at measure 81 tempo 160"), nil, 1)
		for _, p := range compile(t, filepath.ToSlash(f), string(text)).Pieces {
			q, text := journey(t, p)
			if d := cmp.Diff(shared(p), shared(q)); d != "" {
				t.Errorf("%s, %s:\n%s", f, p.Name, d)
			}
			for i, x := range p.Players {
				if i >= len(q.Players) || q.Players[i].Instrument != x.Instrument && instrument.Built[x.Instrument] != nil {
					t.Errorf("%s, %s: other players", f, p.Name)
					break
				}
				// An instrument of one's own comes back as one that Muse knows, which can have
				// another place in the score.
				if instrument.Built[x.Instrument] == nil {
					for j, y := range q.Players {
						if cmp.Equal(facts(p, x.ID), facts(q, y.ID)) {
							i = j
						}
					}
				}
				if d := cmp.Diff(facts(p, x.ID), facts(q, q.Players[i].ID)); d != "" {
					t.Errorf("%s, %s, %s:\n%s", f, p.Name, x.ID, d)
				}
			}
			if t.Failed() {
				t.Logf("%.1200s", text)
				return
			}
		}
	}
}

// Files from other programs. MUSE_XML is a folder with them, such as the W3C test suite.
func TestOtherFiles(t *testing.T) {
	folder := os.Getenv("MUSE_XML")
	if folder == "" {
		t.Skip("set MUSE_XML to a folder with MusicXML files")
	}
	files, _ := filepath.Glob(filepath.Join(folder, "*.*xml"))
	more, _ := filepath.Glob(filepath.Join(folder, "*.mxl"))
	good := 0
	for _, f := range append(files, more...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		r, err := MusicXML(b)
		if err != nil {
			t.Logf("%s: %v", filepath.Base(f), err)
			continue
		}
		clean := true
		for _, n := range r.Notes {
			if strings.HasPrefix(n, "Line ") {
				clean = false
				t.Errorf("%s: %s\n%.1500s", filepath.Base(f), n, r.Text)
				break
			}
		}
		if clean {
			good++
		}
	}
	t.Logf("%d of %d files compile", good, len(files)+len(more))
}
