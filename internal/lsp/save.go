package lsp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/project"
	"musicalang/internal/studio"
)

// soundFiles are the kinds of sound files that the engine writes, by the end of the name.
var soundFiles = []string{".wav", ".flac", ".mp3", ".ogg", ".opus", ".m4a"}

// soundReady tells what is still missing before a file can be saved as sound: the engine or
// recordings. If the user must choose a piece, it lists them.
func (s *server) soundReady(f *file, m *message) error {
	c := s.check(f)
	if !c.Fine() {
		return refuse("There are mistakes in the music. They are underlined in the text.")
	}
	pieces := []string{}
	if c.Music.Main == nil {
		for _, p := range c.Music.Pieces {
			pieces = append(pieces, strings.Trim(p.Name, `"`))
		}
	}
	plans := make([]*plan.Plan, 0, max(1, len(pieces)))
	for _, name := range chosen(c.Music, pieces) {
		p, err := studio.Plan(c.Music, f.name, name)
		if err != nil {
			return refuse("%s", diag.Clean(err.Error()))
		}
		plans = append(plans, p)
	}
	go func() {
		answer := object{"pieces": pieces}
		if path, err := engine.Find(); err != nil {
			answer["engine"] = diag.Clean(err.Error())
		} else if e, err := engine.Start(path); err != nil {
			answer["engine"] = diag.Clean(err.Error())
		} else {
			e.Close()
		}
		all := studio.Missing{}
		for _, p := range plans {
			all.Add(studio.Recorded(p))
		}
		if len(all.Files) > 0 {
			answer["missing"] = object{"instruments": all.Instruments(), "size": studio.Megabytes(all.Size)}
		}
		s.do(func() { s.answer(m.ID, answer, nil) })
	}()
	return nil
}

// chosen are the names to ask a plan for: every piece, or main, which has no name.
func chosen(music *ir.Music, pieces []string) []string {
	if music.Main != nil || len(pieces) == 0 {
		return []string{""}
	}
	return pieces
}

// saveSound writes a piece to a sound file, whole or not at all. The editor can cancel it. If
// files for single players would replace others, it first only lists those.
// The music that plays goes on.
func (s *server) saveSound(f *file, m *message) error {
	var p struct {
		File      string `json:"file"` // an address, file:///...
		Piece     string `json:"piece"`
		Streaming bool   `json:"streaming"` // as loud as on streaming services
		Players   bool   `json:"players"`   // also a file for each player
		Replace   bool   `json:"replace"`   // the user has agreed to replace files of players
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	target, ok := fileName(p.File)
	if !ok {
		return refuse("Sound can only be saved in a folder on this computer.")
	}
	if !slices.Contains(soundFiles, strings.ToLower(filepath.Ext(target))) {
		return refuse("The name of the sound file must end with .wav, .flac, .mp3, .ogg, .opus or .m4a.")
	}
	c := s.check(f)
	if !c.Fine() {
		return refuse("There are mistakes in the music. They are underlined in the text.")
	}
	music, err := studio.Plan(c.Music, f.name, p.Piece)
	if err != nil {
		return refuse("%s", diag.Clean(err.Error()))
	}
	folder := ""
	if f.saved {
		folder = folderOf(f.name)
		if set, err := project.Find(folder); err == nil {
			music.Credits = set.Credits(music.Credits)
		}
	}
	var players []studio.PlayerFile
	if p.Players {
		players = studio.PlayerFiles(music, target)
	}
	if !p.Replace {
		var there []string
		for _, x := range players {
			if _, err := os.Lstat(x.File); err == nil {
				there = append(there, filepath.Base(x.File))
			}
		}
		if len(there) > 0 {
			s.answer(m.ID, object{"exist": there}, nil)
			return nil
		}
	}
	wish := engine.Wish{Tags: map[string]string{"title": music.Title, "comment": strings.Join(music.Credits, "\n")}}
	if p.Streaming {
		loudness := studio.Streaming
		wish.Loudness = &loudness
	}
	ctx, stop := context.WithCancel(context.Background())
	id := string(m.ID)
	s.stops[id] = stop
	go func() {
		said, err := render(ctx, music, folder, wish, target, players)
		s.do(func() {
			late := ctx.Err() != nil
			stop()
			delete(s.stops, id)
			switch {
			case err == nil: // also if it was cancelled too late
				s.answer(m.ID, object{"seconds": said.Seconds, "loudness": studio.Units(said.Loudness), "tooLoud": said.Held >= studio.Held, "players": len(players), "warnings": append(append([]string{}, music.Warnings...), said.Troubles...)}, nil)
			case late:
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
			default:
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
			}
		})
	}()
	return nil
}

func render(ctx context.Context, p *plan.Plan, folder string, wish engine.Wish, target string, players []studio.PlayerFile) (said engine.Message, err error) {
	if _, err = studio.Sounds(p, folder); err != nil {
		return said, err
	}
	studio.SetRoom(p, "")
	path, err := engine.Find()
	if err != nil {
		return said, err
	}
	e, err := engine.Start(path)
	if err != nil {
		return said, err
	}
	end := sync.OnceFunc(e.Stop)
	defer end()
	defer context.AfterFunc(ctx, end)()
	if err = e.Load(p); err != nil {
		return said, err
	}
	return studio.Render(e, wish, target, players, end)
}
