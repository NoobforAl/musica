package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportRecordingWords(t *testing.T) {
	t.Chdir(slowFolder(t))
	t.Setenv("MUSICA_LISTEN", filepath.Join(slowFolder(t), "nothing"))
	for _, name := range []string{"song.wav", "song.mid", "there.muse"} {
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for args, want := range map[string]string{
		"import song.wav --tempo":               "--tempo 96",
		"import song.wav --tempo 9000":          "--tempo 96",
		"import song.wav --tempo=NaN":           "--tempo 96",
		"import song.wav --meter 3/5":           "--meter 3/4",
		"import song.wav --instrument Triangle": "--instrument Guitar",
		"import song.mid --tempo 90":            "only for recordings",
		"import song.wav --loud":                "does not have the option",
		"import song.wav there.muse":            "already there",
		"import song.wav":                       "Musica cannot read song.wav",
		"import none.mp3":                       "Musica cannot read none.mp3",
	} {
		var out bytes.Buffer
		if code := run(strings.Fields(args), &out, &out); code == 0 || !strings.Contains(out.String(), want) {
			t.Errorf("musica %s gave %d:\n%s", args, code, out.String())
		}
	}
	if _, err := os.Stat("song.muse"); err == nil {
		t.Error("a failed import left a file")
	}
}

// A piece that Musica plays is written down again. It needs the C++ programs.
func TestImportWhatMusicaPlays(t *testing.T) {
	for variable, name := range map[string]string{"MUSICA_ENGINE": "musica-engine", "MUSICA_LISTEN": "musica-listen"} {
		path := os.Getenv(variable)
		for _, end := range []string{"", ".exe"} {
			built, err := filepath.Abs("../../engine/build/release/" + name + end)
			if _, missing := os.Stat(built); err == nil && missing == nil && path == "" {
				path = built
			}
		}
		if path == "" {
			t.Skip(name + " is not built")
		}
		t.Setenv(variable, path)
	}
	t.Setenv("PATH", "") // no Essentia
	song, err := filepath.Abs("../../examples/01-first-song.muse")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(slowFolder(t))
	for _, args := range [][]string{
		{"render", song, "song.mp3", "--simple"}, {"import", "song.mp3", "back.muse", "--instrument=guitar"}, {"check", "back.muse"},
	} {
		var out bytes.Buffer
		if code := run(args, &out, &out); code != 0 {
			t.Fatalf("%v gave %d:\n%s", args, code, out.String())
		}
	}
	text, err := os.ReadFile("back.muse")
	for _, want := range []string{"use Guitar", "key C major", "tempo 100", "C4 C4 G4 G4 each quarter", "A4 A4 each quarter  G4 half", "F4 F4 E4 E4 each quarter"} {
		if err != nil || !strings.Contains(string(text), want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}
