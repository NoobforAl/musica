package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"muselang/internal/plan"
)

func TestInstruments(t *testing.T) {
	for _, c := range []struct {
		args string
		code int
		want string
	}{
		{"", 0, "Violin                G3 to A7     recorded"},
		{"Violin", 0, "pizzicato, staccato, tremolo"},
		{"Alto", 0, "ah eh ee oh oo"},
		{"DrumKit", 0, "kick snare"},
		{"StringQuartet", 0, "violin2    Violin"},
		{"Violinn", 1, "Did you mean Violin?"},
	} {
		var out bytes.Buffer
		if code := run(append([]string{"instruments"}, strings.Fields(c.args)...), &out, &out); code != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("%s: %d\n%s", c.args, code, out.String())
		}
	}
}

func TestOwnSounds(t *testing.T) {
	folder, outside := t.TempDir(), t.TempDir()
	for _, f := range []string{filepath.Join(folder, "good.sfz"), filepath.Join(outside, "secret.sfz")} {
		if err := os.WriteFile(f, []byte("<region> sample=*sine"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	try := func(name string) (string, error) {
		p := &plan.Plan{Tracks: []plan.Track{{Own: filepath.ToSlash(filepath.Join(folder, name)), Techniques: map[string]string{"muted": filepath.ToSlash(filepath.Join(folder, name))}}}}
		err := (&request{song: filepath.Join(folder, "song.muse")}).ownSounds(p)
		if err == nil && p.Texts[p.Tracks[0].Own] == "" {
			t.Error("the engine would read the file itself")
		}
		return p.Tracks[0].Own, err
	}
	if path, err := try("good.sfz"); err != nil || path != filepath.Join(folder, "sound-1.sfz") {
		t.Error(path, err)
	}
	if _, err := try("none.sfz"); err == nil || !strings.Contains(err.Error(), "none.sfz is missing") {
		t.Error(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.sfz"), filepath.Join(folder, "link.sfz")); err != nil {
		t.Skip("this computer makes no links")
	}
	if _, err := try("link.sfz"); err == nil {
		t.Error("followed a link out of the folder")
	}
}
