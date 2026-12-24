package playability

// Limits are what a player can do.
type Limits struct {
	Span   int     // semitones that one hand reaches on a piano
	Frets  int     // neighbouring frets that the left hand covers on a guitar
	Frame  int     // the same in semitones on a violin, with notes together on two strings
	Breath float64 // seconds of sound without a chance to breathe
	Slow   float64 // how much more time than a professional the player needs
}

// Profiles are the players that people can choose. The numbers are a start: teachers have not
// reviewed them yet.
var Profiles = map[string]Limits{
	"beginner":     {Span: 11, Frets: 4, Frame: 5, Breath: 5, Slow: 3},
	"intermediate": {Span: 12, Frets: 4, Frame: 6, Breath: 8, Slow: 2},
	"advanced":     {Span: 14, Frets: 5, Frame: 8, Breath: 12, Slow: 1.3},
	"professional": {Span: 16, Frets: 6, Frame: 10, Breath: 16, Slow: 1},
}

// Usual is the profile when nobody chose one.
const Usual = "advanced"

// What a professional needs, in seconds.
const (
	stroke    = 0.050 // from one note to the next, with one hand
	sameKey   = 0.065 // to strike the same key again
	jump      = 0.030 // to start moving the hand
	perKey    = 0.0045
	perFret   = 0.012
	perBow    = 0.006 // for each semitone on a violin
	syllable  = 0.1   // from one sung note to the next
	stick     = 0.09  // to strike with the same hand
	pedal     = 0.1   // to press the kick again
	forgotten = 1.5   // after this, a hand can be anywhere
	burst     = 8     // so many notes can be quicker, as in an ornament or a short run
	noHand    = 21    // no hand reaches further on a keyboard, in semitones
)

// Note is one key that sounds.
type Note struct {
	Key  int
	Line int  // the string, counted from the first in Open, or -1 if any
	Held bool // struck earlier and still sounding
}

// Moment is everything that starts together.
type Moment struct {
	Time  float64 // seconds
	Notes []Note
	Free  bool // the notes come one after the other, as in a strummed chord on a piano
	Pizz  bool // plucked, so the strings need not be neighbours
}

// Kind says what is wrong.
type Kind int

const (
	Stretch Kind = iota // the notes are too far apart
	Fingers             // they need too many fingers
	Move                // there is no time to get there
	Fast                // the notes follow each other too quickly
)

// Problem is a moment that the player cannot manage.
type Problem struct {
	At   int // the index of the moment
	Kind Kind
	Far  int     // frets or semitones, for Stretch and Move
	Time float64 // seconds since the last notes, for Move and Fast
	Held bool    // only because of notes that still sound
}
