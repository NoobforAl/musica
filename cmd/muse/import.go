package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"muselang/internal/diag"
	"muselang/internal/importer"
	"muselang/internal/studio"
)

// maxImport is the largest file that import reads.
const maxImport = 64 << 20

// importFile makes Muse source from sheet music or MIDI.
func importFile(args []string, stdout, stderr io.Writer) int {
	var files []string
	grid := ""
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		switch {
		case name == "--grid":
			if !joined {
				if i++; i < len(args) {
					value = args[i]
				}
			}
			if value == "" {
				fmt.Fprintln(stderr, "Write the shortest note: --grid eighth")
				return 2
			}
			grid = value
		case strings.HasPrefix(name, "--"):
			fmt.Fprintf(stderr, "muse import does not have the option %s\n", name)
			return 2
		default:
			files = append(files, args[i])
		}
	}
	if len(files) == 0 || len(files) > 2 {
		fmt.Fprintln(stderr, "Write the file to read: muse import song.musicxml")
		return 2
	}
	in := files[0]
	kind := strings.ToLower(filepath.Ext(in))
	midi := kind == ".mid" || kind == ".midi"
	switch {
	case !midi && kind != ".musicxml" && kind != ".xml" && kind != ".mxl":
		fmt.Fprintln(stderr, "Muse can import .musicxml, .xml, .mxl and .mid files. In your music program, look for Export and MusicXML.")
		return 2
	case grid != "" && !midi:
		fmt.Fprintln(stderr, "--grid is only for MIDI files. Sheet music says how long its notes are.")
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
		fmt.Fprintf(stderr, "%s is already there, and Muse does not overwrite music. Give another name: muse import %s new.muse\n", out, in)
		return 1
	}

	data, err := readLimited(in)
	if err != nil {
		fmt.Fprintln(stderr, "Muse cannot read", in+":", diag.Clean(err.Error()))
		return 1
	}
	read := importer.MusicXML
	if midi {
		read = func(b []byte) (*importer.Result, error) { return importer.MIDI(b, grid) }
	}
	r, err := read(data)
	if err != nil {
		fmt.Fprintln(stderr, "Muse cannot read", in+":", diag.Clean(err.Error()))
		return 1
	}
	if err := studio.Replace(out, func(part string) error { return os.WriteFile(part, []byte(r.Text), 0o600) }); err != nil {
		fmt.Fprintln(stderr, "Muse cannot write", out+":", err)
		return 1
	}
	fmt.Fprintln(stdout, "Wrote", out)
	for _, n := range r.Notes {
		fmt.Fprintln(stdout, "-", diag.Clean(n))
	}
	return 0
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
