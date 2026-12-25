package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"musicalang/internal/sounds"
)

func TestRemoveUnusedSounds(t *testing.T) {
	folder := slowFolder(t)
	t.Setenv("MUSICA_SOUNDS", folder)
	catalog := sounds.Load()
	old := filepath.Join(folder, catalog.Instruments["Violin"].Source, "old.wav")
	mine := filepath.Join(folder, "my own", "song.wav")
	for _, name := range []string{old, mine} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("sound"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	there := func(name string) bool { _, err := os.Stat(name); return err == nil }
	run := func(answer string) string {
		var out bytes.Buffer
		if code := soundsCommand([]string{"remove", "unused"}, strings.NewReader(answer), &out, &out); code != 0 {
			t.Fatal(code, out.String())
		}
		return out.String()
	}
	for _, answer := range []string{"", "\n", "no\nyes\n"} {
		if out := run(answer); !strings.Contains(out, "old.wav") || !strings.Contains(out, "Nothing was deleted") || !there(old) {
			t.Errorf("%q: %s", answer, out)
		}
	}
	if out := run("yes\n"); !strings.Contains(out, "Deleted") || there(old) {
		t.Error(out)
	}
	if !there(mine) {
		t.Error("a file of the person is gone")
	}
}

func TestYesReadsOneLine(t *testing.T) {
	in := strings.NewReader("YES\r\nq")
	if !yes(in) || in.Len() != 1 {
		t.Error("the next letter belongs to someone else,", in.Len(), "left")
	}
}

func TestTimeLeft(t *testing.T) {
	for _, x := range []struct {
		since      time.Duration
		got, total int64
		want       string
	}{{time.Second, 1, 9, ""}, {10 * time.Second, 50, 100, "less than a minute"}, {time.Minute, 10, 60, "about 5 min"}} {
		if s := left(x.since, x.got, x.total); !strings.HasPrefix(s, x.want) || x.want == "" && s != "" {
			t.Error(x, s)
		}
	}
}
