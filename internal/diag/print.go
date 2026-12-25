package diag

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"musicalang/internal/source"
)

// Style says how messages look.
type Style struct {
	Color bool
	Brief bool // without the line about musica explain
}

const (
	red    = "1;31"
	yellow = "1;33"
	blue   = "1;34"
	green  = "1;32"
	bold   = "1"
)

func (s Style) paint(color, text string) string {
	if !s.Color || text == "" {
		return text
	}
	return "\x1b[" + color + "m" + text + "\x1b[0m"
}

// Print shows a message with its place in the text, without colours.
func Print(w io.Writer, d Diagnostic) { Style{}.Print(w, d) }

// Print shows a message: what is wrong, the lines with marks under them, and what to try.
func (s Style) Print(w io.Writer, d Diagnostic) {
	color := map[Severity]string{Error: red, Warning: yellow, Info: blue}[d.Severity]
	fmt.Fprintf(w, "%s%s\n", s.paint(color, d.Severity.String()+"["+d.Code+"]"), s.paint(bold, ": "+Clean(d.Message)))

	marks := []mark{{Place{d.File, d.Span, d.Label}, '^', color}}
	for _, x := range d.Also {
		marks = append(marks, mark{x, '-', blue})
	}
	if d.From != nil && (d.From.File != d.File || d.From.File.Line(d.From.Span.Start) != d.Line()) {
		marks = append(marks, mark{Place{d.From.File, d.From.Span, "used here"}, '-', blue})
	}
	last := 0 // the greatest line number decides how wide the margin is
	for _, m := range marks {
		last = max(last, m.File.Line(m.Span.Start))
	}
	fix, fixLine := d.corrected()
	last = max(last, fixLine+len(fix))
	p := page{w, s, len(strconv.Itoa(last))}

	for len(marks) > 0 { // one block for each file
		f, here, rest := marks[0].File, marks[:0:0], marks[:0:0]
		for _, m := range marks {
			if m.File == f {
				here = append(here, m)
			} else {
				rest = append(rest, m)
			}
		}
		arrow := "-->"
		if f != d.File || here[0].sign == '-' {
			arrow = ":::"
		}
		at := here[0].Span.Start
		fmt.Fprintf(w, "%s%s %s:%d:%d\n", strings.Repeat(" ", p.margin), s.paint(blue, arrow), Clean(f.Name), f.Line(at), f.Column(at)+1)
		p.text(f, here)
		marks = rest
	}
	for _, more := range []string{d.Where, d.Why} {
		if more != "" {
			p.note(more)
		}
	}
	if d.Help != "" {
		fmt.Fprintf(w, "%s: %s\n", s.paint(green, "help"), Clean(d.Help))
	}
	if len(fix) > 0 {
		p.line("", "")
		for i, x := range fix {
			p.line(strconv.Itoa(fixLine+i), x.text)
			if x.to > x.from {
				p.line("", strings.Repeat(" ", x.from)+s.paint(green, strings.Repeat("+", x.to-x.from)))
			}
		}
		p.line("", "")
	}
	if !s.Brief {
		p.note("more: musica explain " + d.Code)
	}
	fmt.Fprintln(w)
}

type mark struct {
	Place
	sign  byte
	color string
}

type page struct {
	w      io.Writer
	s      Style
	margin int
}

// line prints a line of a text after the margin, with its number or without one.
func (p page) line(number, text string) {
	fmt.Fprintln(p.w, strings.TrimRight(p.s.paint(blue, fmt.Sprintf("%*s |", p.margin, number))+" "+text, " "))
}

func (p page) note(text string) {
	fmt.Fprintf(p.w, "%s %s\n", p.s.paint(blue, strings.Repeat(" ", p.margin)+" ="), Clean(text))
}

// text prints the lines of one file that have a mark. Lines between them are left out.
func (p page) text(f *source.File, marks []mark) {
	sort.SliceStable(marks, func(i, j int) bool { return f.Line(marks[i].Span.Start) < f.Line(marks[j].Span.Start) })
	p.line("", "")
	before := 0
	for _, m := range marks {
		n := f.Line(m.Span.Start)
		text := f.LineText(n)
		start, _ := f.LineStart(n)
		from := min(m.Span.Start-start, len(text))
		to := min(max(m.Span.End-start, from), len(text))
		if m.Span.End-start > len(text) { // it goes on in the next lines
			to = max(from, len(strings.TrimRight(text, " \t")))
		}
		cut, left := window(text, from, to)
		if n != before || cut != text {
			switch {
			case before == 0 || n <= before+1:
			case n == before+2:
				p.line(strconv.Itoa(n-1), short(f.LineText(n-1)))
			default:
				fmt.Fprintln(p.w, p.s.paint(blue, "..."))
			}
			p.line(strconv.Itoa(n), shown(cut))
		}
		before = n
		under := strings.Repeat(string(m.sign), max(1, width(text[from:to])))
		if m.Label != "" {
			under += " " + Clean(m.Label)
		}
		p.line("", strings.Repeat(" ", width(cut[:from-left]))+p.s.paint(m.color, under))
	}
	p.line("", "")
}

// longest is how much of a line is printed. A terminal would break a longer one, and then the
// marks stand in the wrong place.
const longest = 110

// window cuts a long line so that a part of it can be seen. left is how many bytes of the
// text before that part are missing, less the sign that stands for them.
func window(text string, from, to int) (cut string, left int) {
	if width(text) <= longest {
		return text, 0
	}
	start, end := from, to
	for room := longest - width(text[from:min(to, from+longest)]); room > 0 && (start > 0 || end < len(text)); room-- {
		if start > 0 && (end >= len(text) || from-start <= end-to) {
			for start--; start > 0 && text[start]&0xC0 == 0x80; start-- {
			}
		} else {
			for end++; end < len(text) && text[end]&0xC0 == 0x80; end++ {
			}
		}
	}
	cut = text[start:end]
	if end < len(text) {
		cut += "…"
	}
	if start > 0 {
		return "…" + cut, start - len("…")
	}
	return cut, start
}

func short(text string) string {
	cut, _ := window(text, 0, 0)
	return shown(cut)
}

type fixedLine struct {
	text     string
	from, to int // the new part, in columns
}

// corrected gives the lines that a fix changes, as they are afterwards.
func (d *Diagnostic) corrected() (out []fixedLine, first int) {
	x := d.Fix
	if x == nil {
		return nil, 0
	}
	text := d.File.Text[:x.Span.Start] + x.Text + d.File.Text[x.Span.End:]
	after := source.New("", text)
	from, to := x.Span.Start, x.Span.Start+len(x.Text)
	for from < to && (text[from] == '\n' || text[from] == '\r') {
		from++
	}
	for to > from && (text[to-1] == '\n' || text[to-1] == '\r') {
		to--
	}
	first = after.Line(from)
	for n := first; n <= after.Line(max(from, to-1)) && len(out) < 5; n++ {
		start, _ := after.LineStart(n)
		line := after.LineText(n)
		a, b := min(max(from-start, 0), len(line)), min(max(to-start, 0), len(line))
		cut, left := window(line, a, b)
		out = append(out, fixedLine{shown(cut), width(cut[:a-left]), width(cut[:b-left])})
	}
	return out, first
}

// shown is a line as it is printed: tabs are spaces, so that marks stand in the right place.
func shown(text string) string { return Clean(strings.ReplaceAll(text, "\t", "    ")) }

// width is how many columns a terminal needs for a text.
func width(text string) (n int) {
	for _, r := range shown(text) {
		switch {
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) || r >= 0xFF01 && r <= 0xFF60 || r >= 0x1F300 && r <= 0x1FAFF:
			n += 2
		default:
			n++
		}
	}
	return n
}
