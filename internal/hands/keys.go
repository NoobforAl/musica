package hands

import (
	"cmp"
	"math"
	"slices"
)

const (
	widest    = 16 // semitones that one hand reaches: a tenth
	handsKept = 16 // positions of both hands that are followed from step to step
)

// Staffs gives each line of a measure a staff: 1 for high ones, 2 for low ones. Of several
// lines, the lowest one is the left hand, unless it is really high. middle is the average key
// of each line, or 0 if it is silent. Sheet music and hands use the same rule, so that they agree.
func Staffs(middle []float64) []int {
	out := make([]int, len(middle))
	lowest, sung := -1, 0
	for v, m := range middle {
		out[v] = 1
		if m == 0 {
			if v > 0 {
				out[v] = 2
			}
			continue
		}
		sung++
		if m < 57 {
			out[v] = 2
		}
		if lowest < 0 || m < middle[lowest] {
			lowest = v
		}
	}
	if sung > 1 && middle[lowest] < 70 {
		out[lowest] = 2
	}
	return out
}

const (
	nobody = -1 // no hand reaches the key
	either = -1 // both hands may take it
)

// keyed is a step on a keyboard: each key once, from low to high.
type keyed struct {
	step *Step
	keys []int
	home []int // the hand of the line that has the key: 0 left, 1 right, or either
}

// split gives each key a hand: 0 left, 1 right, or nobody.
type split struct {
	hand []int
	cost float64
}

// of lists the keys of one hand.
func (s *split) of(side int, keys []int) (out []int) {
	for i, h := range s.hand {
		if h == side {
			out = append(out, keys[i])
		}
	}
	return out
}

// both is where the two hands are after a step, on the best way there.
type both struct {
	cost float64
	hand [2]oneHand // left, right
	last int        // the hand that played alone, or -1
}

// oneHand is what a hand did last.
type oneHand struct {
	low, high int
	at        float64 // seconds
	down      [5]down // what it may still hold
}

// down is a key that is held.
type down struct {
	key   int
	until float64 // in whole notes
}

// keys chooses a hand and a finger for each note on a keyboard. kind is the instrument of the
// library, such as Piano: all keyboards are played in the same way here.
func (p *Part) keys(_ string) {
	home := p.homes()
	var all []keyed
	for i := range p.Steps {
		s := &p.Steps[i]
		k := keyed{step: s}
		for _, t := range s.Touches {
			k.keys = append(k.keys, t.Key)
		}
		slices.Sort(k.keys)
		k.keys = slices.Compact(k.keys)
		k.home = make([]int, len(k.keys))
		for j, key := range k.keys {
			k.home[j] = either
			first := true
			for n, t := range s.Touches {
				if t.Key != key {
					continue
				}
				if first {
					k.home[j], first = home[i][n], false
				} else if k.home[j] != home[i][n] {
					k.home[j] = either // two lines share the key
				}
			}
		}
		all = append(all, k)
	}
	splits := twoHands(all)
	for side, name := range []string{"left", "right"} {
		var line []grasp
		var from []int
		for i, k := range all {
			if keys := splits[i].of(side, k.keys); len(keys) > 0 {
				line = append(line, grasp{keys, k.step.Seconds})
				from = append(from, i)
			}
		}
		for j, fingers := range fingerHand(line, side == 0) {
			s := all[from[j]].step
			for t := range s.Touches {
				touch := &s.Touches[t]
				if k := slices.Index(line[j].keys, touch.Key); k >= 0 {
					touch.Hand, touch.Finger, touch.Known = name, fingers[k], true
				}
			}
		}
	}
	for i, k := range all { // what nobody reaches is shown with its own hand, or the nearer one
		for t := range k.step.Touches {
			touch := &k.step.Touches[t]
			if touch.Known {
				continue
			}
			side, near := home[i][t], math.MaxInt
			if side == either {
				for j, h := range splits[i].hand {
					if d := max(touch.Key-k.keys[j], k.keys[j]-touch.Key); h != nobody && d < near {
						side, near = h, d
					}
				}
			}
			touch.Hand = []string{"left", "right"}[side]
		}
	}
}

// homes gives each touch the hand of its line. In a measure with one line, each note may be in
// either hand.
func (p *Part) homes() [][]int {
	out := make([][]int, len(p.Steps))
	type sounding struct {
		voice, key int
		until      float64
	}
	var held []sounding
	for from := 0; from < len(p.Steps); {
		to, lines := from, 0
		for ; to < len(p.Steps) && p.Steps[to].Measure == p.Steps[from].Measure; to++ {
			for _, t := range p.Steps[to].Touches {
				lines = max(lines, t.Voice+1)
			}
		}
		// Notes that sound on from the measure before are printed in this one too.
		held = slices.DeleteFunc(held, func(x sounding) bool { return x.until <= p.Steps[from].At+1e-9 })
		for _, x := range held {
			lines = max(lines, x.voice+1)
		}
		sum, count := make([]float64, lines), make([]float64, lines)
		for _, x := range held {
			sum[x.voice] += float64(x.key)
			count[x.voice]++
		}
		for i := from; i < to; i++ {
			s := &p.Steps[i]
			for _, t := range s.Touches {
				sum[t.Voice] += float64(t.Key)
				count[t.Voice]++
				held = append(held, sounding{t.Voice, t.Key, s.At + t.Length})
			}
		}
		for v := range sum {
			if count[v] > 0 {
				sum[v] /= count[v]
			}
		}
		staff := Staffs(sum)
		for i := from; i < to; i++ {
			for _, t := range p.Steps[i].Touches {
				hand := either
				if lines > 1 {
					hand = 2 - staff[t.Voice]
				}
				out[i] = append(out[i], hand)
			}
		}
		from = to
	}
	return out
}

// fits reports whether one hand can strike the keys, which are sorted.
func fits(keys []int) bool {
	return len(keys) == 0 || len(keys) <= 5 && keys[len(keys)-1]-keys[0] <= widest
}

// ways lists good ways to share the keys between the hands, the best first.
func ways(keys, home []int) (out []split) {
	n := len(keys)
	add := func(hand []int) {
		if slices.ContainsFunc(out, func(x split) bool { return slices.Equal(x.hand, hand) }) {
			return
		}
		s := split{hand: hand}
		for i, h := range hand {
			switch {
			case h == nobody:
				s.cost += 200
			case home[i] != either && h != home[i]:
				s.cost += 30 // it takes a note out of its line, which is only right if it must
			}
			switch h {
			case 0:
				s.cost += 0.12 * float64(max(0, keys[i]-60))
			case 1:
				s.cost += 0.12 * float64(max(0, 60-keys[i]))
			}
		}
		// An octave is easy, a tenth is not, and many notes are heavy.
		for side := range 2 {
			if own := s.of(side, keys); len(own) > 0 {
				s.cost += 0.5*float64(max(0, own[len(own)-1]-own[0]-12)) + 0.3*float64(max(0, len(own)-3))
			}
		}
		out = append(out, s)
	}
	// The lowest notes go to the left hand and the highest to the right. What is between them
	// may be out of reach for both.
	for i := range n + 1 {
		hand := make([]int, n)
		for k := range hand {
			hand[k] = nobody
			if k < i && k < 5 && keys[k]-keys[0] <= widest {
				hand[k] = 0
			} else if k >= i && k >= n-5 && keys[n-1]-keys[k] <= widest {
				hand[k] = 1
			}
		}
		add(hand)
	}
	// Lines may also cross.
	if slices.ContainsFunc(home, func(h int) bool { return h != either }) {
		for shared := range 2 {
			if hand := lines(keys, home, shared); hand != nil {
				add(hand)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b split) int { return cmp.Compare(a.cost, b.cost) })
	return out[:min(len(out), 8)]
}

// lines gives each key to the hand of its line, and passes on what that hand does not reach.
// Shared keys go to the hand shared. It is nil if this does not work.
func lines(keys, home []int, shared int) []int {
	s := split{hand: slices.Clone(home)}
	for i, h := range s.hand {
		if h == either {
			s.hand[i] = shared
		}
	}
	for i := len(keys) - 1; i >= 0 && !fits(s.of(0, keys)); i-- {
		s.hand[i] = 1
	}
	for i := 0; i < len(keys) && !fits(s.of(1, keys)); i++ {
		s.hand[i] = 0
	}
	if !fits(s.of(0, keys)) {
		return nil
	}
	return s.hand
}

// twoHands shares the notes of each step between the hands. Each hand stays near its place.
func twoHands(all []keyed) []split {
	type way struct {
		split
		from int
		to   both
	}
	past := math.Inf(-1)
	now := []both{{hand: [2]oneHand{{low: 48, high: 48, at: past}, {low: 67, high: 67, at: past}}, last: -1}}
	kept := make([][]way, len(all))
	for i, k := range all {
		var next []way
		for _, c := range ways(k.keys, k.home) {
			own := [2][]int{c.of(0, k.keys), c.of(1, k.keys)}
			for from := range now {
				to := now[from]
				to.cost += c.cost
				to.play(0, own[0], k.step)
				to.play(1, own[1], k.step)
				alone := -1
				if len(own[0]) == 0 {
					alone = 1
				} else if len(own[1]) == 0 {
					alone = 0
				}
				if alone >= 0 && to.last >= 0 && alone != to.last {
					to.cost += 0.8 // a melody stays in one hand
				}
				to.last = alone
				next = append(next, way{c, from, to})
			}
		}
		slices.SortStableFunc(next, func(a, b way) int { return cmp.Compare(a.to.cost, b.to.cost) })
		var most []way
		for _, w := range next {
			if len(most) == handsKept {
				break
			}
			if !slices.ContainsFunc(most, func(x way) bool { return x.to.hand == w.to.hand && x.to.last == w.to.last }) {
				most = append(most, w)
			}
		}
		now = now[:0:0]
		for _, w := range most {
			now = append(now, w.to)
		}
		kept[i] = most
	}
	out := make([]split, len(all))
	for i, k := len(all)-1, 0; i >= 0; i-- {
		out[i], k = kept[i][k].split, kept[i][k].from
	}
	return out
}

// play moves one hand to the keys and adds what it costs.
func (b *both) play(side int, keys []int, s *Step) {
	if len(keys) == 0 {
		return
	}
	h := &b.hand[side]
	low, high := keys[0], keys[len(keys)-1]
	// Within a fifth of where it was, the hand need not move.
	far := max(0, low-h.low-7, h.high-high-7)
	hurry := min(max(0.4/max(s.Seconds-h.at, 0.01), 0.3), 3)
	b.cost += 0.12 * float64(far) * hurry
	var held [5]down
	count, bottom, top := 0, low, high
	for _, d := range h.down {
		if d.until > s.At+1e-9 && !slices.Contains(keys, d.key) {
			bottom, top = min(bottom, d.key), max(top, d.key)
			held[count] = d
			count++
		}
	}
	if top-bottom > widest || count+len(keys) > 5 {
		b.cost += 4 // it must let go of a note, or hold it with the pedal
		held, count = [5]down{}, 0
	}
	for _, k := range keys {
		until := s.At
		for _, t := range s.Touches {
			if t.Key == k {
				until = max(until, s.At+t.Length)
			}
		}
		held[count] = down{k, until}
		count++
	}
	other := b.hand[1-side]
	if s.Seconds-other.at < 2 && (side == 0 && high > other.high || side == 1 && low < other.low) {
		b.cost++ // the hands would cross
	}
	*h = oneHand{low, high, s.Seconds, held}
}

// grasp is what one hand strikes together.
type grasp struct {
	keys    []int
	seconds float64
}

// spans are the distances between two fingers of the right hand in semitones, after Parncutt
// and others, "An Ergonomic Model of Keyboard Fingering for Melodic Fragments" (1997).
type span struct{ minPossible, minEasy, minRelaxed, maxRelaxed, maxEasy, maxPossible int }

var spans = map[[2]int]span{
	{1, 2}: {-5, -3, 1, 5, 8, 10}, {1, 3}: {-4, -2, 3, 7, 10, 12}, {1, 4}: {-3, -1, 5, 9, 12, 14}, {1, 5}: {-1, 1, 7, 10, 13, 15},
	{2, 3}: {1, 1, 1, 2, 3, 5}, {2, 4}: {1, 1, 3, 4, 5, 7}, {2, 5}: {2, 2, 5, 6, 8, 10},
	{3, 4}: {1, 1, 1, 2, 2, 4}, {3, 5}: {1, 1, 3, 4, 5, 7},
	{4, 5}: {1, 1, 1, 2, 3, 5},
}

// reaches[a][b][d+reachMost] is the cost for finger b to be d semitones above finger a.
const reachMost = 24

var reaches = func() (out [6][6][2*reachMost + 1]float64) {
	for a := 1; a <= 5; a++ {
		for b := 1; b <= 5; b++ {
			for d := -reachMost; d <= reachMost; d++ {
				out[a][b][d+reachMost] = reach(a, b, d)
			}
		}
	}
	return out
}()

func reach(a, b, d int) float64 {
	if a == b {
		return 6 + 0.2*math.Abs(float64(d))
	}
	if a > b {
		a, b, d = b, a, -d
	}
	s, each := spans[[2]int{a, b}], 2
	if a == 1 {
		each = 1 // the thumb moves freely
	}
	cost := each*(max(0, s.minRelaxed-d)+max(0, d-s.maxRelaxed)) + 2*(max(0, s.minEasy-d)+max(0, d-s.maxEasy)) +
		10*(max(0, s.minPossible-d)+max(0, d-s.maxPossible))
	return float64(cost)
}

func black(key int) bool {
	switch (key%12 + 12) % 12 {
	case 1, 3, 6, 8, 10:
		return true
	}
	return false
}

// combos are the ways to choose fingers for a number of notes, from low to high.
var combos = func() (out [6][][]int) {
	for set := 1; set < 32; set++ {
		var c []int
		for f := 1; f <= 5; f++ {
			if set&(1<<(f-1)) != 0 {
				c = append(c, f)
			}
		}
		out[len(c)] = append(out[len(c)], c)
	}
	return out
}()

// fingerHand finds the fingers for all that one hand plays. The left hand is the right hand in
// a mirror.
func fingerHand(line []grasp, left bool) [][]int {
	type way struct {
		cost float64
		from int
	}
	mirror := func(keys []int) []int {
		if !left {
			return keys
		}
		out := make([]int, len(keys))
		for i, k := range keys {
			out[len(keys)-1-i] = -k
		}
		return out
	}
	ways := make([][]way, len(line))
	var before []int
	for i, g := range line {
		keys := mirror(g.keys)
		for _, c := range combos[len(keys)] {
			own, best := hold(keys, c, left), way{}
			if i > 0 {
				best.cost = math.Inf(1)
				easy := 1.0 // with time, the hand can simply be put somewhere else
				if gap := g.seconds - line[i-1].seconds; gap > 0.7 {
					easy = max(0.4, 0.7/gap)
				}
				for k, prev := range combos[len(before)] {
					if x := ways[i-1][k].cost + easy*follow(before, prev, keys, c, left); x < best.cost {
						best = way{x, k}
					}
				}
			}
			best.cost += own
			ways[i] = append(ways[i], best)
		}
		before = keys
	}
	out := make([][]int, len(line))
	k := 0
	for i := len(line) - 1; i >= 0; i-- {
		if i == len(line)-1 {
			for j, w := range ways[i] {
				if w.cost < ways[i][k].cost {
					k = j
				}
			}
		}
		c := slices.Clone(combos[len(line[i].keys)][k])
		if left {
			slices.Reverse(c)
		}
		out[i], k = c, ways[i][k].from
	}
	return out
}

// hold is what it costs to strike these keys together with these fingers.
func hold(keys, fingers []int, left bool) (cost float64) {
	many := len(keys) > 1
	for i, f := range fingers {
		key := keys[i]
		if left {
			key = -key
		}
		switch {
		case f == 1 && black(key) && many:
			cost++
		case f == 1 && black(key):
			cost += 3
		case f == 5 && black(key):
			cost += 0.7
		}
		if many {
			cost += [6]float64{0, 0, 0.05, 0, 0.1, 0}[f] // a triad is 1 3 5
		} else if f >= 4 {
			cost += 0.7 // weak fingers
		}
		for k := range i {
			cost += reaches[fingers[k]][f][min(keys[i]-keys[k], reachMost)+reachMost] / float64(len(keys)-1)
		}
	}
	return cost
}

// follow is what it costs to go from one grasp to the next.
func follow(a, by []int, b, with []int, left bool) (cost float64) {
	if len(a) == 1 && len(b) == 1 {
		d := b[0] - a[0]
		from, to := by[0], with[0]
		if d == 0 {
			if from == to {
				return 0
			}
			return 2
		}
		far := max(d, -d)
		cost = 8 + 0.1*float64(far) // to lift the hand and put it down elsewhere
		if far <= reachMost {
			cost = min(cost, reaches[from][to][d+reachMost])
		}
		low, high := a[0], b[0]
		if from == 1 && to > 1 && d < 0 || to == 1 && from > 1 && d > 0 { // the thumb passes under
			cost++
			if to == 1 {
				low, high = high, low
			}
			if left {
				low, high = -low, -high
			}
			switch { // low is the key of the thumb
			case black(low) && !black(high):
				cost += 2
			case black(high) && !black(low):
				cost--
			}
			if max(from, to) == 2 {
				cost += 3 // under the third or the fourth finger, one move brings more keys
			}
		}
		if from+to == 7 && min(from, to) == 3 {
			cost += 0.5 // these two are not independent
		}
		return cost
	}
	move := math.Abs(thumbAt(b, with) - thumbAt(a, by))
	cost = 0.5 * min(move, 12)
	for i, k := range b {
		if j := slices.Index(a, k); j >= 0 && by[j] != with[i] {
			cost++ // the finger could have stayed
		}
	}
	return cost
}

// thumbAt is about where the thumb is.
func thumbAt(keys, fingers []int) float64 {
	usual := [6]float64{0, 0, 2, 4, 5.5, 7.5}
	sum := 0.0
	for i, k := range keys {
		sum += float64(k) - usual[fingers[i]]
	}
	return sum / float64(len(keys))
}
