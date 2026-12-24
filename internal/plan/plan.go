package plan

import (
	"muselang/internal/theory"
	"muselang/internal/timing"
)

// Version is the version of the plan format. The engine refuses others.
const Version = 1

// Plan is one piece as timed notes. The engine plays it without knowing any music theory.
// The format is described in docs/spec/plan.md.
type Plan struct {
	Version  int           `json:"version"`
	Title    string        `json:"title"`
	Length   timing.Flicks `json:"length"`
	Gain     float64       `json:"gain"` // of everything together; 1 changes nothing
	Tracks   []Track       `json:"tracks"`
	Notes    []Note        `json:"notes"` // by start
	Measures []Measure     `json:"-"`     // in the order of playing
	Tempos   []timing.Step `json:"-"`
	End      timing.Rat    `json:"-"`
	Credits  []string      `json:"-"`
	Free     []string      `json:"-"` // pieces with a tempo of their own, which the measures do not follow
}

// Track is one player.
type Track struct {
	Name       string  `json:"name"`
	Instrument string  `json:"instrument"`
	Synth      string  `json:"synth"`         // tone of the built-in synth
	SFZ        string  `json:"sfz,omitempty"` // recorded sound, used in place of the synth
	SFZGain    float64 `json:"sfzGain,omitempty"`
	Gain       float64 `json:"gain"` // 1 leaves the sound as it is
	Pan        float64 `json:"pan"`  // -1 is left, 1 is right
	Fade       []Point `json:"fade,omitempty"`
	Program    int     `json:"-"`
	Drums      bool    `json:"-"`
}

// Point is how loud a track is at a time. Between two points it changes evenly.
type Point struct {
	At   timing.Flicks `json:"at"`
	Gain float64       `json:"gain"`
}

// Note is one key of one track. The musical positions are kept for MIDI, which counts beats.
type Note struct {
	Start    timing.Flicks `json:"start"`
	Length   timing.Flicks `json:"length"`
	Track    int           `json:"track"`
	Key      int           `json:"key"`
	Velocity int           `json:"velocity"` // 1 to 127
	Line     int           `json:"line"`     // in the source
	At       timing.Rat    `json:"-"`
	Until    timing.Rat    `json:"-"`
	Text     string        `json:"-"` // sung syllable
}

// Measure is a played measure.
type Measure struct {
	Number int
	Time   int // 2 for the second time it is played
	At     timing.Rat
	Start  timing.Flicks
	Meter  timing.Meter
	Key    theory.Key
}
