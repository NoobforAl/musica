package docs

import (
	_ "embed"
	"strings"
)

//go:embed spec/help.md
var help string

// Word explains a word of the language, with an example.
type Word struct{ Meaning, Example string }

// Entry explains one or more words. Block is where they have this meaning, such as play, or "".
type Entry struct {
	Names []string
	Block string
	Word
}

// words are the entries of spec/help.md. A word with another meaning in some blocks has an
// entry such as "volume in make" too.
var words = readWords()

func readWords() map[string]Word {
	out := map[string]Word{}
	for _, e := range Entries() {
		for _, name := range e.Names {
			if e.Block != "" {
				name += " in " + e.Block
			}
			out[name] = e.Word
		}
	}
	return out
}

// Entries are all explained words, in the order of spec/help.md.
func Entries() (out []Entry) {
	for i, entry := range strings.Split(strings.ReplaceAll(help, "\r\n", "\n"), "\n## ") {
		if i == 0 {
			continue // about the page
		}
		names, rest, _ := strings.Cut(entry, "\n\n")
		meaning, rest, _ := strings.Cut(rest, "\n\n```musica\n")
		example, _, _ := strings.Cut(rest, "\n```")
		names, block, _ := strings.Cut(names, " in ")
		out = append(out, Entry{strings.Fields(names), block, Word{meaning, example}})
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
