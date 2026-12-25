package analysis

import (
	"cmp"
	"context"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/importer"
	"musicalang/internal/ir"
	"musicalang/internal/samples"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// scores reads the MusicXML files in the folder MUSICA_SCORES. They are not part of Musica.
func scores(t testing.TB) map[string]*ir.Piece {
	t.Helper()
	folder := os.Getenv("MUSICA_SCORES")
	if folder == "" {
		return nil
	}
	out := map[string]*ir.Piece{}
	var lock sync.Mutex
	var all sync.WaitGroup
	gate := make(chan bool, 8)
	files, _ := filepath.Glob(filepath.Join(folder, cmp.Or(os.Getenv("MUSICA_ONLY"), "*")))
	for _, f := range files {
		all.Add(1)
		gate <- true
		go func() {
			defer func() { <-gate; all.Done() }()
			b, err := os.ReadFile(f)
			if err != nil {
				return
			}
			r, err := importer.MusicXML(b)
			if err != nil {
				return
			}
			diags := &diag.List{}
			m := sema.Compile(syntax.Parse(source.New("song.muse", r.Text), diags), samples.Load(root), diags)
			lock.Lock()
			defer lock.Unlock()
			if diags.Errors() == 0 && len(m.Pieces) == 1 {
				out[filepath.Base(f)] = m.Pieces[0]
			}
		}()
	}
	all.Wait()
	return out
}

// The ways to spoil a piece.
const (
	pitchesMixed  = iota // the notes of each line change places
	measuresMixed        // whole measures change places
	lengthsMixed         // the lengths of each line change places
	wrongNotes           // each note moves by at most two semitones
	ways
)

// mixed gives the piece in a spoiled form.
func mixed(s *score, way int, seed uint64) *score {
	r := rand.New(rand.NewPCG(seed, 1))
	order := r.Perm(len(s.bars))
	place := map[int]int{} // measures only change places with others of the same length
	byLength := map[timing.Rat][]int{}
	for i, b := range s.bars {
		byLength[b.Length] = append(byLength[b.Length], i)
	}
	for _, i := range order {
		k := s.bars[i].Length
		place[i] = byLength[k][0]
		byLength[k] = byLength[k][1:]
	}
	out := &score{p: s.p, parts: s.parts, bars: slices.Clone(s.bars)}
	for _, l := range s.lines {
		x := *l
		x.events, x.role, x.broken = slices.Clone(l.events), 0, false
		switch way {
		case pitchesMixed:
			p := r.Perm(len(x.events))
			for i := range x.events {
				if len(l.events[i].pitches) > 0 && len(l.events[p[i]].pitches) > 0 {
					x.events[i].pitches = l.events[p[i]].pitches
				}
			}
		case wrongNotes:
			for i := range x.events {
				var moved []theory.Pitch
				for _, q := range x.events[i].pitches {
					moved = append(moved, q.Up(theory.Interval{Semitones: r.IntN(3), Steps: -1}, r.IntN(2) == 0, s.bars[x.events[i].bar].key))
				}
				slices.SortFunc(moved, func(a, b theory.Pitch) int { return a.MIDI() - b.MIDI() })
				x.events[i].pitches = moved
			}
		case lengthsMixed:
			p := r.Perm(len(x.events))
			at := x.events[0].At
			for i := range x.events {
				e := &x.events[i]
				o := &l.events[p[i]]
				long, next := o.end.Sub(o.At), o.end
				if p[i]+1 < len(l.events) {
					next = l.events[p[i]+1].At
				}
				e.At, e.end = at, at.Add(long)
				if at = at.Add(next.Sub(o.At)); !at.Less(s.p.End()) {
					x.events = x.events[:i+1]
					e.end = s.p.End()
					break
				}
			}
			for i := range x.events {
				e := &x.events[i]
				e.bar, e.start, e.quarters = s.p.At(e.At), quarters(e.At), quarters(e.end.Sub(e.At))
			}
		case measuresMixed:
			var kept []event
			for _, e := range x.events {
				b := place[e.bar]
				d := s.bars[b].Start.Sub(s.bars[e.bar].Start)
				e.At, e.end = e.At.Add(d), e.end.Add(d)
				if end := s.bars[b].End(); end.Less(e.end) {
					e.end = end
				}
				e.bar, e.start, e.quarters = b, quarters(e.At), quarters(e.end.Sub(e.At))
				kept = append(kept, e)
			}
			slices.SortStableFunc(kept, func(a, b event) int { return a.At.Cmp(b.At) })
			x.events = kept
		}
		out.lines = append(out.lines, &x)
	}
	_ = out.divide(context.Background())
	out.cast()
	return out
}

// The ratings must notice when the same notes are in a random order. This does not show that a
// rating is right, but one that sees no difference says nothing.
func TestReality(t *testing.T) {
	all := scores(t)
	if all == nil {
		t.Skip("set MUSICA_SCORES to a folder with MusicXML files")
	}
	maps.Copy(all, examples(t))
	style := os.Getenv("MUSICA_STYLE")
	type row [1 + ways][]float64
	table := map[string]*row{}
	var lock sync.Mutex
	var wait sync.WaitGroup
	gate := make(chan bool, 8)
	pieces := 0
	for _, name := range slices.Sorted(maps.Keys(all)) {
		p := all[name]
		if len(p.Timeline.Measures) < 8 || len(p.Timeline.Measures) > 400 {
			continue
		}
		pieces++
		wait.Add(1)
		gate <- true
		go func() {
			defer func() { <-gate; wait.Done() }()
			h := fnv.New64a()
			fmt.Fprint(h, name)
			s, _ := read(context.Background(), p)
			st := styles[cmp.Or(style, "general")]
			var got [1 + ways]map[string]float64
			for i := range got {
				x := s
				if i > 0 {
					x = mixed(s, i-1, h.Sum64())
				}
				r, err := judge(context.Background(), x, &Report{}, st, Options{})
				if err != nil {
					t.Error(name, err)
					return
				}
				got[i] = map[string]float64{}
				for _, k := range r.Ratings {
					if k.Value != nil {
						got[i][strings.ToUpper(k.Subject)] = float64(*k.Value)
					}
					for _, part := range k.Parts {
						got[i][part.Name] = part.Value
					}
				}
			}
			lock.Lock()
			defer lock.Unlock()
			for k, v := range got[0] {
				if table[k] == nil {
					table[k] = &row{}
				}
				table[k][0] = append(table[k][0], v)
				for i := 1; i <= ways; i++ {
					x, ok := got[i][k]
					if !ok {
						x = math.NaN()
					}
					table[k][i] = append(table[k][i], x)
				}
			}
		}()
	}
	wait.Wait()
	t.Log(pieces, "pieces")
	at := func(x []float64, part float64) float64 {
		x = slices.DeleteFunc(slices.Sorted(slices.Values(x)), math.IsNaN)
		if len(x) == 0 {
			return math.NaN()
		}
		return x[int(part*float64(len(x)-1))]
	}
	// For each way: the middle value, and how often the real piece has more, less or the same.
	compare := func(a, b []float64) string {
		more, less, all := 0.0, 0.0, 0.0
		for i := range a {
			if !math.IsNaN(b[i]) {
				all++
			}
			if a[i] > b[i] {
				more++
			} else if a[i] < b[i] {
				less++
			}
		}
		return fmt.Sprintf("%6.2f (%3.0f+ %3.0f-)", at(b, 0.5), 100*more/all, 100*less/all)
	}
	t.Logf("%-20s %-27s %-20s %-20s %-20s %-20s", "", "real 10%, 50%, 90%", "pitches mixed", "measures mixed", "lengths mixed", "wrong notes")
	for _, k := range slices.Sorted(maps.Keys(table)) {
		x := table[k]
		t.Logf("%-20s %6.2f %6.2f %6.2f  %s %s %s %s", k, at(x[0], 0.1), at(x[0], 0.5), at(x[0], 0.9), compare(x[0], x[1]), compare(x[0], x[2]), compare(x[0], x[3]), compare(x[0], x[4]))
	}
}
