// Package judging measures two versions of a sound. The program musica-judge does the work. It
// never says which one is better.
package judging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"musicalang/internal/engine"
)

// limit is how long the program may take. The model needs a while for long recordings.
const limit = 30 * time.Minute

// Heard is what was measured in one file. Everything after Peak is measured after all files were
// made equally loud.
type Heard struct {
	Seconds    float64  `json:"seconds"`
	Loudness   *float64 `json:"loudness"`   // in LUFS; nil for silence
	Peak       float64  `json:"peak"`       // the highest wave; 1 is the most that a file can hold
	Clicks     int      `json:"clicks"`     // sudden jumps
	Noise      *float64 `json:"noise"`      // decibels of what never stops, next to the music; nil if the sound is too short
	Brightness float64  `json:"brightness"` // the middle of all frequencies in Hz
	Width      float64  `json:"width"`      // from 0, the same on both sides, to 1
	// Scores are what the model thinks, from 1 to 10. A scale can be missing.
	Scores map[string]float64 `json:"scores,omitempty"`
}

// Trusted are the scales of the model that tell clean sound from spoiled sound often enough. The
// others are left out: docs/judge.md has the numbers.
var Trusted = []string{"quality"}

// Measure listens to files. model is the file of the model, or empty to measure without it.
func Measure(ctx context.Context, model string, files ...string) ([]Heard, error) {
	program, err := engine.Program("musica-judge", "MUSICA_JUDGE", "the program that measures sounds")
	if err != nil {
		return nil, err
	}
	if model == "" {
		model = "-"
	}
	args := []string{filepath.Dir(program), model}
	for _, f := range files {
		if err := readable(f); err != nil {
			return nil, err
		}
		full, err := filepath.Abs(f) // so that no name looks like an option
		if err != nil {
			return nil, err
		}
		args = append(args, full)
	}
	out, err := engine.Run(ctx, limit, program, args...)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Files []Heard `json:"files"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return nil, fmt.Errorf("musica-judge gave a strange answer: %w", err)
	}
	if len(answer.Files) != len(files) {
		return nil, errors.New("musica-judge gave a strange answer")
	}
	for _, h := range answer.Files {
		maps.DeleteFunc(h.Scores, func(scale string, _ float64) bool { return !slices.Contains(Trusted, scale) })
	}
	return answer.Files, nil
}

func readable(name string) error {
	info, err := os.Stat(name)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("%s does not exist", name)
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a file", name)
	}
	return nil
}
