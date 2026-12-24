package plan

import (
	"muselang/internal/source"
	"muselang/internal/theory"
	"muselang/internal/timing"
)

// Version is the version of the plan format. The engine refuses others.
const Version = 1

// Plan is one piece as timed notes. The engine plays it without knowing any music theory.
// The format is described in docs/spec/plan.md.
type Plan struct {
	Version  int               `json:"version"`
	Title    string            `json:"title"`
	Length   timing.Flicks     `json:"length"`
	Gain     float64           `json:"gain"` // of everything together; 1 changes nothing
	Room     *Room             `json:"room,omitempty"`
	Tracks   []Track           `json:"tracks"`
	Texts    map[string]string `json:"texts,omitempty"` // checked content of sound files, by path
	Notes    []Note            `json:"notes"`           // by start
	Measures []Measure         `json:"-"`               // in the order of playing
	Tempos   []timing.Step     `json:"-"`
	End      timing.Rat        `json:"-"`
	Credits  []string          `json:"-"`
	Warnings []string          `json:"-"` // about the sounds, for the user
	Free     []string          `json:"-"` // pieces with a tempo of their own, which the measures do not follow
}

// Room is the room that the players are in.
type Room struct {
	Seconds float64 `json:"seconds"` // until a sound has died away
	Amount  float64 `json:"amount"`  // how loud the echoes are, next to the players
}

// Rooms are the rooms that a user can choose.
var Rooms = map[string]*Room{
	"none":   nil,
	"small":  {Seconds: 0.7, Amount: 0.15},
	"hall":   {Seconds: 1.6, Amount: 0.2},
	"church": {Seconds: 3.2, Amount: 0.35},
}

// RoomFor chooses a room when the user did not: a few players sit in a small one.
func RoomFor(p *Plan) string {
	players := map[string]bool{}
	for _, t := range p.Tracks {
		players[t.Name] = true // one player may have several tracks
	}
	if len(players) < 5 {
		return "small"
	}
	return "hall"
}

// Track is one player.
type Track struct {
	Name       string            `json:"name"`
	Instrument string            `json:"instrument"`
	Synth      string            `json:"synth"`         // tone of the built-in synth
	SFZ        string            `json:"sfz,omitempty"` // recorded sound, used in place of the synth
	SFZGain    float64           `json:"sfzGain,omitempty"`
	Gain       float64           `json:"gain"` // 1 leaves the sound as it is
	Pan        float64           `json:"pan"`  // -1 is left, 1 is right
	Fade       []Point           `json:"fade,omitempty"`
	Own        string            `json:"-"` // an SFZ file that the piece brings itself
	Techniques map[string]string `json:"-"` // more of them, by style
	Program    int               `json:"-"`
	Drums      bool              `json:"-"`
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
	File     string        `json:"-"`
	Span     source.Span   `json:"-"`
	At       timing.Rat    `json:"-"`
	Until    timing.Rat    `json:"-"`
	Text     string        `json:"-"` // sung syllable
	Style    string        `json:"-"` // short, pluck, tremolo or smooth, for choosing a recording
	Again    bool          `json:"-"` // goes on with the tremolo of the note before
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
