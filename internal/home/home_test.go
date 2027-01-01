package home

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFor(t *testing.T) {
	base := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(v, base)
	}
	t.Setenv("LocalAppData", filepath.Join(base, "cache"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(base, "cache"))
	t.Setenv("MUSICA_HOME", "")
	t.Setenv("MUSICA_TEST_SOUNDS", "")
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	is := func(when, want string) {
		t.Helper()
		if got, err := For("sounds", "MUSICA_TEST_SOUNDS"); err != nil || got != want {
			t.Errorf("%s: %s, %v, not %s", when, got, err, want)
		}
	}
	fresh := filepath.Join(base, "musica", "sounds")
	is("a new computer", fresh)
	// The newest place that is there counts.
	for _, old := range []string{filepath.Join(cache, "muse", "sounds"), filepath.Join(cache, "musica", "sounds"), fresh} {
		if err := Make(old); err != nil {
			t.Fatal(err)
		}
		is("after making "+old, old)
	}
	if _, err := os.Stat(filepath.Join(base, "musica", "README.txt")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "musica", "README.txt")); err == nil {
		t.Error("there is a note in the old folder")
	}
	t.Setenv("MUSICA_HOME", filepath.Join(base, "other"))
	is("another home", filepath.Join(base, "other", "sounds"))
	t.Setenv("MUSICA_TEST_SOUNDS", filepath.Join(base, "mine"))
	is("another folder for sounds", filepath.Join(base, "mine"))
}
