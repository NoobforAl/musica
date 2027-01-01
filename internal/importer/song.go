// Package importer turns sheet music and MIDI files from other programs into Musica source.
package importer

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/format"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

type rat = timing.Rat

// song is what both readers make: music in measures, before it is written as Musica source.
type song struct {
	title    string
	credits  [][2]string // role and text
	based    [][2]string // credits of the source it is based on
	basedOn  string
	language string
	measures []*measure
	parts    []*part
	notes    []string // what was left out or changed
	told     map[string]int
}

type measure struct {
	length  rat
	meter   timing.Meter // as printed; the length can differ
	key     string       // D minor, if it changes here
	tempo   rat          // quarter notes per minute, if it changes here
	unit    rat          // the note that was counted
	gradual bool         // it slows down or speeds up until the next tempo
	lasts   int          // for so many measures, if a dashed line says it
	to      rat          // up to this tempo, if the file says it at the end of the line
	section string
	forward bool  // a repeat begins
	back    int   // a repeat ends, after so many times
	ending  []int // it begins here, for these times
	closes  bool  // the ending is over
}

type part struct {
	label      string
	instrument string
	id         string // the short name
	drums      bool
	music      [][]*voice // by measure
}

type voice struct {
	name  string
	items []*note
	held  bool // its first note is tied to the measure before
}

// note is a note, chord, drum or rest.
type note struct {
	at, length rat // in the measure
	pitches    []theory.Pitch
	drum       string
	tie        bool           // to the next note
	tied       bool           // to the note before
	open       []theory.Pitch // the notes of a chord that are tied, if not all
	ratio      rat            // of a tuplet: 2/3 for a triplet; 0 if there is none
	stops      bool
	marks      []string
	loud       []loud // the loudness words that were read
	level      string // the word that counts here, and cresc or dim if one is open
	wedge      string
	before     []string       // the loudness words that are written
	words      map[int]string // by verse; a hyphen at the end if the word goes on
}

// loud is a loudness word at a note. Words of the same event are one sign on the page.
type loud struct {
	word    string
	event   int
	measure int // where the sign stands, which can be before the note
	at      rat
}

func (n *note) rest() bool { return n.drum == "" && len(n.pitches) == 0 }

// tell remembers something that the reader could not keep. Measures count from 1.
func (s *song) tell(what string, measure int) {
	if s.told == nil {
		s.told = map[string]int{}
	}
	s.told[what]++
	if s.told[what] == 1 {
		if measure > 0 {
			what = fmt.Sprintf("Measure %d: %s", measure, what)
		}
		s.notes = append(s.notes, what)
	}
}

// report lists what was left out, each thing once.
func (s *song) report() (out []string) {
	for _, n := range s.notes {
		what := n
		if strings.HasPrefix(n, "Measure ") {
			_, what, _ = strings.Cut(n, ": ")
		}
		if more := s.told[what] - 1; more > 0 {
			n += fmt.Sprintf(" The same happens %d more times.", more)
		}
		out = append(out, n)
	}
	return out
}

// Result is a file that was read.
type Result struct {
	Text  string   // Musica source
	Notes []string // what was left out or changed
}

// finish writes the source and makes sure that Musica can read it.
func finish(s *song) (*Result, error) {
	if len(s.measures) == 0 || len(s.parts) == 0 {
		return nil, fmt.Errorf("there is no music in this file")
	}
	err := s.fits(func(i int) int {
		n := len(s.parts)
		for _, p := range s.parts {
			if i < len(p.music) {
				n += len(p.music[i])
			}
		}
		return n
	})
	if err != nil {
		return nil, err
	}
	w := writer{s: s}
	written := w.write()
	if w.made > maxRests {
		return nil, errMany
	}
	diags := &diag.List{}
	tree := syntax.Parse(source.New("imported.muse", written), diags)
	text := format.File(tree)
	sema.Compile(syntax.Parse(source.New("imported.muse", text), diags), nil, diags)
	out := &Result{Text: text, Notes: s.report()}
	for _, d := range diags.Sorted() {
		if d.Severity == diag.Error {
			line := strings.Count(text[:min(d.Span.Start, len(text))], "\n") + 1
			out.Notes = append(out.Notes, fmt.Sprintf("Line %d needs your help: %s", line, d.Message))
			if len(out.Notes) > 30 {
				break
			}
		}
	}
	return out, nil
}

// A few bytes can ask for a very long measure or for many empty ones, and each is filled with
// rests. The largest scores need about a tenth of maxRests.
const (
	maxWholes = 64 // in one measure
	maxRests  = 4_000_000
)

var errMany = errors.New("this file has too many parts and measures")

// fits reports a piece that would need too much memory. voices is how many there can be in a
// measure.
func (s *song) fits(voices func(i int) int) error {
	total := int64(0)
	for i, m := range s.measures {
		if timing.R(maxWholes, 1).Less(m.length) {
			return fmt.Errorf("measure %d is too long", i+1)
		}
		if total += int64(voices(i)) * (m.length.Times(4).Floor() + 1); total > maxRests {
			return errMany
		}
	}
	return nil
}

// quote writes text that is safe between quotes on one line.
func quote(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '"':
			return '”'
		case r < ' ' || source.Hidden(r) || r == 0x2028 || r == 0x2029:
			return ' '
		}
		return r
	}, text)
	return `"` + strings.Join(strings.Fields(text), " ") + `"`
}

// short makes a short name from a label: violin1 from Violin I.
func short(label, other string, used map[string]bool) string {
	roman := map[string]string{"I": "1", "II": "2", "III": "3", "IV": "4", "V": "5", "VI": "6"}
	var b strings.Builder
	clean := func(text string) {
		for _, w := range strings.FieldsFunc(text, func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9')
		}) {
			if n := roman[w]; n != "" && b.Len() > 0 {
				w = n
			}
			if b.Len() == 0 {
				w = strings.TrimLeft(w, "0123456789")
				if w == "" {
					continue
				}
				if strings.ToUpper(w) == w {
					w = strings.ToLower(w)
				}
				w = strings.ToLower(w[:1]) + w[1:]
			} else {
				w = strings.ToUpper(w[:1]) + w[1:]
			}
			if b.Len()+len(w) > 24 {
				break
			}
			b.WriteString(w)
		}
	}
	if clean(label); b.Len() < 2 {
		b.Reset()
		clean(other)
	}
	name := b.String()
	if name == "" {
		name = "player"
	}
	free := func(n string) bool { return !used[n] && syntax.Taken(n) == "" && !syntax.IsLength(n) }
	for i := 1; ; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s%d", strings.TrimRight(name, "0123456789"), i)
		}
		if free(n) {
			used[n] = true
			return n
		}
	}
}

// ---- lengths ----

var lengths = []struct {
	name string
	is   rat
}{
	{"whole", timing.R(1, 1)}, {"half", timing.R(1, 2)}, {"quarter", timing.R(1, 4)},
	{"eighth", timing.R(1, 8)}, {"sixteenth", timing.R(1, 16)}, {"thirtysecond", timing.R(1, 32)},
}

// word is the length as Musica writes it, or "" if it is no plain one.
func word(l rat) string {
	for _, w := range lengths {
		for dots, m := range []rat{timing.R(1, 1), timing.R(3, 2), timing.R(7, 4)} {
			if w.is.Mul(m).Cmp(l) == 0 {
				return w.name + strings.Repeat(".", dots)
			}
		}
	}
	return ""
}

// count is the length in beats, for lengths without a word: 2.5 or 0.0625.
func count(l rat, beat int64) string {
	if l.Sign() <= 0 {
		return ""
	}
	if n := l.Times(beat); n.Den()&(n.Den()-1) == 0 && n.Den() <= 64 {
		return n.Decimal()
	}
	return ""
}

func say(l rat, beat int64) string {
	if w := word(l); w != "" {
		return w
	}
	return count(l, beat)
}

// even reports whether a place can be reached without a tuplet.
func even(at rat) bool { return at.Den()&(at.Den()-1) == 0 }

// fill puts rests into the gaps of a voice, up to the end of the measure.
func fill(items []*note, length rat) (out []*note) {
	var at rat
	rest := func(until rat) {
		for at.Less(until) {
			l := until.Sub(at)
			if next := timing.R(at.Times(4).Floor()+1, 4); !even(at) || !even(until) {
				if next.Less(until) { // the rest of a triplet
					l = next.Sub(at)
				}
			} else if word(l) == "" {
				for _, w := range lengths {
					if !l.Less(w.is) {
						l = w.is
						break
					}
				}
			}
			out = append(out, &note{at: at, length: l})
			at = at.Add(l)
		}
	}
	for _, n := range items {
		rest(n.at)
		out = append(out, n)
		at = n.at.Add(n.length)
	}
	rest(length)
	return out
}

func sameMarks(a, b *note) bool { return slices.Equal(a.marks, b.marks) }

// check removes what would be a mistake in Musica: ties that lead nowhere, and a last word that
// is never finished.
func (s *song) check() {
	for _, p := range s.parts {
		type last struct {
			n  *note
			at int // measure
		}
		open := map[string]last{} // by voice
		words := map[int]*note{}
		drop := func(l last) {
			l.n.tie = false
			s.tell("a tie leads to no note, so it is left out.", l.at+1)
		}
		for i, voices := range p.music {
			if i >= len(s.measures) {
				break
			}
			seen := map[string]bool{}
			for _, v := range voices {
				seen[v.name] = true
				before, tied := open[v.name]
				delete(open, v.name)
				var at rat
				for _, n := range v.items {
					if tied && (n.at.Cmp(at) != 0 || !n.tied || !shares(before.n, n)) {
						drop(before)
					} else if tied && before.n.open != nil && slices.ContainsFunc(before.n.pitches, func(q theory.Pitch) bool {
						return slices.Contains(n.pitches, q) && !slices.Contains(before.n.open, q)
					}) {
						s.tell("only some notes of this chord are tied. In Musica, a tie joins all notes that are the same.", i+1)
					}
					at = n.at.Add(n.length)
					if tied = n.tie; tied {
						before = last{n, i}
					}
					for verse := range n.words {
						words[verse] = n
					}
				}
				if tied {
					if at.Cmp(s.measures[i].length) == 0 {
						open[v.name] = before
					} else {
						drop(before)
					}
				}
			}
			for name, l := range open {
				if !seen[name] {
					drop(l)
					delete(open, name)
				}
			}
		}
		for _, l := range open {
			drop(l)
		}
		for verse, n := range words {
			n.words[verse] = strings.TrimRight(n.words[verse], "-")
		}
	}
}

func shares(a, b *note) bool {
	if a.drum != "" || b.drum != "" {
		return a.drum == b.drum
	}
	return slices.ContainsFunc(a.pitches, func(p theory.Pitch) bool { return slices.Contains(b.pitches, p) })
}
