package recording

import (
	"math"
	"slices"
	"sort"
)

// pulse is where the quarter notes are, in seconds. There are always two or more. Beat 0 is the
// one where the music begins.
type pulse struct{ beats []float64 }

// at is a time in beats. Before the first beat and after the last, the pulse goes on.
func (p *pulse) at(time float64) float64 {
	i := sort.SearchFloat64s(p.beats, time)
	i = min(max(i, 1), len(p.beats)-1)
	from, to := p.beats[i-1], p.beats[i]
	return float64(i-1) + (time-from)/(to-from)
}

// tempo is the number of beats in a minute.
func (p *pulse) tempo() float64 { return 60 / middle(p.beats) }

// middle is the usual distance between beats.
func middle(beats []float64) float64 {
	gaps := make([]float64, 0, len(beats))
	for i := 1; i < len(beats); i++ {
		gaps = append(gaps, beats[i]-beats[i-1])
	}
	slices.Sort(gaps)
	return gaps[len(gaps)/2]
}

// newPulse makes beats even if they almost are, and moves beat 0 to the first note.
func newPulse(beats []float64, first float64) *pulse {
	beats = slices.Clone(beats)
	// The straight line that is closest to the beats.
	n := float64(len(beats))
	var x, y, xx, xy float64
	for i, b := range beats {
		x, y, xx, xy = x+float64(i), y+b, xx+float64(i)*float64(i), xy+float64(i)*b
	}
	gap := (n*xy - x*y) / (n*xx - x*x)
	from := (y - gap*x) / n
	steady := gap > 0
	for i, b := range beats {
		steady = steady && math.Abs(from+gap*float64(i)-b) < 0.06
	}
	if steady {
		for i := range beats {
			beats[i] = from + gap*float64(i)
		}
	} else {
		gap = middle(beats)
	}
	p := &pulse{beats}
	// A note a little before a beat belongs to it.
	start := int(math.Floor(p.at(first) + 0.12))
	for ; start < 0; start++ {
		p.beats = slices.Insert(p.beats, 0, p.beats[0]-gap)
	}
	for len(p.beats) < start+2 {
		p.beats = append(p.beats, p.beats[len(p.beats)-1]+gap)
	}
	p.beats = p.beats[start:]
	return p
}

// event is a moment when one or more notes begin.
type event struct{ at, weight float64 }

// events puts notes that begin together into one moment. Long notes and chords weigh more,
// because they are more often on a beat.
func events(notes []note) (out []event) {
	for _, n := range notes {
		w := n.strength * (0.3 + min(n.to-n.from, 1))
		if n.key < 48 {
			w *= 3 // so does the bass
		}
		if k := len(out) - 1; k >= 0 && n.from-out[k].at < together {
			out[k].weight += w
			continue
		}
		out = append(out, event{n.from, w})
	}
	for i := range out {
		out[i].weight = math.Sqrt(out[i].weight)
	}
	return out
}

const (
	slowest, fastest = 40.0, 220.0 // quarter notes a minute
	usual            = 115.0
)

// find finds the beat. tempo is what a person said, or 0.
func find(notes []note, tempo float64) *pulse {
	list := events(notes)
	gap := 60 / tempo
	if tempo == 0 {
		gap = distance(list, 60/fastest, 60/slowest)
	}
	first := list[0].at
	beats, score := follow(list, func(float64) float64 { return gap })
	if changed, better := follow(list, changing(list, gap)); better > score*1.03 {
		beats = changed
	}
	// Even beats are the simplest, so they win if they fit about as well.
	from, gap := even(list, gap)
	regular := []float64{from}
	for len(regular) < 4 || regular[len(regular)-1] < list[len(list)-1].at {
		regular = append(regular, from+gap*float64(len(regular)))
	}
	if len(beats) < 4 || fit(list, regular) > 0.6*fit(list, beats) {
		beats = regular
	}
	return newPulse(beats, first)
}

// fit adds the weights of the moments that are on a beat.
func fit(list []event, beats []float64) (sum float64) {
	p := &pulse{beats}
	gap := middle(beats)
	for _, e := range list {
		at := p.at(e.at)
		sum += near((at-math.Round(at))*gap) * e.weight
	}
	return sum
}

// near is 1 if a note is exactly on a beat, and less if it is some seconds away.
func near(seconds float64) float64 { return math.Exp(-seconds * seconds / (2 * 0.02 * 0.02)) }

// even finds beats that never change: where the first one is, and how far they are apart. It
// begins with half a minute and then takes twice as much each time, more and more exactly.
func even(list []event, gap float64) (from, exact float64) {
	first := list[0].at
	length := list[len(list)-1].at - first
	phase := 0.0       // from the first note to a beat
	wide := gap * 0.02 // how much the gap can still differ
	for part := min(30, length); ; part = min(part*2, length) {
		beats := max(part/gap, 1)
		step := 0.02 / beats
		best, g0, p0 := -1.0, gap, phase
		tries, shift := int(wide/step), int(gap/2/0.02)
		if part > 30 {
			shift = 3
		}
		for i := -tries; i <= tries; i++ {
			g := g0 + float64(i)*step
			for k := -shift; k <= shift; k++ {
				p := p0 + float64(k)*0.02
				sum, all := 0.0, 0.0
				for _, e := range list {
					if e.at > first+part {
						break
					}
					at := (e.at - first - p) / g
					sum += near((at-math.Round(at))*g) * e.weight
					all += e.weight
				}
				// Most music begins on a beat.
				at := p / g
				if sum += 0.1 * all * near((at-math.Round(at))*g); sum > best {
					best, gap, phase = sum, g, p
				}
			}
		}
		wide = 2 * step
		if part >= length {
			return first + phase, gap
		}
	}
}

// changing follows a player who slows down or speeds up. It returns the distance between beats
// at each time.
func changing(list []event, gap float64) func(float64) float64 {
	const width, step = 10.0, 2.0 // seconds
	begin := list[0].at
	var gaps []float64
	from, to := 0, 0
	for at := begin; at <= list[len(list)-1].at; at += step {
		for list[from].at < at-width/2 {
			from++
		}
		for to < len(list) && list[to].at < at+width/2 {
			to++
		}
		most := 1.12 // from one place to the next
		if gaps == nil {
			most = 1.3
		}
		if to-from >= 8 {
			gap = min(max(distance(list[from:to], gap/most, gap*most), 60/fastest), 60/slowest)
		}
		gaps = append(gaps, gap)
	}
	return func(time float64) float64 {
		at := min(max((time-begin)/step, 0), float64(len(gaps)-1))
		i := min(int(at), max(0, len(gaps)-2))
		next := gaps[min(i+1, len(gaps)-1)]
		return gaps[i] + (next-gaps[i])*(at-float64(i))
	}
}

// distance finds the time between beats: many notes are that far from each other, or twice or
// three times as far. It is between shortest and widest.
func distance(list []event, shortest, widest float64) float64 {
	const (
		longest = 4.0   // seconds
		step    = 0.005 // seconds
		exact   = 0.025 // how well people keep time, in seconds
	)
	far := make([]float64, int(longest/step)+1) // how often notes are so far apart
	all := 0.0
	for i, a := range list {
		for _, b := range list[i+1:] {
			d := b.at - a.at
			if d >= longest {
				break
			}
			far[int(d/step+0.5)] += a.weight * b.weight
			all += a.weight * b.weight
		}
	}
	if all == 0 {
		return min(max(60/usual, shortest), widest)
	}
	fits := func(gap float64) float64 {
		sum := 0.0
		for i, w := range far {
			d := float64(i) * step
			if near := d - gap*math.Round(d/gap); w > 0 && d > gap/2 {
				sum += w * math.Exp(-near*near/(2*exact*exact))
			}
		}
		return sum * gap // short distances fit more notes by chance
	}
	best, gap := 0.0, min(max(60/usual, shortest), widest)
	for tempo := 60 / widest; tempo <= 60/shortest; tempo *= 1.005 {
		g := 60 / tempo
		// A beat has halves and quarters more often than thirds, and four make a measure. And
		// people feel a beat of about 115 best. With these numbers, Musica finds the tempo of 280
		// of the 360 pieces of GuitarSet, and twice or half of it for 38 more.
		away := math.Log2(tempo / usual)
		score := (fits(g) + fits(g/2)/2 + fits(g/4)/2 + fits(4*g)/2) * math.Exp(-away*away/2/0.7/0.7)
		if score > best {
			best, gap = score, g
		}
	}
	return gap
}

// follow goes through the music and chooses the beats, so that they are on strong notes and
// about as far apart as gap says. It also returns how well they fit. This is the way of Daniel Ellis, "Beat Tracking by Dynamic
// Programming" (2007).
func follow(list []event, gap func(time float64) float64) ([]float64, float64) {
	const (
		step  = 0.01 // seconds
		tight = 300  // how much an uneven beat costs
	)
	begin, end := list[0].at-0.5, list[len(list)-1].at+0.5
	size := int((end-begin)/step) + 1
	strong := make([]float64, size)
	most := 0.0
	for _, e := range list {
		most = max(most, e.weight)
		middle := (e.at - begin) / step
		for i := max(0, int(middle)-6); i < min(size, int(middle)+8); i++ {
			d := (float64(i) - middle) / 2
			strong[i] = max(strong[i], e.weight*math.Exp(-d*d/2))
		}
	}
	if most == 0 {
		return nil, 0
	}
	logs := make([]float64, int(1.5*60/20/step)+2) // people may say a tempo of 20
	for d := range logs {
		logs[d] = math.Log(float64(d) * step)
	}
	total, before := make([]float64, size), make([]int, size)
	last := 0
	for i := range size {
		wanted := gap(begin + float64(i)*step)
		log := math.Log(wanted)
		best, from := 0.0, -1
		for d := max(1, int(wanted/step/1.5)); d <= min(i, int(wanted/step*1.5), len(logs)-1); d++ {
			if t := total[i-d] - tight*(logs[d]-log)*(logs[d]-log); t > best {
				best, from = t, i-d
			}
		}
		total[i], before[i] = best+3*strong[i]/most, from
		if total[i] > total[last] {
			last = i
		}
	}
	var beats []float64
	for i := last; i >= 0; i = before[i] {
		beats = append(beats, begin+float64(i)*step)
	}
	slices.Reverse(beats)
	return beats, total[last]
}
