package perform

import (
	"fmt"
	"sort"

	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

// presses are the times that the pedal of a player is down, in played time. It stays as it is
// where a repeat goes back, as a pianist would do, and goes up at the end of the piece.
func presses(p *ir.Piece, x *ir.Player, played []ir.Played, f *feel) (out []plan.Press, err error) {
	if !x.Plays().HasPedal() || len(played) == 0 {
		return nil, nil
	}
	words := map[int][]ir.PedalWord{} // by measure
	for _, w := range p.PedalWords(x.ID) {
		words[w.Measure] = append(words[w.Measure], w)
	}
	if len(words) == 0 {
		return nil, nil
	}
	var since *timing.Rat
	lift := func(at timing.Rat) {
		if since != nil && since.Less(at) {
			out = append(out, plan.Press{Down: *since, Up: at})
		}
		since = nil
	}
	count := 0
	for _, m := range played {
		if count += len(words[m.Measure]); count > maxNotes {
			return nil, fmt.Errorf("%s has more than %d words for the pedal, repeats included", p.Name, maxNotes)
		}
		for _, w := range words[m.Measure] {
			at := m.Start.Add(w.Into).Add(f.swung(w.At))
			lift(at)
			if !w.Up {
				since = &at
			}
		}
	}
	last := played[len(played)-1]
	lift(last.Start.Add(p.Timeline.Measures[last.Measure].Length))
	return out, nil
}

// ring lets notes sound on while the pedal is down. Only notes whose key goes up while it is down
// are changed, so a key that is still held when the pedal goes up keeps its note. A key that goes
// up just when the pedal changes belongs to what was before: its note ends there.
func ring(notes []plan.Note, pedal []plan.Press) []plan.Note {
	for i := range notes {
		n := &notes[i]
		n.Off = n.Until
		k := sort.Search(len(pedal), func(k int) bool { return n.Off.Less(pedal[k].Up) })
		if k < len(pedal) && pedal[k].Down.Less(n.Off) {
			n.Until = pedal[k].Up
		}
	}
	return notes
}
