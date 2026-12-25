package analysis

import (
	"maps"
	"slices"
)

// span is the usual range of a measurement. Outside of it the rating falls evenly, and it is 0
// at a distance of soft.
type span struct{ low, high, soft float64 }

func (s span) rate(x float64) float64 {
	d := max(s.low-x, x-s.high, 0)
	return max(0, 1-d/s.soft)
}

// style says what is usual in a kind of music.
type style struct {
	about   string
	quiet   map[string]bool    // findings that say nothing here
	usual   map[string]span    // by measurement, in place of the general ones
	weights map[string]float64 // by measurement; 1 is usual
	tension [6]float64         // dissonance, key, height, density, loudness, chords; the sum is 1
}

func set(codes ...string) map[string]bool {
	out := map[string]bool{}
	for _, c := range codes {
		out[c] = true
	}
	return out
}

var even = [6]float64{0.2, 0.1, 0.2, 0.2, 0.25, 0.05}

// Most ranges of general, classical, baroque and romantic hold the middle 80% of real scores that
// were measured. The others are judgements. See docs/deep-check.md.
var styles = map[string]*style{
	"general": {
		about: "Nothing special is expected.", quiet: set("M103", "M104"), tension: even},
	"classical": {
		about: "Clear keys, independent voices and balanced phrases.", tension: even,
		usual: map[string]span{
			"harmony.chords": {0.9, 1, 0.1}, "harmony.dissonance": {0, 0.12, 0.1}, "harmony.motion": {0.9, 2.3, 1.5}, "harmony.key": {0.9, 1, 0.15}, "melody.steps": {0.42, 0.72, 0.25},
			"rhythm.variety": {1.3, 2.3, 0.7}, "rhythm.syncopation": {0, 0.11, 0.3}, "structure.return": {0.25, 0.8, 0.15}, "structure.endings": {0.33, 1, 0.25}, "coherence.balance": {0.72, 0.92, 0.12},
		},
		weights: map[string]float64{"harmony.parallels": 1}},
	"baroque": {
		about: "Independent voices that share ideas, steady movement and frequent changes of chord.", quiet: set("M301", "M502"),
		tension: [6]float64{0.25, 0.15, 0.2, 0.25, 0.05, 0.1},
		usual: map[string]span{
			"harmony.chords": {0.9, 1, 0.1}, "harmony.dissonance": {0, 0.12, 0.1}, "harmony.motion": {1.8, 4.1, 1.5}, "harmony.key": {0.92, 1, 0.15}, "melody.steps": {0.6, 0.82, 0.25},
			"rhythm.variety": {0.8, 1.9, 0.7}, "rhythm.syncopation": {0, 0.1, 0.3}, "structure.return": {0.08, 0.5, 0.1}, "structure.passages": {0, 0.5, 0.1},
		},
		weights: map[string]float64{"harmony.parallels": 1, "coherence.ideas": 2}},
	"romantic": {
		about: "Rich harmony, wide melodies and strong changes of tension.", quiet: set("M103", "M104", "M202"),
		tension: [6]float64{0.2, 0.15, 0.2, 0.15, 0.25, 0.05},
		usual: map[string]span{
			"harmony.chords": {0.84, 1, 0.12}, "harmony.dissonance": {0, 0.15, 0.12}, "harmony.key": {0.77, 1, 0.2}, "melody.steps": {0.33, 0.7, 0.25}, "melody.turning": {0.35, 0.75, 0.15}, "melody.reach": {6, 40, 10},
			"rhythm.variety": {0.8, 2.8, 0.7},
		},
		weights: map[string]float64{"tension.spread": 2}},
	"jazz": {
		about: "Sevenths and richer chords, and accents between the beats.", quiet: set("M101", "M103", "M104", "M202", "M303"),
		tension: even,
		usual: map[string]span{
			"harmony.chords": {0.7, 1, 0.2}, "harmony.dissonance": {0.05, 0.35, 0.2}, "harmony.key": {0.65, 1, 0.2}, "melody.steps": {0.3, 0.8, 0.25}, "rhythm.syncopation": {0.05, 0.9, 0.4},
		},
		weights: map[string]float64{"harmony.loose": 0, "rhythm.syncopation": 2}},
	"contemporary": {
		about: "Free use of dissonance, without a fixed key.", quiet: set("M101", "M102", "M103", "M104", "M105", "M106", "M202"),
		tension: [6]float64{0.25, 0, 0.2, 0.25, 0.25, 0.05},
		usual: map[string]span{
			"harmony.dissonance": {0, 0.5, 0.2}, "harmony.motion": {0, 6, 3}, "melody.steps": {0.15, 0.9, 0.25}, "melody.reach": {5, 48, 10}, "melody.turning": {0.2, 0.85, 0.15}, "melody.leaps": {0, 10, 10},
			"rhythm.syncopation": {0, 1, 0.5}, "rhythm.variety": {0.5, 3.5, 0.7}, "rhythm.density": {0.2, 10, 4}, "structure.return": {0, 0.9, 0.1}, "structure.passages": {0, 0.9, 0.1},
		},
		weights: map[string]float64{"harmony.key": 0, "harmony.chords": 0, "harmony.loose": 0, "structure.endings": 0}},
	"minimalist": {
		about: "Few ideas that repeat and change slowly.", quiet: set("M101", "M103", "M104", "M105", "M203", "M301", "M502"),
		tension: [6]float64{0.15, 0.1, 0.2, 0.3, 0.2, 0.05},
		usual: map[string]span{
			"harmony.motion": {0, 2, 2}, "melody.reach": {2, 24, 10}, "melody.tones": {0.8, 3.5, 1}, "melody.turning": {0.1, 0.9, 0.15}, "rhythm.variety": {0, 1.5, 1}, "structure.return": {0.5, 1, 0.3},
			"structure.passages": {0.4, 1, 0.3}, "tension.spread": {0.02, 0.4, 0.2}, "coherence.ideas": {0.4, 1, 0.3}, "coherence.balance": {0.8, 1, 0.2},
		},
		weights: map[string]float64{"structure.endings": 0, "tension.release": 0}},
	"experimental": {
		about: "Hardly anything is expected.", quiet: set("M101", "M102", "M103", "M104", "M105", "M106", "M201", "M202", "M203", "M502", "M601"),
		tension: [6]float64{0.25, 0, 0.2, 0.25, 0.25, 0.05},
		usual: map[string]span{
			"harmony.dissonance": {0, 1, 1}, "harmony.motion": {0, 10, 5}, "melody.steps": {0, 1, 1}, "melody.reach": {0, 88, 10}, "melody.tones": {0, 6, 1}, "melody.turning": {0, 1, 1}, "melody.leaps": {0, 100, 10},
			"rhythm.syncopation": {0, 3, 1}, "rhythm.variety": {0, 5, 1}, "rhythm.density": {0, 20, 5}, "rhythm.flow": {0, 4, 1}, "structure.return": {0, 1, 1}, "structure.passages": {0, 1, 1},
			"tension.spread": {0, 1, 1}, "coherence.ideas": {0, 1, 1}, "coherence.balance": {0, 1, 1},
		},
		weights: map[string]float64{"harmony.key": 0, "harmony.chords": 0, "harmony.loose": 0, "structure.endings": 0, "tension.release": 0}},
}

// Styles are the names of all styles, in order.
func Styles() []string { return slices.Sorted(maps.Keys(styles)) }

// About says in a few words what a style expects.
func About(name string) string {
	if s := styles[name]; s != nil {
		return s.about
	}
	return ""
}
