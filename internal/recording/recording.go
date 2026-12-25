// Package recording writes down the music of a recording. The program musica-listen finds the
// notes. This package finds the beat and the key, and gives everything to the importer as MIDI.
package recording

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"musicalang/internal/engine"
	"musicalang/internal/importer"
	"musicalang/internal/timing"
)

const (
	// limit is how long listening may take. Half an hour of music needs about a minute.
	limit = 10 * time.Minute
	// maxAnswer is the most that a program may say.
	maxAnswer = 64 << 20
	// maxFile is the largest recording. musica-listen also stops after half an hour of sound.
	maxFile = 2 << 30
	// shortest is the length in milliseconds that a note must have. Shorter ones are mostly noise.
	shortest = "60"
)

// endings are the names of files that hold sound.
var endings = []string{
	".wav", ".mp3", ".flac", ".ogg", ".opus", ".m4a", ".aac", ".aif", ".aiff", ".caf", ".wma", ".mp4", ".mov", ".mkv", ".webm",
}

// Is reports whether a file is a recording, by its name.
func Is(name string) bool { return slices.Contains(endings, strings.ToLower(filepath.Ext(name))) }

// Options is what a person can say to help. Without it, Musica guesses.
type Options struct {
	Grid       string       // the shortest note to round to
	Tempo      float64      // quarter notes per minute
	Meter      timing.Meter // 4/4
	Instrument string       // Guitar
}

// note is a note that was heard.
type note struct {
	from, to float64 // seconds
	key      int     // MIDI number
	strength float64 // how sure it is, from 0 to 1
	attack   float64 // how sure it is that a note starts here
}

// UnmarshalJSON reads the list of numbers that musica-listen writes.
func (n *note) UnmarshalJSON(b []byte) error {
	var x [5]float64
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	*n = note{x[0], x[1], int(x[2]), x[3], x[4]}
	if n.from < 0 || n.to <= n.from || n.key < 0 || n.key > 127 {
		return errors.New("a note is not possible")
	}
	return nil
}

// Import makes Musica source from a recording.
func Import(ctx context.Context, file string, o Options) (*importer.Result, error) {
	second, copied := essentia(), ""
	if second != "" {
		folder, err := os.MkdirTemp("", "musica-essentia-")
		if err != nil {
			return nil, err
		}
		defer func() { _ = os.RemoveAll(folder) }()
		copied = filepath.Join(folder, "sound.wav")
	}
	notes, err := listen(ctx, file, copied)
	if err != nil {
		return nil, err
	}
	if notes = clean(notes); len(notes) == 0 {
		return nil, errors.New("no notes can be heard in it")
	}
	p, k := find(notes, o.Tempo), findKey(notes)
	var told []string
	if second != "" {
		other, err := ask(ctx, second, copied)
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err != nil:
			told = append(told, "Essentia did not help: "+err.Error())
		default:
			if k == nil {
				k = other.key
			}
			if text := other.differs(p.tempo(), k); text != "" {
				told = append(told, text)
			}
		}
	}
	heard := []string{} // about the measures
	if o.Meter.Unit == 0 {
		o.Meter = timing.Meter{Beats: 4, Unit: 4}
		heard = append(heard, "Musica cannot hear the meter, so it wrote 4/4. If it is another one, import again with it, such as --meter 3/4")
	}
	title := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	r, err := importer.MIDI(write(notes, p, k, title, o), o.Grid)
	if err != nil {
		return nil, err
	}
	sounds := fmt.Sprintf("It sounds like %.0f quarter notes a minute", p.tempo())
	if k != nil {
		sounds += " in " + k.String()
	}
	first := []string{
		"This is only a guess from the sound, so listen and correct it. It works best for one instrument alone, and it does not hear drums.",
		sounds + ". If the tempo is wrong, import again with yours, such as --tempo 90",
	}
	if o.Tempo > 0 {
		first[1] = sounds + "."
	}
	heard = append(heard, "The first note begins measure 1. If the piece has a pickup, move the bar lines yourself.")
	r.Notes = slices.DeleteFunc(r.Notes, func(n string) bool { return n == importer.Guessed })
	r.Notes = slices.Concat(first, heard, told, r.Notes)
	return r, nil
}

// listen starts musica-listen, which reads the file. It is a program of its own, because a
// strange file could make it crash. If copied is not empty, it also writes the sound there.
func listen(ctx context.Context, file, copied string) ([]note, error) {
	if info, err := os.Stat(file); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, errors.New("this is not a file")
	} else if info.Size() > maxFile {
		return nil, errors.New("the file is too large")
	}
	file, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	program, err := engine.Program("musica-listen", "MUSICA_LISTEN", "the program that hears notes in recordings")
	if err != nil {
		return nil, err
	}
	args := []string{filepath.Dir(program), file, shortest}
	if copied != "" {
		args = append(args, copied)
	}
	out, err := run(ctx, limit, program, args...)
	if err != nil {
		return nil, errors.New(strings.ReplaceAll(err.Error(), file, "it"))
	}
	var heard struct {
		Notes []note `json:"notes"`
	}
	if err := json.Unmarshal(out, &heard); err != nil {
		return nil, fmt.Errorf("musica-listen gave a strange answer: %w", err)
	}
	slices.SortStableFunc(heard.Notes, func(a, b note) int { return cmp.Compare(a.from, b.from) })
	return heard.Notes, nil
}

// run starts a program, waits for it and returns what it writes.
func run(ctx context.Context, longest time.Duration, program string, args ...string) ([]byte, error) {
	name := strings.TrimSuffix(filepath.Base(program), ".exe")
	ctx, stop := context.WithTimeout(ctx, longest)
	defer stop()
	c := exec.CommandContext(ctx, program, args...)
	c.WaitDelay = 5 * time.Second
	out, said := &some{most: maxAnswer}, &some{most: 2000}
	c.Stdout, c.Stderr = out, said
	err := c.Run()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, fmt.Errorf("%s needed too much time", name)
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case out.cut:
		return nil, fmt.Errorf("%s said too much", name)
	case err == nil:
		return out.text, nil
	}
	if text := strings.TrimSpace(string(said.text)); text != "" && c.ProcessState != nil && c.ProcessState.ExitCode() == 1 {
		return nil, errors.New(text)
	}
	return nil, fmt.Errorf("%s stopped unexpectedly: %w", name, err)
}

// some keeps the beginning of what a program writes.
type some struct {
	text []byte
	most int
	cut  bool
}

func (s *some) Write(p []byte) (int, error) {
	room := s.most - len(s.text)
	s.cut = s.cut || len(p) > room
	s.text = append(s.text, p[:min(len(p), room)]...)
	return len(p), nil
}
