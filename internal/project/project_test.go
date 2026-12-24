package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	top := t.TempDir()
	inner := filepath.Join(top, "songs", "slow")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ text, problem string }{
		{"[project]\nname = \"evening\"\nauthors = [\"A\", \"B\"]\nlicense = \"CC-BY-4.0\"\n[lint.severity]\nP201 = \"error\"\n", ""},
		{"", ""},
		{"[project]\nlicence = \"x\"\n", `does not know "project.licence". Did you mean license?`},
		{"[lint.severity]\nP999 = \"error\"\n", "there is no rule P999"},
		{"[lint.severity]\nP201 = \"loud\"\n", `can be "error", "warning" or "off", not "loud"`},
		{"[project\n", Name},
	} {
		if err := os.WriteFile(filepath.Join(top, Name), []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := Find(inner)
		if c.problem != "" {
			if err == nil || !strings.Contains(err.Error(), c.problem) {
				t.Errorf("%q gave %v", c.text, err)
			}
			continue
		}
		if err != nil || p.File == "" {
			t.Fatal(err)
		}
		if c.text == "" {
			continue
		}
		if got := strings.Join(p.Credits([]string{"words: C"}), "; "); got != "words: C; composer: A, B; license: CC-BY-4.0" {
			t.Error(got)
		}
		if got := p.Credits([]string{"composer: C", "license: CC0"}); len(got) != 2 {
			t.Error("a piece's own credits come first:", got)
		}
	}
}
