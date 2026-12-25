package sounds

import (
	"bytes"
	"compress/flate"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

func TestVowel(t *testing.T) {
	for syllable, want := range map[string]string{
		"Di-": "ee", "es": "eh", "rae,": "eh", "Quan-": "ah", "tus": "oo", "sol-": "oh", "Haaaa": "ah",
		"Miiio": "ee", "sae-": "eh", "cae-": "eh", "qui": "ee", "quod": "oh", "É-": "eh", "": "", "mm": "",
	} {
		if got := Vowel(syllable); got != want {
			t.Errorf("%q: %q, not %q", syllable, got, want)
		}
	}
}

// ready makes a catalog whose recordings are all there.
func ready(t *testing.T, all map[string]Instrument) (*Catalog, string) {
	folder := t.TempDir()
	for name, i := range all {
		i.Source, i.SFZ, i.Gain = "s", name+".sfz", 2
		i.Files = []File{{Path: "x.wav", Size: 1}, {Path: i.SFZ, Text: "<region> sample=x.wav"}}
		for _, sfz := range i.Styles {
			i.Files = append(i.Files, File{Path: sfz, Text: "<region> sample=x.wav"})
		}
		if err := os.MkdirAll(filepath.Join(folder, "s"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(i.place(folder, "x.wav"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		all[name] = i
	}
	return &Catalog{Instruments: all}, folder
}

func TestUse(t *testing.T) {
	c, folder := ready(t, map[string]Instrument{
		"Violin": {Styles: map[string]string{"short": "short.sfz", "pluck": "pluck.sfz", "tremolo": "tremolo.sfz"}},
		"Piano":  {},
		"Alto":   {Styles: map[string]string{"eh": "eh.sfz", "ee": "ee.sfz"}},
	})
	c.Instruments["Cello"] = Instrument{Source: "s", SFZ: "gone.sfz", Files: []File{{Path: "gone.wav", Size: 5}, {Path: "gone.sfz", Text: "<region> sample=gone.wav"}}}
	const second = timing.Flicks(timing.PerSecond)
	p := &plan.Plan{
		Tracks: []plan.Track{{Name: "v", Instrument: "Violin", Pan: -0.5}, {Name: "p", Instrument: "Piano"}, {Name: "a", Instrument: "Alto"}, {Name: "c", Instrument: "Cello"}, {Name: "h", Instrument: "Harp"}},
		Notes: []plan.Note{
			{Track: 0, Start: 0, Length: second},
			{Track: 0, Start: second, Length: second, Style: "pluck"},
			{Track: 0, Start: 2 * second, Length: second / 10},
			{Track: 0, Start: 3 * second, Length: second / 10, Style: "smooth"},
			{Track: 0, Start: 4 * second, Length: second / 8, Style: "tremolo"},
			{Track: 0, Start: 4*second + second/8, Length: second / 8, Style: "tremolo", Again: true},
			{Track: 0, Start: 5 * second, Length: second / 8, Style: "tremolo"},
			{Track: 1, Start: 5 * second, Length: second / 8, Style: "tremolo"},
			{Track: 1, Start: 5*second + second/8, Length: second / 8, Style: "tremolo", Again: true},
			{Track: 2, Start: 6 * second, Length: second, Text: "Di-"},
			{Track: 2, Start: 7 * second, Length: second / 10}, // the same syllable goes on
			{Track: 2, Start: 8 * second, Length: second, Text: "a"},
			{Track: 3, Start: 9 * second, Length: second},
		},
	}
	missing := c.Use(p, folder)
	if len(missing) != 1 || len(missing["Cello"]) != 1 {
		t.Error("missing:", missing)
	}
	var got []string
	for _, n := range p.Notes {
		track := p.Tracks[n.Track]
		got = append(got, track.Name+" "+filepath.Base(track.SFZ))
	}
	want := []string{
		"v Violin.sfz", "v pluck.sfz", "v short.sfz", "v Violin.sfz", "v tremolo.sfz", "v tremolo.sfz",
		"p Piano.sfz", "p Piano.sfz", "a ee.sfz", "a ee.sfz", "a Alto.sfz", "c .",
	}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("note %d: %s, not %s", i, got[i], want[i])
		}
	}
	if n := p.Notes[4]; n.Length != second/4 {
		t.Error("the tremolo is not one note:", n)
	}
	if last := p.Tracks[len(p.Tracks)-1]; last.SFZGain != 2 {
		t.Error("a new track lost its gain:", last)
	}
}

// A big piece may use all tracks. Then the held sound plays everything.
func TestUseManyTracks(t *testing.T) {
	c, folder := ready(t, map[string]Instrument{"Violin": {Styles: map[string]string{"pluck": "pluck.sfz"}}})
	p := &plan.Plan{}
	for i := range maxTracks {
		p.Tracks = append(p.Tracks, plan.Track{Instrument: "Violin"})
		p.Notes = append(p.Notes, plan.Note{Track: i, Length: timing.PerSecond, Style: "pluck"})
	}
	c.Use(p, folder)
	if len(p.Tracks) != maxTracks {
		t.Error(len(p.Tracks), "tracks")
	}
}

func TestStylesExist(t *testing.T) {
	c := Load()
	for _, name := range c.Names() {
		files := map[string]bool{}
		for _, f := range c.Instruments[name].Files {
			files[f.Path] = true
			if (f.Zip != "") != (f.Packed > 0) {
				t.Errorf("%s: %s is not complete", name, f.Path)
			}
		}
		for style, path := range c.Instruments[name].Styles {
			if !files[path] {
				t.Errorf("%s: %s is missing its file", name, style)
			}
		}
	}
}

func TestGetFromZip(t *testing.T) {
	var packed bytes.Buffer
	w, _ := flate.NewWriter(&packed, 9)
	_, _ = w.Write([]byte("a singer"))
	_ = w.Close()
	whole := append(append([]byte("other files"), packed.Bytes()...), "more files"...)
	ranges := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ranges {
			r.Header.Del("Range")
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(whole))
	}))
	defer server.Close()
	f := File{Path: "a.wav", Size: 8, SHA256: sum("a singer"), Zip: "all.zip", At: 11, Packed: int64(packed.Len())}
	c := &Catalog{Sources: map[string]Source{"s": {Files: server.URL + "/"}}, Instruments: map[string]Instrument{"X": {Source: "s", SFZ: "a.wav", Files: []File{f}}}}
	folder := t.TempDir()
	var got int64
	if err := c.Get(context.Background(), folder, "X", []File{f}, func(n int64) { got += n }); err != nil || got != f.Packed {
		t.Fatal(err, got)
	}
	if text, _ := os.ReadFile(filepath.Join(folder, "s", "a.wav")); string(text) != "a singer" {
		t.Errorf("%q", text)
	}
	ranges = false // a server that sends everything
	if err := c.Get(context.Background(), t.TempDir(), "X", []File{f}, func(int64) {}); err == nil {
		t.Error("took the wrong part")
	}
}
