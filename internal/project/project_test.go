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
		{"[project]\nname = \"evening\"\nauthors = [\"A\", \"B\"]\nlicense = \"CC-BY-4.0\"\n[lint.severity]\nP201 = \"error\"\nM101 = \"off\"\n[deep]\nstyle = \"jazz\"\n[deep.weights]\nharmony.dissonance = 0.5\n", ""},
		{"", ""},
		{"[project]\nlicence = \"x\"\n", `does not know "project.licence". Did you mean license?`},
		{"[lint.severity]\nP999 = \"error\"\n", "line 2: There is no rule P999"},
		{"[lint.severity]\nP201 = \"loud\"\n", `line 2: P201 cannot be "loud". Write "error", "warning" or "off".`},
		{"[project\n", Name + ", line "},
		{"[project]\nname = Evening\n", "line 2: Musica cannot read this setting"},
		{"[lint]\n# who plays\nprofile = 'expert' # me\n", `line 3: There is no profile "expert"`},
		{"[packages]\n\"Anna/Oud\" = { version = \"1.0.0\" }\n", `line 2: "Anna/Oud" cannot be a package.`},
		{"[packages]\n'a/b' = { version = '1.0.0', from = 'http://a.b/c.zip' }\n", "line 2: The address of a/b must begin with https://"},
		{"[packages]\n'a/b' = { version = '1.0.0', folder = 'C:/b' }\n", "line 2: The folder of a/b must be counted from this file."},
		{"[packages]\n'a/b' = { version = '1.0.0', folder = '//server/b' }\n", "line 2: The folder"},
		{"[packages]\n'a/b' = { version = '1.0.0', form = 'x' }\n", "Did you mean from?"},
		{"[deep]\nstyle = 'polka'\n", `line 2: There is no style "polka". The style can be baroque`},
		{"[deep.weights]\nharmony.disonance = 1\n", "line 2: There is no measurement harmony.disonance. Did you mean harmony.dissonance?"},
		{"[deep.weights]\nharmony.key = 11\n", "line 2: This weight is not possible."},
		{"[deep.weights]\nharmony.key = nan\n", "line 2: This weight is not possible."},
		{"[deep.weights]\nharmony.key = -1\n", "line 2: This weight is not possible."},
		{"lint.limits.piano = 99\n", "line 1: A limit here is not possible."},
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
		if o := p.Judging(); o.Style != "jazz" || o.Weights["harmony.dissonance"] != 0.5 {
			t.Error(o)
		}
		if got := strings.Join(p.Credits([]string{"words: C"}), "; "); got != "words: C; composer: A, B; license: CC-BY-4.0" {
			t.Error(got)
		}
		if got := p.Credits([]string{"composer: C", "license: CC0"}); len(got) != 2 {
			t.Error("a piece's own credits come first:", got)
		}
	}
}

func TestLinksOutAreRefused(t *testing.T) {
	folder, other := t.TempDir(), filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(other, []byte("[project]\nname = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(folder, Name)); err != nil {
		t.Skip("this system does not allow links")
	}
	if p, err := Find(folder); err == nil {
		t.Errorf("followed the link: %+v", p)
	}
	folder = t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, Name), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Find(folder); err == nil {
		t.Error("read a folder")
	}
}
