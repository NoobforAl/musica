package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/imports"
	"musicalang/internal/recording"
	"musicalang/internal/studio"
)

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
	midi, sound := imports.IsMIDI(in), recording.Is(in)
	switch {
	case !imports.Can(in):
		fmt.Fprintln(stderr, imports.ErrKind)
		return 2
	case grid != "" && !midi && !sound:
		fmt.Fprintln(stderr, "--grid is only for MIDI files and recordings. Sheet music says how long its notes are.")
		return 2
	case !sound && (given["--tempo"] != "" || given["--meter"] != "" || given["--instrument"] != ""):
		fmt.Fprintln(stderr, "--tempo, --meter and --instrument are only for recordings. Other files say it themselves.")
		return 2
	}
	help, wrong := imports.Options(given)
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

	if sound {
		fmt.Fprintln(stdout, "Listening to", in)
	}
	r, err := imports.File(context.Background(), in, help)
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
