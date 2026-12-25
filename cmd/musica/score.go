package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/engrave"
	"musicalang/internal/export/musicxml"
	"musicalang/internal/ir"
	"musicalang/internal/studio"
)

// scoreRequest reads the words after musica score or export musicxml.
func scoreRequest(args []string) (r *request, o musicxml.Options, err error) {
	var rest []string
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		switch name {
		case "--concert":
			o.Concert = true
		case "--fingers":
			o.Hands = true
		case "--only":
			if !joined {
				if i++; i < len(args) {
					value = args[i]
				}
			}
			for n := range strings.SplitSeq(value, ",") {
				if n = strings.TrimSpace(n); n != "" {
					o.Only = append(o.Only, n)
				}
			}
			if o.Only == nil {
				return nil, o, errors.New("write the players: --only alto,tenor")
			}
		default:
			rest = append(rest, args[i])
		}
	}
	r, err = soundRequest(rest)
	if err == nil && (r.from != "" || r.volume != 1 || r.simple || r.room != "") {
		err = errors.New("sheet music only takes the options --piece, --only, --concert and --fingers")
	}
	return r, o, err
}

// engrave compiles the file and chooses the piece for sheet music.
func (r *request) engrave(o musicxml.Options, stderr io.Writer) (*ir.Piece, bool) {
	music, ok := compile(r.song, stderr)
	if !ok {
		return nil, false
	}
	set, ok := settings(r.song, stderr)
	if !ok {
		return nil, false
	}
	p, err := studio.Score(music, set, r.piece, o.Only)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, false
	}
	return p, true
}

func exportMusicXML(args []string, stdout, stderr io.Writer) int {
	r, o, err := scoreRequest(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	p, ok := r.engrave(o, stderr)
	if !ok {
		return 1
	}
	name := r.name(".musicxml")
	var notes []string
	err = studio.Replace(name, func(part string) error {
		f, err := os.Create(part)
		if err != nil {
			return err
		}
		notes, err = musicxml.Write(f, p, o)
		return errors.Join(err, f.Close())
	})
	if err != nil {
		fmt.Fprintln(stderr, "Musica cannot write", name+":", err)
		return 1
	}
	fmt.Fprintln(stdout, "Wrote", name)
	if p.Designed() {
		fmt.Fprintln(stdout, "Sheet music has no effects and no sounds of your own, so the file has only the notes.")
	}
	for _, n := range notes {
		fmt.Fprintln(stdout, diag.Clean(n))
	}
	return 0
}

// score draws a piece: as a page for a browser, which can print it, or as SVG pictures.
func score(args []string, stdout, stderr io.Writer) int {
	hand := slices.Contains(args, "--handwritten")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--handwritten" })
	r, o, err := scoreRequest(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	name := r.name(".html")
	ending := strings.ToLower(filepath.Ext(name))
	if ending != ".html" && ending != ".svg" {
		fmt.Fprintln(stderr, "The sheet music must end with .html, which a browser can print, or .svg, a picture.")
		return 2
	}
	p, ok := r.engrave(o, stderr)
	if !ok {
		return 1
	}
	s, err := engrave.Draw(context.Background(), p, engrave.Options{Options: o, Hand: hand})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	files := map[string]string{name: s.Page()}
	if ending == ".svg" {
		papers := s.Papers()
		files = map[string]string{name: papers[0]}
		if len(papers) > 1 {
			files = map[string]string{}
			for i, page := range papers {
				files[fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, filepath.Ext(name)), i+1, filepath.Ext(name))] = page
			}
		}
	}
	for _, f := range slices.Sorted(maps.Keys(files)) {
		err := studio.Replace(f, func(part string) error { return os.WriteFile(part, []byte(files[f]), 0o600) })
		if err != nil {
			fmt.Fprintln(stderr, "Musica cannot write", f+":", err)
			return 1
		}
		fmt.Fprintln(stdout, "Wrote", f)
	}
	if ending == ".html" {
		fmt.Fprintln(stdout, "Open it in a browser. To print it or save it as PDF, press Ctrl+P there.")
	}
	for _, n := range s.Notes {
		fmt.Fprintln(stdout, diag.Clean(n))
	}
	return 0
}
