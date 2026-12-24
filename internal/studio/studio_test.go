package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadInside(t *testing.T) {
	folder, away := t.TempDir(), t.TempDir()
	write := func(name string, size int) {
		if err := os.WriteFile(name, []byte(strings.Repeat("x", size)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(folder, "fine.muse"), maxFile)
	write(filepath.Join(folder, "large.muse"), maxFile+1)
	write(filepath.Join(away, "secret.muse"), 5)
	if err := os.Mkdir(filepath.Join(folder, "folder.muse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(away, "secret.muse"), filepath.Join(folder, "link.muse")); err != nil {
		t.Log("links cannot be made here:", err)
	}
	if text, err := ReadInside(folder, "fine.muse"); err != nil || len(text) != maxFile {
		t.Error(len(text), err)
	}
	outside := filepath.Join("..", filepath.Base(away), "secret.muse")
	for _, name := range []string{"large.muse", "folder.muse", "link.muse", "none.muse", outside} {
		if text, err := ReadInside(folder, name); err == nil {
			t.Errorf("%s was read: %d bytes", name, len(text))
		}
	}
}
