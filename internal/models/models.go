// Package models keeps the models that learned from recordings. They are large, so Musica
// downloads one only when a person asks for it.
package models

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"musicalang/internal/sounds"
)

// Model is one model. The version is fixed, and what is downloaded is what was tested.
type Model struct {
	Name    string // what people write
	Use     string // what it is good for
	Title   string
	Author  string
	Licence string
	Page    string
	Changes string // what is different from the original
	Files   string // address of the folder with the file
	File    sounds.File
}

// Judge compares two versions of a sound, for musica compare.
var Judge = &Model{
	Name:    "judge",
	Use:     "Judges two versions of a sound, for musica compare",
	Title:   "Audiobox Aesthetics",
	Author:  "Meta (Andros Tjandra and others)",
	Licence: "CC BY 4.0",
	Page:    "https://huggingface.co/OpenVoiceOS-Model-Exports/audiobox-aesthetics-onnx",
	Changes: "converted to ONNX by OpenVoiceOS",
	Files:   "https://huggingface.co/OpenVoiceOS-Model-Exports/audiobox-aesthetics-onnx/resolve/6ed11a04fcd2076a16cf41b3d3987cc616e09180/",
	File: sounds.File{
		Path:   "audiobox-aesthetics.onnx",
		Size:   416058608,
		SHA256: "13f85b253b55633dde0b8e96741a58d3d913e599a35705cd8c3d7fbd6862cce5",
	},
}

// All lists the models that Musica knows.
var All = []*Model{Judge}

// Find returns the model with a name, or nil.
func Find(name string) *Model {
	for _, m := range All {
		if m.Name == name {
			return m
		}
	}
	return nil
}

// Folder is where models are kept. MUSICA_MODELS changes it.
func Folder() (string, error) {
	if f := os.Getenv("MUSICA_MODELS"); f != "" {
		return filepath.Abs(f)
	}
	base, err := os.UserCacheDir()
	return filepath.Join(base, "musica", "models"), err
}

// State is how much of a model is on this computer.
type State int

// Missing and the others are the states of a model.
const (
	Missing State = iota
	Begun         // the download was stopped
	Damaged       // the file has another size
	Ready
)

// Place is the full name of the file of a model.
func (m *Model) Place(folder string) string { return filepath.Join(folder, m.File.Path) }

// State looks for the model. Only its size is compared, because reading all of it takes a while.
func (m *Model) State(folder string) State {
	info, err := os.Stat(m.Place(folder))
	switch {
	case err == nil && info.Mode().IsRegular() && info.Size() == m.File.Size:
		return Ready
	case err == nil:
		return Damaged
	case m.begun(folder) > 0:
		return Begun
	}
	return Missing
}

// begun is how much came before a download was stopped.
func (m *Model) begun(folder string) int64 {
	info, err := os.Stat(sounds.Part(m.Place(folder)))
	if err != nil {
		return 0
	}
	return info.Size()
}

// Left is how many bytes must still be downloaded.
func (m *Model) Left(folder string) int64 {
	if m.State(folder) == Ready {
		return 0
	}
	return max(m.File.Size-m.begun(folder), 0)
}

// Whole reads the model on this computer and reports whether it is undamaged.
func (m *Model) Whole(folder string) bool {
	if m.State(folder) != Ready {
		return false
	}
	ok, err := sounds.Intact(m.Place(folder), m.File)
	return ok && err == nil
}

// Get downloads the model, and goes on where an earlier call stopped. A damaged one stays until
// the new one is there. told is called with how many bytes are there.
func (m *Model) Get(ctx context.Context, folder string, told func(int64)) error {
	return sounds.Large(ctx, m.Files, m.File, m.Place(folder), told)
}

// Remove deletes the model, also one that is not complete, and says how large it was.
func (m *Model) Remove(folder string) (freed int64, err error) {
	for _, place := range []string{m.Place(folder), sounds.Part(m.Place(folder))} {
		info, failed := os.Stat(place)
		if errors.Is(failed, os.ErrNotExist) {
			continue
		}
		if failed == nil {
			failed = os.Remove(place)
		}
		if failed == nil {
			freed += info.Size()
		}
		err = errors.Join(err, failed)
	}
	return freed, err
}
