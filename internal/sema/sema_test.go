package sema

import (
	"os"
	"path/filepath"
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
			Code, Message, Help, Source string
			Line                        int
		}
	}
	if _, err := toml.DecodeFile(root+"testdata/syntax/invalid.toml", &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Case) < 70 {
		t.Fatalf("only %d cases", len(file.Case))
	}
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
		})
	}
}

func TestExamples(t *testing.T) {
	files, _ := filepath.Glob(root + "examples/*.muse")
	more, _ := filepath.Glob(root + "examples/patterns/*.muse")
	project, _ := filepath.Glob(root + "examples/revolutionary/*.muse")
	more = append(more, project...)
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
