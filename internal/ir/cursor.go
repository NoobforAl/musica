package ir

import (
	"sort"

	"musicalang/internal/timing"
)

// Event is a note, rest or loudness word at its exact place in written time.
type Event struct {
	At, Length Rat
	Voice      int
	Item       int       // index of the node in its voice
	Note       *Note     // nil for rests and loudness words
	Word       string    // for loudness words
	Syllable   *Syllable // first verse, if the note is sung
	Loud       string    // the loudness in force, set by Piece.Events
	Call       *Instance // the use of a pattern that it comes from, seen from the piece
}

// Walk calls fn for everything in n that sounds between from and to, in order. at is where
// n starts. It uses the stored lengths to jump over what lies outside, so a small range of
// a long repeat is quick. It stops when fn returns false.
func Walk(n Node, at, from, to Rat, fn func(Event) bool) bool {
	return walk(n, nil, at, timing.R(1, 1), from, to, fn)
}

func walk(n Node, call *Instance, at, scale, from, to Rat, fn func(Event) bool) bool {
	length := n.Length().Mul(scale)
	end := at.Add(length)
	if !at.Less(to) || (!from.Less(end) && (!length.IsZero() || at.Cmp(from) != 0)) {
		return true
	}
	switch n := n.(type) {
	case *Note:
		return fn(Event{At: at, Length: length, Note: n, Call: call})
	case *Rest:
		return fn(Event{At: at, Length: length})
	case *Dynamic:
		return fn(Event{At: at, Word: n.Word})
	case *Sequence:
		for _, c := range n.Items {
			if !walk(c, call, at, scale, from, to, fn) {
				return false
			}
			at = at.Add(c.Length().Mul(scale))
		}
	case *Parallel:
		for _, c := range n.Voices {
			if !walk(c, call, at, scale, from, to, fn) {
				return false
			}
		}
	case *Tuplet:
		return walk(n.Child, call, at, scale.Mul(n.Ratio), from, to, fn)
	case *Instance:
		if call == nil {
			call = n
		}
		return walk(n.Body, call, at, scale, from, to, fn)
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
			if !walk(n.Child, call, start, scale, from, to, fn) {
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
	loud := p.loudnessFor(player)
	i := sort.Search(len(cells), func(i int) bool {
		return from.Less(cells[i].Start.Add(cells[i].Voices[0].Length()))
	})
	for ; i < len(cells) && cells[i].Start.Less(to); i++ {
		c := cells[i]
		sung := c.syllables()
		for v, voice := range c.Voices {
			at := c.Start
			for k, item := range voice.Items {
				heard := 0
				ok := Walk(item, at, c.Start, c.Start.Add(voice.Length()), func(e Event) bool {
					e.Voice, e.Item = v, k
					if e.Note != nil {
						e.Syllable = sung[noteKey{v, k, heard}]
						heard++
						if e.Loud = e.Note.With; e.Loud == "" {
							e.Loud = level(loud, e.At)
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

// loudnessFor returns the levels that can cover a player, in order of their start.
func (p *Piece) loudnessFor(player string) []Loudness {
	var out []Loudness
	for _, l := range p.Loudness {
		if (l.Player == "" || l.Player == player) && !l.IsChange() {
			out = append(out, l)
		}
	}
	return out
}

// Level gives the loudness word in force for a player at a position, or "" if nothing was
// written, which means mf.
func (p *Piece) Level(player string) func(at Rat) string {
	sorted := p.loudnessFor(player)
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

// EndChanges lets each cresc and dim end where the next loudness word of its player begins.
// The list must be sorted. The same word again only continues the change before it, and of
// two different changes that begin together the later one counts.
func EndChanges(list []Loudness) []Loudness {
	open := map[string]int{} // by player: the change that has not ended yet, as an index of out
	out := make([]Loudness, 0, len(list))
	end := func(player string, at Rat) {
		if i, ok := open[player]; ok && out[i].From.Less(at) {
			if at.Less(out[i].To) {
				out[i].To = at
			}
			delete(open, player)
		}
	}
	for _, x := range list {
		if !x.IsChange() {
			if x.Player != "" {
				end(x.Player, x.From)
			} else {
				for player := range open {
					end(player, x.From)
				}
			}
			out = append(out, x)
			continue
		}
		if i, ok := open[x.Player]; ok && x.From.Less(out[i].To) {
			if out[i].Word == x.Word {
				if out[i].To.Less(x.To) {
					out[i].To = x.To
				}
				continue
			}
			if out[i].From.Cmp(x.From) == 0 {
				out[i] = x
				continue
			}
			out[i].To = x.From
		}
		open[x.Player] = len(out)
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
