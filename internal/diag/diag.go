package diag

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"muselang/internal/source"
)

// Severity says how serious a message is.
type Severity int

const (
	Error Severity = iota
	Warning
	Info
)

func (s Severity) String() string { return [...]string{"error", "warning", "note"}[s] }

// Diagnostic is one message to the user. Codes are listed in docs/spec/messages.md.
type Diagnostic struct {
	Severity Severity
	Code     string
	File     *source.File
	Span     source.Span
	Message  string
	Help     string
	Where    string // the place in the music, such as measure 3, beat 1
	Why      string // what a warning is based on
	From     *Place // the use of a pattern that led here
}

// Place is a place in a file.
type Place struct {
	File *source.File
	Span source.Span
}

// Line is the line the message is about.
func (d Diagnostic) Line() int { return d.File.Line(d.Span.Start) }

// List collects messages. The same mistake at the same place is kept once.
type List struct {
	items []Diagnostic
	seen  map[string]bool
}

// Add records a message.
func (l *List) Add(d Diagnostic) {
	key := fmt.Sprint(d.Code, " ", d.File.Name, " ", d.Span.Start, " ", d.Where)
	if l.seen[key] {
		return
	}
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	l.seen[key] = true
	l.items = append(l.items, d)
}

// Sorted returns the messages in the order of the text.
func (l *List) Sorted() []Diagnostic {
	out := append([]Diagnostic(nil), l.items...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File.Name != out[j].File.Name {
			return out[i].File.Name < out[j].File.Name
		}
		return out[i].Span.Start < out[j].Span.Start
	})
	return out
}

// Errors counts the messages that stop the music.
func (l *List) Errors() int {
	n := 0
	for _, d := range l.items {
		if d.Severity == Error {
			n++
		}
	}
	return n
}

// Print shows a message with its place in the text.
func Print(w io.Writer, d Diagnostic) {
	line := d.Line()
	fmt.Fprintf(w, "%s %s: %s\n  %s, line %d\n", d.Severity, d.Code, Clean(d.Message), Clean(d.File.Name), line)
	if d.Where != "" {
		fmt.Fprintf(w, "  %s\n", Clean(d.Where))
	}
	show(w, Place{d.File, d.Span})
	if d.From != nil && (d.From.File != d.File || d.From.File.Line(d.From.Span.Start) != line) {
		fmt.Fprintf(w, "  Used here: %s, line %d\n", Clean(d.From.File.Name), d.From.File.Line(d.From.Span.Start))
		show(w, *d.From)
	}
	if d.Why != "" {
		fmt.Fprintf(w, "  %s\n", Clean(d.Why))
	}
	if d.Help != "" {
		fmt.Fprintf(w, "  Try: %s\n", Clean(d.Help))
	}
	if d.Why != "" || d.Help != "" {
		fmt.Fprintln(w)
	}
}

// show prints a line of the text with a mark under a part of it.
func show(w io.Writer, d Place) {
	line := d.File.Line(d.Span.Start)
	text := Clean(d.File.LineText(line))
	trimmed := strings.TrimLeft(text, " ")
	before := d.File.Column(d.Span.Start) - (len(text) - len(trimmed))
	before = max(before, 0)
	var marks int
	if d.File.Line(max(d.Span.Start, d.Span.End-1)) == line {
		marks = max(1, utf8.RuneCountInString(d.File.Text[d.Span.Start:d.Span.End]))
	} else {
		marks = max(1, utf8.RuneCountInString(strings.TrimRight(trimmed, " "))-before)
	}
	fmt.Fprintf(w, "\n    %s\n    %s%s\n\n", trimmed, strings.Repeat(" ", before), strings.Repeat("^", marks))
}

// Clean makes text safe to print. Messages often quote a piece, which may come from someone
// else, and must not control the terminal. Damaged bytes become a visible replacement sign.
func Clean(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\r' || r == '\n' || source.Hidden(r) {
			return ' '
		}
		return r
	}, text)
}
