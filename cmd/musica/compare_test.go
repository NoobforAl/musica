package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"musicalang/internal/judging"
	"musicalang/internal/models"
)

func f(x float64) *float64 { return &x }

func TestShowCompared(t *testing.T) {
	before := judging.Heard{Seconds: 12.34, Loudness: f(-14.2), Peak: 1, Clicks: 3, Noise: f(-71.5), Brightness: 2100, Width: 0.31, Scores: map[string]float64{"enjoyment": 7.1, "quality": 7.8, "complexity": 5}}
	after := judging.Heard{Seconds: 12.34, Loudness: f(-13), Peak: 0.5, Brightness: 2350.4, Width: 0.3, Scores: map[string]float64{"enjoyment": 7.5, "quality": 7.4}}
	var out bytes.Buffer
	showCompared(&out, before, after, "ready")
	want := `                               Before        After   Difference
  Length                       12.3 s       12.3 s          0.0
  Loudness                 -14.2 LUFS   -13.0 LUFS         +1.2
  Highest wave                 0.0 dB      -6.0 dB         -6.0

At the same loudness:
  Clicks                            3            0           -3
  Steady noise               -71.5 dB            -
  Brightness                  2100 Hz      2350 Hz         +250
  Width, from 0 to 1             0.31         0.30        -0.01

What the model thinks, from 1 to 10:
  Clean recording                7.80         7.40        -0.40

The model notices hiss, distortion and dull sound. It does not notice wrong tuning, and it hears
nothing above 8000 Hz. A difference below 0.2 says nothing. It is only a hint: your ears decide.
`
	if out.String() != want {
		t.Errorf("got\n%s\nnot\n%s", out.String(), want)
	}
	for state, text := range map[string]string{"missing": "musica models get judge", "damaged": "is damaged", "ready": "no scores"} {
		out.Reset()
		if showCompared(&out, judging.Heard{Loudness: f(-9)}, after, state); !strings.Contains(out.String(), text) || strings.Contains(out.String(), "thinks") {
			t.Errorf("%s:\n%s", state, out.String())
		}
	}
}

func TestCompareMistakes(t *testing.T) {
	folder := slowFolder(t)
	t.Setenv("MUSICA_MODELS", folder)
	t.Setenv("MUSICA_JUDGE", "")
	one, two := filepath.Join(folder, "one.wav"), filepath.Join(folder, "two.wav")
	for _, name := range []string{one, two} {
		if err := os.WriteFile(name, []byte("sound"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "needs two sound files"},
		{[]string{one}, 2, "needs two sound files"},
		{[]string{one, "song.muse"}, 2, "musica render"},
		{[]string{one, two, "--loud"}, 2, "unknown option --loud"},
		{[]string{one, one}, 2, "the same file"},
		{[]string{one, two}, 1, "musica-judge, the program that measures sounds, is missing"},
	} {
		var out, err bytes.Buffer
		if code := compare(c.args, &out, &err); code != c.code || !strings.Contains(err.String(), c.want) || out.Len() > 0 {
			t.Errorf("%v: %d %s%s", c.args, code, out.String(), err.String())
		}
	}
}

func TestJudgeModel(t *testing.T) {
	folder := slowFolder(t)
	t.Setenv("MUSICA_MODELS", folder)
	if file, state, err := judgeModel(); file != "" || state != "missing" || err != nil {
		t.Error(file, state, err)
	}
	place := models.Judge.Place(folder)
	if err := os.WriteFile(place, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if file, state, err := judgeModel(); file != "" || state != "damaged" || err != nil {
		t.Error(file, state, err)
	}
}

// Files that other programs read keep their names.
func TestComparedJSON(t *testing.T) {
	text, err := json.Marshal(compared{"a.wav", judging.Heard{Seconds: 1, Loudness: f(-14)}})
	if want := `{"file":"a.wav","seconds":1,"loudness":-14,"peak":0,"clicks":0,"noise":null,"brightness":0,"width":0}`; err != nil || string(text) != want {
		t.Error(string(text), err)
	}
}

func TestModelsCommand(t *testing.T) {
	folder := slowFolder(t)
	t.Setenv("MUSICA_MODELS", folder)
	call := func(code int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if got := modelsCommand(args, &out, &out); got != code {
			t.Errorf("%v: %d %s", args, got, out.String())
		}
		return out.String()
	}
	for _, args := range [][]string{nil, {"list"}} {
		if out := call(0, args...); !strings.Contains(out, "416 MB to download") || !strings.Contains(out, "CC BY 4.0") || !strings.Contains(out, folder) {
			t.Error(out)
		}
	}
	for _, args := range [][]string{{"get"}, {"remove"}, {"take", "judge"}, {"get", "judge", "judge"}} {
		if out := call(2, args...); !strings.Contains(out, "Write one of these") {
			t.Error(out)
		}
	}
	if out := call(2, "get", "nobody"); !strings.Contains(out, `no model "nobody"`) {
		t.Error(out)
	}
	if out := call(0, "remove", "judge"); !strings.Contains(out, "not on this computer") {
		t.Error(out)
	}
	if err := os.WriteFile(models.Judge.Place(folder), []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := call(0); !strings.Contains(out, "damaged, 416 MB to download") {
		t.Error(out)
	}
	if out := call(0, "remove", "judge"); !strings.Contains(out, "Deleted judge") {
		t.Error(out)
	}
}
