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

	"musicalang/internal/export/midi"
	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/perform"
)

// keysOf lists where each key goes down. That is what a MIDI file really holds.
func keysOf(p *ir.Piece) (out []string) {
	for _, x := range p.Players {
		tied := map[int]rat{}
		var all []ir.Event
		p.Events(x.ID, rat{}, p.End(), func(e ir.Event) bool {
			if e.Note != nil {
				all = append(all, e)
			}
			return true
		})
		sort.SliceStable(all, func(i, j int) bool { return all[i].At.Less(all[j].At) })
		for _, e := range all {
			keys := []int{}
			for _, q := range e.Note.Pitches {
				keys = append(keys, q.MIDI())
			}
			if e.Note.Drum != "" {
				keys = append(keys, instrument.DrumKey(e.Note.Drum))
			}
			for _, k := range keys {
				end, ok := tied[k]
				delete(tied, k)
				if e.Note.Tie {
					tied[k] = e.At.Add(e.Length)
				}
				if !ok || end.Cmp(e.At) != 0 {
					out = append(out, fmt.Sprint(e.At, " ", k))
				}
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out) // two voices can use one key
}

func throughMIDI(t testing.TB, p *ir.Piece, grid string) (*ir.Piece, string) {
	t.Helper()
	plan, err := perform.Piece(p)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := midi.Write(&b, plan); err != nil {
		t.Fatal(err)
	}
	r, err := MIDI(b.Bytes(), grid)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range r.Notes[1:] {
		t.Logf("%s: %s", p.Name, n)
	}
	return compile(t, p.Name, r.Text).Pieces[0], r.Text
}

// plainOrTriplets reports whether every note begins at a plain place or at one of a triplet.
func plainOrTriplets(p *ir.Piece) bool {
	ok := true
	for _, x := range p.Players {
		p.Events(x.ID, rat{}, p.End(), func(e ir.Event) bool {
			ok = ok && 96%e.At.Den() == 0
			return ok
		})
	}
	return ok
}

func TestExamplesThroughMIDI(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.muse")
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range compile(t, filepath.ToSlash(f), string(text)).Pieces {
			if order, _ := p.Timeline.Play(); len(order) != len(p.Timeline.Measures) || strings.Contains(string(text), "tremolo") || strings.Contains(string(text), "layer") {
				continue // MIDI holds every repeat, every stroke and every layer
			}
			if !plainOrTriplets(p) {
				continue // MIDI has only times, and the importer knows no other groups
			}
			q, out := throughMIDI(t, p, "thirtysecond")
			if d := cmp.Diff(keysOf(p), keysOf(q)); d != "" {
				t.Errorf("%s, %s:\n%s\n%.1500s", f, p.Name, d, out)
			}
		}
	}
}
