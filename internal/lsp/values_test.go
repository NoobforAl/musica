package lsp

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const valuesPiece = `use "ideas"
use theme, tap from "ideas/tune"
use Piano as pf
use Guitar as gt
use DrumKit as dr

number fast = 140
notes own = theme up octave

composition Song {
    tempo fast
    measure 1 {
        pf. theme each tap
        gt. tune.riff
        dr. tune.beat each quarter
    }
    measure 2 {
        pf. C4 whole
    }
}
`

const valuesTune = `// The main idea.
notes theme = D4 F4 A4 D5
rhythm tap = 1 1 1 1
notes riff for Guitar = E3 quarter G3 quarter A3 half
notes beat for DrumKit = kick snare hihat snare
`

func folderWithValues(t *testing.T) (e *editor, song, tune string) {
	t.Helper()
	folder := t.TempDir()
	for name, text := range map[string]string{"song.muse": valuesPiece, "ideas/tune.muse": valuesTune, "ideas/more.muse": "note home = D3\n"} {
		name = filepath.Join(folder, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	e = start(t, folder)
	song = e.open(filepath.Join(folder, "song.muse"), valuesPiece)
	if found := e.mistakes(song, 1); len(found) != 0 {
		t.Fatalf("%+v", found)
	}
	return e, song, uriOf(filepath.Join(folder, "ideas", "tune.muse"))
}

func TestValues(t *testing.T) {
	e, song, tune := folderWithValues(t)
	for at, line := range map[string]int{"pf. the^me": 1, "each ta^p": 2, "tune.ri^ff": 3, "use the^me": 1} {
		var to location
		e.ask("textDocument/definition", e.spotOf(song, at), &to)
		if to.URI != tune || to.Range.Start.Line != line {
			t.Errorf("%s leads to %+v", at, to)
		}
	}
	for at, want := range map[string]string{
		"pf. the^me":  "The main idea.",
		"each ta^p":   "rhythm tap",
		"tune.ri^ff":  "Guitar",
		"tempo fa^st": "140",
	} {
		if got := e.hover(song, at); !strings.Contains(got, want) {
			t.Errorf("%s shows\n%s", at, got)
		}
	}
	spot := e.spotOf(song, "pf. the^me")
	spot["newName"] = "melody"
	var edit workspaceEdit
	e.ask("textDocument/rename", spot, &edit)
	if len(edit.Changes[song]) != 3 || len(edit.Changes[tune]) != 1 {
		t.Errorf("%+v", edit)
	}
}

// A player is offered only what can be played.
func TestValuesOffered(t *testing.T) {
	e, song, _ := folderWithValues(t)
	for _, c := range []struct {
		at      string
		yes, no []string
	}{
		{"pf. ^C4", []string{"theme", "own", "tune."}, []string{"tap", "fast"}},
		{"dr. ^tune", []string{"kick", "tune."}, []string{"theme", "own"}},
		{"gt. tune.^riff", []string{"riff", "theme"}, []string{"beat", "tap"}},
		{"dr. tune.^beat", []string{"beat"}, []string{"riff", "theme", "tap"}},
		{"each ^tap", []string{"tap", "quarter"}, []string{"theme", "own"}},
		{"tempo ^fast", []string{"fast"}, []string{"theme", "tap"}},
	} {
		var items []completionItem
		e.ask("textDocument/completion", e.spotOf(song, c.at), &items)
		var got []string
		for _, i := range items {
			got = append(got, i.Label)
		}
		for _, x := range c.yes {
			if !slices.Contains(got, x) {
				t.Errorf("%s does not offer %s: %v", c.at, x, got)
			}
		}
		for _, x := range c.no {
			if slices.Contains(got, x) {
				t.Errorf("%s offers %s", c.at, x)
			}
		}
	}
}
