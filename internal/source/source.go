package source

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// File is one source file. Offsets everywhere are bytes into Text.
type File struct {
	Name  string
	Text  string
	lines []int // offset of the first byte of each line
}

// New prepares a file. A byte order mark at the start is removed.
func New(name, text string) *File {
	f := &File{Name: name, Text: strings.TrimPrefix(text, "\uFEFF"), lines: []int{0}}
	for i := 0; i < len(f.Text); i++ {
		if f.Text[i] == '\n' {
			f.lines = append(f.lines, i+1)
		}
	}
	return f
}

// Span is a piece of the text, from Start up to but not including End.
type Span struct{ Start, End int }

// To returns the span from the start of s to the end of t.
func (s Span) To(t Span) Span { return Span{s.Start, max(s.End, t.End)} }

// Line returns the line number of an offset, counted from 1.
func (f *File) Line(offset int) int {
	return sort.Search(len(f.lines), func(i int) bool { return f.lines[i] > offset })
}

// LineStart returns the offset where a line starts. It reports false after the last line.
func (f *File) LineStart(line int) (int, bool) {
	if line < 1 || line > len(f.lines) {
		return 0, false
	}
	return f.lines[line-1], true
}

// LineText returns a line without its line break.
func (f *File) LineText(line int) string {
	start, end := f.lines[line-1], len(f.Text)
	if line < len(f.lines) {
		end = f.lines[line] - 1
	}
	return strings.TrimSuffix(f.Text[start:end], "\r")
}

// Column returns how many characters come before an offset on its line.
func (f *File) Column(offset int) int {
	return utf8.RuneCountInString(f.Text[f.lines[f.Line(offset)-1]:offset])
}

// Hidden reports whether a sign cannot be seen and has no use in a piece. Printed, some of
// them would control the terminal.
func Hidden(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r'
}

// FirstHidden finds the first place that is hidden or damaged, or -1. A carriage return
// belongs only to the end of a line: elsewhere it would let one text print over another.
func FirstHidden(text string) int {
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if Hidden(r) || r == utf8.RuneError && size == 1 || r == '\r' && !strings.HasPrefix(text[i+1:], "\n") {
			return i
		}
		i += size
	}
	return -1
}
