package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"musicalang/internal/engine"
	"musicalang/internal/plan"
	"musicalang/internal/sounds"
	"musicalang/internal/timing"
)

// The whole way of a sound file: written in every format, measured, checked and played.
func TestSoundFiles(t *testing.T) {
	name := "musica-engine"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if os.Getenv("MUSICA_ENGINE") == "" {
		path, err := filepath.Abs(filepath.Join("..", "..", "engine", "build", "release", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Skip("the engine is not built")
		}
		t.Setenv("MUSICA_ENGINE", path)
	}
	path, err := engine.Find()
	if err != nil {
		t.Skip("the engine is not built")
	}
	t.Setenv("MUSICA_SOUNDS", slowFolder(t))
	t.Chdir(slowFolder(t))
	e, err := engine.Start(path)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Load(&plan.Plan{Version: plan.Version, Length: 7 * timing.PerSecond / 2, Gain: 1, Tracks: []plan.Track{{Name: "a", Synth: "organ", Gain: 1}}, Notes: []plan.Note{{Length: 7 * timing.PerSecond / 2, Key: 69, Velocity: 100}}}); err != nil {
		t.Fatal(err)
	}
	for _, ending := range []string{"wav", "flac", "mp3", "ogg", "opus", "m4a"} {
		file := "tone." + ending
		m, err := e.Render(engine.Wish{File: file})
		if err != nil {
			t.Fatal(ending, err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		ms, err := sounds.Length(file, bytes.NewReader(data), int64(len(data)))
		if err != nil || math.Abs(float64(ms)/1000-m.Seconds) > 0.08 {
			t.Errorf("%s: %d ms, not %.3f seconds, %v", ending, ms, m.Seconds, err)
		}
		song := "main {\n    play \"" + file + "\" { start 1 seconds }\n}\n"
		if err := os.WriteFile("clip.muse", []byte(song), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if code := run([]string{"loudness", "clip.muse", "--simple"}, &out, &out); code != 0 || !strings.Contains(out.String(), "Loudness: ") {
			t.Errorf("%s: %s", ending, &out)
		}
	}
	// Nothing outside of the folder of the piece, and nothing that is not a sound file.
	if err := os.Mkdir("inner", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("inner/fake.wav", []byte("RIFF, but not really a sound file at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"../tone.wav": "E209", "//server/x.wav": "E209", "none.wav": "E213", "fake.wav": "E213"} {
		if err := os.WriteFile("inner/a.muse", []byte("main { play \""+name+"\" }\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if code := run([]string{"check", "inner/a.muse"}, &out, &out); code != 1 || !strings.Contains(out.String(), want) {
			t.Errorf("%s: %s", name, &out)
		}
	}
}
