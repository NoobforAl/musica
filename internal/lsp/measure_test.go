package lsp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"musicalang/internal/source"
)

// put adds a snippet as the editor does: further lines get the spaces of the line before.
func put(text string, at position, snippet string) string {
	src := source.New("", text)
	i := offset(src, at)
	line := src.LineText(at.Line + 1)
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	return text[:i] + strings.ReplaceAll(snippet, "\n", "\n"+indent) + text[i:]
}

func TestNextMeasure(t *testing.T) {
	e := start(t, t.TempDir())
	for name, c := range map[string]struct{ text, want string }{
		"one line": {
			"composition A {\n    instrument Piano\n    measure 1 { C4 ^C4 G4 G4 }\n}\n",
			"composition A {\n    instrument Piano\n    measure 1 { C4 C4 G4 G4 }\n    measure 2 { $1 }$0\n}\n",
		},
		"the next free number": {
			"composition A {\n    instrument Piano\n    measure 1 { ^C4 whole }\n    measure 2 { C4 whole } // two\n\n    measure 9 { C4 whole }\n}\n",
			"composition A {\n    instrument Piano\n    measure 1 { C4 whole }\n    measure 2 { C4 whole } // two\n    measure 3 { $1 }$0\n\n    measure 9 { C4 whole }\n}\n",
		},
		"several players": {
			"use Violin as vi\nuse Cello as vc\ncomposition A {\n    measure 1 {\n        vi.  C5 half\n        then D5 half\n        vc.  f\n        vc.  C3 whole\n        also G3 whole\n    ^}\n}\n",
			"use Violin as vi\nuse Cello as vc\ncomposition A {\n    measure 1 {\n        vi.  C5 half\n        then D5 half\n        vc.  f\n        vc.  C3 whole\n        also G3 whole\n    }\n    measure 2 {\n        vi.  $1\n        vc.  $2\n    }$0\n}\n",
		},
		"a part counts alone": {
			"use Violin as vi\nuse Cello as vc\ncomposition A {\n    part vi {\n        measure 1 { C5 whole }\n        measure 2 { C5 whole }\n    }\n    part vc {\n        measure 1 { C3 whole^ }\n    }\n}\n",
			"use Violin as vi\nuse Cello as vc\ncomposition A {\n    part vi {\n        measure 1 { C5 whole }\n        measure 2 { C5 whole }\n    }\n    part vc {\n        measure 1 { C3 whole }\n        measure 2 { $1 }$0\n    }\n}\n",
		},
		"sections count together": {
			"composition A {\n    instrument Piano\n    section One {\n        measure 1 { C4^ whole }\n    }\n    section Two {\n        measure 2 { C4 whole }\n    }\n}\n",
			"composition A {\n    instrument Piano\n    section One {\n        measure 1 { C4 whole }\n    }\n    section Two {\n        measure 2 { C4 whole }\n        measure 3 { $1 }$0\n    }\n}\n",
		},
		"without numbers": {
			"composition A {\n    instrument Piano\n    measure { ^C4 whole }\n    measure { D4 whole }\n}\n",
			"composition A {\n    instrument Piano\n    measure { C4 whole }\n    measure { $1 }$0\n    measure { D4 whole }\n}\n",
		},
		"the first": {
			"composition A {\n    instrument Piano\n    tempo 90\n    ^\n}\n",
			"composition A {\n    instrument Piano\n    tempo 90\n    measure 1 { $1 }$0\n    \n}\n",
		},
		"the first in an empty piece": {
			"composition A {^}\n",
			"composition A {\n    measure 1 { $1 }$0\n}\n",
		},
		"a pickup is measure 0": {
			"composition A {\n    instrument Piano\n    pickup quarter^\n}\n",
			"composition A {\n    instrument Piano\n    pickup quarter\n    measure 0 { $1 }$0\n}\n",
		},
		"a pattern of two measures": {
			"pattern Long() { C4 whole  D4 whole }\ncomposition A {\n    instrument Piano\n    measure 1 { Long()^ }\n}\n",
			"pattern Long() { C4 whole  D4 whole }\ncomposition A {\n    instrument Piano\n    measure 1 { Long() }\n    measure 3 { $1 }$0\n}\n",
		},
		"groups and repeats of notes": {
			"composition A {\n    instrument Piano\n    measure 1 {\n        { C4 D4 E4 } half  F4\n        repeat 2 { C4 eighth }\n    ^}\n}\n",
			"composition A {\n    instrument Piano\n    measure 1 {\n        { C4 D4 E4 } half  F4\n        repeat 2 { C4 eighth }\n    }\n    measure 2 {\n        $1\n    }$0\n}\n",
		},
		"an empty line between measures": {
			"composition A {\n    instrument Piano\n    measure 1 { C4 whole }\n\n    measure 2 { C4 whole }^\n}\n",
			"composition A {\n    instrument Piano\n    measure 1 { C4 whole }\n\n    measure 2 { C4 whole }\n\n    measure 3 { $1 }$0\n}\n",
		},
		"with a mistake in it": {
			"composition A {\n    instrument Piano\n    measure 1 { C4 hlaf^ }\n}\n",
			"composition A {\n    instrument Piano\n    measure 1 { C4 hlaf }\n    measure 2 { $1 }$0\n}\n",
		},
	} {
		text := strings.Replace(c.text, "^", "", 1)
		uri := e.open(filepath.Join(t.TempDir(), "a.muse"), text)
		var got struct {
			Position position
			Text     string
		}
		e.ask("musica/nextMeasure", object{"textDocument": object{"uri": uri}, "position": where(source.New("", text), strings.Index(c.text, "^"))}, &got)
		made := put(text, got.Position, got.Text)
		tidy := regexp.MustCompile(`(?m)[ \t]+$`)
		if tidy.ReplaceAllString(made, "") != tidy.ReplaceAllString(c.want, "") {
			t.Errorf("%s:\n%s", name, made)
		}
	}
	uri := e.open(filepath.Join(t.TempDir(), "a.muse"), "use Violin as vi\n")
	if p := e.try("musica/nextMeasure", object{"textDocument": object{"uri": uri}, "position": position{}}, nil); p == nil {
		t.Error("there is no composition")
	}
}

func TestMeasureInCompletion(t *testing.T) {
	e := start(t, t.TempDir())
	uri := e.open(filepath.Join(t.TempDir(), "a.muse"), "composition A {\n    instrument Piano\n    measure 1 { C4 whole }\n    me\n}\n")
	var items []completionItem
	e.ask("textDocument/completion", e.spotOf(uri, "    me^\n"), &items)
	for _, i := range items {
		if i.Label == "measure 2" {
			return
		}
	}
	t.Error("measure 2 is not offered")
}

func TestBeats(t *testing.T) {
	e := start(t, t.TempDir())
	for name, c := range map[string]struct {
		text, want string
		full       bool
	}{
		"missing":       {"composition A {\n    instrument Piano\n    measure 1 { C4 half D4^ quarter }\n}\n", "3 of 4 beats", false},
		"full":          {"composition A {\n    instrument Piano\n    measure 1 { C4 D4^ E4 F4 }\n}\n", "4 of 4 beats", true},
		"too much":      {"composition A {\n    instrument Piano\n    meter 3/4\n    measure 1 { C4 whole^ }\n}\n", "4 of 3 beats", false},
		"half a beat":   {"composition A {\n    instrument Piano\n    measure 1 { C4 eighth^ }\n}\n", "0.5 of 4 beats", false},
		"eighths":       {"composition A {\n    instrument Piano\n    meter 7/8\n    measure 1 { C4 half^ D4 eighth }\n}\n", "5 of 7 beats", false},
		"also is alone": {"composition A {\n    instrument Piano\n    measure 1 {\n        C4 whole\n        also C3 ^half\n    }\n}\n", "2 of 4 beats", false},
		"then goes on":  {"composition A {\n    instrument Piano\n    measure 1 {\n        C4 ^half\n        then C3 quarter\n    }\n}\n", "3 of 4 beats", false},
		"two measures":  {"pattern Long() { C4 whole  D4 whole }\ncomposition A {\n    instrument Piano\n    measure 1 { Long^() }\n}\n", "8 beats in 2 measures", true},
		"no notes":      {"composition A {\n    instrument^ Piano\n    measure 1 { C4 whole }\n}\n", "", false},
		"a part":        {"use Violin as vi\ncomposition A {\n    part vi {\n        measure 1 { C5 half^ }\n    }\n}\n", "2 of 4 beats", false},
		"pickup":        {"composition A {\n    instrument Piano\n    pickup quarter\n    measure 0 { C4^ quarter }\n    measure 1 { C4 whole }\n}\n", "1 of 1 beat", true},
	} {
		text := strings.Replace(c.text, "^", "", 1)
		uri := e.open(filepath.Join(t.TempDir(), "a.muse"), text)
		var got *struct {
			Text string
			Full bool
		}
		e.ask("musica/beats", object{"textDocument": object{"uri": uri}, "position": where(source.New("", text), strings.Index(c.text, "^"))}, &got)
		if got == nil && c.want != "" || got != nil && (got.Text != c.want || got.Full != c.full) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestPatternAlone(t *testing.T) {
	s := newServer()
	look := func(text, name string) (instrument string, notes int, ok bool) {
		f := &file{uri: "untitled:a", name: "a", text: text}
		s.files = map[string]*file{f.uri: f}
		c := s.patternAlone(f, s.check(f), name)
		if c == nil {
			return "", 0, false
		}
		p := c.Music.Main.Plays[0].Piece
		if p == nil {
			t.Fatal("nothing is played")
		}
		for _, x := range p.Cells {
			for _, v := range x.Voices {
				notes += int(v.Count())
			}
		}
		return p.Players[0].Instrument, notes, true
	}
	for name, c := range map[string]struct {
		text, pattern, want string
		notes               int
	}{
		"as in its first use":   {"use Violin as vi\npattern Up(a) { a half  a + 2 half }\ncomposition A {\n    tempo 70\n    measure 1 { vi. Up(D5) }\n}\n", "Up", "Violin", 2},
		"one instrument":        {"pattern Up(a) { a quarter }\ncomposition A {\n    instrument Flute\n    measure 1 { Up(D5) x4 }\n}\n", "Up", "Flute", 1},
		"in a part":             {"use Cello as vc\npattern Up(a) { a whole }\ncomposition A {\n    part vc {\n        measure 1 { Up(D3) }\n    }\n}\n", "Up", "Cello", 1},
		"never used":            {"pattern Up(a, b) { a quarter b eighth }\n", "Up", "Piano", 2},
		"drums, never used":     {"pattern Beat() { kick quarter snare quarter }\n", "Beat", "DrumKit", 2},
		"another main":          {"pattern Up(a) { a whole }\ncomposition A {\n    instrument Harp\n    measure 1 { Up(D5) }\n}\nmain {\n    play A\n    play A\n}\n", "Up", "Harp", 1},
		"inside another":        {"pattern In(a) { a half }\npattern Out(a) { In(a) In(a) }\ncomposition A {\n    instrument Harp\n    measure 1 { Out(D5) }\n}\n", "In", "Piano", 1},
		"an odd length is fine": {"pattern Odd() { C4 quarter. D4 sixteenth }\n", "Odd", "Piano", 2},
	} {
		who, notes, ok := look(c.text, c.pattern)
		if !ok || who != c.want || notes != c.notes {
			t.Errorf("%s: %s, %d notes, %v", name, who, notes, ok)
		}
	}
	if _, _, ok := look("pattern Up(a) { a whole }\n", "Down"); ok {
		t.Error("there is no pattern Down")
	}
}

func TestPlayLinks(t *testing.T) {
	e := start(t, t.TempDir())
	uri := e.open(filepath.Join(t.TempDir(), "a.muse"), "pattern Up(a) { a whole }\ncomposition A {\n    instrument Piano\n    measure 1 { Up(C4) }\n}\n")
	ask := func() (links []codeLens) {
		e.ask("textDocument/codeLens", object{"textDocument": object{"uri": uri}}, &links)
		return links
	}
	if got := ask(); len(got) != 0 {
		t.Error("an editor without the command must not get links")
	}
	e.c.notify("workspace/didChangeConfiguration", object{"settings": object{"musica": object{"playLinks": true}}})
	got := ask()
	if len(got) != 2 || got[0].Command.Arguments[1] != "pattern" || got[1].Command.Arguments[2] != "A" || got[1].Range.Start.Line != 1 {
		t.Errorf("%+v", got)
	}
}

func TestImport(t *testing.T) {
	folder := t.TempDir()
	e := start(t, folder)
	const sheet = `<?xml version="1.0"?><score-partwise version="4.0"><part-list><score-part id="P1"><part-name>Flute</part-name></score-part></part-list>
<part id="P1"><measure number="1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>
<note><pitch><step>C</step><octave>5</octave></pitch><duration>4</duration><type>whole</type></note></measure></part></score-partwise>`
	from := filepath.Join(folder, "my song.musicxml")
	if err := os.WriteFile(from, []byte(sheet), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"my song.muse", "my song-2.muse"} {
		var got struct {
			File  string
			Notes []string
		}
		e.ask("musica/import", object{"file": uriOf(from)}, &got)
		if name, _ := fileName(got.File); filepath.Base(name) != want || got.Notes == nil {
			t.Errorf("%+v", got)
		}
		if text, err := os.ReadFile(filepath.Join(folder, want)); err != nil || !strings.Contains(string(text), "composition") {
			t.Error(err)
		}
	}
	for _, bad := range []string{uriOf(filepath.Join(folder, "none.mid")), uriOf(filepath.Join(folder, "my song.muse")), "untitled:x.mid"} {
		if p := e.try("musica/import", object{"file": bad}, nil); p == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}
