package sema

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"muselang/internal/diag"
	"muselang/internal/ir"
	"muselang/internal/source"
	"muselang/internal/syntax"
)

const root = "../../"

func compile(name, text string) (*ir.Music, *diag.List) {
	diags := &diag.List{}
	f := syntax.Parse(source.New(name, text), diags)
	m := Compile(f, func(n string) (string, error) {
		if strings.HasSuffix(n, ".ogg") {
			return "12.000", nil // its length, as the studio says it
		}
		b, err := os.ReadFile(root + n)
		return string(b), err
	}, diags)
	return m, diags
}

func show(l *diag.List) string {
	var b strings.Builder
	for _, d := range l.Sorted() {
		diag.Print(&b, d)
	}
	return b.String()
}

// Every documented mistake gives its message, at its line, and nothing else.
func TestMistakes(t *testing.T) {
	var file struct {
		Case []struct {
			Code, Message, Help, Source, Right string
			Line                               int
		}
	}
	if _, err := toml.DecodeFile(root+"docs/spec/mistakes.toml", &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Case) < 70 {
		t.Fatalf("only %d cases", len(file.Case))
	}
	var printed strings.Builder
	defer func() { same(t, "messages.txt", printed.String()) }()
	for _, c := range file.Case {
		t.Run(c.Code, func(t *testing.T) {
			_, l := compile("test.muse", c.Source)
			ds := l.Sorted()
			if len(ds) != 1 {
				t.Fatalf("want one message %s at line %d, got %d:\n%s", c.Code, c.Line, len(ds), show(l))
			}
			if d := ds[0]; d.Code != c.Code || d.Line() != c.Line || d.Message != c.Message || d.Help != c.Help {
				t.Errorf("got  %s line %d: %s\n     %s\nwant %s line %d: %s\n     %s", d.Code, d.Line(), d.Message, d.Help, c.Code, c.Line, c.Message, c.Help)
			}
			fmt.Fprintf(&printed, "%s\n", show(l))
			if x := ds[0].Fix; x != nil && x.Best && c.Right != "" {
				t.Error("Muse corrects this by itself, so it needs no corrected text")
			}
			switch c.Code {
			case "E205", "E209", "E213", "E219":
				return // the corrected text needs another file
			}
			if _, l := compile("test.muse", c.Right); c.Right != "" && len(l.Sorted()) > 0 {
				t.Errorf("the corrected text is wrong too:\n%s\n%s", c.Right, show(l))
			}
		})
	}
}

func TestExamples(t *testing.T) {
	files, _ := filepath.Glob(root + "examples/*.muse")
	more, _ := filepath.Glob(root + "examples/patterns/*.muse")
	project, _ := filepath.Glob(root + "examples/revolutionary/*.muse")
	library, _ := filepath.Glob(root + "examples/library/*.muse")
	own, _ := filepath.Glob(root + "examples/library/night-sounds/*.muse")
	more = slices.Concat(more, project, library, own)
	if len(files) < 10 {
		t.Fatal("examples not found")
	}
	for _, f := range append(files, more...) {
		name := strings.TrimPrefix(filepath.ToSlash(f), root)
		t.Run(name, func(t *testing.T) {
			b, _ := os.ReadFile(f)
			if _, l := compile(name, string(b)); l.Errors() > 0 {
				t.Error(show(l))
			}
		})
	}
}
