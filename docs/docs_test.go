package docs

import (
	"os"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/format"
	"musicalang/internal/ir"
	"musicalang/internal/lint"
	"musicalang/internal/perform"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// Every piece in the guides must work, be tidy, and be possible to play.
func TestTutorial(t *testing.T) { pieces(t, "tutorial.md", 8) }

func TestMakingInstruments(t *testing.T) { pieces(t, "making-instruments.md", 4) }

func pieces(t *testing.T, name string, least int) {
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "```musica\n")[1:]
	if len(blocks) < least {
		t.Fatal("pieces not found")
	}
	for _, block := range blocks {
		text, _, _ := strings.Cut(block, "```")
		diags := &diag.List{}
		f := syntax.Parse(source.New("song.muse", text), diags)
		music := sema.Compile(f, nil, diags)
		for _, d := range diags.Sorted() {
			t.Errorf("%s %s\n%s", d.Code, d.Message, text)
		}
		if diags.Errors() > 0 {
			continue
		}
		if tidy := format.File(f); tidy != text {
			t.Errorf("not tidy:\n%s\nshould be\n%s", text, tidy)
		}
		for _, p := range music.Pieces {
			for _, w := range lint.Piece(p, lint.Options{}) {
				t.Errorf("%s %s\n%s", w.Code, w.Message, text)
			}
		}
		if p, err := played(music); err != nil || len(p.Notes) == 0 {
			t.Errorf("no sound: %v\n%s", err, text)
		}
	}
}

func played(m *ir.Music) (*plan.Plan, error) {
	if m.Main != nil {
		return perform.Main(m.Main, "tutorial")
	}
	return perform.Piece(m.Pieces[0])
}
