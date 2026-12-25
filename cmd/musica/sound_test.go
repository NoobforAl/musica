package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// useEngine finds the engine that was built here, or leaves the test out.
func useEngine(t *testing.T) {
	t.Helper()
	if os.Getenv("MUSICA_ENGINE") != "" {
		return
	}
	name := "musica-engine"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path, err := filepath.Abs(filepath.Join("..", "..", "engine", "build", "release", name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Skip("the engine is not built")
	}
	t.Setenv("MUSICA_ENGINE", path)
}

func TestCheckSound(t *testing.T) {
	useEngine(t)
	t.Chdir(slowFolder(t))
	temp := t.TempDir()
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, temp)
	}
	t.Setenv("MUSICA_SOUNDS", t.TempDir())
	musica := func(args string) (int, string) {
		var out bytes.Buffer
		return run(strings.Fields(args), &out, &out), out.String()
	}
	write := func(name, text string) {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	four := func(notes string) string { // four measures at 120, which are 8 seconds
		var b strings.Builder
		for i := range 4 {
			b.WriteString("    measure " + string(rune('1'+i)) + " {\n" + notes + "    }\n")
		}
		return b.String()
	}
	write("hidden.muse", "use Flute as fl { volume 10% }\nuse Trumpet as t1\nuse Trumpet as t2\ncomposition Hidden {\n    meter 4/4\n"+
		four("        fl. E4 G4 E4 G4\n        t1. fff D4 F4 D4 F4\n        t2. fff F4 A4 F4 A4\n")+"}\n")
	const left = "use Violin as vi { pan left 90% }\nuse Piano as pf { pan left 90% }\ncomposition Left {\n    meter 4/4\n"
	notes := four("        vi. A4 B4 C5 B4\n        pf. C4 E4 G4 E4\n")
	write("left.muse", left+notes+"}\n")
	write("meant.muse", left+"    allow S104 \"meant\"\n"+notes+"}\n")
	write("two.muse", "composition One {\n    instrument Piano\n    measure 1 { C4 whole }\n}\ncomposition Two {\n    instrument Piano\n    measure 1 { rest whole }\n}\n")
	for _, c := range []struct {
		args string
		code int
		want []string
		not  string
	}{
		{"check hidden.muse --sound --simple --verbose", 0, []string{"note[S102]: fl can hardly be heard.", "--> hidden.muse:7:13", "measures 1 to 4", "not covered by others", "Judged with the simple built-in sounds"}, "S104"},
		{"check left.muse --sound --simple", 0, []string{"note[S104]: The left side is louder in the whole piece."}, "not covered"},
		{"check meant.muse --sound --simple", 0, []string{"Musica found nothing unusual"}, "S104"},
		{"check two.muse --sound --simple", 0, []string{"One, the finished sound", "Two, the finished sound", "silent"}, "Musica cannot"},
		{"check left.muse --deep --sound --simple", 0, []string{"judged as general music", "the finished sound"}, ""},
		{"check left.muse --simple", 2, []string{"--sound"}, ""},
		{"explain S102", 0, []string{"24 bands"}, ""},
	} {
		code, out := musica(c.args)
		for _, w := range c.want {
			if code != c.code || !strings.Contains(out, w) {
				t.Errorf("musica %s: code %d, no %q\n%s", c.args, code, w, out)
			}
		}
		if c.not != "" && strings.Contains(out, c.not) {
			t.Errorf("musica %s: %q in\n%s", c.args, c.not, out)
		}
	}
	_, out := musica("check left.muse --sound --simple --json")
	var got struct {
		Sound  int
		Pieces []struct {
			Loudness *float64
			Side     float64
			Findings []struct{ Code, Severity string }
			Limits   []string
		}
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Sound != 1 || got.Pieces[0].Side > -3 || got.Pieces[0].Findings[0].Code != "S104" || got.Pieces[0].Findings[0].Severity != "note" {
		t.Error(err, out)
	}
	write("muse.toml", "[lint.severity]\nS104 = \"error\"\n")
	if code, out := musica("check left.muse --sound --simple"); code != 1 || !strings.Contains(out, "error[S104]") {
		t.Error(code, out)
	}
	if left, err := os.ReadDir(temp); err != nil || len(left) > 0 {
		t.Error("files were left behind:", left, err)
	}
}
