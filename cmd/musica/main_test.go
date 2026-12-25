package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		code           int
		stdout, stderr string
	}{
		{"no arguments", nil, 0, "Usage:", ""},
		{"version", []string{"version"}, 0, version, ""},
		{"unknown", []string{"nope"}, 2, "", `unknown command "nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tt.args, &stdout, &stderr); code != tt.code {
				t.Errorf("exit code = %d, want %d", code, tt.code)
			}
			if !strings.Contains(stdout.String(), tt.stdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tt.stdout)
			}
			if !strings.Contains(stderr.String(), tt.stderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.stderr)
			}
		})
	}
}

// A beginner's first minute: start a piece, check it, tidy it, make a mistake.
func TestFirstPiece(t *testing.T) {
	t.Chdir(slowFolder(t))
	musica := func(want int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if code := run(args, &out, &out); code != want {
			t.Fatalf("musica %s: exit code %d, want %d\n%s", strings.Join(args, " "), code, want, &out)
		}
		return out.String()
	}
	musica(2, "check") // nothing here yet
	musica(0, "init", "my-song")
	name := filepath.Join("my-song", "song.muse")
	if out := musica(0, "check", name); !strings.Contains(out, "measures played 2, players 1, time 0:05") {
		t.Error(out)
	}
	musica(0, "fmt", name)
	if got, _ := os.ReadFile(name); string(got) != firstSong {
		t.Errorf("musica fmt changed the first song:\n%s", got)
	}
	musica(1, "init", "my-song") // never replaces a piece

	if err := os.WriteFile("a.muse", []byte("composition A{\ninstrument Piano\nmeasure 1 {C4 whole}\n}"), 0o644); err != nil {
		t.Fatal(err)
	}
	musica(0, "fmt")
	want := "composition A {\n    instrument Piano\n    measure 1 { C4 whole }\n}\n"
	if got, _ := os.ReadFile("a.muse"); string(got) != want {
		t.Errorf("got\n%s", got)
	}
	if out := musica(0, "ir", "a.muse"); !json.Valid([]byte(out)) {
		t.Error("musica ir did not write JSON")
	}

	const broken = "composition A{\nmeasure 1 { C4"
	if err := os.WriteFile("b.muse", []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := musica(1, "fmt", "b.muse"); !strings.Contains(out, "E101") {
		t.Error(out)
	}
	if got, _ := os.ReadFile("b.muse"); string(got) != broken {
		t.Error("musica fmt changed a file with mistakes")
	}
	musica(1, "check", "b.muse", "a.muse")
	musica(1, "check", "missing.muse")
	musica(2, "check", "--fast")
}

// A link inside the folder of a piece must not lead out of it.
func TestUseDoesNotFollowLinksOut(t *testing.T) {
	outside, inside := slowFolder(t), slowFolder(t)
	write := func(name, text string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	const pattern = "pattern Motif { C4 whole }\n"
	write(filepath.Join(outside, "secret.muse"), pattern)
	write(filepath.Join(inside, "patterns", "basic.muse"), pattern)
	link := filepath.Join(inside, "link")
	var err error
	if runtime.GOOS == "windows" { // a junction, which needs no special rights
		err = exec.Command("cmd", "/c", "mklink", "/J", link, outside).Run()
	} else {
		err = os.Symlink(outside, link)
	}
	if err != nil {
		t.Fatal(err)
	}
	for used, want := range map[string]int{"patterns/basic": 0, "link/secret": 1} {
		song := filepath.Join(inside, "song.muse")
		write(song, "use \""+used+"\" as te\ncomposition A {\n    instrument Piano\n    measure 1 { te.Motif }\n}\n")
		var out bytes.Buffer
		if code := run([]string{"check", song}, &out, &out); code != want {
			t.Errorf("use %s: exit code %d, want %d\n%s", used, code, want, &out)
		}
	}
}

// The same music by part and by measure.
func TestView(t *testing.T) {
	t.Chdir(slowFolder(t))
	musica := func(want int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if code := run(args, &out, &out); code != want {
			t.Fatalf("musica %s: exit code %d, want %d\n%s", strings.Join(args, " "), code, want, &out)
		}
		return out.String()
	}
	const byMeasure = `use Violin as vi
use Cello as vc

composition Duet {
    measure 1 {
        vi. D5 E5 F5 G5    // a tune
        vc. D3 whole
    }
}
`
	const byPart = `use Violin as vi
use Cello as vc

composition Duet {
    part vi {
        measure 1 {
            D5 E5 F5 G5    // a tune
        }
    }

    part vc {
        measure 1 { D3 whole }
    }
}
`
	if err := os.WriteFile("duet.muse", []byte(byMeasure), 0o644); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		b, _ := os.ReadFile("duet.muse")
		return string(b)
	}
	if out := musica(0, "view", "--by", "part"); out != byPart || read() != byMeasure {
		t.Errorf("got\n%s", out)
	}
	if out := musica(0, "view", "duet.muse", "--only=vc"); !strings.Contains(out, "measure 1 { vc. D3 whole }") || strings.Contains(out, "vi. ") {
		t.Errorf("got\n%s", out)
	}
	musica(0, "fmt", "--by=part", "duet.muse")
	if read() != byPart {
		t.Errorf("got\n%s", read())
	}
	musica(0, "fmt", "duet.muse")
	if read() != byPart {
		t.Error("fmt changed the view")
	}
	musica(0, "fmt", "--by", "measure")
	if read() != byMeasure {
		t.Errorf("got\n%s", read())
	}
	if out := musica(1, "view", "--only", "flute"); !strings.Contains(out, "This file has: vi, vc") {
		t.Error(out)
	}
	musica(2, "view", "--by", "page")
	musica(2, "view", "--only")
	musica(2, "fmt", "--only", "vi")
	musica(2, "view", "--fast")
	musica(1, "view", "missing.muse")
}
