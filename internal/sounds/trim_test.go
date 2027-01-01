package sounds

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

func TestTrim(t *testing.T) {
	const text = "<global>\nampeg_release=1\n<group>\nlovel=1\nhivel=60\n<region>\nsample=a.wav\nkey=60\n<region>\nsample=b.wav\nkey=61\n" +
		"<group>\nlovel=61\n<region>\nsample=c.wav\nlokey=0\nhikey=60\n<region>\nsample=d.wav\nlokey=c4\nhikey=c4\n"
	got := trim(text, map[stroke]bool{{60, 90}: true, {61, 20}: true}, false)
	want := "<global>\nampeg_release=1\n<group>\nlovel=1\nhivel=60\n<region>\nsample=b.wav\nkey=61\n" +
		"<group>\nlovel=61\n<region>\nsample=c.wav\nlokey=0\nhikey=60\n<region>\nsample=d.wav\nlokey=c4\nhikey=c4\n"
	if got != want {
		t.Errorf("got\n%s", got)
	}
	if got := trim("<region>\nkey=1\n", map[stroke]bool{{60, 90}: true}, false); got != "<region>\nkey=1\n" {
		t.Errorf("got %q", got)
	}
}

// Every sound file of the catalogue can be read, and plays only recordings of the catalogue.
func TestPlainCatalog(t *testing.T) {
	for name, i := range Load().Instruments {
		all := map[string]bool{}
		for _, f := range i.Files {
			if f.Text == "" {
				continue
			}
			text, err := plain(f)
			if err != nil {
				t.Fatal(name, err)
			}
			found := i.recordings(text)
			if len(found) == 0 {
				t.Errorf("%s: %s plays nothing", name, f.Path)
			}
			for _, r := range found {
				all[r.Path] = true
			}
		}
		for _, f := range i.Files {
			if ext := filepath.Ext(f.Path); (ext == ".wav" || ext == ".flac") && !all[f.Path] {
				t.Errorf("%s: nothing plays %s", name, f.Path)
			}
		}
	}
}

// A piece needs only the loudness and the ways of playing that it uses, but for every key.
func TestNeeds(t *testing.T) {
	folder := t.TempDir()
	files := []File{{Path: "LICENSE", Size: 1}, {Path: "x.sfz", Text: "<region> sample=low.wav hikey=59 lovel=61\n<region> sample=high.wav lokey=60 lovel=61\n<region> sample=soft.wav hivel=60"}, {Path: "p.sfz", Text: "<region> sample=pluck.wav"}}
	for _, f := range []string{"low.wav", "high.wav", "soft.wav", "pluck.wav"} {
		files = append(files, File{Path: f, Size: 1})
	}
	c := &Catalog{Instruments: map[string]Instrument{"X": {Source: "s", SFZ: "x.sfz", Gain: 1, Styles: map[string]string{"pluck": "p.sfz"}, Files: files}}}
	use := func() (*plan.Plan, []string) {
		p := &plan.Plan{Tracks: []plan.Track{{Instrument: "X"}}, Notes: []plan.Note{{Key: 72, Velocity: 90, Length: timing.PerSecond}}}
		var names []string
		for _, f := range c.Use(p, folder)["X"] {
			names = append(names, f.Path)
		}
		return p, names
	}
	p, names := use()
	if len(names) != 3 || names[0] != "LICENSE" || names[1] != "low.wav" || names[2] != "high.wav" || p.Tracks[0].SFZ != "" {
		t.Fatal(names, p.Tracks)
	}
	if err := os.MkdirAll(filepath.Join(folder, "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The one recording that is played is enough.
	if err := os.WriteFile(filepath.Join(folder, "s", "high.wav"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, names = use()
	if len(names) != 0 || p.Texts[p.Tracks[0].SFZ] != "<region>\nsample=high.wav\nlokey=60\nlovel=61\n" {
		t.Error(names, p.Texts)
	}
}

// Who has a piano from before keeps it, without what is heard when a key goes up, and learns how
// to get that. The large one stays the large one.
func TestReleasedLater(t *testing.T) {
	folder := t.TempDir()
	version := func(name, held string) Instrument {
		return Instrument{Source: "s", SFZ: name, Gain: 1, Files: []File{
			{Path: name, Text: "<global>\n<region> sample=" + held + "\n<global> trigger=release\n<region> sample=up.wav"}, {Path: held, Size: 1}, {Path: "up.wav", Size: 1},
		}}
	}
	piano, large := version("small.sfz", "a.wav"), version("large.sfz", "b.wav")
	piano.Large = &large
	c := &Catalog{Instruments: map[string]Instrument{"Piano": piano}}
	if err := os.MkdirAll(filepath.Join(folder, "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c2 := range []struct {
		there           string // now too
		held            string
		up              bool
		missing, warned int
	}{
		{"", "", false, 2, 0}, // everything that a new person needs
		{"a.wav", "a.wav", false, 0, 1},
		{"b.wav", "b.wav", false, 0, 1},
		{"up.wav", "b.wav", true, 0, 0},
	} {
		if c2.there != "" {
			if err := os.WriteFile(filepath.Join(folder, "s", c2.there), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		p := &plan.Plan{Tracks: []plan.Track{{Instrument: "Piano"}}, Notes: []plan.Note{{Key: 72, Velocity: 90, Length: timing.PerSecond}}}
		missing := c.Use(p, folder)["Piano"]
		text := p.Texts[p.Tracks[0].SFZ]
		if len(missing) != c2.missing || len(p.Warnings) != c2.warned || !strings.Contains(text, c2.held) || strings.Contains(text, "up.wav") != c2.up {
			t.Errorf("with %q: missing %v, warnings %q, plays %q", c2.there, missing, p.Warnings, text)
		}
	}
}

// Each key of both pianos has a sound for when it goes up, soft or loud.
func TestPianoKeysGoUp(t *testing.T) {
	piano := Load().Instruments["Piano"]
	for _, i := range []Instrument{piano, *piano.Large} {
		text, err := plain(i.Files[0])
		if err != nil {
			t.Fatal(err)
		}
		up, _ := cut(text, func(find finder) bool { return !struck(find) })
		for key := 21; key <= 108; key++ {
			for _, velocity := range []int{1, 44, 45, 127} {
				one, ok := cut(up, func(find finder) bool { return plays(find, map[stroke]bool{{key, velocity}: true}, false) })
				want := 3 // the key, and two of its strings
				if key > 88 {
					want = 1 // these strings have no dampers
				}
				if n := len(i.recordings(one)); !ok || n != want {
					t.Errorf("key %d, strength %d: %d sounds, want %d", key, velocity, n, want)
				}
			}
		}
	}
}

// The noise of the pedal is only there for a piece that uses it. Who lacks it, or only it, keeps
// all the rest.
func TestPedalNoise(t *testing.T) {
	c := &Catalog{Instruments: map[string]Instrument{"Piano": {Source: "s", SFZ: "p.sfz", Gain: 1, Files: []File{
		{Path: "p.sfz", Text: "<global>\n<region> sample=a.wav\n<global> trigger=release\n<region> sample=up.wav\n<global> trigger=attack hikey=-1\n<group> on_locc300=64 on_hicc300=127\n<region> sample=noise.wav"},
		{Path: "a.wav", Size: 1}, {Path: "up.wav", Size: 1}, {Path: "noise.wav", Size: 1},
	}}}}
	for _, c2 := range []struct {
		there, plays string
		pedal        bool
		missing      int
		warning      string
	}{
		{"", "", true, 3, ""},
		{"a.wav", "a.wav", true, 0, "goes up, and the noise of the pedal. To"},
		{"a.wav", "a.wav", false, 0, "goes up. To"},
		{"a.wav up.wav", "a.wav up.wav", true, 0, "missing: the noise of the pedal. To"},
		{"a.wav up.wav", "a.wav up.wav", false, 0, ""},
		{"a.wav noise.wav", "a.wav noise.wav", true, 0, "goes up. To"},
		{"a.wav up.wav noise.wav", "a.wav up.wav noise.wav", true, 0, ""},
		{"a.wav up.wav noise.wav", "a.wav up.wav", false, 0, ""},
	} {
		folder := t.TempDir()
		if err := os.MkdirAll(filepath.Join(folder, "s"), 0o755); err != nil {
			t.Fatal(err)
		}
		for f := range strings.FieldsSeq(c2.there) {
			if err := os.WriteFile(filepath.Join(folder, "s", f), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		p := &plan.Plan{Tracks: []plan.Track{{Instrument: "Piano"}}, Notes: []plan.Note{{Key: 72, Velocity: 90, Length: timing.PerSecond}}}
		if c2.pedal {
			p.Tracks[0].Pedals = []plan.Span{{Start: 0, Length: timing.PerSecond}}
		}
		missing := c.Use(p, folder)["Piano"]
		var plays []string
		for _, f := range c.Instruments["Piano"].recordings(p.Texts[p.Tracks[0].SFZ]) {
			plays = append(plays, f.Path)
		}
		warning := strings.Join(p.Warnings, "; ")
		if len(missing) != c2.missing || strings.Join(plays, " ") != c2.plays || !strings.Contains(warning, c2.warning) || (c2.warning == "") != (warning == "") {
			t.Errorf("with %q, pedal %v: missing %v, plays %v, warnings %q", c2.there, c2.pedal, missing, plays, warning)
		}
	}
}
