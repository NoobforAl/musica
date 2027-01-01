package syntax

import "musicalang/internal/source"

// The tree keeps what was written, without judging it: names and lengths are checked by
// package sema. Comments and spacing stay in File.Tokens, which the formatter uses.

// File is the tree of one source file.
type File struct {
	Source *source.File
	Tokens []Token
	Decls  []Decl
}

// Name is a word or a quoted text, with its place.
type Name struct {
	Text string
	Span source.Span
}

// Decl is something at the top of a file.
type Decl interface{ decl() }

type (
	// Use is use Violin as vi { … }, use "file" as te, use "folder" or use Motif from "file".
	Use struct {
		Span  source.Span
		What  Name // the instrument, voice or file
		File  bool
		Names []Name // what is taken from the file; none means all, behind its short name
		As    Name   // empty if not written
		Setup Setup
	}
	// Setup is how a player looks and sounds.
	Setup struct {
		Label    string
		Volume   string     // percent, or empty
		VolumeOf Ref        // the name of a number, in place of Volume
		Pan      []string   // such as left 30
		Sound    []Property // room, bass, middle, treble and even
	}
	Composition struct {
		Span source.Span
		Name Name
		Body []Stmt
	}
	Pattern struct {
		Span   source.Span
		Name   Name
		Params []Param
		Body   []Stmt
	}
	Param struct {
		Name    Name
		Default *Value
	}
	Main struct {
		Span     source.Span
		Settings []Stmt
		Plays    []*Play
		Effects  []Property
	}
	Play struct {
		Span    source.Span
		Target  Name
		Prefix  []Name
		File    bool // a name in quotes
		Call    Item // the inputs and changes of a pattern
		On      Name
		Options []Property
	}
	Instrument struct {
		Span       source.Span
		Name, Like Name
		Properties []Property
		Layers     []*Instrument
	}
	Ensemble struct {
		Span    source.Span
		Name    Name
		Members []*Use
	}
	// Named is a value with a kind and a name: rhythm tap = 1 1 1 1.
	Named struct {
		Span   source.Span
		Kind   Name // note, notes, chord, rhythm or number
		Name   Name
		For    []Name // the instruments that may use it; none means all
		Items  []Item // of note, notes and chord
		Beats  []Beat // of rhythm
		Amount Token  // of number
		Bad    bool   // a mistake in it was reported already
	}
	// Beat is one step of a rhythm.
	Beat struct {
		Rest   bool
		Length Length
		Times  int
	}
	// Property is a word with what follows it. Later phases give it a meaning.
	Property struct {
		Name   Name
		Values []Token
		Block  []Property // of synth { }
	}
)

func (*Use) decl()         {}
func (*Composition) decl() {}
func (*Pattern) decl()     {}
func (*Main) decl()        {}
func (*Instrument) decl()  {}
func (*Ensemble) decl()    {}
func (*Named) decl()       {}

// Stmt is something inside a composition, section, part, repeat or pattern.
type Stmt interface{ Where() source.Span }

type (
	// Setting is tempo, meter, key, pickup, language, by, instrument, players, feel, room,
	// fade, volume or pan.
	Setting struct {
		Span   source.Span
		Player Name // for volume and pan; empty for everyone
		Word   string
		At     source.Span // of the word, if it belongs to the sound of a player
		Values []Token
	}
	// Loud is a loudness word alone on a line.
	Loud struct {
		Span   source.Span
		Player Name // empty for everyone
		Word   string
	}
	// At is at measure 3 to 5, followed by a Setting or Loud.
	At struct {
		Span     source.Span
		From, To int
		Ranged   bool // it has "to"
		Do       Stmt
	}
	Section struct {
		Span source.Span
		Name Name
		Body []Stmt
	}
	Order struct {
		Span  source.Span
		Names []Name
	}
	Part struct {
		Span source.Span
		Name Name
		Body []Stmt
	}
	Measure struct {
		Span      source.Span // measure 3
		Number    int
		HasNumber bool
		Body      []Stmt // Line, Sings and Loud
	}
	Repeat struct {
		Span   source.Span // repeat 4
		Count  int
		Body   []Stmt
		Ending []*Ending
	}
	Ending struct {
		Span   source.Span // ending 1
		Number int
		Body   []Stmt
	}
	Credits struct {
		Span    source.Span
		Entries []Credit
	}
	Credit struct {
		Word    string
		Text    string
		Entries []Credit // for based on
	}
	Allow struct {
		Span         source.Span
		Code, Reason string
	}
	// Line is one line of notes for one player.
	Line struct {
		Span  source.Span
		Join  string // then, also or empty
		Items []Item
		Bad   bool // a mistake in it was reported already
	}
	// Sings is the words for the line above.
	Sings struct {
		Span  source.Span
		Verse int
		Text  string
	}
)

func (s *Setting) Where() source.Span { return s.Span }
func (s *Loud) Where() source.Span    { return s.Span }
func (s *At) Where() source.Span      { return s.Span }
func (s *Section) Where() source.Span { return s.Span }
func (s *Order) Where() source.Span   { return s.Span }
func (s *Part) Where() source.Span    { return s.Span }
func (s *Measure) Where() source.Span { return s.Span }
func (s *Repeat) Where() source.Span  { return s.Span }
func (s *Ending) Where() source.Span  { return s.Span }
func (s *Credits) Where() source.Span { return s.Span }
func (s *Allow) Where() source.Span   { return s.Span }
func (s *Line) Where() source.Span    { return s.Span }
func (s *Sings) Where() source.Span   { return s.Span }

// ItemKind says what an item in a line is.
type ItemKind int

const (
	NoteItem    ItemKind = iota // D5, root + 7, kick, or only a text to sing
	RestItem                    // rest
	ChordItem                   // chord D4 F4 A4
	CallItem                    // Arpeggio(C4)
	GroupItem                   // { C5 D5 E5 }
	RepeatItem                  // repeat 4 { D4 eighth }
	PluckItem                   // pluck D 4 3 2 1
	SameItem                    // same as measure 1
	DynamicItem                 // ff, cresc, pedal, pedal up
	EachItem                    // each eighth
)

// Item is one thing in a line of notes.
type Item struct {
	Kind    ItemKind
	Span    source.Span // without length and marks
	Prefix  []Name
	Pitches []Pitch  // NoteItem, ChordItem
	Text    *Name    // sung text beside a note
	Name    Name     // CallItem, PluckItem, DynamicItem
	Args    []Value  // CallItem
	Changes []Change // CallItem, or a NoteItem that is the name of several notes
	Items   []Item   // GroupItem, RepeatItem
	Numbers []int    // PluckItem: strings; none means the whole chord
	Count   int      // RepeatItem: times. SameItem: measure, or 0 for the last one
	Length  *Length
	Rhythm  *Ref // EachItem, in place of Length
	Marks   []Name
	With    string // loudness of this note only
	Times   int    // x3, or 1
}

// Ref is the name of a value, with the file that it is from if one is written: te.tap.
type Ref struct{ From, Name Name }

// Pitch is D5, or a name with distances added.
type Pitch struct {
	From Name
	Name Name
	Add  []Distance
}

// Distance is + perfectFifth or - 7.
type Distance struct {
	Down bool
	From Name
	Name Name
}

// Change is up perfectFifth, reversed and so on.
type Change struct {
	Word  Name
	From  Name
	Value Name
}

// Value is an input of a pattern.
type Value struct {
	From Name
	Name Name
	Text bool
}

// Length is quarter. or 1.5, as written.
type Length struct {
	Text   string
	Number bool
	Span   source.Span
}
