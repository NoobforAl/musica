package ir

import (
	"encoding/json"
	"slices"

	"musicalang/internal/instrument"
	"musicalang/internal/source"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Rat is a musical length or position in whole notes.
type Rat = timing.Rat

// Music is everything in one source file. Nothing in it changes after it is built.
type Music struct {
	Pieces []*Piece `json:"pieces"`
	Main   *Main    `json:"main,omitempty"`

	Sources map[string]*source.File `json:"-"` // every file that was read, by name
}

// Piece is one composition.
type Piece struct {
	Name     string     `json:"name"`
	Language string     `json:"language,omitempty"`
	Credits  []Credit   `json:"credits,omitempty"`
	Natural  bool       `json:"natural,omitempty"` // played like a person, not exactly as written
	Swing    bool       `json:"swing,omitempty"`   // eighth notes are long and short
	Room     string     `json:"room,omitempty"`
	FadeIn   Rat        `json:"fadeIn,omitzero"` // seconds
	FadeOut  Rat        `json:"fadeOut,omitzero"`
	Changes  []Change   `json:"changes,omitempty"` // of volume and pan, in the order they were written
	Timeline Timeline   `json:"timeline"`
	Players  []*Player  `json:"players"`
	Cells    []*Cell    `json:"cells"` // by measure, then in the order of Players
	Loudness []Loudness `json:"loudness,omitempty"`
	Allows   []Allow    `json:"allows,omitempty"`

	Filled []Filled `json:"-"` // for editors only

	byPlayer map[string][]*Cell
}

// Filled says how full one voice of a player is in a measure, also if that is a mistake.
type Filled struct {
	File    *source.File
	Lines   []source.Span // more than one with "then"
	Has, Of timing.Rat    // of a whole note
	Meter   timing.Meter
	Covers  int // measures
}

// Credit is a line of the credits. Entries is only used for "based on".
type Credit struct {
	Role    string   `json:"role"`
	Text    string   `json:"text"`
	Entries []Credit `json:"entries,omitempty"`
}

// Timeline holds what everyone shares.
type Timeline struct {
	Measures []Measure `json:"measures"`
	Tempos   []Tempo   `json:"tempos,omitempty"`
	Keys     []KeyAt   `json:"keys,omitempty"`
	Sections []Section `json:"sections,omitempty"`
	Flow     []Flow    `json:"flow"`
}

// Measure is a measure as written. Start counts written measures, without repeats.
type Measure struct {
	Number int          `json:"number"`
	Start  Rat          `json:"start"`
	Length Rat          `json:"length"`
	Meter  timing.Meter `json:"meter"`
}

// End is where the next measure starts.
func (m Measure) End() Rat { return m.Start.Add(m.Length) }

// Tempo is a tempo in quarter notes per minute. If To differs from From, the tempo
// changes evenly over Length.
type Tempo struct {
	At     Rat `json:"at"`
	From   Rat `json:"from"`
	To     Rat `json:"to"`
	Length Rat `json:"length"`
	Unit   Rat `json:"unit,omitzero"` // the note that was counted, if not a quarter; only for printing
}

// Value is the tempo at a position from At on, exactly.
func (x *Tempo) Value(at Rat) Rat {
	past := at.Sub(x.At)
	if !past.Less(x.Length) {
		return x.To
	}
	return x.From.Add(x.To.Sub(x.From).Mul(past.Div(x.Length)))
}

// End is where a gradual change is over. Without one it is At.
func (x *Tempo) End() Rat { return x.At.Add(x.Length) }

// KeyAt is a key signature from a position on.
type KeyAt struct {
	At  Rat        `json:"at"`
	Key theory.Key `json:"key"`
}

// Section is a named range of measures. The numbers are indexes into Measures.
type Section struct {
	Name string `json:"name"`
	From int    `json:"from"`
	To   int    `json:"to"` // the first measure after it
}

// Flow is the order of playing: a range of measures, or a repeat.
type Flow struct {
	From   int      `json:"from"`
	To     int      `json:"to"` // the first measure after it
	Count  int      `json:"count,omitempty"`
	Body   []Flow   `json:"body,omitempty"`
	Ending []Ending `json:"endings,omitempty"`
}

// Ending is played at its own time of a repeat, and at later times that have none.
type Ending struct {
	Number int    `json:"number"`
	Body   []Flow `json:"body"`
}

// Player is one instrument or singer.
type Player struct {
	ID         string                 `json:"id"`
	Instrument string                 `json:"instrument"`
	Like       string                 `json:"like,omitempty"` // the instrument of the library it was made from
	Made       *instrument.Instrument `json:"made,omitempty"` // if it does not come with Musica
	Label      string                 `json:"label,omitempty"`
	Volume     string                 `json:"volume,omitempty"`
	Pan        string                 `json:"pan,omitempty"`
	Sound
}

// Plays is the instrument of the player, or nil if Musica does not know it.
func (p *Player) Plays() *instrument.Instrument {
	if p.Made != nil {
		return p.Made
	}
	return instrument.Built[p.Instrument]
}

// Played is a note without the marks that mean nothing on the player's instrument.
func (p *Player) Played(n *Note) *Note {
	none := p.Plays().Ignored(n.Marks)
	if len(none) == 0 {
		return n
	}
	x := *n
	x.Marks = slices.DeleteFunc(slices.Clone(n.Marks), func(m string) bool { return slices.Contains(none, m) })
	return &x
}

// Cell is what one player does in one measure. A long pattern or a free line can cover
// several measures.
type Cell struct {
	Player  string      `json:"player"`
	Measure int         `json:"measure"` // index into Measures
	Covers  int         `json:"covers"`  // number of measures
	SameAs  *int        `json:"sameAs,omitempty"`
	Voices  []*Sequence `json:"voices"`
	Words   []Words     `json:"words,omitempty"`
	Start   Rat         `json:"start"`
}

// Words are the syllables of one line, one for each sung note from node From to node To
// of a voice.
type Words struct {
	Voice int `json:"voice"`
	From  int `json:"from"`
	To    int `json:"to"`
	Verse int `json:"verse"`
	// Continues is true if the first note is tied to the one before, so it has no syllable.
	Continues bool       `json:"continues,omitempty"`
	Syllables []Syllable `json:"syllables"`
}

// Syllable is one syllable. Kind is single, begin, middle or end; it is "hold" for a note
// that continues the syllable before.
type Syllable struct {
	Text string `json:"text"`
	Kind string `json:"kind"`
}

// Loudness is a loudness word and the time it covers. For a player's own word Player is
// set, and Line if only one of the player's lines is meant: 1 is the first one below the top
// line. cresc and dim are changes; the others are levels.
type Loudness struct {
	Word   string `json:"word"`
	Player string `json:"player,omitempty"`
	Line   int    `json:"line,omitempty"`
	From   Rat    `json:"from"`
	To     Rat    `json:"to"`
	Narrow int    `json:"narrow"` // if two start together, the higher one wins
}

// Allow is a warning the composer accepted for the next measure.
type Allow struct {
	Code    string `json:"code"`
	Reason  string `json:"reason"`
	Measure int    `json:"measure"`
}

// Node is a piece of music for one player.
type Node interface {
	// Length is the time it takes.
	Length() Rat
	// Count is the number of notes and rests when it is played out.
	Count() int64
}

// Origin is the place in the source a node came from.
type Origin struct {
	File        string `json:"file"`
	Line        int    `json:"line"`
	source.Span `json:"-"`
}

type (
	// Note is one note, or a chord if it has several pitches.
	Note struct {
		Pitches []theory.Pitch `json:"pitches,omitempty"`
		Drum    string         `json:"drum,omitempty"`
		Dur     Rat            `json:"length"`
		Tie     bool           `json:"tie,omitempty"`
		Marks   []string       `json:"marks,omitempty"`
		With    string         `json:"with,omitempty"`   // loudness of this note only
		Text    string         `json:"text,omitempty"`   // sung text written beside it
		String  int            `json:"string,omitempty"` // guitar string, 1 is the thinnest
		Origin  Origin         `json:"origin"`
	}
	// Rest is silence.
	Rest struct {
		Dur Rat `json:"length"`
	}
	// Dynamic is a word between notes: loudness, or the pedal.
	Dynamic struct {
		Word   string `json:"word"`
		Origin Origin `json:"-"` // empty in reversed music
	}
	// Sequence is nodes one after the other.
	Sequence struct {
		Items []Node `json:"items"`
		dur   Rat
		count int64
		more  int // lines beyond the first
	}
	// Parallel is voices at the same time.
	Parallel struct {
		Voices []Node `json:"voices"`
		count  int64
		more   int // lines beyond the first
	}
	// Tuplet plays its child faster or slower: 2/3 for a triplet.
	Tuplet struct {
		Ratio Rat  `json:"ratio"`
		Child Node `json:"child"`
		dur   Rat
	}
	// Repeat plays its child several times.
	Repeat struct {
		Times int64 `json:"count"`
		Child Node  `json:"child"`
		dur   Rat
		count int64
	}
	// Instance is a use of a pattern. Uses with the same inputs share their body.
	Instance struct {
		Pattern string   `json:"pattern"`
		Args    []string `json:"args,omitempty"`
		Changes []string `json:"changes,omitempty"`
		Body    Node     `json:"body"`
		Origin  Origin   `json:"origin"`
	}
)

// tooMany stands for any number of notes above every limit.
const tooMany = int64(1) << 40

// NewSequence joins nodes.
func NewSequence(items []Node) *Sequence {
	s := &Sequence{Items: items}
	for _, n := range items {
		s.dur = s.dur.Add(n.Length())
		s.count = min(tooMany, s.count+n.Count())
		s.more = max(s.more, more(n))
	}
	return s
}

// NewParallel puts voices of the same length together.
func NewParallel(voices []Node) *Parallel {
	p := &Parallel{Voices: voices, more: len(voices) - 1}
	for _, n := range voices {
		p.count = min(tooMany, p.count+n.Count())
		p.more += more(n)
	}
	return p
}

// more counts the lines of a node beyond the first.
func more(n Node) int {
	for {
		switch x := n.(type) {
		case *Sequence:
			return x.more
		case *Parallel:
			return x.more
		case *Tuplet:
			n = x.Child
		case *Repeat:
			n = x.Child
		case *Instance:
			n = x.Body
		default:
			return 0
		}
	}
}

// Branches numbers the lines of a pattern for fn. The first goes on with the line that the
// pattern stands in, and the others get the next free numbers. So the same lines have the same
// numbers in every measure of the pattern.
func (n *Parallel) Branches(line, free int, fn func(voice Node, line, free int) bool) bool {
	next := free + len(n.Voices) - 1
	for i, v := range n.Voices {
		if i > 0 {
			line = free + i - 1
		}
		if !fn(v, line, next) {
			return false
		}
		next += more(v)
	}
	return true
}

// Free is the first number that lines inside the patterns of a voice get. The voices of the
// cell come before them.
func (c *Cell) Free(voice int) int {
	free := len(c.Voices)
	for _, v := range c.Voices[:voice] {
		free += v.more
	}
	return free
}

// Lines counts the lines that sound together in a cell.
func (c *Cell) Lines() int {
	n := len(c.Voices)
	for _, v := range c.Voices {
		n += v.more
	}
	return n
}

// NewTuplet scales a node by a ratio.
func NewTuplet(ratio Rat, child Node) *Tuplet {
	return &Tuplet{Ratio: ratio, Child: child, dur: child.Length().Mul(ratio)}
}

// NewRepeat repeats a node.
func NewRepeat(times int64, child Node) *Repeat {
	r := &Repeat{Times: times, Child: child, dur: child.Length().Times(times)}
	r.count = tooMany
	if c := child.Count(); c == 0 || times <= tooMany/c {
		r.count = c * times
	}
	return r
}

func (n *Note) Length() Rat     { return n.Dur }
func (n *Rest) Length() Rat     { return n.Dur }
func (n *Dynamic) Length() Rat  { return Rat{} }
func (n *Sequence) Length() Rat { return n.dur }
func (n *Parallel) Length() Rat { return n.Voices[0].Length() }
func (n *Tuplet) Length() Rat   { return n.dur }
func (n *Repeat) Length() Rat   { return n.dur }
func (n *Instance) Length() Rat { return n.Body.Length() }

func (n *Note) Count() int64     { return 1 }
func (n *Rest) Count() int64     { return 1 }
func (n *Dynamic) Count() int64  { return 1 }
func (n *Sequence) Count() int64 { return n.count }
func (n *Parallel) Count() int64 { return n.count }
func (n *Tuplet) Count() int64   { return n.Child.Count() }
func (n *Repeat) Count() int64   { return n.count }
func (n *Instance) Count() int64 { return n.Body.Count() }

// withKind writes a node as JSON with its kind first.
func withKind(kind string, v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	head := []byte(`{"kind":"` + kind + `"`)
	if len(b) > 2 {
		head = append(head, ',')
	}
	return append(head, b[1:]...), nil
}

func (n *Note) MarshalJSON() ([]byte, error)    { type t Note; return withKind("note", (*t)(n)) }
func (n *Rest) MarshalJSON() ([]byte, error)    { type t Rest; return withKind("rest", (*t)(n)) }
func (n *Dynamic) MarshalJSON() ([]byte, error) { type t Dynamic; return withKind("dynamic", (*t)(n)) }
func (n *Sequence) MarshalJSON() ([]byte, error) {
	type t Sequence
	return withKind("sequence", (*t)(n))
}
func (n *Parallel) MarshalJSON() ([]byte, error) {
	type t Parallel
	return withKind("parallel", (*t)(n))
}
func (n *Tuplet) MarshalJSON() ([]byte, error) { type t Tuplet; return withKind("tuplet", (*t)(n)) }
func (n *Repeat) MarshalJSON() ([]byte, error) { type t Repeat; return withKind("repeat", (*t)(n)) }
func (n *Instance) MarshalJSON() ([]byte, error) {
	type t Instance
	return withKind("instance", (*t)(n))
}
