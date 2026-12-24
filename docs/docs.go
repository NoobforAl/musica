// Package docs lets the program show parts of the documents.
package docs

import (
	_ "embed"
	"strings"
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
