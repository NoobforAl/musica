package diag

import (
	"regexp"
	"strings"

	"musicalang/internal/source"
)

var (
	didYouMean = regexp.MustCompile(`^Did you mean (\S+)\?$`)
	addAtTop   = regexp.MustCompile(`^Add this line at the top: (use \S+ as \S+)$`)
)

// suggested turns the usual suggestions into a change of the text.
func suggested(d *Diagnostic) *Fix {
	if d.File == nil {
		return nil
	}
	text := d.File.Text
	if m := didYouMean.FindStringSubmatch(d.Help); m != nil && d.Span.Start < d.Span.End {
		word := m[1]
		switch old := text[d.Span.Start:d.Span.End]; {
		case strings.HasSuffix(old, "."):
			word += "." // vj.D5
		case strings.HasPrefix(old, `"`):
			word = `"` + word + `"`
		}
		return &Fix{"Change to " + m[1], d.Span, word, true}
	}
	if m := addAtTop.FindStringSubmatch(d.Help); m != nil {
		at := top(d.File)
		return &Fix{"Add " + m[1], source.Span{Start: at, End: at}, m[1] + "\n", true}
	}
	if d.Help == "Add } at the end." {
		end := len(strings.TrimRight(text, " \t\r\n"))
		return &Fix{"Add } at the end", source.Span{Start: end, End: len(text)}, "\n}\n", true}
	}
	return nil
}

// top is where a new use line goes: after the ones that are there, or after the comments at
// the start.
func top(src *source.File) int {
	at := 0
	for line := 1; ; line++ {
		start, ok := src.LineStart(line)
		if !ok {
			return at
		}
		text := strings.TrimSpace(src.LineText(line))
		next, more := src.LineStart(line + 1)
		if !more {
			return at
		}
		switch {
		case strings.HasPrefix(text, "use ") && !strings.HasSuffix(text, "{"):
			at = next
		case text == "" || strings.HasPrefix(text, "//"):
			if at == start && text != "" {
				at = next
			}
		default:
			return at
		}
	}
}
