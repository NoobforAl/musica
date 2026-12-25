package studio

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// A folder shows only its own pieces. A link must not lead out of the folder of the piece.
func TestListInside(t *testing.T) {
	folder, away := t.TempDir(), t.TempDir()
	for _, name := range []string{"ideas/b.muse", "ideas/a.muse", "ideas/notes.txt", "ideas/.hidden.muse", "ideas/deep/c.muse"} {
		name = filepath.Join(folder, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, nil, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(away, "secret.muse"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if names, err := ListInside(folder, "ideas"); err != nil || strings.Join(names, " ") != "a.muse b.muse" {
		t.Error(names, err)
	}
	bad := []string{"none", "ideas/a.muse", filepath.Join("..", filepath.Base(away))}
	link := filepath.Join(folder, "link")
	err := os.Symlink(away, link)
	if err != nil && runtime.GOOS == "windows" {
		err = exec.Command("cmd", "/c", "mklink", "/J", link, away).Run() // needs no special rights
	}
	if err != nil {
		t.Log("links cannot be made here:", err)
	} else {
		bad = append(bad, "link")
	}
	for _, name := range bad {
		if names, err := ListInside(folder, name); err == nil {
			t.Errorf("%s was read: %v", name, names)
		}
	}
}
