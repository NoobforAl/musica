package ir

import (
	"cmp"
	"slices"
	"sort"

	"musicalang/internal/timing"
)

// How players slow down, in percent of the tempo. These places and sizes come from 1036
// performances of 234 piano pieces, made a little milder: see docs/spec/playing.md.
const breath = 95 // in the beat before a long note or a silence, and in the silence

var ending = []int64{97, 90, 78} // in the last beats before the last note, which keeps the last one

// slower is a range where the tempo is lower.
type slower struct {
	from, to Rat
	percent  int64
}

// beatAt is the length of a beat at a written position. In 6/8 it has three eighths.
func (t *Timeline) beatAt(at Rat) Rat {
	i := max(0, sort.Search(len(t.Measures), func(i int) bool { return at.Less(t.Measures[i].Start) })-1)
	m := t.Measures[i].Meter
	if m.Unit >= 8 && m.Beats%3 == 0 {
		return timing.R(3, m.Unit)
	}
	return timing.R(1, m.Unit)
}

type span struct {
	at, end Rat
	key     int
}

// breaths finds where players take a little time, in written positions: at a silence of
// everyone, and before a long note of the melody.
func (p *Piece) breaths() []slower {
	var notes []span
	for _, x := range p.Players {
		p.Events(x.ID, Rat{}, p.End(), func(e Event) bool {
			if e.Note != nil && len(e.Note.Pitches) > 0 {
				top := 0
				for _, n := range e.Note.Pitches {
					top = max(top, n.MIDI())
				}
				notes = append(notes, span{e.At, e.At.Add(e.Length), top})
			}
			return true
		})
	}
	slices.SortStableFunc(notes, func(a, b span) int { return cmp.Or(a.at.Cmp(b.at), b.key-a.key) })
	var out []slower
	var until Rat
	var melody []span
	for i, n := range notes {
		if beat := p.Timeline.beatAt(until); i > 0 && n.at.Sub(until).Cmp(beat.Mul(timing.R(1, 2))) >= 0 {
			to := until.Add(beat)
			if n.at.Less(to) {
				to = n.at
			}
			out = append(out, slower{until.Sub(beat), to, breath})
		}
		if until.Less(n.end) {
			until = n.end
		}
		// The melody is the highest note, and not one below a note that still sounds.
		if k := len(melody) - 1; k < 0 || melody[k].at.Less(n.at) && (melody[k].end.Cmp(n.at) <= 0 || n.key >= melody[k].key) {
			melody = append(melody, n)
		}
	}
	for i := 1; i+1 < len(melody); i++ {
		length := func(i int) Rat { return melody[i+1].at.Sub(melody[i].at) }
		beat := p.Timeline.beatAt(melody[i].at)
		if length(i).Less(beat.Times(2)) {
			continue
		}
		var near []Rat
		for k := max(0, i-8); k < min(len(melody)-1, i+9); k++ {
			near = append(near, length(k))
		}
		slices.SortFunc(near, Rat.Cmp)
		if length(i).Cmp(near[len(near)/2].Times(3)) >= 0 {
			out = append(out, slower{melody[i].at.Sub(beat), melody[i].at, breath})
		}
	}
	slices.SortStableFunc(out, func(a, b slower) int { return a.from.Cmp(b.from) })
	// One after the other, without going over each other.
	var all, whole Rat
	kept := out[:0]
	for _, s := range out {
		if n := len(kept); n > 0 && s.from.Less(kept[n-1].to) {
			s.from = kept[n-1].to
		}
		if s.from.Less(Rat{}) {
			s.from = Rat{}
		}
		if s.from.Less(s.to) {
			kept = append(kept, s)
			all = all.Add(s.to.Sub(s.from))
		}
	}
	// What happens all the time is a rhythm, and not a breath.
	if whole = p.End(); whole.Less(all.Times(6)) {
		return nil
	}
	return kept
}

// Breathing is the tempo of a piece whose players take a little time before long notes and
// silences, and at the end. Where the composer changes the tempo gradually, only that counts.
func (p *Piece) Breathing(played []Played) *timing.TempoMap {
	t := &p.Timeline
	var slow []slower
	breaths := p.breaths()
	for _, m := range played {
		w := t.Measures[m.Measure]
		move := m.Start.Sub(w.Start)
		for i := sort.Search(len(breaths), func(i int) bool { return w.Start.Less(breaths[i].to) }); i < len(breaths) && breaths[i].from.Less(w.End()); i++ {
			s := breaths[i]
			if s.from.Less(w.Start) {
				s.from = w.Start
			}
			if w.End().Less(s.to) {
				s.to = w.End()
			}
			slow = append(slow, slower{s.from.Add(move), s.to.Add(move), s.percent})
		}
	}
	end := p.ending(played)
	var marks []timing.Scale
	add := func(at Rat, percent int64) {
		if n := len(marks); n > 0 && marks[n-1].At.Cmp(at) == 0 {
			marks = marks[:n-1]
		}
		marks = append(marks, timing.Scale{At: at, Percent: percent})
	}
	for _, s := range slow {
		if len(end) > 0 && !s.to.Less(end[0].from) {
			break
		}
		add(s.from, s.percent)
		add(s.to, 100)
	}
	for _, s := range end {
		add(s.from, s.percent)
	}
	return t.TempoMap(played).Scaled(marks)
}

// ending slows down into the last note, unless the piece is very short or the composer wrote
// a tempo near its end.
func (p *Piece) ending(played []Played) (out []slower) {
	t := &p.Timeline
	if len(played) < 4 {
		return nil
	}
	near := t.Measures[played[len(played)-4].Measure].Start
	if n := len(t.Tempos); n > 0 && t.Tempos[n-1].At.Sign() > 0 && (!t.Tempos[n-1].At.Less(near) || near.Less(t.Tempos[n-1].End())) {
		return nil
	}
	for i := len(played) - 1; i >= len(played)-4; i-- {
		w := t.Measures[played[i].Measure]
		last, found := Rat{}, false
		for _, x := range p.Players {
			p.Events(x.ID, w.Start, w.End(), func(e Event) bool {
				if e.Note != nil && !e.At.Less(w.Start) && e.At.Less(w.End()) && (!found || last.Less(e.At)) {
					last, found = e.At, true
				}
				return true
			})
		}
		if !found {
			continue
		}
		beat, at := t.beatAt(last), played[i].Start.Add(last.Sub(w.Start))
		for k, percent := range ending {
			if from := at.Sub(beat.Times(int64(len(ending) - k))); from.Sign() >= 0 {
				out = append(out, slower{from: from, percent: percent})
			}
		}
		return out
	}
	return nil
}

// Breathes reports whether the tempo of a piece may move. With drums, the beat stays steady.
func (p *Piece) Breathes() bool {
	return p.Natural && !p.Swing && !slices.ContainsFunc(p.Players, func(x *Player) bool {
		i := x.Plays()
		return i != nil && i.Unpitched()
	})
}
