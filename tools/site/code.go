package main

import (
	"fmt"
	"html"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/project"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/syntax"
	"musicalang/internal/web"
)

// code writes music with colours. wrong is underlined. If places is true, each word says where
// it stands, so that the page can mark what sounds.
func code(text string, wrong []source.Span, places bool) string {
	text = strings.TrimRight(text, "\n")
	var b strings.Builder
	at := 0
	isWrong := func(i int) bool {
		return slices.ContainsFunc(wrong, func(s source.Span) bool { return i >= s.Start && i < max(s.End, s.Start+1) })
	}
	// plain writes what stands between two words.
	plain := func(to int) {
		for at < to {
			end, bad := at, isWrong(at)
			for end < to && isWrong(end) == bad {
				end++
			}
			if bad {
				b.WriteString(`<span class="wrong">` + html.EscapeString(text[at:end]) + `</span>`)
			} else {
				b.WriteString(html.EscapeString(text[at:end]))
			}
			at = end
		}
	}
	for _, t := range syntax.Lex(source.New("song.muse", text), &diag.List{}) {
		class := web.Class(t)
		if t.Span.End > len(text) || t.Span.End <= at || class == "" && !places {
			continue
		}
		plain(t.Span.Start)
		if isWrong(t.Span.Start) {
			class = strings.TrimSpace(class + " wrong")
		}
		attributes := ""
		if class != "" {
			attributes = ` class="` + class + `"`
		}
		if places {
			if t.Kind == syntax.NewLine || t.Kind == syntax.Comment {
				if class == "" {
					continue
				}
			} else {
				attributes += fmt.Sprintf(` data-at="%d"`, t.Span.Start)
			}
		}
		b.WriteString("<span" + attributes + ">" + html.EscapeString(text[t.Span.Start:t.Span.End]) + "</span>")
		at = t.Span.End
	}
	plain(len(text))
	return b.String()
}

// block is code on a page. People can scroll it with the keyboard.
func block(inner, class string) string {
	return `<pre class="` + class + `" tabindex="0"><code>` + inner + "</code></pre>\n"
}

// isMusic reports whether a block without the name of a language is music.
func isMusic(text string) bool {
	for line := range strings.Lines(text) {
		switch first, _, _ := strings.Cut(strings.TrimSpace(line), " "); first {
		case "", "//":
			continue
		case "composition", "use", "pattern", "measure", "instrument", "main", "notes":
			return true
		}
		return false
	}
	return false
}

// says gives the messages that Musica writes about a text, as in a terminal.
func says(text string, warnings bool) (string, error) {
	c := studio.Compile("song.muse", text, nil)
	if warnings && c.Fine() {
		studio.Lint(c.Music, &project.Project{}, c.Diags)
	}
	all := c.Diags.Sorted()
	if len(all) == 0 {
		return "", fmt.Errorf("there is no message about:\n%s", text)
	}
	var b strings.Builder
	(&diag.Style{}).Print(&b, all[0])
	return strings.TrimSpace(b.String()), nil
}
