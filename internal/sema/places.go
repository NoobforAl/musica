package sema

import (
	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// Places says where the text of a composition belongs in time. Package view uses it to
// write the same music in another order.
type Places struct {
	Piece  *ir.Piece
	Pickup bool
	// The first measure of each block and setting, and the measure after each block.
	At, End map[syntax.Stmt]int
	// What single players do, in the order it was read. Something in a repeat of one player
	// is there once for each time.
	Entries []Entry
}

// Entry is a line of one player, its words or its loudness.
type Entry struct {
	Player    string // empty for everyone
	Measure   int
	InMeasure bool // it stands in a measure, not between them
	End       int  // for loudness between measures of a part: the measure after the part
	Stmt      syntax.Stmt
	// For a line outside measures: the position in its first measure, and the length of each
	// note. The words after it have the same position.
	Offset  timing.Rat
	Lengths []timing.Rat
}

// CompilePlaces is Compile, and also returns the places of each composition.
func CompilePlaces(f *syntax.File, load Load, diags *diag.List) (*ir.Music, map[*syntax.Composition]*Places) {
	c := newCompiler(load, diags)
	c.places = map[*syntax.Composition]*Places{}
	return c.compile(f), c.places
}

func (b *builder) placed(s syntax.Stmt, from int) {
	if b.places != nil {
		b.places.At[s] = from
	}
}

func (b *builder) ended(s syntax.Stmt, end int) {
	if b.places != nil {
		b.places.End[s] = end
	}
}

func (b *builder) entry(e Entry) {
	if b.places != nil {
		b.places.Entries = append(b.places.Entries, e)
	}
}
