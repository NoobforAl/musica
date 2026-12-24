package playability

import (
	"math"
	"slices"
)

// hand is the keys that a hand played last, and when. A hand that rested long is hand{}.
type hand struct {
	low, high int
	at        float64
	busy      bool
	quick     int // how many of the last notes came too soon
}

// holds reports whether one hand can take these keys, which go up.
func holds(keys []int, l Limits) (span, fingers bool) {
	if len(keys) == 0 {
		return true, true
	}
	n := 0
	for i := 0; i < len(keys); n++ {
		if i+1 < len(keys) && keys[i+1]-keys[i] <= 2 && len(keys) > 5 {
			i++ // one finger takes two neighbours
		}
		i++
	}
	return keys[len(keys)-1]-keys[0] <= l.Span, n <= 5
}

// fits reports whether two hands can share the keys, and if not, what is missing.
func fits(keys []int, l Limits) (bool, Kind) {
	why := Stretch
	for cut := 0; cut <= len(keys); cut++ {
		s1, f1 := holds(keys[:cut], l)
		s2, f2 := holds(keys[cut:], l)
		if s1 && s2 {
			if f1 && f2 {
				return true, 0
			}
			why = Fingers
		}
	}
	return false, why
}

// reaches moves a hand to keys that it plays at a time, or says why it cannot.
func (h hand) reaches(low, high int, time float64, l Limits) (hand, bool, Problem) {
	next := hand{low: low, high: high, at: time, busy: true}
	if !h.busy {
		return next, true, Problem{}
	}
	gap := time - h.at
	least := stroke
	if low == high && h.low == h.high && low == h.low {
		least = sameKey
	}
	if gap < least*l.Slow {
		if next.quick = h.quick + 1; least == sameKey {
			next.quick = burst + 1 // no ornament does this
		}
	}
	if next.quick > burst {
		return next, false, Problem{Kind: Fast, Time: gap}
	}
	if far := max(high, h.high) - min(low, h.low) - l.Span; far > 0 && gap < (jump+perKey*float64(far))*l.Slow {
		return next, false, Problem{Kind: Move, Far: max(high-h.high, h.low-low, 1), Time: gap}
	}
	return next, true, Problem{}
}

// Hands follows every way to share the notes between two hands on a keyboard.
func Hands(moments []Moment, l Limits) (out []Problem) {
	type pair [2]hand
	ways := map[pair]bool{{}: true}
	for i, m := range moments {
		var keys, all []int
		for _, n := range m.Notes {
			all = append(all, n.Key)
			if !n.Held {
				keys = append(keys, n.Key)
			}
		}
		slices.Sort(keys)
		slices.Sort(all)
		if m.Free || len(ways) > 2000 {
			ways = map[pair]bool{{}: true}
			continue
		}
		if ok, why := fits(keys, l); !ok {
			out = append(out, Problem{At: i, Kind: why, Far: smallest(keys, l)})
			ways = map[pair]bool{{}: true}
			continue
		}
		// The pedal can hold notes, so these only tell that it is needed.
		if ok, why := fits(all, Limits{Span: noHand}); !ok && why == Stretch {
			out = append(out, Problem{At: i, Kind: why, Far: smallest(all, l), Held: true})
		}
		next := map[pair]bool{}
		play := func(w pair, free bool) (best Problem) {
			best.Time = math.Inf(1)
			for cut := 0; cut <= len(keys); cut++ {
				sides := [2][]int{keys[:cut], keys[cut:]}
				now, ok := w, true
				for k, side := range sides {
					s, f := holds(side, l)
					if !s || !f {
						ok = false
						break
					}
					if len(side) == 0 {
						if w[k].busy && m.Time-w[k].at > forgotten*l.Slow {
							now[k] = hand{}
						}
						continue
					}
					low, high := side[0], side[len(side)-1]
					to, can, p := w[k].reaches(low, high, m.Time, l)
					if !can && !free {
						if ok = false; best.Kind != Move || p.Kind == Move && p.Far < best.Far {
							best = p
						}
						break
					}
					now[k] = to
				}
				if ok {
					next[now] = true
				}
			}
			return best
		}
		var worst Problem
		for w := range ways {
			if p := play(w, false); worst.Time == 0 || p.Kind == Move && (worst.Kind != Move || p.Far < worst.Far) {
				worst = p
			}
		}
		if len(next) == 0 {
			worst.At = i
			out = append(out, worst)
			play(pair{}, true)
		}
		ways = next
	}
	return out
}

// smallest is the span that a hand needs at least, if two share the keys.
func smallest(keys []int, l Limits) int {
	best := math.MaxInt
	for cut := 0; cut <= len(keys); cut++ {
		need := 0
		for _, side := range [][]int{keys[:cut], keys[cut:]} {
			if len(side) > 0 {
				need = max(need, side[len(side)-1]-side[0])
			}
		}
		best = min(best, need)
	}
	return max(best, l.Span)
}
