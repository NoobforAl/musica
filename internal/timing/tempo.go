package timing

import (
	"math"
	"math/big"
	"sort"
)

// Flicks is a time in units of 1/705,600,000 second. One sample is a whole number
// of flicks at every common sample rate.
type Flicks int64

// PerSecond is the number of flicks in a second.
const PerSecond = 705600000

// Seconds converts to seconds, for showing to people.
func (f Flicks) Seconds() float64 { return float64(f) / PerSecond }

// Meter is a time signature such as 3/4.
type Meter struct{ Beats, Unit int64 }

// Length is how long a measure is.
func (m Meter) Length() Rat { return R(m.Beats, m.Unit) }

func (m Meter) String() string { return Rat{m.Beats, m.Unit}.raw() }

func (a Rat) raw() string { return big.NewInt(a.n).String() + "/" + big.NewInt(a.d).String() }

// MarshalText writes the meter in JSON as "4/4".
func (m Meter) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

// TempoMap turns musical positions into time. Add its pieces in order.
type TempoMap struct{ pieces []tempoPiece }

type tempoPiece struct {
	at, length Rat // length zero: until the next piece
	from, to   Rat // quarter notes per minute
	start      *big.Rat
}

// Add starts a tempo at a position. With from == to it is constant. Otherwise it changes
// evenly along the written music for length, and then stays at to.
func (t *TempoMap) Add(at, length, from, to Rat) {
	start := new(big.Rat)
	if len(t.pieces) > 0 {
		start = t.flicks(at)
	}
	if n := len(t.pieces); n > 0 && t.pieces[n-1].at.Cmp(at) == 0 {
		t.pieces = t.pieces[:n-1]
	}
	t.pieces = append(t.pieces, tempoPiece{at, length, from, to, start})
	if from.Cmp(to) != 0 {
		end := at.Add(length)
		t.pieces = append(t.pieces, tempoPiece{end, Rat{}, to, to, t.flicks(end)})
	}
}

// Step is a tempo from a position on, in quarter notes per minute.
type Step struct {
	At  Rat
	QPM float64
}

// Steps lists the tempos for formats that cannot change evenly. A change becomes 16 steps
// that take the same time.
func (t *TempoMap) Steps() []Step {
	var out []Step
	for _, p := range t.pieces {
		if p.from.Cmp(p.to) == 0 {
			f, _ := toBig(p.from).Float64()
			out = append(out, Step{p.at, f})
			continue
		}
		part := p.length.Mul(R(1, 16))
		for i := range int64(16) {
			at := p.at.Add(part.Times(i))
			quarters, _ := toBig(part.Times(4)).Float64()
			out = append(out, Step{at, 60 * quarters / (t.Time(at.Add(part)) - t.Time(at)).Seconds()})
		}
	}
	return out
}

func toBig(r Rat) *big.Rat { return big.NewRat(r.Num(), r.Den()) }

// flicks is exact for constant tempo. Every position is worked out from the start of its
// tempo, never by adding note lengths, so errors do not build up.
func (t *TempoMap) flicks(at Rat) *big.Rat {
	i := max(0, sort.Search(len(t.pieces), func(i int) bool { return at.Less(t.pieces[i].at) })-1)
	p := t.pieces[i]
	q := toBig(at.Sub(p.at).Times(4)) // quarter notes since the tempo began
	add := new(big.Rat)
	if p.from.Cmp(p.to) == 0 {
		add.Quo(q.Mul(q, big.NewRat(60*PerSecond, 1)), toBig(p.from))
	} else {
		x, _ := q.Float64()
		a, _ := toBig(p.from).Float64()
		b, _ := toBig(p.to).Float64()
		l, _ := toBig(p.length.Times(4)).Float64()
		seconds := 60 * l / (b - a) * math.Log1p((b-a)*x/(a*l))
		add.SetInt64(int64(math.Round(seconds * PerSecond)))
	}
	return add.Add(add, p.start)
}

// Time is when a position sounds, rounded once to flicks.
func (t *TempoMap) Time(at Rat) Flicks {
	f := t.flicks(at)
	// Round half up: floor((2n + d) / 2d).
	n := new(big.Int).Lsh(f.Num(), 1)
	n.Add(n, f.Denom())
	return Flicks(new(big.Int).Div(n, new(big.Int).Lsh(f.Denom(), 1)).Int64())
}

// Then continues with another tempo map from a position on.
func (t *TempoMap) Then(at Rat, next *TempoMap) {
	for _, p := range next.pieces {
		t.Add(at.Add(p.at), Rat{}, p.from, p.from)
		if p.from.Cmp(p.to) != 0 {
			t.Add(at.Add(p.at), p.length, p.from, p.to)
		}
	}
}

// First is the tempo at the beginning.
func (t *TempoMap) First() Rat { return t.pieces[0].from }

// Constant reports whether the tempo never changes.
func (t *TempoMap) Constant() bool {
	return len(t.pieces) == 1 && t.pieces[0].from.Cmp(t.pieces[0].to) == 0
}

// finest is the smallest part of a whole note that At tells apart: 1/64 of a MIDI tick.
const finest = 4 * 960 * 64

// At is the position that sounds at a time: the opposite of Time. It is rounded, since
// most times fall on no simple position.
func (t *TempoMap) At(time Flicks) Rat {
	now := new(big.Rat).SetInt64(int64(time))
	i := max(0, sort.Search(len(t.pieces), func(i int) bool { return now.Cmp(t.pieces[i].start) < 0 })-1)
	p := t.pieces[i]
	left := now.Sub(now, p.start)
	left.Quo(left, big.NewRat(60*PerSecond, 1)) // minutes
	var whole *big.Rat
	if p.from.Cmp(p.to) == 0 {
		whole = left.Mul(left, toBig(p.from))
	} else {
		minutes, _ := left.Float64()
		a, _ := toBig(p.from).Float64()
		b, _ := toBig(p.to).Float64()
		l, _ := toBig(p.length.Times(4)).Float64()
		whole = new(big.Rat).SetFloat64(a * l * math.Expm1(minutes*(b-a)/l) / (b - a))
	}
	whole.Mul(whole, big.NewRat(finest/4, 1))
	n := new(big.Int).Lsh(whole.Num(), 1)
	n.Add(n, whole.Denom())
	return p.at.Add(R(n.Div(n, new(big.Int).Lsh(whole.Denom(), 1)).Int64(), finest))
}

// Scale makes the tempo faster or slower from a position on.
type Scale struct {
	At      Rat
	Percent int64
}

// Scaled is the same tempo with scales on it, in order. Gradual changes stay as they are.
func (t *TempoMap) Scaled(scales []Scale) *TempoMap {
	out := &TempoMap{}
	next, percent := 0, int64(100)
	for i, p := range t.pieces {
		if p.from.Cmp(p.to) != 0 {
			out.Add(p.at, p.length, p.from, p.to)
			continue
		}
		for next < len(scales) && scales[next].At.Cmp(p.at) <= 0 {
			percent = scales[next].Percent
			next++
		}
		add := func(at Rat) {
			tempo := p.from.Mul(R(percent, 100))
			out.Add(at, Rat{}, tempo, tempo)
		}
		add(p.at)
		for ; next < len(scales) && (i+1 == len(t.pieces) || scales[next].At.Less(t.pieces[i+1].at)); next++ {
			percent = scales[next].Percent
			add(scales[next].At)
		}
	}
	return out
}
