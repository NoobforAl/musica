package judging

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The test program can play the part of musica-judge.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_JUDGE") {
	case "":
		os.Exit(m.Run())
	case "fine": // the first length tells whether it got a model and full names
		seconds := 1
		if len(os.Args) == 5 && os.Args[2] == "-" && filepath.IsAbs(os.Args[3]) && filepath.IsAbs(os.Args[4]) {
			seconds = 2
		}
		fmt.Printf(`{"files":[{"seconds":%d,"loudness":-14.2,"noise":null},{"seconds":3,"loudness":null,"scores":{"quality":7.5,"enjoyment":9}}]}`, seconds)
	case "one":
		fmt.Println(`{"files":[{"seconds":4}]}`)
	case "strange":
		fmt.Println("hello")
	case "damaged":
		fmt.Fprintln(os.Stderr, "this is no sound")
		os.Exit(1)
	case "crash":
		os.Exit(3)
	}
}

func fake(t *testing.T, kind string) (string, string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSICA_JUDGE", self)
	t.Setenv("FAKE_JUDGE", kind)
	folder := t.TempDir()
	one, two := filepath.Join(folder, "پیش.wav"), filepath.Join(folder, "after.wav")
	for _, f := range []string{one, two} {
		if err := os.WriteFile(f, []byte("sound"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return one, two
}

func TestMeasure(t *testing.T) {
	one, two := fake(t, "fine")
	h, err := Measure(context.Background(), "", one, two)
	if err != nil {
		t.Fatal(err)
	}
	if h[0].Seconds != 2 || *h[0].Loudness != -14.2 || h[0].Noise != nil || h[0].Scores != nil || h[1].Loudness != nil || h[1].Scores["quality"] != 7.5 || len(h[1].Scores) != 1 {
		t.Errorf("%+v", h)
	}
	if h, err = Measure(context.Background(), "model.onnx", one, two); err != nil || h[0].Seconds != 1 {
		t.Error("the model was not given to the program", h, err)
	}
}

func TestBadPrograms(t *testing.T) {
	for kind, want := range map[string]string{
		"one": "strange answer", "strange": "strange answer", "damaged": "this is no sound", "crash": "stopped unexpectedly",
	} {
		one, two := fake(t, kind)
		if _, err := Measure(context.Background(), "", one, two); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", kind, err)
		}
	}
	one, _ := fake(t, "fine")
	if _, err := Measure(context.Background(), "", one, one+"x"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Error(err)
	}
	if _, err := Measure(context.Background(), "", one, t.TempDir()); err == nil || !strings.Contains(err.Error(), "not a file") {
		t.Error(err)
	}
}
