package perform

import (
	"container/heap"
	"hash/fnv"
	"slices"
	"sort"
	"strconv"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/timing"
)

// feel is what players add to the written notes. The zero value adds nothing.
type feel struct {
	piece    *ir.Piece
	straight map[int64]bool // beats of the piece, as written, with notes shorter than an eighth
}

func newFeel(p *ir.Piece) *feel {
	f := &feel{piece: p}
	if p.Swing {
		f.straight = map[int64]bool{}
		for _, x := range p.Players {
			p.Events(x.ID, timing.Rat{}, p.End(), func(e ir.Event) bool {
				if beat, part, ok := f.beat(e.At); ok && part.Den() > 2 && part.Den()&(part.Den()-1) == 0 {
					f.straight[beat] = true
				}
				return true
			})
		}
	}
	return f
}

// ---- Swing ----

// beat finds the quarter note that a written position lies in, and the part of it that has
// passed. Beats of different measures have different numbers. In 6/8 there are none.
func (f *feel) beat(at timing.Rat) (beat int64, part timing.Rat, ok bool) {
	measures := f.piece.Timeline.Measures
	i := sort.Search(len(measures), func(i int) bool { return at.Less(measures[i].Start) }) - 1
	if i < 0 || measures[i].Meter.Unit > 4 {
		return 0, timing.Rat{}, false
	}
	m := measures[i]
	into := at.Sub(m.Start)
	if short := m.Meter.Length().Sub(m.Length); i == 0 && short.Sign() > 0 { // a pickup ends on the beat
		into = into.Add(short)
	}
	quarters := into.Times(4)
	whole := quarters.Floor()
	return int64(i)<<20 + whole, quarters.Sub(timing.R(whole, 1)), true
}

// swung is how much later a written position sounds. The second eighth of a beat comes where
// the third note of a triplet would. Beats with sixteenths stay straight, and so do triplets.
func (f *feel) swung(at timing.Rat) timing.Rat {
	if f.straight == nil {
		return timing.Rat{}
	}
	beat, part, ok := f.beat(at)
	if !ok || part.Cmp(timing.R(1, 2)) != 0 || f.straight[beat] {
		return timing.Rat{}
	}
	return timing.R(1, 24)
}

// ---- Natural ----

// What 1036 performances of 234 piano pieces have in common: see docs/spec/playing.md.
const (
	melody  = 6    // steps that the melody of a keyboard is louder
	others  = -4   // and the other notes softer
	highest = 8    // most steps for a high or low note
	lead    = 6    // milliseconds that the melody comes earlier
	tick    = 3840 // of MIDI, in a whole note
)

// play changes the sounds of one player: the melody comes out, high notes are a little
// louder, and nothing is exactly together. Everything follows
// from the notes, so a piece always sounds the same.
func (f *feel) play(x *ir.Player, sounds []sounding) {
	if !f.piece.Natural || len(sounds) == 0 {
		return
	}
	inst := x.Plays()
	drums := inst != nil && inst.Unpitched()
	keyboard := inst != nil && inst.Kind == instrument.Keyboard
	order := make([]*sounding, len(sounds))
	for i := range sounds {
		order[i] = &sounds[i]
	}
	slices.SortStableFunc(order, func(a, b *sounding) int { return a.At.Cmp(b.At) })
	tops := top(order)
	steps := make([]int64, len(order))
	if !drums {
		heights(order, tops, steps)
	}
	who := slices.Index(f.piece.Players, x)
	for i, s := range order {
		if keyboard {
			if tops[i] {
				steps[i] += melody
			} else {
				steps[i] += others
			}
		}
		together := f.chance(who, s, -1)
		own := f.chance(who, s, s.Key)
		steps[i] += own%7 - 3
		late := together%13 + own/7%9 // milliseconds
		if drums {
			late /= 3
		}
		if keyboard && !tops[i] {
			late += lead
		}
		s.Velocity = int(min(max(int64(s.Velocity)+steps[i], 1), 127))
		s.At = s.At.Add(f.later(s, late))
	}
}

// later turns milliseconds into written time, but never takes much of a short note.
func (f *feel) later(s *sounding, ms int64) timing.Rat {
	tempo, all := int64(120), f.piece.Timeline.Tempos
	if i := sort.Search(len(all), func(i int) bool { return s.written.Less(all[i].At) }) - 1; i >= 0 {
		tempo = max(all[i].To.Floor(), 1)
	}
	late := timing.R(ms*tempo*tick/4/60_000, tick)
	if most := s.Until.Sub(s.At).Mul(timing.R(1, 8)); most.Less(late) {
		return most
	}
	return late
}

// chance is a number that looks random but is always the same for the same note. It does not
// depend on the name of the player, so a new name changes nothing.
func (f *feel) chance(player int, s *sounding, key int) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strconv.Itoa(player) + " " + s.At.String() + " " + string(rune(key+1))))
	return int64(h.Sum64() >> 24)
}

// top finds the melody: notes with no higher note of the same player above them.
func top(order []*sounding) []bool {
	out := make([]bool, len(order))
	sounding := &highFirst{}
	for i := 0; i < len(order); {
		j := i
		for ; j < len(order) && order[j].At.Cmp(order[i].At) == 0; j++ {
			heap.Push(sounding, order[j])
		}
		for !order[i].At.Less((*sounding)[0].Until) && len(*sounding) > 1 {
			heap.Pop(sounding)
		}
		for ; i < j; i++ {
			out[i] = order[i].Key >= (*sounding)[0].Key
		}
	}
	return out
}

type highFirst []*sounding

func (h highFirst) Len() int           { return len(h) }
func (h highFirst) Less(i, j int) bool { return h[i].Key > h[j].Key }
func (h highFirst) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *highFirst) Push(x any)        { *h = append(*h, x.(*sounding)) }
func (h *highFirst) Pop() any {
	last := len(*h) - 1
	x := (*h)[last]
	*h = (*h)[:last]
	return x
}

// heights makes notes of the melody louder if they are higher than the notes around them,
// by one step for two semitones. Around means two whole notes before and after.
func heights(order []*sounding, tops []bool, steps []int64) {
	near := timing.R(2, 1)
	from, to, sum, n := 0, 0, int64(0), int64(0)
	for i, s := range order {
		if !tops[i] {
			continue
		}
		for ; to < len(order) && order[to].At.Cmp(s.At.Add(near)) <= 0; to++ {
			if tops[to] {
				sum += int64(order[to].Key)
				n++
			}
		}
		for ; order[from].At.Less(s.At.Sub(near)); from++ {
			if tops[from] {
				sum -= int64(order[from].Key)
				n--
			}
		}
		steps[i] = min(max((int64(s.Key)-sum/n)/2, -highest), highest)
	}
}
