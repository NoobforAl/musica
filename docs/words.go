package docs

import (
	_ "embed"
	"strings"
)

//go:embed spec/help.md
var help string

// Word explains a word of the language, with an example.
type Word struct{ Meaning, Example string }

// words are the entries of spec/help.md. A word with another meaning in some blocks has an
// entry such as "volume in make" too.
var words = readWords()

func readWords() map[string]Word {
	out := map[string]Word{}
	for i, entry := range strings.Split(strings.ReplaceAll(help, "\r\n", "\n"), "\n## ") {
		if i == 0 {
			continue // about the page
		}
		names, rest, _ := strings.Cut(entry, "\n\n")
		meaning, rest, _ := strings.Cut(rest, "\n\n```musica\n")
		example, _, _ := strings.Cut(rest, "\n```")
		w := Word{meaning, example}
		names, block, limited := strings.Cut(names, " in ")
		for name := range strings.FieldsSeq(names) {
			if limited {
				name += " in " + block
			}
			out[name] = w
		}
	}
	return out
}

// Explain finds a word. block is where it stands: top, play, credits, make for the
// blocks that describe instruments, or anything else.
func Explain(word, block string) (Word, bool) {
	if w, ok := words[word+" in "+block]; ok {
		return w, true
	}
	w, ok := words[word]
	return w, ok
}
