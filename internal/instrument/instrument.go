// Package instrument says what Musica knows about instruments: what they play, how they are
// written, what one person can do with them, and how they sound. The instruments themselves
// are data, in the folder library and in people's own files.
package instrument

import (
	"maps"
	"slices"

	"musicalang/internal/sound"
)

// Instrument is what an instrument block says. Only the name is always there.
type Instrument struct {
	Name string `json:"name"`
	Like string `json:"like,omitempty"` // the instrument of the library that it was made from

	Low  string `json:"low,omitempty"` // sounding range; empty when it has no limits
	High string `json:"high,omitempty"`

	Clef    string `json:"clef,omitempty"`
	Written string `json:"written,omitempty"` // printed higher or lower than it sounds: "up M2"

	Kind  Kind     `json:"kind,omitempty"`
	Voice bool     `json:"voice,omitempty"`
	Open  []string `json:"open,omitempty"` // the open strings, in the order they are strung
	Frets int      `json:"frets,omitempty"`
	Drums []string `json:"drums,omitempty"` // names used in place of pitches

	Sound
	Layers []*Instrument `json:"layers,omitempty"` // sounds played together, in place of its own
}

// Sound is how an instrument is heard.
type Sound struct {
	Tone       string            `json:"tone,omitempty"`     // of the built-in synth
	Plugin     *sound.Plugin     `json:"plugin,omitempty"`   // in place of all of these, if it is on this computer
	Synth      *sound.Synth      `json:"synth,omitempty"`    // in place of the tone
	Midi       int               `json:"midi,omitempty"`     // General MIDI program, counted from 1
	Recorded   string            `json:"recorded,omitempty"` // whose recordings are used, if there are any
	File       string            `json:"file,omitempty"`     // an SFZ file of its own, used first
	Techniques map[string]string `json:"techniques,omitempty"`
	Volume     float64           `json:"volume,omitempty"` // 1 changes nothing; 0 means that nothing was said
	Octave     int               `json:"octave,omitempty"`
	Softest    string            `json:"softest,omitempty"` // it is silent when the music is softer
	Loudest    string            `json:"loudest,omitempty"`
}

// Kind is how an instrument makes its notes, as far as it limits what one person can play.
type Kind string

const (
	Keyboard Kind = "keyboard" // two hands on keys
	Fretted  Kind = "fretted"
	Bowed    Kind = "bowed"
	Wind     Kind = "wind"  // one note at a time; also voices
	Fixed    Kind = "fixed" // has only its own notes, such as a harp or a marimba
	Kit      Kind = "drums" // drums for two hands and two feet
)

// Tones are the sounds of the built-in synth.
var Tones = []string{"struck", "plucked", "bowed", "blown", "reed", "brass", "organ", "voice", "drums"}

// Unpitched reports whether the instrument uses drum names in place of pitches.
func (i *Instrument) Unpitched() bool { return i.Kind == Kit }

// Same reports whether another instrument has the same strings or drums, so that music for one
// is music for the other.
func (i *Instrument) Same(x *Instrument) bool {
	return i != nil && x != nil && i.Kind == x.Kind &&
		(len(i.Open) > 0 && slices.Equal(i.Open, x.Open) || len(i.Drums) > 0 && slices.Equal(i.Drums, x.Drums))
}

// Parts are the sounds that play together: the layers, or the instrument itself.
func (i *Instrument) Parts() []*Instrument {
	if len(i.Layers) == 0 {
		return []*Instrument{i}
	}
	return i.Layers
}

// drumKeys are the General MIDI keys of the drums. Drums that General MIDI does not have get
// the key of the nearest one. Within one instrument, each drum needs its own key.
var drumKeys = map[string]int{
	"kick": 36, "snare": 38, "rim": 37, "tom1": 48, "tom2": 45, "tom3": 41,
	"hihat": 42, "openhat": 46, "ride": 51, "crash": 49,

	"bassdrum": 35, "cymbals": 57, "suspended": 49, "gong": 52, "triangle": 81, "tambourine": 54,
	"sleighbells": 83, "whip": 39, "woodblock": 76,

	"conga": 63, "tumba": 64, "bongohigh": 60, "bongolow": 61, "claves": 75, "guiro": 73,
	"cowbell": 56, "cabasa": 69, "shaker": 70, "agogohigh": 67, "agogolow": 68,

	"cajon": 36, "cajonslap": 38, "darbuka": 64, "darbukarim": 62, "framedrum": 41,
}

// DrumKey is the MIDI key of a drum.
func DrumKey(drum string) int {
	if k, ok := drumKeys[drum]; ok {
		return k
	}
	return 37
}

// DrumNames lists the drums in alphabetical order.
func DrumNames() []string { return slices.Sorted(maps.Keys(drumKeys)) }

// standard is the tuning that the chord shapes are for.
var standard = []string{"E2", "A2", "D3", "G3", "B3", "E4"}

// ChordShapes reports whether the chord shapes fit the instrument.
func (i *Instrument) ChordShapes() bool { return i.Kind == Fretted && slices.Equal(i.Open, standard) }

// Shapes are guitar chords in standard tuning, lowest string first; x is not played.
var Shapes = map[string]string{
	"A": "x02220", "Am": "x02210", "A7": "x02020", "B7": "x21202", "Bm": "x24432",
	"C": "x32010", "C7": "x32310", "D": "xx0232", "Dm": "xx0231", "D7": "xx0212",
	"E": "022100", "Em": "022000", "E7": "020100", "F": "133211", "G": "320003", "G7": "320001",
}
