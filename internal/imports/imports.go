// Package imports makes Musica source from files of other programs: sheet music, MIDI and
// recordings. The command line and the editor both use it.
package imports

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/importer"
	"musicalang/internal/instrument"
	"musicalang/internal/recording"
)

// largest is the most bytes of a file, apart from recordings.
const largest = 64 << 20

// ErrKind is for files that Musica cannot read.
var ErrKind = errors.New("Musica can import .musicxml, .xml, .mxl and .mid files, and recordings such as .wav and .mp3. In your music program, look for Export and MusicXML.") //nolint:staticcheck,revive // whole sentences for the user

func ending(name string) string { return strings.ToLower(filepath.Ext(name)) }

// IsMIDI reports whether a file has MIDI notes, by its name.
func IsMIDI(name string) bool { return ending(name) == ".mid" || ending(name) == ".midi" }

// Can reports whether Musica can read such a file, by its name.
func Can(name string) bool {
	return IsMIDI(name) || recording.Is(name) || slices.Contains([]string{".musicxml", ".xml", ".mxl"}, ending(name))
}

// Options reads what a person says about a recording. wrong is the option with a mistake.
func Options(given map[string]string) (o recording.Options, wrong string) {
	o.Grid = given["--grid"]
	if text := given["--tempo"]; text != "" {
		var err error
		if o.Tempo, err = strconv.ParseFloat(text, 64); err != nil || !(o.Tempo >= 20 && o.Tempo <= 400) {
			return o, "--tempo"
		}
	}
	if text := given["--meter"]; text != "" {
		var ok bool
		if o.Meter, ok = recording.Meter(text); !ok {
			return o, "--meter"
		}
	}
	if text := given["--instrument"]; text != "" {
		for name, i := range instrument.Built {
			if strings.EqualFold(name, text) && !i.Unpitched() {
				o.Instrument = name
			}
		}
		if o.Instrument == "" {
			return o, "--instrument"
		}
	}
	return o, ""
}

// File reads a file. The options are for recordings, and the grid also for MIDI.
func File(ctx context.Context, name string, o recording.Options) (*importer.Result, error) {
	switch {
	case !Can(name):
		return nil, ErrKind
	case recording.Is(name):
		return recording.Import(ctx, name, o)
	}
	data, err := limited(name)
	if err != nil {
		return nil, err
	}
	if IsMIDI(name) {
		return importer.MIDI(data, o.Grid)
	}
	return importer.MusicXML(data)
}

func limited(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, largest+1))
	if err == nil && len(data) > largest {
		err = errors.New("the file is too large")
	}
	return data, err
}

// Beside writes the music into a new file beside the one that it came from, and returns its
// name. If song.muse is there already, it takes song-2.muse, and never replaces a file.
func Beside(from, text string) (string, error) {
	base := strings.TrimSuffix(from, filepath.Ext(from))
	for i := 1; i < 1000; i++ {
		name := base + ".muse"
		if i > 1 {
			name = fmt.Sprintf("%s-%d.muse", base, i)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		} else if err != nil {
			return "", err
		}
		_, err = f.WriteString(text)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(name)
			return "", err
		}
		return name, nil
	}
	return "", errors.New("there are too many files with this name")
}
