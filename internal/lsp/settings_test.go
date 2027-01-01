package lsp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type setAnswer struct {
	File   string
	Create bool
	Edits  []textEdit
}

type settingsAnswer struct {
	Pieces    []pieceSettings
	Players   []playerSettings
	MainTempo bool
	Project   *projectSettings
	Choices   struct {
		Instruments []string
		Profiles    []profileChoice
	}
}

func TestSetPieceAndPlayers(t *testing.T) {
	e := start(t, t.TempDir())
	const song = "composition A {\n    measure 1 { C4 whole }\n}\n"
	for name, c := range map[string]struct {
		text, of, in, field string
		value               any
		want                string // or a part of the error, after !
	}{
		"change the tempo":             {"composition A {\n    tempo 90 // calm\n}\n", "piece", "A", "tempo", "quarter = 100", "composition A {\n    tempo quarter = 100 // calm\n}\n"},
		"a new tempo":                  {"composition A { // x\n    measure 1 { C4 whole }\n}\n", "piece", "A", "tempo", "90", "composition A { // x\n    tempo 90\n    measure 1 { C4 whole }\n}\n"},
		"after the other settings":     {"composition A {\r\n  instrument Piano // x\r\n\r\n  measure 1 { C4 whole }\r\n}\r\n", "piece", "A", "key", "D minor", "composition A {\r\n  instrument Piano // x\r\n  key D minor\r\n\r\n  measure 1 { C4 whole }\r\n}\r\n"},
		"a short composition":          {"composition A { measure 1 { C4 whole } }\n", "piece", "A", "meter", "4/4", "composition A {\n    meter 4/4\n    measure 1 { C4 whole } }\n"},
		"in the first section":         {"composition A {\n    section One {\n        tempo 90\n    }\n}\n", "piece", "A", "tempo", "80", "composition A {\n    section One {\n        tempo 80\n    }\n}\n"},
		"the right composition":        {"composition B {\n    tempo 70\n}\ncomposition A {\n    tempo 90\n}\n", "piece", "A", "tempo", "80", "composition B {\n    tempo 70\n}\ncomposition A {\n    tempo 80\n}\n"},
		"no tempo any more":            {"composition A {\n    tempo 90\n    meter 3/4\n}\n", "piece", "A", "tempo", "", "composition A {\n    meter 3/4\n}\n"},
		"a comment stays":              {"composition A {\n    tempo 90 // calm\n}\n", "piece", "A", "tempo", "", "composition A {\n    // calm\n}\n"},
		"nothing to take away":         {song, "piece", "A", "tempo", "", song},
		"a meter that does not fit":    {"composition A {\n    instrument Piano\n    meter 4/4\n    measure 1 { C4 whole }\n}\n", "piece", "A", "meter", "3/4", "composition A {\n    instrument Piano\n    meter 3/4\n    measure 1 { C4 whole }\n}\n"},
		"a wrong tempo":                {song, "piece", "A", "tempo", "0", "!more than 0"},
		"a wrong key":                  {song, "piece", "A", "key", "H major", "!"},
		"a wrong meter":                {song, "piece", "A", "meter", "three", "!"},
		"more than a value":            {song, "piece", "A", "tempo", "90 }", "!cannot be written"},
		"a composition that is gone":   {song, "piece", "B", "tempo", "90", "!no composition B"},
		"a new label":                  {"use Violin as vi // mine\n", "player", "vi", "label", "Violin I", "use Violin as vi { label \"Violin I\" } // mine\n"},
		"one more in a line":           {"use Violin as vi { pan left 30% }\n", "player", "vi", "volume", 80, "use Violin as vi { volume 80%  pan left 30% }\n"},
		"one more in a block":          {"use Violin as vi {\n    pan left 30% // x\n}\n", "player", "vi", "volume", 80, "use Violin as vi {\n    volume 80%\n    pan left 30% // x\n}\n"},
		"an empty block":               {"use Violin as vi { }\n", "player", "vi", "pan", -20, "use Violin as vi { pan left 20% }\n"},
		"change a side":                {"use Violin as vi { pan left  volume 80% }\n", "player", "vi", "pan", 12.5, "use Violin as vi { pan right 12.5%  volume 80% }\n"},
		"to the center":                {"use Violin as vi { volume 80%  pan left 20% }\n", "player", "vi", "pan", 0, "use Violin as vi { volume 80%  pan center }\n"},
		"as usual again":               {"use Violin as vi { volume 80%  pan left 20% }\n", "player", "vi", "pan", nil, "use Violin as vi { volume 80% }\n"},
		"the first goes":               {"use Violin as vi { volume 80%  pan left 20% }\n", "player", "vi", "volume", nil, "use Violin as vi { pan left 20% }\n"},
		"nothing is left":              {"use Violin as vi { volume 80% }\n", "player", "vi", "volume", nil, "use Violin as vi\n"},
		"a line goes":                  {"use Violin as vi {\n    volume 80%\n    pan left 20%\n}\n", "player", "vi", "volume", nil, "use Violin as vi {\n    pan left 20%\n}\n"},
		"a word inside effects stays":  {"use Violin as vi { effects { delay 20 ms 30% }  volume 80% }\n", "player", "vi", "volume", 70, "use Violin as vi { effects { delay 20 ms 30% }  volume 70% }\n"},
		"a member of an ensemble":      {"ensemble Trio {\n    Violin as vi\n    Cello as vc { volume 50% }\n}\n", "player", "vi", "volume", 90, "ensemble Trio {\n    Violin as vi { volume 90% }\n    Cello as vc { volume 50% }\n}\n"},
		"another instrument":           {"use Violin as vi { volume 80% }\n", "player", "vi", "instrument", "Flute", "use Flute as vi { volume 80% }\n"},
		"an instrument nobody knows":   {"use Violin as vi\n", "player", "vi", "instrument", "Flite", "!Flite"},
		"an instrument without a name": {"use Violin\n", "player", "Violin", "instrument", "Flute", "!short name"},
		"too loud":                     {"use Violin as vi\n", "player", "vi", "volume", 120, "!0 to 100"},
		"a quote in a label":           {"use Violin as vi\n", "player", "vi", "label", "a\" b", "!cannot be written"},
		"a player who is gone":         {"use Violin as vi\n", "player", "vc", "volume", 50, "!no player vc"},
		"a new player":                 {"use Violin as vi\n" + song, "newPlayer", "", "", "Flute", "use Violin as vi\nuse Flute as flute\n" + song},
		"a second player":              {"use Flute as flute\n" + song, "newPlayer", "", "", "Flute", "use Flute as flute\nuse Flute as flute2\n" + song},
		"a new player nobody knows":    {song, "newPlayer", "", "", "Flite", "!Flite"},
		"a new player that is no name": {song, "newPlayer", "", "", "a b", "!instrument"},
		"a file with a mistake in it":  {"use Violin as vi\ncomposition A {\n    tempo 90\n    measure 1 { vi. X }\n}\n", "piece", "A", "tempo", "80", "use Violin as vi\ncomposition A {\n    tempo 80\n    measure 1 { vi. X }\n}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			uri := e.open(filepath.Join(t.TempDir(), "a.muse"), c.text)
			group := ""
			if strings.HasPrefix(c.text, "ensemble Trio") {
				group = "Trio"
			}
			var got setAnswer
			p := e.try("musica/set", object{"textDocument": object{"uri": uri}, "of": c.of, "group": group, "name": c.in, "field": c.field, "value": c.value}, &got)
			if want, bad := strings.CutPrefix(c.want, "!"); bad {
				if p == nil || !strings.Contains(p.Message, want) {
					t.Errorf("gave %v and %+v", p, got)
				}
				return
			}
			if p != nil {
				t.Fatal(p)
			}
			if text := apply(c.text, got.Edits); text != c.want || got.File != uri || got.Create {
				t.Errorf("gave\n%s\nwant\n%s", text, c.want)
			}
		})
	}
}

func TestSettings(t *testing.T) {
	folder := t.TempDir()
	e := start(t, folder)
	text := "use Violin as vi { label \"Violin I\"  pan left  volume 70% }\nuse Cello\nnumber soft = 40%\nensemble Duo {\n    Flute as fl { pan right 10%  volume soft }\n}\ncomposition A {\n    players Duo\n    tempo 60 to 90\n    key D minor\n    measure 1 { vi. D4 whole }\n}\nmain {\n    tempo 100\n    play A\n}\n"
	uri := e.open(filepath.Join(folder, "a.muse"), text)
	where := object{"textDocument": object{"uri": uri}}
	var got settingsAnswer
	e.ask("musica/settings", where, &got)
	if len(got.Pieces) != 1 || got.Pieces[0] != (pieceSettings{"A", "60 to 90", "", "D minor", ""}) || !got.MainTempo {
		t.Errorf("%+v", got.Pieces)
	}
	if len(got.Players) != 3 {
		t.Fatalf("%+v", got.Players)
	}
	vi, cello, fl := got.Players[0], got.Players[1], got.Players[2]
	if vi.Label != "Violin I" || *vi.Volume != 70 || *vi.Pan != -50 || cello.Name != "Cello" || cello.Volume != nil || cello.Pan != nil || fl.Of != "Duo" || *fl.Pan != 10 || fl.VolumeOf != "soft" {
		t.Errorf("%+v", got.Players)
	}
	if got.Project == nil || got.Project.Exists || len(got.Choices.Profiles) != 4 || got.Choices.Profiles[0].Name != "beginner" {
		t.Errorf("%+v %+v", got.Project, got.Choices.Profiles)
	}

	// The project: a new file, then changes in it.
	file := filepath.Join(folder, "muse.toml")
	toml := ""
	for _, c := range []struct {
		field string
		value any
	}{{"project.name", "Evening"}, {"project.authors", []string{"Anna", " ", "Ben"}}, {"lint.limits.breath", 7.5}, {"lint.severity.P101", "off"}, {"lint.severity.P101", "error"}, {"project.name", "Night"}, {"lint.rules", []string{"theory"}}, {"deep.style", "jazz"}} {
		var set setAnswer
		e.ask("musica/set", object{"textDocument": object{"uri": uri}, "of": "project", "field": c.field, "value": c.value}, &set)
		if set.Create != (toml == "") || set.File != uriOf(file) || len(set.Edits) != 1 {
			t.Fatalf("%s: %+v", c.field, set)
		}
		toml = apply(toml, set.Edits)
		if err := os.WriteFile(file, []byte(toml), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := "[project]\nname = \"Night\"\nauthors = [\"Anna\", \"Ben\"]\n\n[lint.limits]\nbreath = 7.5\n\n[lint.severity]\nP101 = \"error\"\n\n[lint]\nrules = [\"theory\"]\n\n[deep]\nstyle = \"jazz\"\n"
	if toml != want {
		t.Errorf("gave\n%s\nwant\n%s", toml, want)
	}
	e.ask("musica/settings", where, &got)
	if p := got.Project; !p.Exists || p.Name != "Night" || p.Breath != 7.5 || p.Style != "jazz" || len(p.Severity) != 1 || p.Severity[0].Title == "" {
		t.Errorf("%+v", p)
	}
	for field, value := range map[string]any{"lint.limits.piano": 12.5, "lint.profile": "master", "packages.a": "b", "lint.limits.frets": 99} {
		if p := e.try("musica/set", object{"textDocument": object{"uri": uri}, "of": "project", "field": field, "value": value}, nil); p == nil {
			t.Errorf("%s can be %v", field, value)
		}
	}
	if err := os.WriteFile(file, []byte("[project]\nnam = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.ask("musica/settings", where, &got)
	if !strings.Contains(got.Project.Problem, "line 2") {
		t.Errorf("%+v", got.Project)
	}
}
