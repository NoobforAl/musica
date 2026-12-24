package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestLint(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(name, text string) {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	muse := func(args string) (int, string) {
		var out bytes.Buffer
		code := run(strings.Fields(args), &out, &out)
		return code, out.String()
	}
	write("hard.muse", "pattern Low(root) { root quarter  root - 3 quarter }\ncomposition X {\n    instrument Guitar\n    measure 1 { Low(F2) Low(C9) }\n}\n"+
		"composition Y {\n    measure 1 { chord C5 E5 }\n}\nmain {\n    play X\n    play Y on Flute\n    play Y on Oboe\n}\n")
	for _, c := range []struct {
		toml string
		code int
		want []string
	}{
		{"", 0, []string{"warning[P101]: D2 is too low for a guitar.", "C9 is too high", "A8 is too high", "--- used here", "A flute plays one note", "An oboe plays one note", "5 warnings"}},
		{"[lint.severity]\nP101 = \"off\"\n", 0, []string{"2 warnings"}},
		{"[lint.severity]\nP202 = \"error\"\n", 1, []string{"error[P202]"}},
		{"[lint]\nprofile = \"advanced\"\n", 0, []string{"5 warnings"}},
		{"[lint]\nprofile = \"expert\"\n", 1, []string{"beginner, intermediate, advanced or professional"}},
		{"[lint]\nrules = [\"taste\"]\n", 1, []string{"playability, arrangement, theory"}},
		{"[lint.limits]\npiano = 99\n", 1, []string{"1 to 24 semitones"}},
	} {
		write("muse.toml", c.toml)
		code, out := muse("lint hard.muse")
		if code != c.code {
			t.Errorf("%q: code %d", c.toml, code)
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%q: no %q in\n%s", c.toml, w, out)
			}
		}
	}
	write("muse.toml", "[lint]\nprofile = \"professional\"\n")
	write("wide.muse", "composition X {\n    instrument Piano\n    measure 1 { chord C2 E3 C5 E6 whole }\n}\n")
	for args, want := range map[string]string{
		"lint wide.muse":                           "no warnings",
		"lint --profile intermediate wide.muse":    "Likely, for an intermediate player",
		"lint --profile=beginner --json wide.muse": `"code":"P204"`,
		"lint --profile expert wide.muse":          "the profile can be",
	} {
		if _, out := muse(args); !strings.Contains(out, want) {
			t.Errorf("muse %s: %s", args, out)
		}
	}
	for args, want := range map[string]string{
		"explain": "P203", "explain p201": "allow P201", "explain E301": "Corrected:", "explain E107": "C4 quarter  D4", "explain E901": "muse.toml", "explain E104": "the sign |.", "explain X1": "no message",
	} {
		if _, out := muse(args); !strings.Contains(out, want) {
			t.Errorf("muse %s: %s", args, out)
		}
	}
	write("muse.toml", "[project]\nauthors = [\"Me\"]\nlicense = \"CC0\"\n")
	if _, out := muse("export midi hard.muse"); !strings.Contains(out, "Wrote hard.mid") {
		t.Error(out)
	}
	if b, _ := os.ReadFile("hard.mid"); !bytes.Contains(b, []byte("composer: Me")) || !bytes.Contains(b, []byte("license: CC0")) {
		t.Error("the project's credits are not in the MIDI file")
	}
}

func TestColorOption(t *testing.T) {
	for in, want := range map[string]string{"check a --color never": "check a|never", "--color=always check": "check|always", "check --color": "check|missing", "check": "check|"} {
		rest, color := withoutColor(strings.Fields(in))
		if got := strings.Join(rest, " ") + "|" + color; got != want {
			t.Errorf("%q gave %q", in, got)
		}
	}
}
