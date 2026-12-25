// Package docs lets the program show parts of the documents.
package docs

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

//go:embed spec/messages.md
var messages string

// Message finds the usual words of a message and its suggestion by code, such as E301.
func Message(code string) (message, help string, ok bool) {
	for line := range strings.Lines(messages) {
		line = strings.ReplaceAll(strings.TrimSpace(line), `\|`, "\x00")
		cells := strings.Split(line, "|")
		if len(cells) == 5 && strings.TrimSpace(cells[1]) == code {
			clean := func(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "\x00", "|") }
			return clean(cells[2]), clean(cells[3]), true
		}
	}
	return "", "", false
}

//go:embed spec/mistakes.toml
var mistakes string

// Mistake is a wrong piece of text, as an example for a message.
type Mistake struct {
	Code   string
	Source string
	Right  string // corrected, or empty if Musica corrects it by itself
}

var examples = sync.OnceValue(func() (all []Mistake) {
	var file struct{ Case []Mistake }
	if _, err := toml.Decode(mistakes, &file); err != nil {
		panic(err) // a test reads them all
	}
	return file.Case
})

// Example finds a mistake that gives the message with a code, if possible a corrected one.
func Example(code string) (best Mistake, ok bool) {
	for _, m := range examples() {
		if m.Code == code && (!ok || best.Right == "" && m.Right != "") {
			best, ok = m, true
		}
	}
	return best, ok
}

// Codes are the codes of all messages, with their usual words.
func Codes() (list [][2]string) {
	for line := range strings.Lines(messages) {
		if cells := strings.Split(line, "|"); len(cells) > 2 {
			code := strings.TrimSpace(cells[1])
			if text, _, ok := Message(code); ok && code != "Code" && !strings.HasPrefix(code, "-") {
				list = append(list, [2]string{code, text})
			}
		}
	}
	return list
}
