package sema

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"musicalang/internal/diag"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// quickly fails if do takes too long, without waiting for it to end.
func quickly(t *testing.T, do func()) {
	t.Helper()
	done := make(chan bool)
	go func() { do(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("too slow")
	}
}

func load(text string, read Load) *diag.List {
	diags := &diag.List{}
	Compile(syntax.Parse(source.New("songs/test.muse", text), diags), read, diags)
	return diags
}

// A shared piece must not make Musica open files outside its folder or on another computer.
func TestUseStaysInFolder(t *testing.T) {
	for _, name := range []string{`\\server\share\x`, `//server/share/x`, `/etc/x`, `C:/x`, `C:x`, `../x`, `a/../../x`, `a\..\..\x`} {
		l := load("use \""+name+"\" as te\n", func(n string) (string, error) {
			t.Errorf("%s: read %s", name, n)
			return "", errors.New("no")
		})
		if ds := l.Sorted(); len(ds) != 1 || ds[0].Code != "E209" {
			t.Errorf("%s:\n%s", name, show(l))
		}
	}
	var read []string
	load("use \"patterns/basic\" as te\nuse \"packages/a/b/c\"\nuse \"a/b/../../c\"\n", func(n string) (string, error) {
		read = append(read, n)
		return "", errors.New("no")
	})
	if got := strings.Join(read, " "); got != "songs/patterns/basic.muse songs/packages/patterns/basic/basic.muse songs/patterns/basic/ songs/packages/a/b/c.muse songs/packages/a/b/c/ songs/c.muse songs/c/" {
		t.Errorf("read %q", got)
	}
}

// Every file uses the next one twice, which would double the work 40 times.
func TestFilesAreReadOnce(t *testing.T) {
	quickly(t, func() {
		reads := 0
		l := load("use \"f1\" as aa\nuse \"f1\" as bb\n", func(n string) (string, error) {
			if strings.HasSuffix(n, "/") {
				return "", errors.New("no folder")
			}
			reads++
			var i int
			if _, err := fmt.Sscanf(strings.TrimPrefix(n, "songs/"), "f%d.muse", &i); err != nil || i > 40 {
				return "", nil
			}
			return fmt.Sprintf("use \"f%d\" as aa\nuse \"f%d\" as bb\n", i+1, i+1), nil
		})
		if reads != 41 || l.Errors() > 0 {
			t.Errorf("read %d files\n%s", reads, show(l))
		}
	})
}

func TestWordsOnTooManyNotes(t *testing.T) {
	quickly(t, func() {
		_, l := compile("a.muse", "use Soprano as so\ncomposition A {\nmeasure 1 {\nso.{ { { { C4 x1000 } x1000 } x1000 } x1000 } whole\nsings \"la\"\n}\n}")
		if ds := l.Sorted(); len(ds) != 1 || ds[0].Code != "E802" {
			t.Error(show(l))
		}
	})
}

// Each time but the last plays nothing, so counting measures alone would not stop it.
func TestSilentRepeats(t *testing.T) {
	quickly(t, func() {
		text := "measure { C4 whole }"
		for range 6 {
			text = "repeat 1000000 {\nending 1000000 {\n" + text + "\n}\n}"
		}
		body := "repeat 1000000 {\nrepeat 1000000 {\nending 1000000 {\nmeasure { C4 whole }\n}\n}\n}"
		for _, x := range []string{text, body} {
			if _, l := compile("a.muse", "composition A {\ninstrument Piano\n"+x+"\n}"); l.Errors() == 0 {
				t.Error("no message")
			}
		}
	})
}

// Windows treats f1 and F1 as the same file, so a file can use itself under many names.
func TestManySpellings(t *testing.T) {
	quickly(t, func() {
		reads := 0
		l := load("use \"n0\" as aa\nuse \"m0\" as bb\n", func(n string) (string, error) {
			if strings.HasSuffix(n, "/") {
				return "", errors.New("no folder")
			}
			reads++
			return fmt.Sprintf("use \"n%d\" as aa\nuse \"m%d\" as bb\n", reads, reads), nil
		})
		if ds := l.Sorted(); reads > maxFiles || len(ds) != 1 || ds[0].Code != "E802" {
			t.Errorf("read %d files\n%s", reads, show(l))
		}
	})
}

// Someone else's piece must not be able to control the terminal, wherever the signs are.
func TestHiddenSigns(t *testing.T) {
	for _, text := range []string{
		"composition \"A\x1b[2J\" {\n    instrument Piano\n    measure 1 { C4 whole }\n}\n",
		"composition A {\n    instrument Piano\n    measure 1 { C4 whole } // \u009b2J\n}\n",
		"composition A {\n    measure 1 { C4 \x07 whole }\n}\n",
		"composition \"A\x9b2J\" {\n    instrument Piano\n    measure 1 { C4 whole }\n}\n",
		"composition \"A\rB\" {\n    instrument Piano\n    measure 1 { C4 whole }\n}\n",
		"composition A {\n    instrument Piano\n    measure 1 { C4 whole \x9b }\n}\n",
	} {
		_, diags := compile("a.muse", text)
		if diags.Errors() != 1 {
			t.Errorf("%q: %d mistakes, want 1", text, diags.Errors())
		}
		var out strings.Builder
		for _, d := range diags.Sorted() {
			diag.Print(&out, d)
		}
		if strings.ContainsAny(out.String(), "\x1b\x07\u009b\r") || !utf8.ValidString(out.String()) {
			t.Errorf("printed: %q", out.String())
		}
	}
}

// Windows line ends and Persian text, with its invisible joiner signs, are fine.
func TestOrdinarySigns(t *testing.T) {
	_, diags := compile("a.muse", "composition \"می\u200cخوانم\" {\r\n    instrument Piano\r\n    measure 1 { C4 whole }\r\n}\r\n")
	if diags.Errors() > 0 {
		t.Error(diags.Sorted())
	}
}

// Messages quote what is written, so they must be clean as well.
func TestMessagesAreClean(t *testing.T) {
	for _, bad := range []string{"\x1b[2J", "\x9b2J", "\r", "\u009b2J"} {
		for _, text := range []string{
			"composition A {\n    measure 1 { \"x" + bad + "y }\n}\n",
			"use \"x" + bad + "y\" as te\n",
			"use \"../x" + bad + "y\" as te\n",
			"composition A {\n    instrument \"x" + bad + "y\"\n    measure 1 { x" + bad + "y }\n}\n",
		} {
			_, diags := compile("a.muse", text)
			var out strings.Builder
			for _, d := range diags.Sorted() {
				diag.Print(&out, d)
			}
			if out.Len() == 0 || strings.ContainsAny(out.String(), "\x1b\u009b\r") || !utf8.ValidString(out.String()) {
				t.Errorf("%q printed %q", text, out.String())
			}
		}
	}
}
