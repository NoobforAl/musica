package lsp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"

	"musicalang/internal/diag"
	"musicalang/internal/imports"
)

// inTerminal is the part of an advice that is about options of the command line.
var inTerminal = regexp.MustCompile(`, such as --\w+ \S+`)

// importMusic makes a new piece from a file of another program, as musica import does. A
// recording can take minutes.
func (s *server) importMusic(m *message) error {
	var p struct {
		File  string `json:"file"`
		Tempo string `json:"tempo"` // these two are only for recordings, if the user knows them
		Meter string `json:"meter"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	name, ok := fileName(p.File)
	if !ok {
		return refuse("This file is not on this computer.")
	}
	help, wrong := imports.Options(map[string]string{"--tempo": p.Tempo, "--meter": p.Meter})
	if wrong != "" {
		return refuse("The tempo is a number from 20 to 400, and the meter is written like 3/4.")
	}
	s.beside(m, func(ctx context.Context) (object, error) {
		r, err := imports.File(ctx, filepath.FromSlash(name), help)
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil { // stopped at the last moment, so nothing is written
			return nil, ctx.Err()
		}
		made, err := imports.Beside(filepath.FromSlash(name), r.Text)
		if err != nil {
			return nil, err
		}
		notes := []string{}
		for _, n := range r.Notes {
			notes = append(notes, diag.Clean(inTerminal.ReplaceAllString(n, "")))
		}
		return object{"file": (&server{}).address(filepath.ToSlash(made)), "notes": notes}, nil
	})
	return nil
}
