package sema

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"muselang/internal/diag"
	"muselang/internal/source"
	"muselang/internal/syntax"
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

// A shared piece must not make Muse open files outside its folder or on another computer.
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
	read := ""
	load("use \"patterns/basic\" as te\n", func(n string) (string, error) { read = n; return "", nil })
	if read != "songs/patterns/basic.muse" {
		t.Errorf("read %q", read)
	}
}

// Every file uses the next one twice, which would double the work 40 times.
func TestFilesAreReadOnce(t *testing.T) {
	quickly(t, func() {
		reads := 0
		l := load("use \"f1\" as aa\nuse \"f1\" as bb\n", func(n string) (string, error) {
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
		l := load("use \"n0\" as aa\nuse \"m0\" as bb\n", func(string) (string, error) {
			reads++
			return fmt.Sprintf("use \"n%d\" as aa\nuse \"m%d\" as bb\n", reads, reads), nil
		})
		if ds := l.Sorted(); reads > maxFiles || len(ds) != 1 || ds[0].Code != "E802" {
			t.Errorf("read %d files\n%s", reads, show(l))
		}
	})
}
