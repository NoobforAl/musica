package sounds

import (
	"os"
	"path/filepath"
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
