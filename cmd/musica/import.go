package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/importer"
	"musicalang/internal/instrument"
	"musicalang/internal/recording"
	"musicalang/internal/studio"
)

// maxImport is the largest file that import reads.
const maxImport = 64 << 20

// importFile makes Musica source from sheet music, MIDI or a recording.
func importFile(args []string, stdout, stderr io.Writer) int {
	var files []string
	examples := map[string]string{
		"--grid": "Write the shortest note: --grid eighth", "--tempo": "Write the tempo in quarter notes a minute, from 20 to 400: --tempo 96",
		"--meter": "Write the meter: --meter 3/4", "--instrument": "Write the instrument: --instrument Guitar. musica instruments shows all.",
	}
	given := map[string]string{}
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		switch {
		case examples[name] != "":
			if !joined {
				if i++; i < len(args) {
					value = args[i]
				}
			}
			if value == "" {
				fmt.Fprintln(stderr, examples[name])
				return 2
			}
			given[name] = value
		case strings.HasPrefix(name, "--"):
			fmt.Fprintf(stderr, "musica import does not have the option %s\n", name)
			return 2
		default:
			files = append(files, args[i])
		}
	}
	grid := given["--grid"]
	if len(files) == 0 || len(files) > 2 {
		fmt.Fprintln(stderr, "Write the file to read: musica import song.musicxml")
		return 2
	}
	in := files[0]
	kind := strings.ToLower(filepath.Ext(in))
	midi := kind == ".mid" || kind == ".midi"
	sound := recording.Is(in)
	switch {
	case !midi && !sound && kind != ".musicxml" && kind != ".xml" && kind != ".mxl":
		fmt.Fprintln(stderr, "Musica can import .musicxml, .xml, .mxl and .mid files, and recordings such as .wav and .mp3. In your music program, look for Export and MusicXML.")
		return 2
	case grid != "" && !midi && !sound:
		fmt.Fprintln(stderr, "--grid is only for MIDI files and recordings. Sheet music says how long its notes are.")
		return 2
	case !sound && (given["--tempo"] != "" || given["--meter"] != "" || given["--instrument"] != ""):
		fmt.Fprintln(stderr, "--tempo, --meter and --instrument are only for recordings. Other files say it themselves.")
		return 2
	}
	help, wrong := recordingHelp(given)
	if wrong != "" {
		fmt.Fprintln(stderr, examples[wrong])
		return 2
	}
	out := strings.TrimSuffix(in, filepath.Ext(in)) + ".muse"
	if len(files) == 2 {
		out = files[1]
	}
	if filepath.Ext(out) != ".muse" {
		fmt.Fprintln(stderr, "The new file must end with .muse")
		return 2
	}
	if _, err := os.Lstat(out); !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(stderr, "%s is already there, and Musica does not overwrite music. Give another name: musica import %s new.muse\n", out, in)
		return 1
	}

	var r *importer.Result
	var err error
	if sound {
		fmt.Fprintln(stdout, "Listening to", in)
		r, err = recording.Import(context.Background(), in, help)
	} else {
		r, err = importNotes(in, midi, grid)
	}
	if err != nil {
		fmt.Fprintln(stderr, "Musica cannot read", in+":", diag.Clean(err.Error()))
		return 1
	}
	if err := studio.Replace(out, func(part string) error { return os.WriteFile(part, []byte(r.Text), 0o600) }); err != nil {
		fmt.Fprintln(stderr, "Musica cannot write", out+":", err)
		return 1
	}
	fmt.Fprintln(stdout, "Wrote", out)
	for _, n := range r.Notes {
		fmt.Fprintln(stdout, "-", diag.Clean(n))
	}
	return 0
}

// recordingHelp reads what a person says about a recording. wrong is the option with a mistake.
func recordingHelp(given map[string]string) (o recording.Options, wrong string) {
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

// importNotes reads sheet music or MIDI.
func importNotes(name string, midi bool, grid string) (*importer.Result, error) {
	data, err := readLimited(name)
	if err != nil {
		return nil, err
	}
	if midi {
		return importer.MIDI(data, grid)
	}
	return importer.MusicXML(data)
}

func readLimited(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxImport+1))
	if err == nil && len(data) > maxImport {
		err = errors.New("the file is too large")
	}
	return data, err
}
