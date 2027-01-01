package analysis

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"musicalang/internal/ir"
	"musicalang/internal/timing"
)

// Tension is one measure of the tension curve. Every number goes from 0 to 1.
type Tension struct {
	Measure    int     `json:"measure"`
	Place      Place   `json:"-"` // of the first note in it, or of one that goes on
	Total      float64 `json:"total"`
	Dissonance float64 `json:"dissonance"`
	Key        float64 `json:"key"`      // how far the notes and chords are from the key
	Height     float64 `json:"height"`   // of the highest notes, in the range of the piece
	Density    float64 `json:"density"`  // how many notes start in a second
	Loudness   float64 `json:"loudness"` // as written
	Chords     float64 `json:"chords"`   // how quickly they change
	Rest       float64 `json:"rest"`     // what a cadence takes away
}

var loudness = map[string]float64{"ppp": 0, "pp": 0.14, "p": 0.29, "mp": 0.43, "mf": 0.57, "f": 0.71, "ff": 0.86, "fff": 1}

// loudAt gives the written loudness of a line of a player at a position. A cresc or dim moves evenly to
// the next word, or by one and a half steps.
func (a *analyzer) loudAt(player string, line int) func(timing.Rat) float64 {
	level := a.p.Level(player, line)
	word := func(at timing.Rat) float64 {
		if x, ok := loudness[level(at)]; ok {
			return x
		}
		return loudness["mf"]
	}
	type change struct {
		ir.Loudness
		from, to float64
	}
	var all []change
	for _, x := range a.p.LoudnessFor(player, line) {
		if !x.IsChange() {
			continue
		}
		c := change{Loudness: x, from: word(x.From)}
		if n := len(all); n > 0 && all[n-1].To.Cmp(x.From) == 0 && all[n-1].from == c.from {
			c.from = all[n-1].to
		}
		up := 0.21
		if x.Word == "dim" {
			up = -up
		}
		if c.to = word(x.To); (c.to-c.from)*up <= 0 {
			c.to = min(1, max(0, c.from+up))
		}
		all = append(all, c)
	}
	return func(at timing.Rat) float64 {
		i := sort.Search(len(all), func(i int) bool { return at.Less(all[i].From) }) - 1
		if i < 0 || !at.Less(all[i].To) {
			return word(at)
		}
		c := all[i]
		return c.from + (c.to-c.from)*quarters(at.Sub(c.From))/quarters(c.To.Sub(c.From))
	}
}

func (a *analyzer) findTension() {
	n := len(a.bars)
	a.tension = make([]Tension, n)
	// The highest notes of the piece, without the outermost ones.
	var tops []int
	for _, x := range a.slices {
		if len(x.tones) > 0 {
			tops = append(tops, x.tones[len(x.tones)-1].key)
		}
	}
	slices.Sort(tops)
	low, high := 0, 0
	if len(tops) > 0 {
		low, high = tops[len(tops)/20], tops[len(tops)-1-len(tops)/20]
	}
	louds := map[*part]func(int) func(timing.Rat) float64{}
	for _, p := range a.parts {
		louds[p] = ir.ByLine(a.p, p.player.ID, func(line int) func(timing.Rat) float64 { return a.loudAt(p.player.ID, line) })
	}
	loud, notes := make([]float64, n), make([]float64, n)
	for _, l := range a.lines {
		for i := range l.events {
			e := &l.events[i]
			x := louds[l.part](e.Line)(e.At)
			if e.Note.With != "" {
				x = loudness[e.Note.With]
			}
			loud[e.bar] += x
			notes[e.bar]++
		}
	}
	for i := range a.bars {
		b, t := &a.bars[i], &a.tension[i]
		t.Measure, t.Place = b.Number, a.span(i, i+1)
		key := a.keyOf[i]
		time, changes := 0.0, 0
		for k := b.from; k < b.to; k++ {
			x := &a.slices[k]
			if k > b.from && a.chordAt[k] != a.chordAt[k-1] {
				changes++
			}
			if len(x.tones) == 0 {
				continue
			}
			time += x.quarters
			t.Dissonance += x.quarters * min(1, 2*x.rough())
			out := 0.0
			for _, q := range x.tones {
				if !key.Has(q.pitch) {
					out += 1 / float64(len(x.tones))
				}
			}
			far := 0.0
			if c := a.chords[a.chordAt[k]]; c.shape != nil {
				// Steps on the circle of fifths from the home chord, at most 6.
				s := (c.root - key.Lowest() + 12) * 7 % 12
				far = float64(min(s, 12-s)) / 6
			}
			t.Key += x.quarters * (0.5*out + 0.5*far)
			if high > low {
				t.Height += x.quarters * min(1, max(0, float64(x.tones[len(x.tones)-1].key-low)/float64(high-low)))
			} else {
				t.Height += x.quarters * 0.5
			}
		}
		if time > 0 {
			t.Dissonance, t.Key, t.Height = t.Dissonance/time, t.Key/time, t.Height/time
		}
		t.Density = 1 - math.Exp(-a.pulses[i].density/6)
		if notes[i] > 0 {
			t.Loudness = loud[i] / notes[i]
		}
		t.Chords = min(1, float64(changes)/4)
	}
	for _, c := range a.ends {
		a.tension[c.bar].Rest = map[string]float64{"full": 0.15, "plagal": 0.1, "half": 0.05}[c.name]
	}
	w := a.style.tension
	for i := range a.tension {
		t := &a.tension[i]
		if notes[i] > 0 {
			t.Total = w[0]*t.Dissonance + w[1]*t.Key + w[2]*t.Height + w[3]*t.Density + w[4]*t.Loudness + w[5]*t.Chords
			t.Total = max(0, t.Total-t.Rest)
		}
		for _, x := range []*float64{&t.Total, &t.Dissonance, &t.Key, &t.Height, &t.Density, &t.Loudness, &t.Chords} {
			*x = round(*x)
		}
	}
}

// tensions reports the shape of the curve.
func (a *analyzer) tensions() {
	n := len(a.tension)
	if a.enough("structure") != "" {
		return
	}
	top := 0
	sorted := make([]float64, 0, n)
	for i, t := range a.tension {
		if t.Total > a.tension[top].Total {
			top = i
		}
		sorted = append(sorted, t.Total)
	}
	slices.Sort(sorted)
	a.count.spread = sorted[n-1-n/10] - sorted[n/10]
	a.count.peak = float64(top) / float64(n-1)
	end := 0.0
	for _, t := range a.tension[n-max(1, n/10):] {
		end += t.Total / float64(max(1, n/10))
	}
	a.count.release = a.tension[top].Total - end

	if a.count.spread < 0.08 {
		if n >= 16 {
			a.add(Finding{Code: "M502", Kind: Interpretation,
				Message:  "The tension hardly changes in the whole piece.",
				Evidence: []string{fmt.Sprintf("most measures are between %.2f and %.2f", sorted[n/10], sorted[n-1-n/10])}, Place: a.span(0, n)})
		}
		return
	}
	t := a.tension[top]
	a.add(Finding{Code: "M501", Kind: Interpretation,
		Message: fmt.Sprintf("The tension is highest here, after %.0f%% of the measures.", 100*float64(top)/float64(n)),
		Evidence: []string{fmt.Sprintf("tension %.2f; the mean is %.2f", t.Total, mean(sorted)),
			fmt.Sprintf("dissonance %.2f, key %.2f, height %.2f, density %.2f, loudness %.2f, chords %.2f", t.Dissonance, t.Key, t.Height, t.Density, t.Loudness, t.Chords)},
		Place: a.span(top, top+1)})
}

func mean(x []float64) (m float64) {
	for _, v := range x {
		m += v / float64(len(x))
	}
	return m
}
