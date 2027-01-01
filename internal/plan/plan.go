package plan

import (
	"slices"
	"sort"

	"musicalang/internal/sound"
	"musicalang/internal/source"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Version is the version of the plan format. The engine refuses others.
const Version = 3

// Plan is one piece as timed notes. The engine plays it without knowing any music theory.
// The format is described in docs/spec/plan.md.
type Plan struct {
	Version  int               `json:"version"`
	Title    string            `json:"title"`
	Length   timing.Flicks     `json:"length"`
	Gain     float64           `json:"gain"` // of everything together; 1 changes nothing
	Room     *Room             `json:"room,omitempty"`
	Tracks   []Track           `json:"tracks"`
	Texts    map[string]string `json:"texts,omitempty"`   // checked content of sound files, by path
	Buses    []Track           `json:"buses,omitempty"`   // each is the sum of the tracks and buses before it that name it
	Effects  []Effect          `json:"effects,omitempty"` // on everything
	Notes    []Note            `json:"notes"`             // by start
	Clips    []Clip            `json:"clips,omitempty"`
	RoomName string            `json:"-"` // that the composer chose, or empty
	Measures []Measure         `json:"-"` // in the order of playing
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
		if t.File != "" {
			continue // a sound file
		}
		players[t.Name] = true // one player may have several tracks
	}
	if len(players) < 5 {
		return "small"
	}
	return "hall"
}

// Track is one player.
type Track struct {
	Name       string             `json:"name"`
	Instrument string             `json:"instrument"`
	Synth      string             `json:"synth"`            // tone of the built-in synth
	Design     *sound.Synth       `json:"design,omitempty"` // a synth that someone described, used in place of Synth
	Plugin     *Plugin            `json:"plugin,omitempty"` // an instrument from someone else, in place of all others
	SFZ        string             `json:"sfz,omitempty"`    // recorded sound, used in place of the synth
	SFZGain    float64            `json:"sfzGain,omitempty"`
	Gain       float64            `json:"gain"`            // 1 leaves the sound as it is
	Pan        float64            `json:"pan"`             // -1 is left, 1 is right
	Fades      [][]Point          `json:"fades,omitempty"` // they are multiplied
	Pans       []Point            `json:"pans,omitempty"`  // added to Pan
	Bass       float64            `json:"bass,omitempty"`  // these three in decibels, more or less
	Middle     float64            `json:"middle,omitempty"`
	Treble     float64            `json:"treble,omitempty"`
	Even       float64            `json:"even,omitempty"`    // 1 brings loud and soft closest together
	Echo       float64            `json:"echo"`              // how much goes into the room; 1 is as usual
	Room       *Room              `json:"room,omitempty"`    // in place of the room of the others
	Clip       string             `json:"clip,omitempty"`    // a sound file on this computer, in place of an instrument
	Effects    []Effect           `json:"effects,omitempty"` // before the fades, Gain and Pan
	Changes    map[string][]Point `json:"changes,omitempty"` // of bass, middle, treble, even and echo, in place of them
	Loud       float64            `json:"loud,omitempty"`    // what its sound is multiplied with later, for effects that depend on it
	Bus        int                `json:"bus,omitempty"`     // where its sound goes, counted from 1; 0 is the whole
	Pedals     []Span             `json:"pedals,omitempty"`  // when the strings of a piano are free to hum
	File       string             `json:"-"`                 // the same file as the piece names it
	RoomName   string             `json:"-"`                 // of its own room, or empty
	Own        string             `json:"-"`                 // an SFZ file that the piece brings itself
	Techniques map[string]string  `json:"-"`                 // more of them, by style
	Program    int                `json:"-"`
	Drums      bool               `json:"-"`
	Pedal      []Press            `json:"-"` // for MIDI; the notes are long enough already
}

// Span is a stretch of time.
type Span struct {
	Start  timing.Flicks `json:"start"`
	Length timing.Flicks `json:"length"`
}

// Press is the time that the pedal of a piano is down. One that begins where another ends is the
// pedal going up and down at once.
type Press struct{ Down, Up timing.Rat }

// Effect changes a sound. The values are named in docs/spec/plan.md.
type Effect struct {
	Kind    string             `json:"kind"`
	Values  map[string]float64 `json:"values"`
	Changes map[string][]Point `json:"changes,omitempty"` // in place of a value
	Plugin  *Plugin            `json:"plugin,omitempty"`
}

// Plugin is a program from someone else. Package plugins finds its file and checks that the
// person has allowed it.
type Plugin struct {
	Name   string  `json:"name"`
	File   string  `json:"file"`
	ID     string  `json:"id"`
	Params []Param `json:"params,omitempty"`
}

// Param is a setting of a plugin. Until its file is found, the values are from 0 to 1. Then
// they are in its own units.
type Param struct {
	Name    string  `json:"-"`
	ID      uint32  `json:"id"`
	Value   float64 `json:"value"`
	Changes []Point `json:"changes,omitempty"`
}

// NewPlugin is a plugin as a piece describes it, or nil.
func NewPlugin(p *sound.Plugin) *Plugin {
	if p == nil {
		return nil
	}
	out := &Plugin{Name: p.Name}
	for _, s := range p.Settings {
		out.Params = append(out.Params, Param{Name: s.Name, Value: s.Value})
	}
	return out
}

// Whole is a track with the volume, side and fades of the buses that it goes through.
func (p *Plan) Whole(t Track) Track {
	for t.Bus > 0 {
		b := p.Buses[t.Bus-1]
		t.Gain *= b.Gain
		t.Pan = min(max(t.Pan+b.Pan, -1), 1)
		t.Fades = slices.Concat(t.Fades, b.Fades)
		if len(t.Pans) == 0 {
			t.Pans = b.Pans
		}
		t.Bus = b.Bus
	}
	return t
}

// Designed reports whether the sound was changed in ways that only Musica can play.
func (p *Plan) Designed() bool {
	own := func(t Track) bool { return len(t.Effects) > 0 || t.Design != nil || t.Plugin != nil }
	return len(p.Effects) > 0 || slices.ContainsFunc(p.Tracks, own) || slices.ContainsFunc(p.Buses, own)
}

// Heard is the name under which a track can be heard alone. Players who share effects are
// one sound.
func (p *Plan) Heard(t Track) string {
	for t.Bus > 0 {
		t = p.Buses[t.Bus-1]
	}
	return t.Name
}

// Point is how loud a track is at a time, or how far to one side. Between two points it
// changes evenly.
type Point struct {
	At    timing.Flicks `json:"at"`
	Value float64       `json:"value"`
}

// Value is where a list of points stands at a time. Without points it is usual.
func Value(points []Point, at timing.Flicks, usual float64) float64 {
	i := sort.Search(len(points), func(i int) bool { return points[i].At > at })
	switch {
	case len(points) == 0:
		return usual
	case i == 0:
		return points[0].Value
	case i == len(points):
		return points[i-1].Value
	}
	a, b := points[i-1], points[i]
	return a.Value + (b.Value-a.Value)*float64(at-a.At)/float64(b.At-a.At)
}

// Clip is a sound file, or its beginning, at one time.
type Clip struct {
	Start  timing.Flicks `json:"start"`
	Length timing.Flicks `json:"length"`
	Track  int           `json:"track"`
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
	Until    timing.Rat    `json:"-"` // when the sound ends
	Off      timing.Rat    `json:"-"` // when the key goes up: with the pedal, that is earlier
	Keyed    timing.Flicks `json:"-"` // from Start until then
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
