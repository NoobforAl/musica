package format

import (
	"strings"

	"musicalang/internal/syntax"
)

// File lays out a source file without mistakes: four spaces for each block, at most one
// empty line in a row, and { and } of a longer block at the end and start of a line. It
// keeps the spaces between notes, because musicians use them to line up columns.
func File(f *syntax.File) string {
	toks, long := f.Tokens, map[int]bool{} // braces of blocks with more than one line
	var open []int
	var broken []bool
	for i, t := range toks {
		switch {
		case t.Kind == syntax.NewLine:
			for k := range broken {
				broken[k] = true
			}
		case t.Is("{"):
			open, broken = append(open, i), append(broken, false)
		case t.Is("}") && len(open) > 0:
			n := len(open) - 1
			if broken[n] {
				long[open[n]], long[i] = true, true
			}
			open, broken = open[:n], broken[:n]
		}
	}

	var out strings.Builder
	depth, lines := 0, 0 // lines: line breaks that are waiting
	for i, t := range toks {
		if t.Kind == syntax.EOF {
			break
		}
		if t.Kind == syntax.NewLine {
			lines++
			continue
		}
		var before syntax.Token
		for k := i - 1; k >= 0; k-- {
			if toks[k].Kind != syntax.NewLine {
				before = toks[k]
				if before.Kind == syntax.Comment && k > 0 && long[k-1] && toks[k-1].Is("{") {
					lines = 1
				}
				if long[k] && before.Is("{") {
					lines = 1 // no empty line at the start of a block
					if t.Kind == syntax.Comment && k == i-1 {
						lines = 0 // measure 1 { // a comment
					}
				}
				break
			}
		}
		if t.Is("}") {
			depth--
			if long[i] {
				lines = 1
			}
		}
		text := f.Source.Text[t.Span.Start:t.Span.End]
		if t.Kind == syntax.Comment {
			text = t.Text
		}
		switch {
		case out.Len() == 0:
		case lines > 0:
			out.WriteString(strings.Repeat("\n", min(lines, 2)))
			out.WriteString(strings.Repeat("    ", max(depth, 0)))
		default:
			out.WriteString(strings.Repeat(" ", gap(f, before, t)))
		}
		out.WriteString(text)
		lines = 0
		if t.Is("{") {
			depth++
		}
	}
	if out.Len() > 0 {
		out.WriteByte('\n')
	}
	return out.String()
}

// gap is the number of spaces between two tokens on a line.
func gap(f *syntax.File, a, b syntax.Token) int {
	between := f.Source.Text[a.Span.End:b.Span.Start]
	if strings.Contains(between, "\n") {
		between = ""
	}
	n := strings.Count(between, " ")
	if strings.ContainsAny(between, "\t\u00a0") {
		n = 1
	}
	switch {
	case b.Is(",") || b.Is(")") || a.Is("("):
		return 0
	case a.Is(",") || a.Is("{") || a.Is("}") || b.Is("{") || b.Is("}") || a.Is("=") || b.Is("=") || b.Kind == syntax.Comment:
		return max(n, 1)
	}
	return n
}
