package docs

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

const players = `use Violin as vi
use Piano as pf
use Flute as fl
use Guitar as gt
use Trumpet as tpt
use Soprano as so
pattern Motif { C4 quarter  E4 quarter }
pattern Around(step) { C4 half  C4 + step half }
`

const twoPieces = `composition Intro {
    instrument Piano
    measure 1 { C4 whole }
}
composition Melody {
    instrument Piano
    measure 1 { C4 whole }
}
`

// Every example works in one of the places where a word can stand.
func TestHelp(t *testing.T) {
	places := []string{
		"%s",
		players + "composition Example {\n    instrument Piano\n%s\n}\n",
		players + "composition Example {\n%s\n}\n",
		players + "composition Example {\n    instrument Piano\n    measure 1 {\n%s\n    }\n}\n",
		players + "" + twoPieces + "main {\nplay Intro\n%s\n}\n",
		players + "" + twoPieces + "%s\n",
		players + "composition Example {\n    instrument Piano\n%s\n    measure 1 { C4 whole }\n}\n",
	}
	for name, w := range words {
		if w.Meaning == "" || w.Example == "" {
			t.Errorf("%s has no meaning or no example", name)
		}
		var all []string
		fine := false
		for _, place := range places {
			diags := &diag.List{}
			sema.Compile(syntax.Parse(source.New("song.muse", fmt.Sprintf(place, w.Example)), diags), nil, diags)
			if diags.Errors() == 0 {
				fine = true
				break
			}
			all = append(all, diags.Sorted()[0].Message)
		}
		if !fine {
			t.Errorf("the example for %s does not work:\n%s\n%s", name, w.Example, strings.Join(all, "\n"))
		}
	}
}

// Every word of the language is explained.
func TestHelpIsComplete(t *testing.T) {
	groups := map[string]string{"block": "top", "setting": "", "loudness": "", "mark": "", "line": "", "later": "", "credit": "", "option": "play", "make": "make", "synth": "synth", "synthValue": "synth", "effect": "effects", "effectValue": "effects", "other": "", "length": "", "kind": "top"}
	// An example shows at least one of the words of its entry.
	for i, entry := range strings.Split(strings.ReplaceAll(help, "\r\n", "\n"), "\n## ") {
		names, rest, _ := strings.Cut(entry, "\n")
		names, _, _ = strings.Cut(names, " in ")
		_, example, _ := strings.Cut(rest, "```musica")
		if i > 0 && !slices.ContainsFunc(strings.Fields(names), func(w string) bool { return strings.Contains(example, w) }) {
			t.Errorf("the example for %s does not have it", names)
		}
	}
	for group, block := range groups {
		list := syntax.Words(group)
		if len(list) == 0 {
			t.Error("there are no words in", group)
		}
		for _, w := range list {
			if _, ok := Explain(w, block); !ok {
				t.Errorf("docs/spec/help.md does not explain %q", w)
			}
		}
	}
	if w, _ := Explain("volume", "make"); !strings.Contains(w.Meaning, "layer") {
		t.Error("a word with two meanings has only one")
	}
}
