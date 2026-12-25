package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestLint(t *testing.T) {
	t.Chdir(slowFolder(t))
	write := func(name, text string) {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	musica := func(args string) (int, string) {
		var out bytes.Buffer
		code := run(strings.Fields(args), &out, &out)
		return code, out.String()
	}
	write("hard.muse", "pattern Low(root) { root quarter  root - 3 quarter }\ncomposition X {\n    instrument Guitar\n    measure 1 { Low(F2) Low(C9) }\n}\n"+
		"composition Y {\n    measure 1 { chord C5 E5 }\n}\nmain {\n    play X\n    play Y on Flute\n    play Y on Oboe\n}\n")
	for _, c := range []struct {
		toml string
		code int
		want []string
	}{
		{"", 0, []string{"warning[P101]: D2 is too low for a guitar.", "C9 is too high", "A8 is too high", "--- used here", "A flute plays one note", "An oboe plays one note", "5 warnings"}},
		{"[lint.severity]\nP101 = \"off\"\n", 0, []string{"2 warnings"}},
		{"[lint.severity]\nP202 = \"error\"\n", 1, []string{"error[P202]"}},
		{"[lint]\nprofile = \"advanced\"\n", 0, []string{"5 warnings"}},
		{"[lint]\nprofile = \"expert\"\n", 1, []string{"beginner, intermediate, advanced or professional"}},
		{"[lint]\nrules = [\"taste\"]\n", 1, []string{"playability, arrangement, theory"}},
		{"[lint.limits]\npiano = 99\n", 1, []string{"1 to 24 semitones"}},
	} {
		write("muse.toml", c.toml)
		code, out := musica("lint hard.muse")
		if code != c.code {
			t.Errorf("%q: code %d", c.toml, code)
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%q: no %q in\n%s", c.toml, w, out)
			}
		}
	}
	write("muse.toml", "[lint]\nprofile = \"professional\"\n")
	write("wide.muse", "composition X {\n    instrument Piano\n    measure 1 { chord C2 E3 C5 E6 whole }\n}\n")
	for args, want := range map[string]string{
		"lint wide.muse":                           "no warnings",
		"lint --profile intermediate wide.muse":    "Likely, for an intermediate player",
		"lint --profile=beginner --json wide.muse": `"code":"P204"`,
		"lint --profile expert wide.muse":          "the profile can be",
	} {
		if _, out := musica(args); !strings.Contains(out, want) {
			t.Errorf("musica %s: %s", args, out)
		}
	}
	// A word that the instrument does not have is a warning, and the music still plays.
	write("ways.muse", "use Piano as pf\nuse Violin as vi\ncomposition X {\n    measure 1 {\n        pf. D4 whole pizzicato\n        vi. chord G3 D4 whole strum\n    }\n}\n")
	for toml, want := range map[string]int{"": 0, "[lint.severity]\nP209 = \"error\"\n": 1} {
		write("muse.toml", toml)
		code, out := musica("lint ways.muse")
		word := map[int]string{0: "warning", 1: "error"}[want]
		if code != want || !strings.Contains(out, word+"[P209]: pizzicato does nothing on a piano") || !strings.Contains(out, word+"[P209]: strum does nothing on a violin") {
			t.Errorf("%q: code %d\n%s", toml, code, out)
		}
		if code, out := musica("export midi ways.muse"); code != 0 {
			t.Error("it does not play:", out)
		}
		if code, out := musica("export musicxml ways.muse"); code != 0 {
			t.Error(out)
		}
		if b, _ := os.ReadFile("ways.musicxml"); len(b) == 0 || bytes.Contains(b, []byte("pizz")) || bytes.Contains(b, []byte("arpeggiate")) {
			t.Error("the score has a word that is ignored")
		}
	}
	for args, want := range map[string]string{
		"explain": "P203", "explain p201": "allow P201", "explain E301": "Corrected:", "explain E107": "C4 quarter  D4", "explain E901": "muse.toml", "explain E104": "the sign |.", "explain X1": "no message",
	} {
		if _, out := musica(args); !strings.Contains(out, want) {
			t.Errorf("musica %s: %s", args, out)
		}
	}
	write("muse.toml", "[project]\nauthors = [\"Me\"]\nlicense = \"CC0\"\n")
	if _, out := musica("export midi hard.muse"); !strings.Contains(out, "Wrote hard.mid") {
		t.Error(out)
	}
	if b, _ := os.ReadFile("hard.mid"); !bytes.Contains(b, []byte("composer: Me")) || !bytes.Contains(b, []byte("license: CC0")) {
		t.Error("the project's credits are not in the MIDI file")
	}
}

func TestCheckDeep(t *testing.T) {
	t.Chdir(slowFolder(t))
	write := func(name, text string) {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	musica := func(args string) (int, string, string) {
		var out, problems bytes.Buffer
		code := run(strings.Fields(args), &out, &problems)
		return code, out.String(), problems.String()
	}
	const song = "use Piano as pf\nuse Violin as vi\ncomposition Song {\n    key C major\n    meter 4/4\n%s    measure 1 {\n        pf. chord C3 E3 G3 C4 whole\n        vi. C5 half  F#5 quarter  C5 quarter\n    }\n}\n"
	write("song.muse", strings.Replace(song, "%s", "", 1))
	write("fine.muse", strings.Replace(song, "%s", "    allow M101 \"meant\"\n", 1))
	write("bad.muse", "composition X { measure 1 { H4 } }\n")
	_, plain, _ := musica("check song.muse")
	if plain != "song.muse: no mistakes\n  Song: measures played 1, players 2, time 0:02\n" {
		t.Error(plain) // without --deep, nothing changes
	}
	for _, c := range []struct {
		args, toml string
		code       int
		want, not  string
	}{
		{"check song.muse --deep", "", 0, "note[M101]: F#5 does not belong to the chord C.", "melody.steps"},
		{"check song.muse --deep", "", 0, "not enough music to say: it needs 16 notes", ""},
		{"check --deep --verbose song.muse", "", 0, "Tension of each measure", ""},
		{"check --deep --style jazz song.muse", "", 0, "judged as jazz music", "M101"},
		{"check --deep --style=jazz song.muse", "[deep]\nstyle = \"classical\"\n", 0, "judged as jazz music", "M101"},
		{"check --deep song.muse", "[deep]\nstyle = \"baroque\"\n", 0, "judged as baroque music", ""},
		{"check --deep song.muse", "[lint.severity]\nM101 = \"error\"\n", 1, "error[M101]", ""},
		{"check --deep song.muse", "[lint.severity]\nM101 = \"warning\"\n", 0, "warning[M101]", ""},
		{"check --deep song.muse", "[lint.severity]\nM101 = \"off\"\n", 0, "judged as general", "M101"},
		{"check --deep fine.muse", "", 0, "judged as general", "M101"},
		{"check --deep --style polka song.muse", "", 2, "the style can be baroque, classical", ""},
		{"check --style jazz song.muse", "", 2, "musica check --deep", ""},
		{"check --deep --format xml song.muse", "", 2, "text or json", ""},
		{"check --deep bad.muse", "", 1, "H4", "judged"},
		{"check --deep --json bad.muse", "", 1, `"severity":"error"`, `"deep"`},
		{"explain M101", "", 0, "allow M101", ""},
		{"explain", "", 0, "M601", ""},
	} {
		write("muse.toml", c.toml)
		code, out, problems := musica(c.args)
		if out += problems; code != c.code || !strings.Contains(out, c.want) || c.not != "" && strings.Contains(out, c.not) {
			t.Errorf("musica %s with %q: code %d\n%s", c.args, c.toml, code, out)
		}
	}
	write("muse.toml", "")
	_, one, _ := musica("check --deep --json song.muse")
	_, two, _ := musica("check --deep --format json song.muse")
	var got struct {
		Deep   int
		File   string
		Pieces []struct {
			Piece    string
			Key      struct{ Name string }
			Ratings  []struct{ Value *int }
			Findings []struct {
				Code, Severity, Kind string
				Evidence             []string
				Place                struct {
					Measure int
					Origin  struct{ Line int }
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(one), &got); err != nil || one != two || strings.Count(one, "\n") != 1 {
		t.Fatal(err, one)
	}
	if got.Deep != 1 || got.File != "song.muse" || got.Pieces[0].Key.Name != "C major" || len(got.Pieces[0].Ratings) != 6 || got.Pieces[0].Ratings[0].Value != nil {
		t.Error(one)
	}
	if f := got.Pieces[0].Findings[0]; f.Code != "M101" || f.Severity != "note" || f.Kind != "observation" || f.Place.Origin.Line != 8 || len(f.Evidence) == 0 {
		t.Error(one)
	}
}

func TestColorOption(t *testing.T) {
	for in, want := range map[string]string{"check a --color never": "check a|never", "--color=always check": "check|always", "check --color": "check|missing", "check": "check|"} {
		rest, color := withoutColor(strings.Fields(in))
		if got := strings.Join(rest, " ") + "|" + color; got != want {
			t.Errorf("%q gave %q", in, got)
		}
	}
}
