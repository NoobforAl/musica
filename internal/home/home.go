// Package home knows the folder where Musica keeps what it downloads, for all projects of a
// person: recorded instruments, models and packages.
package home

import (
	"os"
	"path/filepath"
)

// Folder is musica in the home folder of the person. MUSICA_HOME changes it.
func Folder() (string, error) {
	if f := os.Getenv("MUSICA_HOME"); f != "" {
		return filepath.Abs(f)
	}
	base, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "musica"), nil
}

// For is the folder for one kind of things, such as sounds. Another one can be in a variable.
func For(kind, variable string) (string, error) {
	if f := os.Getenv(variable); f != "" {
		return filepath.Abs(f)
	}
	base, err := Folder()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(base, kind)
	if os.Getenv("MUSICA_HOME") != "" || isFolder(folder) {
		return folder, nil
	}
	// Older versions kept everything in the folder for caches, and were once called Muse. What
	// was downloaded then does not need a second download.
	if cache, err := os.UserCacheDir(); err == nil {
		for _, name := range []string{"musica", "muse"} {
			if old := filepath.Join(cache, name, kind); isFolder(old) {
				return old, nil
			}
		}
	}
	return folder, nil
}

func isFolder(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

const note = `Musica keeps here what it downloaded, for all your projects:

sounds     recorded instruments
models     models that learned from recordings
packages   packages from other people, as zip files

You can delete any of it. Musica downloads it again when you ask for it.
Please keep your own files in another place: Musica may delete files in these folders.
`

// Make makes a folder that For gave. If it is in the folder of Musica, a note there says what
// it is, because people will find it.
func Make(folder string) error {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	base, err := Folder()
	if err != nil || filepath.Dir(filepath.Clean(folder)) != base {
		return nil //nolint:nilerr // without a home there is no place for a note
	}
	f, err := os.OpenFile(filepath.Join(base, "README.txt"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil //nolint:nilerr // it is there already, or it is only a note
	}
	_, _ = f.WriteString(note)
	_ = f.Close()
	return nil
}
