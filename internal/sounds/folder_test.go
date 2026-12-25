package sounds

import (
	"os"
	"path/filepath"
	"testing"
)

// Sounds from the time when Musica was called Muse are found, until there is a new folder.
func TestOldFolder(t *testing.T) {
	base := t.TempDir()
	for _, v := range []string{"LocalAppData", "XDG_CACHE_HOME", "HOME"} {
		t.Setenv(v, base)
	}
	t.Setenv("MUSICA_SOUNDS", "")
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ made, want string }{{"", "musica"}, {"muse", "muse"}, {"musica", "musica"}} {
		if c.made != "" {
			if err := os.MkdirAll(filepath.Join(cache, c.made, "sounds"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := Folder(); err != nil || got != filepath.Join(cache, c.want, "sounds") {
			t.Errorf("after making %q: %s, %v", c.made, got, err)
		}
	}
}
