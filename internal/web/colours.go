// Package web is what the website and the editor in the browser share: the colours of the words,
// and which word and which printed note sound when.
package web

import (
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
)

// colours are the classes of words in music. See site/style.css.
var colours = func() map[string]string {
	out := map[string]string{"rest": "note", "cresc": "loud", "dim": "loud", "pedal": "loud", "with": "loud"}
	for _, g := range []struct{ group, class string }{
		{"block", "block"}, {"loudness", "loud"}, {"mark", "mark"}, {"length", "length"},
		{"setting", "set"}, {"line", "set"}, {"other", "set"}, {"kind", "set"}, {"option", "set"}, {"setup", "set"},
		{"make", "set"}, {"credit", "set"}, {"synth", "set"}, {"synthValue", "set"}, {"effect", "set"}, {"effectValue", "set"},
	} {
		for _, w := range syntax.Words(g.group) {
			if out[w] == "" {
				out[w] = g.class
			}
		}
	}
	return out
}()

// Class is the colour of a word, or "" for the colour of the text.
func Class(t syntax.Token) string {
	switch t.Kind {
	case syntax.Comment:
		return "comment"
	case syntax.String:
		return "text"
	case syntax.Prefix:
		return "who"
	case syntax.Number, syntax.Percent:
		return "length"
	case syntax.Word:
		if syntax.IsLength(t.Text) {
			return "length"
		}
		if _, _, ok := theory.ParsePitch(t.Text); ok {
			return "note"
		}
		return colours[t.Text]
	}
	return ""
}
