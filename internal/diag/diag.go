package diag

import (
	"fmt"
	"sort"
	"strings"

	"musicalang/internal/source"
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
	Label    string // a few words beside the mark
	Also     []Place
	Fix      *Fix
}

// Place is a place in a file, with a few words about it.
type Place struct {
	File  *source.File
	Span  source.Span
	Label string
}

// Fix is a change of the text that takes the mistake away.
type Fix struct {
	Title string // for the editor, such as Change to Violin
	Span  source.Span
	Text  string
	Best  bool // hardly anything else can be meant
}

// Mark puts a few words beside the mark.
func (d *Diagnostic) Mark(label string) *Diagnostic {
	d.Label = label
	return d
}

// See adds another place that has to do with the mistake. A place without text is left out.
func (d *Diagnostic) See(f *source.File, at source.Span, label string) *Diagnostic {
	if f != nil && at.Start < at.End {
		d.Also = append(d.Also, Place{f, at, label})
	}
	return d
}

// Correct says which change takes the mistake away.
func (d *Diagnostic) Correct(title string, at source.Span, text string) *Diagnostic {
	d.Fix = &Fix{Title: title, Span: at, Text: text}
	return d
}

// Line is the line the message is about.
func (d Diagnostic) Line() int { return d.File.Line(d.Span.Start) }

// List collects messages. The same mistake at the same place is kept once.
type List struct {
	items []*Diagnostic
	seen  map[string]bool
}

// Add records a message. More can be said about it afterwards.
func (l *List) Add(d Diagnostic) *Diagnostic {
	if d.Fix == nil {
		d.Fix = suggested(&d)
	}
	key := fmt.Sprint(d.Code, " ", d.File.Name, " ", d.Span.Start, " ", d.Where)
	if l.seen[key] {
		return &d
	}
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	l.seen[key] = true
	l.items = append(l.items, &d)
	return &d
}

// Sorted returns the messages in the order of the text.
func (l *List) Sorted() []Diagnostic {
	out := make([]Diagnostic, len(l.items))
	for i, d := range l.items {
		out[i] = *d
	}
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
