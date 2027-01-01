package ir

import (
	"cmp"
	"slices"
	"sort"
)

// The words for the pedal that holds the notes of a piano. They stand between the notes of a
// line, but there is only one such pedal, so they are for all lines of the player.
const (
	PedalDown = "pedal" // also if it is down already: then it goes up and down again
	PedalUp   = "pedal up"
)

// IsPedal reports whether this word is for the pedal, and not loudness.
func (n *Dynamic) IsPedal() bool { return n.Word == PedalDown || n.Word == PedalUp }

// PedalWord is a word for the pedal at its place.
type PedalWord struct {
	Up      bool
	Line    int
	Measure int // index into Measures; a word after the last note of a measure still belongs to it
	Into    Rat // from the start of this measure
	At      Rat // in written time
	Origin  Origin
}

// PedalWords lists the words for the pedal of a player in written order. Of those at one place
// in the same line, the last one counts.
func (p *Piece) PedalWords(player string) []PedalWord {
	var out []PedalWord
	measures := p.Timeline.Measures
	for _, c := range p.byPlayer[player] {
		last := c.Measure + max(c.Covers, 1) - 1
		c.words(func(word *Dynamic, line int, at Rat) {
			if !word.IsPedal() {
				return
			}
			at = c.Start.Add(at)
			m := min(p.At(at), last)
			out = append(out, PedalWord{word.Word == PedalUp, line, m, at.Sub(measures[m].Start), at, word.Origin})
		})
	}
	slices.SortStableFunc(out, func(a, b PedalWord) int {
		return cmp.Or(cmp.Compare(a.Measure, b.Measure), a.Into.Cmp(b.Into))
	})
	return out
}

// PedalHolds tells whether the pedal still holds notes from before a written position. If it is
// pressed again just there, it does not.
func (p *Piece) PedalHolds(player string) func(at Rat) bool {
	words := p.PedalWords(player)
	return func(at Rat) bool {
		i := sort.Search(len(words), func(i int) bool { return at.Less(words[i].At) }) - 1
		return i >= 0 && words[i].At.Less(at) && !words[i].Up
	}
}
