package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../../"

func load(n string) (string, error) {
	if strings.HasSuffix(n, ".ogg") {
		return "12.000", nil // its length, as the studio says it
	}
	b, err := os.ReadFile(root + n)
	return string(b), err
}

// Every example can be turned to both views and back. After the first time the text stays
// the same.
func TestExamples(t *testing.T) {
	files, _ := filepath.Glob(root + "examples/*.muse")
	files = append(files, root+"examples/revolutionary/song.muse")
	if len(files) < 10 {
		t.Fatal("examples not found")
	}
	for _, f := range files {
		name := strings.TrimPrefix(filepath.ToSlash(f), root)
		t.Run(name, func(t *testing.T) {
			b, _ := os.ReadFile(f)
			round(t, name, string(b))
		})
	}
}

func round(t *testing.T, name, text string) (byPart, byMeasure string) {
	t.Helper()
	turn := func(text string, part bool) string {
		out, err := Turn(name, text, load, Options{ByPart: part})
		if err != nil {
			t.Fatalf("by part %v: %v\n%s", part, err, text)
		}
		return out
	}
	byPart = turn(text, true)
	byMeasure = turn(byPart, false)
	again := turn(byMeasure, true)
	differ(t, again, byPart)
	differ(t, turn(again, false), byMeasure)
	return byPart, byMeasure
}

// differ shows the first line that is not the same.
func differ(t *testing.T, got, want string) {
	t.Helper()
	a, b := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			t.Errorf("the second time, line %d changed\nfrom %s\nto   %s\nin\n%s", i+1, b[i], a[i], want)
			return
		}
	}
	if len(a) != len(b) {
		t.Error("the second time, the length changed")
	}
}

// Pieces that need care.
func TestCareful(t *testing.T) {
	for name, text := range map[string]string{
		"pickup, comments, lone loudness": `use Violin as vi
use Cello as vc
composition X {
    pickup quarter
    // the opening
    vi. p     // soft violin
    tempo 90
    measure 0 { vi.G4 }
    measure 1 {
        // a tune
        vi.C5 { D5 E5
          F5 } half  G5 quarter // end
        vc.C3 whole
        // left over
    }
    allow P101 "why not"
    measure 2 { vi. cresc C5 D5 }
    vc. ff
    repeat 2 {
        // in the repeat
        measure 3 {
            vi.C5
            also vi.E4 F4
            vc.C3
        }
    }
}`,
		"one instrument, endings": `composition Y {
    instrument Piano
    meter 3/4
    f
    repeat 2 {
        mp
        measure 1 { C4 D4 E4 }
        ending 1 { measure 2 { F4 half. } }
        ending 2 {
            at measure 3 meter 4/4
            tempo 60
            measure 3 { G4 whole } }
    }
    tempo 70  // slower
    ff
    measure 5 { C5 D5 E5 C5 }
    p
    measure 6 { C5 D5 E5 C5 }
    // the end
}`,
		"order, main and credits": `use Violin as vi
composition Z {
    credits { composer "Somebody" }
    order A, B, A
    section A { part vi { C5 whole // one
        D5 whole } }
    section B { p
        measure 3 { vi.E5 whole } }
}
main { play Z { volume 50% } }
// after everything`,
		"mixing": `use Violin as vi { volume 80%  bass down 20%  room church 50% }
use Cello as vc
composition Mixed {
    room hall
    fade in 2 seconds
    // closer
    at measure 1 to 2 vc. volume 30% to 90%
    at measure 2 vi. pan left 20%
    measure 1 { vi.C5 whole
        vc.C3 whole }
    volume 70%
    measure 2 { vi.D5 whole
        vc.D3 whole }
    vc. volume 50%
    section B {
        volume 60%
        measure 3 { vi.E5 whole
            vc.E3 whole }
    }
    fade out 3 seconds
}
main {
    room small
    play Mixed { even 20% }
}`,
		"nothing": "composition Empty { }",
	} {
		t.Run(name, func(t *testing.T) {
			byPart, byMeasure := round(t, "x.muse", text)
			if again, err := Turn("x.muse", text, nil, Options{}); err != nil {
				t.Error("by measure:", err, "\n", byPart, byMeasure, again)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	for _, tt := range []struct{ body, want string }{
		{"part vi { C5 half D5 quarter E5 half F5 half G5 quarter }", "line 3: a note here goes on into the next measure"},
		{"measure 1 { vi.C5 C5 C5 }", "the file has mistakes"},
		{"measure 1 { vi.C5 whole }\nvolume 50%", "line 4: this stands after the last measure"},
	} {
		text := "use Violin as vi\ncomposition A {\n" + tt.body + "\n}"
		if _, err := Turn("x.muse", text, nil, Options{ByPart: true}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", tt.body, err)
		}
	}
}
