package docs

import (
	"os"
	"strings"
	"testing"

	"muselang/internal/diag"
	"muselang/internal/format"
	"muselang/internal/ir"
	"muselang/internal/lint"
	"muselang/internal/perform"
	"muselang/internal/plan"
	"muselang/internal/sema"
	"muselang/internal/source"
	"muselang/internal/syntax"
)

// Every piece in the tutorial must work, be tidy, and be possible to play.
func TestTutorial(t *testing.T) {
	b, err := os.ReadFile("tutorial.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "```muse\n")[1:]
	if len(blocks) < 8 {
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
			for _, w := range lint.Piece(p) {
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
