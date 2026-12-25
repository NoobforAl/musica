package studio

import (
	"os"
	"path/filepath"
)

// Replace writes a file whole or not at all. The work happens in a new file beside it, which
// then takes its name. So a link that came with someone's piece is replaced, not followed.
func Replace(name string, write func(part string) error) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".musica-*"+filepath.Ext(name))
	if err != nil {
		return err
	}
	part := f.Name()
	err = f.Close()
	if err == nil {
		err = write(part)
	}
	if err == nil {
		err = os.Chmod(part, 0o644) // temporary files are private at first
	}
	if err == nil {
		err = os.Rename(part, name)
	}
	if err != nil {
		_ = os.Remove(part)
	}
	return err
}
