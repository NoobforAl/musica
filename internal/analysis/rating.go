package analysis

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Subjects are the six ratings, in the order in which they are shown.
var Subjects = []string{"harmony", "melody", "rhythm", "structure", "tension", "coherence"}

// Rating says how usual a subject is for the style, from 0 to 100. It does not say how good or
// how beautiful the music is.
type Rating struct {
	Subject string `json:"subject"`
	Value   *int   `json:"value"`         // nil if there is not enough music to say
	Why     string `json:"why,omitempty"` // what is missing
	Parts   []Part `json:"parts,omitempty"`
}

// Part is one measurement.
type Part struct {
	Name   string  `json:"name"`
	About  string  `json:"about"`
	Value  float64 `json:"value"`
	Low    float64 `json:"low"` // the usual range
	High   float64 `json:"high"`
	Score  float64 `json:"score"` // from 0 to 1
	Weight float64 `json:"weight"`
}

// counted are the numbers that the parts of the check collect.
type counted struct {
	notes, loose, parallels int

	tune, moves, steps, repeated, wild, unbalanced, reach int
	turning, tones                                        float64

	ideas                 float64
	spread, peak, release float64
}

// measure is one measurement with its usual range in the general style.
type measure struct {
	name, about string
	usual       span
	weight      float64
	value       func(*analyzer) (float64, bool)
}

func per100(n, of int) (float64, bool) { return 100 * float64(n) / float64(max(1, of)), of > 0 }

var measures = []measure{
	{"harmony.chords", "share of the sound that belongs to a chord", span{0.88, 1, 0.12}, 1, func(a *analyzer) (float64, bool) {
		in, all := 0.0, 0.0
		for _, c := range a.chords {
			for _, x := range a.slices[c.from:c.to] {
				for _, t := range x.tones {
					all += x.quarters
					if c.has(t.key) {
						in += x.quarters
					}
				}
			}
		}
		return in / max(all, 1e-9), all > 0
	}},
	{"harmony.dissonance", "how much the notes rub, 0 to 1", span{0, 0.14, 0.12}, 1, func(a *analyzer) (float64, bool) {
		sum, all := 0.0, 0.0
		for i := range a.slices {
			if x := &a.slices[i]; len(x.tones) > 1 {
				sum += x.quarters * x.rough()
				all += x.quarters
			}
		}
		return sum / max(all, 1e-9), all > 0
	}},
	{"harmony.motion", "chords in a measure", span{0.4, 4, 2}, 0.5, func(a *analyzer) (float64, bool) {
		n := 0
		for _, c := range a.chords {
			if c.shape != nil {
				n++
			}
		}
		return float64(n) / float64(len(a.bars)), true
	}},
	{"harmony.key", "share of the notes that belong to the key", span{0.85, 1, 0.2}, 1, func(a *analyzer) (float64, bool) {
		in, all := 0.0, 0.0
		for _, x := range a.slices {
			for _, t := range x.tones {
				all += x.quarters
				if a.keyOf[x.bar].Has(t.pitch) {
					in += x.quarters
				}
			}
		}
		return in / max(all, 1e-9), all > 0
	}},
	{"harmony.loose", "dissonances that come and go by leap, in 100 notes", span{0, 0.6, 2.5}, 1, func(a *analyzer) (float64, bool) {
		return per100(a.count.loose, a.count.notes)
	}},
	{"harmony.parallels", "parallel fifths and octaves, in 100 notes", span{0, 0.2, 2}, 0, func(a *analyzer) (float64, bool) {
		return per100(a.count.parallels, a.count.notes)
	}},
	{"melody.reach", "semitones from the lowest to the highest note", span{6, 29, 8}, 0.5, func(a *analyzer) (float64, bool) {
		return float64(a.count.reach), true
	}},
	{"melody.steps", "share of the moves that are steps", span{0.4, 0.82, 0.25}, 2, func(a *analyzer) (float64, bool) {
		return float64(a.count.steps) / float64(max(1, a.count.moves)), a.count.moves > 0
	}},
	{"melody.tones", "variety of the notes, in bits", span{1.9, 4.6, 1}, 0.5, func(a *analyzer) (float64, bool) { return a.count.tones, true }},
	{"melody.turning", "how often the direction changes, 0 to 1", span{0.35, 0.6, 0.15}, 1, func(a *analyzer) (float64, bool) {
		return a.count.turning, a.count.moves > 2
	}},
	{"melody.leaps", "large leaps in a row and wide leaps that are not balanced, in 100 notes", span{0, 1.3, 5}, 1, func(a *analyzer) (float64, bool) {
		return per100(a.count.wild+a.count.unbalanced, a.count.tune)
	}},
	{"rhythm.variety", "variety of the lengths in the melodies, in bits", span{0.8, 2.7, 0.7}, 1, func(a *analyzer) (float64, bool) {
		return a.lengths, a.count.tune > 0
	}},
	{"rhythm.syncopation", "how strongly the accents fall between the beats", span{0, 0.2, 0.4}, 1, func(a *analyzer) (float64, bool) {
		sum, n := 0.0, 0
		for _, p := range a.pulses {
			if p.starts > 0 {
				sum, n = sum+p.syncopated, n+1
			}
		}
		return sum / float64(max(1, n)), n > 0
	}},
	{"rhythm.density", "how many notes start in a second", span{1, 7.2, 4}, 0.5, func(a *analyzer) (float64, bool) {
		sum, n := 0.0, 0
		for _, p := range a.pulses {
			if p.starts > 0 {
				sum, n = sum+p.density, n+1
			}
		}
		return sum / float64(max(1, n)), n > 0
	}},
	{"rhythm.flow", "how much the number of notes changes from measure to measure", span{0, 1, 0.6}, 0.5, func(a *analyzer) (float64, bool) {
		sum, n := 0.0, 0
		for i := 1; i < len(a.pulses); i++ {
			if x, y := a.pulses[i-1].density, a.pulses[i].density; x > 0 && y > 0 {
				sum, n = sum+math.Abs(math.Log2(y/x)), n+1
			}
		}
		return sum / float64(max(1, n)), n > 0
	}},
	{"structure.return", "share of the measures that are much like an earlier one", span{0.1, 0.76, 0.1}, 1, func(a *analyzer) (float64, bool) {
		n := 0
		for _, x := range a.nearest {
			if x >= 0.8 {
				n++
			}
		}
		return float64(n) / float64(max(1, len(a.nearest))), true
	}},

	{"structure.passages", "share of the measures that belong to a passage much like an earlier one", span{0.05, 0.7, 0.1}, 1, func(a *analyzer) (float64, bool) {
		n, in := a.tabled, 0
		for i := 1; i < n; i++ {
			for k := range i {
				before := k > 0 && a.like(i-1, k-1) >= 0.75
				after := i+1 < n && k+1 < i && a.like(i+1, k+1) >= 0.75
				if a.like(i, k) >= 0.75 && (before || after) && !a.looked[i].empty {
					in++
					break
				}
			}
		}
		return float64(in) / float64(max(1, n)), n > 1
	}},
	{"structure.endings", "share of the phrases that end with a cadence", span{0.28, 1, 0.25}, 1, func(a *analyzer) (float64, bool) {
		n, good := 0, 0
		for _, p := range a.phrases {
			if p.line != a.main {
				continue
			}
			n++
			last := a.chordAt[p.line.events[p.to-1].to-1]
			for _, c := range a.ends {
				if c.at == last {
					good++
					break
				}
			}
		}
		return float64(good) / float64(max(1, n)), n >= 3 && !a.single
	}},
	{"tension.spread", "distance between calm and tense measures", span{0.16, 0.4, 0.12}, 1, func(a *analyzer) (float64, bool) { return a.count.spread, true }},

	{"tension.release", "how far the tension falls from its highest place to the end", span{0.1, 0.46, 0.12}, 1, func(a *analyzer) (float64, bool) {
		return a.count.release, a.count.spread >= 0.08
	}},
	{"tension.arc", "how evenly the tension moves from measure to measure, 0 to 1", span{0.35, 1, 0.35}, 2, func(a *analyzer) (float64, bool) {
		var x []float64
		for _, t := range a.tension {
			if t.Total > 0 {
				x = append(x, t.Total+t.Rest)
			}
		}
		m, all, next := mean(x), 0.0, 0.0
		for i := range x {
			all += (x[i] - m) * (x[i] - m)
			if i > 0 {
				next += (x[i] - m) * (x[i-1] - m)
			}
		}
		return next / max(all, 1e-9), all > 0
	}},
	{"coherence.ideas", "share of the melody notes in ideas that come back", span{0.25, 0.9, 0.2}, 2, func(a *analyzer) (float64, bool) {
		return a.count.ideas, true
	}},
	{"coherence.balance", "how much each measure is like the nearest earlier one, 0 to 1", span{0.66, 0.95, 0.12}, 1, func(a *analyzer) (float64, bool) {
		return mean(a.nearest[1:]), len(a.nearest) > 1
	}},
}

// Measurements are the names that weights in muse.toml can have.
func Measurements() (out []string) {
	for _, m := range measures {
		out = append(out, m.name)
	}
	return out
}

// Usual is the usual range of a measurement in the general style, and its weight.
func Usual(name string) (low, high, weight float64) {
	for _, m := range measures {
		if m.name == name {
			return m.usual.low, m.usual.high, m.weight
		}
	}
	return 0, 0, 0
}

// enough says what is missing to judge a subject, or "".
func (a *analyzer) enough(subject string) string {
	pitched, known, tune, all, bars := 0, 0, 0, 0, 0
	for _, l := range a.lines {
		all += len(l.events)
		for i := range l.events {
			pitched += min(1, len(l.events[i].pitches))
		}
		if l.tune() {
			tune += len(l.events)
		}
	}
	for _, c := range a.chords {
		if c.shape != nil {
			known++
		}
	}
	for i := range a.bars {
		if a.pulses[i].starts > 0 {
			bars++
		}
	}
	need := func(have, want int, what string) string {
		if have >= want {
			return ""
		}
		return fmt.Sprintf("it needs %d %s, and there are %d", want, what, have)
	}
	switch subject {
	case "harmony":
		if s := need(pitched, 12, "notes with a pitch"); s != "" {
			return s
		}
		return need(known, 3, "chords")
	case "melody":
		return need(tune, 8, "notes in a melody")
	case "rhythm":
		if s := need(all, 16, "notes"); s != "" {
			return s
		}
		return need(bars, 2, "measures with notes")
	case "tension": // in shorter pieces, the number did not tell real music from mixed measures
		return need(bars, 32, "measures with notes")
	case "coherence":
		if s := need(tune, 16, "notes in a melody"); s != "" {
			return s
		}
	}
	return need(bars, 8, "measures with notes")
}

func (a *analyzer) rate(weights map[string]float64) (out []Rating) {
	for _, subject := range Subjects {
		r := Rating{Subject: subject, Why: a.enough(subject)}
		if r.Why != "" {
			out = append(out, r)
			continue
		}
		sum, all := 0.0, 0.0
		for _, m := range measures {
			if m.name[:len(subject)] != subject {
				continue
			}
			usual, weight := m.usual, m.weight
			if s, ok := a.style.usual[m.name]; ok {
				usual = s
			}
			if w, ok := a.style.weights[m.name]; ok {
				weight = w
			}
			if w, ok := weights[m.name]; ok {
				weight = w
			}
			x, ok := m.value(a)
			if !ok || weight == 0 {
				continue
			}
			p := Part{Name: m.name, About: m.about, Value: round(x), Low: usual.low, High: usual.high, Score: round(usual.rate(x)), Weight: weight}
			r.Parts = append(r.Parts, p)
			sum, all = sum+weight*usual.rate(x), all+weight
		}
		if all == 0 {
			r.Why = "nothing is measured in this style"
		} else {
			v := int(math.Round(100 * sum / all))
			r.Value = &v
		}
		out = append(out, r)
	}
	return out
}

// strangers finds sections that share nothing with the others.
func (a *analyzer) strangers() {
	if len(a.form) < 3 {
		return
	}
	for i, x := range a.form {
		if x.to-x.from < 4 {
			continue
		}
		best := 0.0
		for k, y := range a.form {
			if k == i {
				continue
			}
			for p := x.from; p < x.to; p++ {
				for q := y.from; q < y.to; q++ {
					best = max(best, a.like(p, q))
				}
			}
		}
		shares := slices.ContainsFunc(a.motifs, func(m *motif) bool {
			in, out := false, false
			for _, u := range m.uses {
				b := u.line.events[u.from].bar
				if b >= x.from && b < x.to {
					in = true
				} else {
					out = true
				}
			}
			return in && out
		})
		if best >= 0.6 || shares {
			continue
		}
		a.add(Finding{Code: "M601", Kind: Interpretation,
			Message:  fmt.Sprintf("%s has little in common with the other sections.", a.called(x)),
			Evidence: []string{fmt.Sprintf("its most similar measure elsewhere is alike by %.0f%%", 100*best), "no idea of it comes back elsewhere"},
			Place:    a.span(x.from, x.to)})
	}
}

func (a *analyzer) called(x stretch) string {
	if x.written {
		return fmt.Sprintf("The section %q", x.name)
	}
	return "This part"
}

// About says in a few words what a rating is based on: the measurement that is furthest from
// what is usual, or else what was found.
func (r *Report) About(x Rating) string {
	low := -1
	for i, p := range x.Parts {
		if p.Score < 0.8 && (low < 0 || (1-p.Score)*p.Weight > (1-x.Parts[low].Score)*x.Parts[low].Weight) {
			low = i
		}
	}
	if low >= 0 {
		p := x.Parts[low]
		return fmt.Sprintf("%s: %.2f, usual is %.2f to %.2f", p.About, p.Value, p.Low, p.High)
	}
	count := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	switch x.Subject {
	case "harmony":
		return fmt.Sprintf("%s, %s, %s", r.Key.Name, count(len(r.Chords), "chord"), count(len(r.Cadences), "cadence"))
	case "melody":
		return count(r.Phrases, "phrase")
	case "structure":
		var names []string
		for _, s := range r.Sections[:min(12, len(r.Sections))] {
			names = append(names, s.Name)
		}
		return strings.Join(names, ", ")
	}
	return ""
}
