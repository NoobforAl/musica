package diag

import (
	"strings"
	"testing"
	"unicode/utf8"

	"musicalang/internal/source"
)

func at(f *source.File, text string) source.Span {
	i := strings.Index(f.Text, text)
	return source.Span{Start: i, End: i + len(text)}
}

// column is where a text begins, as a terminal shows it.
func column(line, text string) int { return utf8.RuneCountInString(line[:strings.Index(line, text)]) }

// The marks must stand under the right signs, whatever comes before them.
func TestMarks(t *testing.T) {
	for _, before := range []string{"", "é ", "\t", "\t\té é", "می ", strings.Repeat("C4 é ", 200)} {
		f := source.New("a.muse", "meter 4/4\nx\ny\nz\n"+before+"wrong"+strings.Repeat(" after", 60)+"\n")
		d := Diagnostic{Code: "E1", File: f, Span: at(f, "wrong"), Message: "No."}
		d.Mark("here").See(f, at(f, "4/4"), "there").Correct("", d.Span, "right")
		var b strings.Builder
		Print(&b, d)
		lines := strings.Split(b.String(), "\n")
		found := 0
		for i, l := range lines {
			for text, under := range map[string]string{"wrong": "^^^^^ here", "4/4": "--- there", "right": "+++++"} {
				if strings.Contains(l, text) && strings.Contains(l, " | ") {
					found++
					if !strings.Contains(lines[i+1], under) || column(l, text) != column(lines[i+1], under[:3]) {
						t.Errorf("%q\n%s", before, b.String())
					}
				}
			}
			if utf8.RuneCountInString(l) > longest+12 {
				t.Errorf("a line is too long: %q", l)
			}
		}
		if found != 3 {
			t.Errorf("%q: %d marks\n%s", before, found, b.String())
		}
	}
}

// Places in other files, at the end of a text and over several lines must not stop Musica.
func TestStrangePlaces(t *testing.T) {
	f, other := source.New("a.muse", "one\r\ntwo\r\n\r\nthree"), source.New("b.muse", "")
	for start := 0; start <= len(f.Text); start++ {
		for end := start; end <= len(f.Text); end++ {
			d := Diagnostic{Code: "E1", File: f, Span: source.Span{Start: start, End: end}, From: &Place{File: other}}
			d.Correct("", d.Span, "\nnew\n")
			var b strings.Builder
			Print(&b, d)
			if !strings.Contains(b.String(), "::: b.muse:1:1") || strings.Contains(b.String(), "\r") {
				t.Fatal(b.String())
			}
		}
	}
}

func TestColors(t *testing.T) {
	f := source.New("a\x1b.muse", "bad \x1b[2J")
	d := Diagnostic{Code: "E1", File: f, Span: source.Span{End: 8}, Message: "\x1b[2J", Help: "\x1b[2J", Label: "\x1b[2J"}
	var plain, colored strings.Builder
	Print(&plain, d)
	Style{Color: true}.Print(&colored, d)
	if strings.Contains(plain.String(), "\x1b") {
		t.Errorf("%q", plain.String())
	}
	if !strings.Contains(colored.String(), "\x1b[1;31merror[E1]\x1b[0m") || strings.Contains(colored.String(), "\x1b[2J") {
		t.Errorf("%q", colored.String())
	}
}
