package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
	t.Chdir(t.TempDir())
	muse := func(want int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if code := run(args, &out, &out); code != want {
			t.Fatalf("muse %s: exit code %d, want %d\n%s", strings.Join(args, " "), code, want, &out)
		}
		return out.String()
	}
	muse(2, "check") // nothing here yet
	muse(0, "init", "my-song")
	name := filepath.Join("my-song", "song.muse")
	if out := muse(0, "check", name); !strings.Contains(out, "measures played 2, players 1, time 0:05") {
		t.Error(out)
	}
	muse(0, "fmt", name)
	if got, _ := os.ReadFile(name); string(got) != firstSong {
		t.Errorf("muse fmt changed the first song:\n%s", got)
	}
	muse(1, "init", "my-song") // never replaces a piece

	if err := os.WriteFile("a.muse", []byte("composition A{\ninstrument Piano\nmeasure 1 {C4 whole}\n}"), 0o644); err != nil {
		t.Fatal(err)
	}
	muse(0, "fmt")
	want := "composition A {\n    instrument Piano\n    measure 1 { C4 whole }\n}\n"
	if got, _ := os.ReadFile("a.muse"); string(got) != want {
		t.Errorf("got\n%s", got)
	}
	if out := muse(0, "ir", "a.muse"); !json.Valid([]byte(out)) {
		t.Error("muse ir did not write JSON")
	}

	const broken = "composition A{\nmeasure 1 { C4"
	if err := os.WriteFile("b.muse", []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := muse(1, "fmt", "b.muse"); !strings.Contains(out, "E101") {
		t.Error(out)
	}
	if got, _ := os.ReadFile("b.muse"); string(got) != broken {
		t.Error("muse fmt changed a file with mistakes")
	}
	muse(1, "check", "b.muse", "a.muse")
	muse(1, "check", "missing.muse")
	muse(2, "check", "--fast")
}
