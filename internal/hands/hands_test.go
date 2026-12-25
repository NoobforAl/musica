package hands

import (
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// compiled is the first piece of a text.
func compiled(t *testing.T, text string) *ir.Piece {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New("song.muse", text), diags), nil, diags)
	for _, d := range diags.Sorted() {
		if d.Severity == diag.Error {
			t.Fatal(d.Message)
		}
	}
	return m.Pieces[0]
}

func part(t *testing.T, text, player string) *Part {
	t.Helper()
	p, err := Build(compiled(t, text), player, "song.muse")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSteps(t *testing.T) {
	text := `use Piano as pn
composition T {
    tempo 60
    measure 1 { pn. chord C4 E4 G4 half  C5 half tie }
    measure 2 { pn. C5 half  D5 quarter  rest quarter }
}`
	p := part(t, text, "pn")
	if len(p.Steps) != 3 {
		t.Fatalf("%+v", p.Steps)
	}
	if s := p.Steps[0]; len(s.Touches) != 3 || s.Touches[2].Name != "G4" || s.Length != 0.5 || s.Measure != 1 {
		t.Errorf("%+v", s)
	}
	last := p.Steps[2]
	if x := last.Touches[0]; last.At != 1.5 || last.In != 0.5 || last.Seconds != 6 || last.Measure != 2 || text[x.From:x.From+2] != "D5" {
		t.Errorf("%+v", last)
	}
	if _, err := Build(compiled(t, text), "vi", ""); err == nil {
		t.Error("there is no vi")
	}
}
