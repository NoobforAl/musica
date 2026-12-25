package studio

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/sounds"
)

// Sound files that main plays, such as a recording of rain.

func isSound(name string) bool {
	return slices.Contains(sema.SoundFiles, strings.ToLower(path.Ext(name)))
}

// measured remembers how long sound files are, because the editor asks after each change.
var measured sync.Map // of lengthKey to int64

type lengthKey struct {
	folder, name string
	size         int64
	changed      time.Time
}

// openSound opens a sound file in the folder of a piece. See ReadInside for the rules.
func openSound(folder, name string) (*os.File, fs.FileInfo, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("this is not an ordinary file")
	}
	f, err := root.Open(name)
	return f, info, err
}

// lengthOf writes the length of a sound file in seconds, as sema.Load promises.
func lengthOf(folder, name string) (string, error) {
	f, info, err := openSound(folder, name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	key := lengthKey{folder, name, info.Size(), info.ModTime()}
	ms, known := measured.Load(key)
	if !known {
		if ms, err = sounds.Length(name, f, info.Size()); err != nil {
			return "", err
		}
		measured.Store(key, ms)
	}
	return fmt.Sprintf("%d.%03d", ms.(int64)/1000, ms.(int64)%1000), nil
}

// Clips finds the sound files of a plan in the folder of the piece.
func Clips(p *plan.Plan, folder string) error {
	for i := range p.Tracks {
		t := &p.Tracks[i]
		if t.File == "" {
			continue
		}
		if folder == "" {
			return errors.New("save the piece first, because it has its own sound files")
		}
		f, _, err := openSound(folder, filepath.FromSlash(t.File))
		if err != nil {
			return fmt.Errorf("the sound file %s is missing, or it is not in the folder of the piece", t.File)
		}
		_ = f.Close()
		if t.Clip, err = filepath.Abs(filepath.Join(folder, filepath.FromSlash(t.File))); err != nil {
			return err
		}
	}
	return nil
}
