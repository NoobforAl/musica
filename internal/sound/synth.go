package sound

import (
	"fmt"

	"musicalang/internal/syntax"
)

// The limits are the same in engine/src/plan/plan.cpp.
const (
	maxWaves = 8
	lowest   = 20    // Hz
	highest  = 20000 // Hz
)

// Shapes are the waves of the synth.
var Shapes = []string{"sine", "triangle", "saw", "square", "noise"}

// Synth is a sound made of waves. Times are in seconds.
type Synth struct {
	Waves    []Wave   `json:"waves"`
	Attack   float64  `json:"attack"`  // until it is loudest
	Decay    float64  `json:"decay"`   // from there to sustain
	Sustain  float64  `json:"sustain"` // how loud a held note stays; 1 is as loud as at first
	Release  float64  `json:"release"` // until it is silent after the end of the note
	Lowpass  *Filter  `json:"lowpass,omitempty"`
	Highpass *Filter  `json:"highpass,omitempty"`
	Vibrato  *Vibrato `json:"vibrato,omitempty"`
}

// Wave is one of the waves that sound together.
type Wave struct {
	Shape  string  `json:"shape"`
	Level  float64 `json:"level"` // next to the other waves
	Octave int     `json:"octave,omitempty"`
	Detune float64 `json:"detune,omitempty"` // cents; there are two of it, one lower and one higher
}

// Filter takes away what is above or below a frequency.
type Filter struct {
	Hertz float64 `json:"hertz"`
	Sharp float64 `json:"sharp,omitempty"` // how much stronger the sound is just at the border, 0 to 1
}

// Vibrato moves the pitch up and down.
type Vibrato struct {
	Hertz float64 `json:"hertz"`
	Cents float64 `json:"cents"`
}

// ReadSynth reads synth { }. It returns nil after a mistake.
func ReadSynth(block syntax.Property, fail Fail) *Synth {
	s := &Synth{Attack: 0.01, Sustain: 1, Release: 0.2}
	ok := true
	seen := map[string]bool{}
	for _, p := range block.Block {
		word := p.Name.Text
		if seen[word] && word != "wave" {
			fail(p.Name.Span, "E221", word+" is here twice.", "Remove one of them.")
			ok = false
			continue
		}
		seen[word] = true
		r := read(p, fail)
		switch word {
		case "wave":
			s.Waves = append(s.Waves, r.wave())
		case "attack":
			s.Attack = r.amount(millis, 0, 10_000) / 1000
		case "decay":
			s.Decay = r.amount(millis, 0, 60_000) / 1000
		case "sustain":
			s.Sustain = r.amount(percent, 0, 100) / 100
		case "release":
			s.Release = r.amount(millis, 0, 10_000) / 1000
		case "lowpass":
			s.Lowpass = r.filter()
		case "highpass":
			s.Highpass = r.filter()
		case "vibrato":
			s.Vibrato = &Vibrato{r.amount(hertz, 0.1, 20), r.amount(cents, 0, 200)}
		}
		r.end()
		ok = ok && !r.bad
	}
	if ok && len(s.Waves) == 0 {
		fail(block.Name.Span, "E221", "This synth has no wave, so it is silent.", "Write a wave in it, such as "+examples["wave"])
		return nil
	}
	if len(s.Waves) > maxWaves {
		fail(block.Name.Span, "E221", fmt.Sprintf("This synth has %d waves, but Musica plays %d at most.", len(s.Waves), maxWaves), "Remove some of them.")
		return nil
	}
	if !ok {
		return nil
	}
	return s
}

func (r *reader) wave() Wave {
	w := Wave{Level: 1}
	if len(r.rest) == 0 {
		r.needs("a shape")
		return w
	}
	w.Shape = r.option(Shapes...)
	if r.starts() {
		w.Level = r.amount(percent, 1, 100) / 100
	}
	for r.more() {
		switch r.option("octave", "detune") {
		case "octave":
			r.what = "octave"
			before := r.rest
			x := r.amount(count, -4, 4)
			if w.Octave = int(x); !r.bad && float64(w.Octave) != x {
				r.wrong(before[0].Span, "octave needs a whole number.", "Write octave 1 or octave -1")
			}
		case "detune":
			r.what = "detune"
			w.Detune = r.amount(cents, 0, 100)
		}
	}
	if w.Shape == "noise" && !r.bad && (w.Octave != 0 || w.Detune != 0) {
		r.wrong(r.p.Name.Span, "Noise has no pitch, so it cannot be moved.", "Remove octave and detune.")
	}
	return w
}

func (r *reader) filter() *Filter {
	f := &Filter{Hertz: r.amount(hertz, lowest, highest)}
	if r.more() && r.option("sharp") != "" {
		r.what = "sharp"
		f.Sharp = r.amount(percent, 0, 100) / 100
	}
	return f
}
