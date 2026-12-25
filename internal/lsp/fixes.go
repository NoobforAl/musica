package lsp

import (
	"regexp"
	"strconv"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
)

var range101 = regexp.MustCompile(`^The (lowest|highest) note is `)

// fixes turns the suggestions of messages into changes that need one click.
func (s *server) fixes(f *file, found []diagnostic) []codeAction {
	out := []codeAction{}
	src := source.New(f.name, f.text)
	for _, d := range found {
		if d.Source != "musica" {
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
		if d.Data != nil && d.Data.Fix != nil {
			x := d.Data.Fix
			at := source.Span{Start: span.Start + x.From, End: span.Start + x.From + len(x.Old)}
			if at.Start >= 0 && at.End <= len(src.Text) && src.Text[at.Start:at.End] == x.Old {
				add(x.Title, at, x.New, x.Best)
			}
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
		if (d.Code == "E204" || d.Code == "E206") && span.Start <= span.End && span.End <= len(src.Text) {
			n := s.namesOf(f)
			l := &list{src: src, at: span, seen: map[string]bool{}}
			if d.Code == "E204" {
				n.bringNames(l, s.others(f), false)
			} else {
				n.bringPatterns(l, s.others(f), "")
			}
			for _, x := range l.out {
				if name := src.Text[span.Start:span.End]; x.Label == name || strings.HasSuffix(x.Label, "."+name) {
					_, line, _ := strings.Cut(x.Docs, "\n")
					edits := x.More
					if x.Label != name {
						edits = append(edits, *x.TextEdit)
					}
					edit := &workspaceEdit{map[string][]textEdit{f.uri: edits}}
					out = append(out, codeAction{Title: "Add " + line, Kind: "quickfix", Diagnostics: []diagnostic{d}, Edit: edit})
				}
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
