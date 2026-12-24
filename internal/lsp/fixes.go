package lsp

import (
	"regexp"
	"strconv"
	"strings"

	"muselang/internal/diag"
	"muselang/internal/source"
	"muselang/internal/syntax"
	"muselang/internal/theory"
)

var (
	didYouMean = regexp.MustCompile(`^Did you mean (\S+)\?$`)
	addAtTop   = regexp.MustCompile(`^Add this line at the top: (use \S+ as \S+)$`)
	addAtEnd   = regexp.MustCompile(`^Add } at the end\.$`)
	range101   = regexp.MustCompile(`^The (lowest|highest) note is `)
)

// fixes turns the suggestions of messages into changes that need one click.
func (s *server) fixes(f *file, found []diagnostic) []codeAction {
	out := []codeAction{}
	src := source.New(f.name, f.text)
	for _, d := range found {
		if d.Source != "muse" {
			continue
		}
		span := source.Span{Start: offset(src, d.Range.Start), End: offset(src, d.Range.End)}
		add := func(title string, at source.Span, text string, best bool) {
			edit := &workspaceEdit{map[string][]textEdit{f.uri: {{rangeOf(src, at), text}}}}
			out = append(out, codeAction{Title: title, Kind: "quickfix", Diagnostics: []diagnostic{d}, Preferred: best, Edit: edit})
		}
		help := ""
		if d.Data != nil {
			help = d.Data.Help
		}
		if m := didYouMean.FindStringSubmatch(help); m != nil && span.Start < span.End {
			text := m[1]
			switch old := src.Text[span.Start:span.End]; {
			case strings.HasSuffix(old, "."):
				text += "." // vj.D5
			case strings.HasPrefix(old, `"`):
				text = `"` + text + `"`
			}
			add("Change to "+m[1], span, text, true)
		}
		if m := addAtTop.FindStringSubmatch(help); m != nil {
			at := top(src)
			add("Add "+m[1], source.Span{Start: at, End: at}, m[1]+"\n", true)
		}
		if addAtEnd.MatchString(help) {
			end := len(strings.TrimRight(src.Text, " \t\r\n"))
			add("Add } at the end", source.Span{Start: end, End: len(src.Text)}, "\n}\n", true)
		}
		if m := range101.FindStringSubmatch(help); d.Code == "P101" && m != nil {
			octave, title := 1, "Move the note up an octave"
			if m[1] == "highest" {
				octave, title = -1, "Move the note down an octave"
			}
			if at, text, ok := moved(src, span, octave); ok {
				add(title, at, text, false)
			}
		}
		if strings.HasPrefix(d.Code, "P") {
			if at, indent, ok := measureAbove(src, span.Start); ok {
				add("Accept this in the measure", source.Span{Start: at, End: at}, indent+"allow "+d.Code+" \"on purpose\"\n", false)
			}
		}
	}
	return out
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

// moved writes a note in another octave. A note without a number takes the octave of the
// one before, so the next note gets the old number if it had none.
func moved(src *source.File, span source.Span, by int) (at source.Span, text string, ok bool) {
	toks := syntax.Lex(src, &diag.List{})
	for i, t := range toks {
		if t.Span.Start != span.Start {
			continue
		}
		_, octave, pitch := theory.ParsePitch(t.Text)
		if t.Kind != syntax.Word || !pitch || octave == "" {
			break // a chord, or a note that has no octave of its own
		}
		old, err := strconv.Atoi(octave)
		if err != nil || old+by < 0 || old+by > 9 {
			return at, "", false
		}
		at, text = t.Span, strings.TrimSuffix(t.Text, octave)+strconv.Itoa(old+by)
		for _, next := range toks[i+1:] {
			if next.Is("}") || next.Is("then") || next.Is("also") {
				break
			}
			if _, o, pitch := theory.ParsePitch(next.Text); next.Kind == syntax.Word && pitch {
				if o == "" {
					text += src.Text[at.End:next.Span.End] + octave
					at.End = next.Span.End
				}
				break
			}
		}
		return at, text, true
	}
	return at, "", false
}

// measureAbove finds the line of the measure around a place, to write something before it.
func measureAbove(src *source.File, at int) (start int, indent string, ok bool) {
	for line := src.Line(at); line > 0; line-- {
		text := src.LineText(line)
		trimmed := strings.TrimLeft(text, " \t")
		if strings.HasPrefix(trimmed, "measure ") || strings.HasPrefix(trimmed, "measure{") {
			start, _ = src.LineStart(line)
			return start, text[:len(text)-len(trimmed)], true
		}
		if strings.HasPrefix(trimmed, "pattern ") || strings.HasPrefix(trimmed, "composition ") {
			break // allow stands only before a measure of a composition
		}
	}
	return 0, "", false
}
