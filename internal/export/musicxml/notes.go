package musicxml

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

type rat = timing.Rat

// tuplet is one group of notes in the time of others: 3 in the time of 2.
type tuplet struct{ ratio rat }

// leaf is a note or rest as the composer wrote it. It can cross bar lines.
type leaf struct {
	at, length rat
	scale      rat
	tuplets    []*tuplet
	note       *ir.Note // nil for a rest
	line       string   // of the lines that sound together inside a pattern: "" is the first
	own        int      // its line, as ir.Event counts them
	voice      int
	item       int
	in, out    []bool // for each pitch: tied to the note before, and to the next one
	words      []*syllable
	slur       string // start, stop or stopstart
}

func (l *leaf) end() rat { return l.at.Add(l.length) }

type syllable struct {
	verse int
	ir.Syllable
	long bool // it goes on under the next notes
}

// sign is one printed note or rest: a leaf, or a part of one that is tied to the rest of it.
type sign struct {
	*leaf
	at, length  rat // at counts from the start of the measure
	scale       rat // the length is that of the sign times scale
	kind        string
	flags, dots int
	first, last bool // of its leaf
	begin, stop []int
	accidental  []string
	beams       []string
	whole       bool // a rest for the whole measure
}

// leaves lists what a player plays, in written time.
func leaves(p *ir.Piece, player string) (out []*leaf) {
	held := map[int]*syllable{} // the last syllable of each verse
	for _, c := range p.CellsOf(player) {
		for v, voice := range c.Voices {
			at := c.Start
			var own []*leaf
			for k, item := range voice.Items {
				flatten(item, at, timing.R(1, 1), nil, "", v, c.Free(v), func(l *leaf) {
					l.voice, l.item = v, k
					own = append(own, l)
				})
				at = at.Add(item.Length())
			}
			for w := range c.Words {
				if c.Words[w].Voice == v {
					sing(own, &c.Words[w], held)
				}
			}
			out = append(out, own...)
		}
	}
	apart(out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Less(out[j].at) })
	tie(out)
	slurs(out, func(l *leaf) int { return p.At(l.at) })
	spoken(out)
	return out
}

// apart gives lines that sound together inside a pattern a voice of their own, after those
// of the measures.
func apart(list []*leaf) {
	type strand struct {
		voice int
		line  string
	}
	next := 0
	for _, l := range list {
		next = max(next, l.voice+1)
	}
	voices := map[strand]int{}
	for _, l := range list {
		if l.line == "" {
			continue
		}
		s := strand{l.voice, l.line}
		if _, ok := voices[s]; !ok {
			voices[s] = next
			next++
		}
		l.voice = voices[s]
	}
}

func flatten(n ir.Node, at, scale rat, groups []*tuplet, line string, own, free int, add func(*leaf)) {
	switch n := n.(type) {
	case *ir.Note:
		add(&leaf{at: at, length: n.Dur.Mul(scale), scale: scale, tuplets: groups, line: line, own: own, note: n, in: make([]bool, len(n.Pitches)), out: make([]bool, len(n.Pitches))})
	case *ir.Rest:
		add(&leaf{at: at, length: n.Dur.Mul(scale), scale: scale, tuplets: groups, line: line, own: own})
	case *ir.Sequence:
		for _, c := range n.Items {
			flatten(c, at, scale, groups, line, own, free, add)
			at = at.Add(c.Length().Mul(scale))
		}
	case *ir.Parallel:
		i := 0
		n.Branches(own, free, func(c ir.Node, own, free int) bool {
			path := line
			if i > 0 {
				path += fmt.Sprint(".", i)
			}
			i++
			flatten(c, at, scale, groups, path, own, free, add)
			return true
		})
	case *ir.Tuplet:
		if one := near(n.Ratio); one.Cmp(timing.R(1, 1)) != 0 {
			groups = append(slices.Clone(groups), &tuplet{one})
		}
		flatten(n.Child, at, scale.Mul(n.Ratio), groups, line, own, free, add)
	case *ir.Instance:
		flatten(n.Body, at, scale, groups, line, own, free, add)
	case *ir.Repeat:
		for range n.Times {
			flatten(n.Child, at, scale, groups, line, own, free, add)
			at = at.Add(n.Child.Length().Mul(scale))
		}
	}
}

// near brings a ratio between 1/2 and 1 by halving or doubling, which changes the kind of
// note but not the sound. Musicians write 3 eighths in the time of 2, not in that of 1.
func near(r rat) rat {
	for timing.R(1, 1).Less(r) {
		r = r.Mul(timing.R(1, 2))
	}
	for !timing.R(1, 2).Less(r) {
		r = r.Times(2)
	}
	return r
}

// sing gives the notes of a line their syllables. It counts as ir.Piece.Events does.
func sing(notes []*leaf, w *ir.Words, held map[int]*syllable) {
	next, tied := 0, w.Continues
	for _, l := range notes {
		if l.note == nil || l.item < w.From || l.item >= w.To {
			continue
		}
		if !tied && next < len(w.Syllables) {
			s := w.Syllables[next]
			next++
			if s.Kind == "hold" {
				if last := held[w.Verse]; last != nil {
					last.long = true
				}
			} else {
				held[w.Verse] = &syllable{verse: w.Verse, Syllable: s}
				l.words = append(l.words, held[w.Verse])
			}
		}
		tied = l.note.Tie
	}
}

// spoken takes the text that is written right after a note: A4 "Ha-".
func spoken(list []*leaf) {
	open := false
	for _, l := range list {
		if l.note == nil || l.note.Text == "" || l.words != nil {
			continue
		}
		text, more := strings.CutSuffix(l.note.Text, "-")
		kind := "single"
		switch {
		case open && more:
			kind = "middle"
		case open:
			kind = "end"
		case more:
			kind = "begin"
		}
		open = more
		l.words = []*syllable{{verse: 1, Syllable: ir.Syllable{Text: text, Kind: kind}}}
	}
}

// tie finds the note that each tie leads to.
func tie(list []*leaf) {
	starts := map[string][]*leaf{}
	for _, l := range list {
		if l.note != nil {
			starts[l.at.String()] = append(starts[l.at.String()], l)
		}
	}
	for _, l := range list {
		if l.note == nil || !l.note.Tie {
			continue
		}
		for i, p := range l.note.Pitches {
			for _, next := range starts[l.end().String()] {
				if k := slices.Index(next.note.Pitches, p); next.voice == l.voice && k >= 0 && !next.in[k] {
					l.out[i], next.in[k] = true, true
					break
				}
			}
		}
	}
	for _, l := range list { // then into other lines
		if l.note == nil || !l.note.Tie {
			continue
		}
		for i, p := range l.note.Pitches {
			for _, next := range starts[l.end().String()] {
				if k := slices.Index(next.note.Pitches, p); !l.out[i] && k >= 0 && !next.in[k] {
					l.out[i], next.in[k] = true, true
				}
			}
		}
	}
}

// longest is how many measures one slur may touch. Longer ones are cut at the bar lines,
// because nobody can read a line over a whole page.
const longest = 4

// slurs draws a line over notes that are played legato.
func slurs(list []*leaf, measure func(*leaf) int) {
	voices := map[int][]*leaf{}
	for _, l := range list {
		voices[l.voice] = append(voices[l.voice], l)
	}
	smooth := func(l *leaf) bool { return l.note != nil && slices.Contains(l.note.Marks, "legato") }
	for _, v := range voices {
		for i := 0; i < len(v); i++ {
			if !smooth(v[i]) {
				continue
			}
			k := i
			for k+1 < len(v) && smooth(v[k+1]) && v[k].end().Cmp(v[k+1].at) == 0 {
				k++
			}
			if k+1 < len(v) && v[k+1].note != nil && v[k].end().Cmp(v[k+1].at) == 0 {
				k++ // the last legato note lasts until the next one, so the line ends there
			}
			first := i
			if measure(v[k])-measure(v[i]) >= longest {
				for n := i + 1; n < k; n++ {
					if measure(v[n]) != measure(v[n-1]) {
						v[first].slur += "start"
						v[n].slur = "stop" // and the next slur starts at the same note
						first = n
					}
				}
			}
			if k > first {
				v[first].slur += "start"
				v[k].slur = "stop"
			}
			i = k
		}
	}
}

var kinds = []string{"breve", "whole", "half", "quarter", "eighth", "16th", "32nd", "64th", "128th", "256th", "512th", "1024th"}

type written struct {
	kind        string
	flags, dots int
	length      rat // without the tuplet
}

// spell finds the signs for a length. scale is that of its tuplets, and changes if the length
// needs a tuplet of its own, such as a tenth of a whole note.
func spell(length, scale rat) (rat, []written, error) {
	scale = near(scale)
	size := length.Div(scale)
	odd := size.Den()
	for odd%2 == 0 {
		odd /= 2
	}
	if odd > 1 {
		below := int64(1)
		for below*2 < odd {
			below *= 2
		}
		scale = near(scale.Mul(timing.R(below, odd)))
		size = length.Div(scale)
	}
	var out []written
	for !size.IsZero() {
		best := written{}
		value := timing.R(2, 1)
		for i, k := range kinds {
			for dots := 2; dots >= 0; dots-- {
				full := value.Mul(timing.R(int64(2<<dots)-1, int64(1)<<dots))
				if best.kind == "" && !size.Less(full) {
					best = written{k, max(0, i-3), dots, full}
				}
			}
			value = value.Mul(timing.R(1, 2))
		}
		if best.kind == "" || len(out) > 40 {
			return scale, nil, errors.New("a note is too short to print")
		}
		out = append(out, best)
		size = size.Sub(best.length)
	}
	return scale, out, nil
}

// signs cuts the leaves at the bar lines and into lengths that can be printed. The result is
// by measure and then by voice.
func signs(p *ir.Piece, list []*leaf) ([][][]*sign, error) {
	measures := p.Timeline.Measures
	out := make([][][]*sign, len(measures))
	for _, l := range list {
		at := l.at
		for m := p.At(l.at); at.Less(l.end()) && m < len(measures); m++ {
			till := l.end()
			if e := measures[m].End(); e.Less(till) {
				till = e
			}
			for len(out[m]) <= l.voice {
				out[m] = append(out[m], nil)
			}
			voice := &out[m][l.voice]
			from := at.Sub(measures[m].Start)
			if l.note == nil && from.IsZero() && till.Cmp(measures[m].End()) == 0 {
				*voice = append(*voice, &sign{leaf: l, at: from, length: measures[m].Length, scale: timing.R(1, 1), whole: true})
				at = till
				continue
			}
			scale, parts, err := spell(till.Sub(at), l.scale)
			if err != nil {
				return nil, err
			}
			for _, w := range parts {
				length := w.length.Mul(scale)
				*voice = append(*voice, &sign{
					leaf: l, at: at.Sub(measures[m].Start), length: length, scale: scale, kind: w.kind, flags: w.flags, dots: w.dots,
					first: at.Cmp(l.at) == 0, last: at.Add(length).Cmp(l.end()) == 0,
				})
				at = at.Add(length)
			}
		}
	}
	for m := range out {
		kept := out[m][:0]
		for _, v := range out[m] {
			if len(v) > 0 {
				brackets(v)
				kept = append(kept, v)
			}
		}
		out[m] = kept
	}
	return out, nil
}

// brackets marks where the tuplets of a voice begin and end in a measure.
func brackets(v []*sign) {
	for i, s := range v {
		for level, t := range s.tuplets {
			has := func(k int) bool {
				return k >= 0 && k < len(v) && slices.Contains(v[k].tuplets, t)
			}
			before, after := has(i-1), has(i+1)
			if !before && after {
				s.begin = append(s.begin, level)
			}
			if before && !after {
				s.stop = append(s.stop, level)
			}
		}
	}
}

// beats lists where the groups of a measure end, for beams.
func beats(m ir.Measure) (out []rat) {
	unit := timing.R(1, m.Meter.Unit)
	var groups []int64
	switch b := m.Meter.Beats; {
	case m.Meter.Unit >= 8 && b%3 == 0:
		for range b / 3 {
			groups = append(groups, 3)
		}
	case m.Meter.Unit >= 8 && b == 5:
		groups = []int64{3, 2}
	case m.Meter.Unit >= 8:
		for ; b > 3; b -= 2 {
			groups = append(groups, 2)
		}
		groups = append(groups, b)
	default:
		for range b {
			groups = append(groups, 1)
		}
	}
	var at rat
	if m.Start.IsZero() { // a pickup is the end of a measure
		at = m.Length.Sub(m.Meter.Length())
	}
	for _, g := range groups {
		at = at.Add(unit.Times(g))
		if at.Sign() > 0 {
			out = append(out, at)
		}
	}
	return out
}

// beam joins eighths and shorter notes inside a beat.
func beam(v []*sign, m ir.Measure) {
	ends := beats(m)
	group := func(at rat) int {
		return sort.Search(len(ends), func(i int) bool { return at.Less(ends[i]) })
	}
	if m.Meter == (timing.Meter{Beats: 4, Unit: 4}) && m.Length == m.Meter.Length() {
		group = halves(v, group)
	}
	for i := 0; i < len(v); {
		k := i
		for k < len(v) && v[k].note != nil && v[k].flags > 0 && group(v[k].at) == group(v[i].at) {
			k++
		}
		if k == i {
			i++
			continue
		}
		if k-i > 1 {
			join(v[i:k])
		}
		i = k
	}
}

// halves puts the four eighths of half a 4/4 measure under one beam.
func halves(v []*sign, group func(rat) int) func(rat) int {
	plain := [2]bool{true, true}
	count := [2]int{}
	for _, s := range v {
		h := 0
		if !s.at.Less(timing.R(1, 2)) {
			h = 1
		}
		count[h]++
		if s.note == nil || s.kind != "eighth" || s.dots > 0 || s.length.Cmp(timing.R(1, 8)) != 0 {
			plain[h] = false
		}
	}
	return func(at rat) int {
		g := group(at)
		if h := g / 2; h < 2 && plain[h] && count[h] == 4 {
			return h * 2
		}
		return g
	}
}

func join(g []*sign) {
	for i, s := range g {
		for level := 1; level <= s.flags; level++ {
			left, right := i > 0 && g[i-1].flags >= level, i+1 < len(g) && g[i+1].flags >= level
			word := "forward hook"
			switch {
			case left && right:
				word = "continue"
			case left:
				word = "end"
			case right:
				word = "begin"
			case i > 0:
				word = "backward hook"
			}
			s.beams = append(s.beams, word)
		}
	}
}

var alters = map[int]string{0: "natural", 1: "sharp", -1: "flat", 2: "double-sharp", -2: "flat-flat"}

const sharps = "FCGDAEB"

// inKey is how a key changes a step from 0 (C) to 6.
func inKey(fifths, step int) int {
	letter := "CDEFGAB"[step]
	for i := range min(7, max(fifths, -fifths)) {
		if fifths > 0 && sharps[i] == letter {
			return 1
		}
		if fifths < 0 && sharps[6-i] == letter {
			return -1
		}
	}
	return 0
}

// accidentals decides which sharps, flats and naturals are printed on one staff in a measure.
func accidentals(list []*sign, fifths int, printed func(theory.Pitch) theory.Pitch) {
	list = slices.Clone(list)
	sort.SliceStable(list, func(i, j int) bool { return list[i].at.Less(list[j].at) })
	now := map[[2]int]int{}
	for _, s := range list {
		if s.note == nil {
			continue
		}
		s.accidental = make([]string, len(s.note.Pitches))
		for i, p := range s.note.Pitches {
			p = printed(p)
			key := [2]int{p.Step, p.Octave}
			was, ok := now[key]
			if !ok {
				was = inKey(fifths, p.Step)
			}
			if !s.first || s.in[i] {
				continue // the sign before the tie still counts
			}
			if p.Alter != was {
				s.accidental[i] = alters[p.Alter]
			}
			now[key] = p.Alter
		}
	}
}
