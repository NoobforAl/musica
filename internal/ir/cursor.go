package ir

import (
	"slices"
	"sort"

	"musicalang/internal/timing"
)

// Event is a note, rest, or a word such as cresc or pedal, at its exact place in written time.
type Event struct {
	At, Length Rat
	Voice      int
	Line       int       // like Voice, but lines inside a pattern have numbers of their own
	Item       int       // index of the node in its voice
	Note       *Note     // nil for rests and words
	Word       string    // for loudness and the pedal
	Syllable   *Syllable // first verse, if the note is sung
	Loud       string    // the loudness in force, set by Piece.Events
	word       *Dynamic
	Call       *Instance // the use of a pattern that it comes from, seen from the piece
}

// Walk calls fn for everything in n that sounds between from and to, in order. at is where
// n starts. It uses the stored lengths to jump over what lies outside, so a small range of
// a long repeat is quick. It stops when fn returns false.
func Walk(n Node, at, from, to Rat, fn func(Event) bool) bool {
	return walk(n, spot{free: 1}, at, timing.R(1, 1), from, to, fn)
}

// spot is what a node takes from around it: the use of a pattern, its line, and the first
// number that is free for other lines.
type spot struct {
	call       *Instance
	line, free int
}

func walk(n Node, in spot, at, scale, from, to Rat, fn func(Event) bool) bool {
	length := n.Length().Mul(scale)
	end := at.Add(length)
	if !at.Less(to) || (!from.Less(end) && (!length.IsZero() || at.Cmp(from) != 0)) {
		return true
	}
	switch n := n.(type) {
	case *Note:
		return fn(Event{At: at, Length: length, Note: n, Call: in.call, Line: in.line})
	case *Rest:
		return fn(Event{At: at, Length: length, Line: in.line})
	case *Dynamic:
		return fn(Event{At: at, Word: n.Word, Line: in.line, word: n})
	case *Sequence:
		for _, c := range n.Items {
			if !walk(c, in, at, scale, from, to, fn) {
				return false
			}
			at = at.Add(c.Length().Mul(scale))
		}
	case *Parallel:
		return n.Branches(in.line, in.free, func(c Node, line, free int) bool {
			return walk(c, spot{in.call, line, free}, at, scale, from, to, fn)
		})
	case *Tuplet:
		return walk(n.Child, in, at, scale.Mul(n.Ratio), from, to, fn)
	case *Instance:
		if in.call == nil {
			in.call = n
		}
		return walk(n.Body, in, at, scale, from, to, fn)
	case *Repeat:
		one := n.Child.Length().Mul(scale)
		k := int64(0)
		if at.Less(from) && !one.IsZero() {
			k = from.Sub(at).Div(one).Floor()
		}
		for ; k < n.Times; k++ {
			start := at.Add(one.Times(k))
			if !start.Less(to) {
				break
			}
			if !walk(n.Child, in, start, scale, from, to, fn) {
				return false
			}
		}
	}
	return true
}

// Player returns a player by its ID, or nil.
func (p *Piece) Player(id string) *Player {
	for _, x := range p.Players {
		if x.ID == id {
			return x
		}
	}
	return nil
}

// Seal puts the cells in order and prepares the piece for reading. The compiler and the
// importers call it once, when the piece is complete.
func (p *Piece) Seal() {
	place := map[string]int{}
	for i, x := range p.Players {
		place[x.ID] = i
	}
	sort.SliceStable(p.Cells, func(i, j int) bool {
		a, b := p.Cells[i], p.Cells[j]
		if a.Measure != b.Measure {
			return a.Measure < b.Measure
		}
		return place[a.Player] < place[b.Player]
	})
	p.byPlayer = map[string][]*Cell{}
	for _, c := range p.Cells {
		c.Start = p.Timeline.Measures[c.Measure].Start
		p.byPlayer[c.Player] = append(p.byPlayer[c.Player], c)
	}
}

// CellsOf returns a player's cells in order.
func (p *Piece) CellsOf(player string) []*Cell { return p.byPlayer[player] }

// End is the end of the written music.
func (p *Piece) End() Rat {
	if n := len(p.Timeline.Measures); n > 0 {
		return p.Timeline.Measures[n-1].End()
	}
	return Rat{}
}

// At is the index of the written measure at a position.
func (p *Piece) At(at Rat) int {
	t := p.Timeline.Measures
	return sort.Search(len(t), func(i int) bool { return at.Less(t[i].Start) }) - 1
}

// Events calls fn for what a player has between two written positions: cell by cell, and
// voice by voice in each cell. Notes carry their loudness and syllable.
func (p *Piece) Events(player string, from, to Rat, fn func(Event) bool) {
	cells := p.byPlayer[player]
	loud := p.levels(player)
	i := sort.Search(len(cells), func(i int) bool {
		return from.Less(cells[i].Start.Add(cells[i].Voices[0].Length()))
	})
	for ; i < len(cells) && cells[i].Start.Less(to); i++ {
		c := cells[i]
		sung := c.syllables()
		for v, voice := range c.Voices {
			at, in := c.Start, spot{line: v, free: c.Free(v)}
			for k, item := range voice.Items {
				heard := 0
				ok := walk(item, in, at, timing.R(1, 1), c.Start, c.Start.Add(voice.Length()), func(e Event) bool {
					e.Voice, e.Item = v, k
					if e.Note != nil {
						e.Syllable = sung[noteKey{v, k, heard}]
						heard++
						if e.Loud = e.Note.With; e.Loud == "" {
							e.Loud = level(loud(e.Line), e.At)
						}
					}
					if !e.At.Less(to) || !from.Less(e.At.Add(e.Length)) && (!e.Length.IsZero() || e.At.Cmp(from) != 0) {
						return true
					}
					return fn(e)
				})
				if !ok {
					return
				}
				at = at.Add(item.Length())
			}
		}
	}
}

type noteKey struct{ voice, item, heard int }

// syllables gives each sung note of the first verse its syllable.
func (c *Cell) syllables() map[noteKey]*Syllable {
	if len(c.Words) == 0 {
		return nil
	}
	out := map[noteKey]*Syllable{}
	for w := range c.Words {
		words := &c.Words[w]
		if words.Verse != 1 {
			continue
		}
		next, tied := 0, words.Continues
		for k := words.From; k < words.To; k++ {
			heard := 0
			Walk(c.Voices[words.Voice].Items[k], Rat{}, Rat{}, c.Voices[words.Voice].Length(), func(e Event) bool {
				if e.Note != nil {
					if !tied && next < len(words.Syllables) {
						out[noteKey{words.Voice, k, heard}] = &words.Syllables[next]
						next++
					}
					tied = e.Note.Tie
					heard++
				}
				return true
			})
		}
	}
	return out
}

// LoudnessWords calls fn for each loudness word in the notes of a cell, with its line and its place
// in the cell. A word at the very end counts for what comes after the cell.
func (c *Cell) LoudnessWords(fn func(word *Dynamic, line int, at Rat)) {
	c.words(func(word *Dynamic, line int, at Rat) {
		if !word.IsPedal() {
			fn(word, line, at)
		}
	})
}

// words calls fn for each word between the notes of a cell.
func (c *Cell) words(fn func(word *Dynamic, line int, at Rat)) {
	for v, voice := range c.Voices {
		walk(voice, spot{line: v, free: c.Free(v)}, Rat{}, timing.R(1, 1), Rat{}, voice.Length().Add(timing.R(1, 1)), func(e Event) bool {
			if e.Word != "" {
				fn(e.word, e.Line, e.At)
			}
			return true
		})
	}
}

// LoudnessFor lists the loudness that reaches one line of a player, in order of its start. The
// words of the top line are for all lines.
func (p *Piece) LoudnessFor(player string, line int) []Loudness {
	var out []Loudness
	own := false
	for _, l := range p.Loudness {
		own = own || l.Line > 0 && l.Player == player
		if (l.Player == "" || l.Player == player) && (l.Line == 0 || l.Line == line) {
			out = append(out, l)
		}
	}
	if own { // a word of this line also ends a change that is for all of them
		return endChanges(out, nil, func(Loudness) lineOf { return lineOf{} })
	}
	return out
}

// LoudnessOfLines counts what ByLine can take from LoudnessFor, for players whose lines have words
// of their own.
func (p *Piece) LoudnessOfLines() int {
	all, words, lines := 0, map[string]int{}, map[lineOf]bool{}
	for _, l := range p.Loudness {
		if words[l.Player]++; l.Line > 0 {
			lines[lineOf{l.Player, l.Line}] = true
			lines[lineOf{l.Player, 0}] = true // all the others
		}
	}
	for l := range lines {
		all += words[l.player] + words[""]
	}
	return all
}

// OwnLines reports whether a line of a player has loudness of its own.
func (p *Piece) OwnLines(player string) bool {
	return slices.ContainsFunc(p.Loudness, func(l Loudness) bool { return l.Line > 0 && l.Player == player })
}

// ByLine gives something for each line of a player, and works it out only once. All lines without
// loudness of their own share what is for line 0, because there may be very many of them.
func ByLine[T any](p *Piece, player string, get func(line int) T) func(line int) T {
	own, done := map[int]bool{}, map[int]T{}
	for _, l := range p.Loudness {
		if l.Player == player {
			own[l.Line] = true
		}
	}
	return func(line int) T {
		if !own[line] {
			line = 0
		}
		x, ok := done[line]
		if !ok {
			x = get(line)
			done[line] = x
		}
		return x
	}
}

// levels gives the loudness of each line without cresc and dim.
func (p *Piece) levels(player string) func(line int) []Loudness {
	return ByLine(p, player, func(line int) []Loudness {
		return slices.DeleteFunc(p.LoudnessFor(player, line), Loudness.IsChange)
	})
}

// Level gives the loudness word in force for a line of a player at a position, or "" if nothing
// was written, which means mf.
func (p *Piece) Level(player string, line int) func(at Rat) string {
	sorted := p.levels(player)(line)
	return func(at Rat) string {
		i := sort.Search(len(sorted), func(i int) bool { return at.Less(sorted[i].From) })
		for i--; i >= 0; i-- {
			if at.Less(sorted[i].To) {
				return sorted[i].Word
			}
		}
		return ""
	}
}

// level finds the loudness at a position: the one that started last wins, then the
// narrower one. Without any it is mf.
func level(sorted []Loudness, at Rat) string {
	i := sort.Search(len(sorted), func(i int) bool { return at.Less(sorted[i].From) })
	for i--; i >= 0; i-- {
		if at.Less(sorted[i].To) {
			return sorted[i].Word
		}
	}
	return "mf"
}

// SortLoudness puts loudness in the order that Events needs.
func SortLoudness(l []Loudness) {
	sort.SliceStable(l, func(i, j int) bool {
		if c := l[i].From.Cmp(l[j].From); c != 0 {
			return c < 0
		}
		return l[i].Narrow < l[j].Narrow
	})
}

// IsChange reports whether this is cresc or dim, not a level.
func (l Loudness) IsChange() bool { return l.Word == "cresc" || l.Word == "dim" }

// lineOf is one line of a player, or all of them if line is 0.
type lineOf struct {
	player string
	line   int
}

// EndChanges lets each cresc and dim end where the next loudness word that reaches all of it
// begins. The list must be sorted. The same word again only continues the change before it, and
// of two different changes that begin together the later one counts.
//
// If a player has lines with loudness of their own, the same word stays twice: in one of the
// lines, something can stand between them. LoudnessFor joins them for each line.
func EndChanges(list []Loudness) []Loudness {
	twice := map[string]bool{}
	for _, l := range list {
		if l.Line > 0 {
			twice[l.Player] = true
		}
	}
	return endChanges(list, twice, func(l Loudness) lineOf { return lineOf{l.Player, l.Line} })
}

func endChanges(list []Loudness, twice map[string]bool, of func(Loudness) lineOf) []Loudness {
	open := map[lineOf][]int{} // the changes that have not ended yet, as indexes of out
	out := make([]Loudness, 0, len(list))
	for _, x := range list {
		who := of(x)
		if !x.IsChange() {
			for k, all := range open {
				if (who.player == "" || who.player == k.player) && (who.line == 0 || who.line == k.line) {
					open[k] = slices.DeleteFunc(all, func(i int) bool {
						ends := out[i].From.Less(x.From)
						if ends && x.From.Less(out[i].To) {
							out[i].To = x.From
						}
						return ends
					})
				}
			}
			out = append(out, x)
			continue
		}
		if all := open[who]; len(all) > 0 && x.From.Less(out[all[len(all)-1]].To) {
			i := all[len(all)-1]
			switch {
			case out[i].Word == x.Word && !twice[x.Player]:
				if out[i].To.Less(x.To) {
					out[i].To = x.To
				}
				continue
			case out[i].Word == x.Word:
				open[who] = append(all, len(out))
				out = append(out, x)
				continue
			case out[i].From.Cmp(x.From) == 0:
				out[i] = x
				continue
			}
			for _, i := range all {
				out[i].To = x.From
			}
		}
		open[who] = append(open[who][:0], len(out))
		out = append(out, x)
	}
	return out
}

// Played is a measure in the order of playing.
type Played struct {
	Measure int // index into Measures
	Start   Rat // in played time
}

// MaxPlayed is the most measures a piece may play.
const MaxPlayed = 100_000

// Play lists the measures in the order they are played, with every repeat. It reports
// false if there are more than MaxPlayed, or if repeats go round more often than that.
func (t *Timeline) Play() ([]Played, bool) {
	var out []Played
	var at Rat
	times := 0 // a repeat can also play nothing, many times
	var run func([]Flow) bool
	run = func(flow []Flow) bool {
		for _, f := range flow {
			if f.Count == 0 {
				for i := f.From; i < f.To; i++ {
					if len(out) >= MaxPlayed {
						return false
					}
					out = append(out, Played{i, at})
					at = at.Add(t.Measures[i].Length)
				}
				continue
			}
			for k := 1; k <= f.Count && f.From < f.To; k++ {
				if times++; times > MaxPlayed {
					return false
				}
				if !run(f.Body) {
					return false
				}
				last := -1
				for i, e := range f.Ending {
					if e.Number <= k {
						last = i
					}
				}
				if last >= 0 && !run(f.Ending[last].Body) {
					return false
				}
			}
		}
		return true
	}
	ok := run(t.Flow)
	return out, ok
}

// TempoMap gives the time of every played position. Each repeat starts with the tempo that
// is written where it begins.
func (t *Timeline) TempoMap(played []Played) *timing.TempoMap {
	m := &timing.TempoMap{}
	last := timing.R(120, 1)
	if len(t.Tempos) == 0 || (Rat{}).Less(t.Tempos[0].At) {
		m.Add(Rat{}, Rat{}, last, last)
	}
	for _, p := range played {
		w := t.Measures[p.Measure]
		i := sort.Search(len(t.Tempos), func(i int) bool { return w.Start.Less(t.Tempos[i].At) }) - 1
		// The tempo in force at the start of the measure, then those inside it.
		now := timing.R(120, 1)
		if i >= 0 {
			x := &t.Tempos[i]
			now = x.To
			if x.At.Cmp(w.Start) == 0 || w.Start.Less(x.End()) {
				// A gradual change may last many measures, and a repeat may begin inside it.
				// So each measure plays its own part of it.
				end := x.End()
				if w.End().Less(end) {
					end = w.End()
				}
				last = x.Value(end)
				m.Add(p.Start, end.Sub(w.Start), x.Value(w.Start), last)
				continue
			}
		}
		if now.Cmp(last) != 0 {
			m.Add(p.Start, Rat{}, now, now)
			last = now
		}
	}
	return m
}
