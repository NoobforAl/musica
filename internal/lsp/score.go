package lsp

import (
	"context"
	"encoding/json"
	"slices"

	"musicalang/internal/diag"
	"musicalang/internal/engrave"
	"musicalang/internal/export/musicxml"
	"musicalang/internal/hands"
	"musicalang/internal/ir"
	"musicalang/internal/studio"
)

// maxDrawn is how many pieces of one file are drawn.
const maxDrawn = 12

// playerName is one player to choose from.
type playerName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// soloists are the players of all pieces of a file, and the first of them. The same short name
// in two pieces counts once.
func soloists(music *ir.Music) (out []playerName, first string) {
	out = []playerName{}
	for i, piece := range music.Pieces {
		if i == maxDrawn {
			break
		}
		for _, p := range piece.Players {
			if slices.ContainsFunc(out, func(n playerName) bool { return n.ID == p.ID }) || p.Plays() == nil {
				continue
			}
			name := p.Label
			if name == "" {
				name = p.Instrument
			}
			out = append(out, playerName{p.ID, name})
		}
	}
	if len(out) > 0 {
		first = out[0].ID
	}
	return out, first
}

// score draws the pieces of a file as sheet music. Only the newest request for a file is
// drawn, because someone who types asks again and again.
func (s *server) score(f *file, m *message) error {
	var p struct {
		Print bool `json:"print"` // a page to print, in place of pictures for a panel
		Hand  bool `json:"hand"`  // as if someone wrote it with a pen
		// The player who is shown alone, with how the music is played. "" shows everyone.
		// Without this, a file for one player shows that one.
		Player *string `json:"player"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	c := s.check(f)
	if !c.Fine() {
		return refuse("There are mistakes in the music. They are underlined in the text.")
	}
	if len(c.Music.Pieces) == 0 {
		return refuse("There is no composition in this file, so there is no sheet music.")
	}
	o := engrave.Options{Options: musicxml.Options{Places: c.File.Source.Name}, Hand: p.Hand}
	if p.Print {
		o.Places = ""
	}
	names, alone := soloists(c.Music)
	switch {
	case p.Player != nil && (*p.Player == "" || slices.ContainsFunc(names, func(n playerName) bool { return n.ID == *p.Player })):
		alone = *p.Player
	case len(names) > 1:
		alone = ""
	}
	if alone != "" {
		o.Only, o.Hands = []string{alone}, true
	}
	var sheets []*engrave.Sheet
	parts := []*hands.Part{}
	notes := []string{}
	for i, x := range c.Music.Pieces {
		if i == maxDrawn {
			notes = append(notes, "Only the first pieces of this file are shown.")
			break
		}
		if len(x.Players) == 0 || alone != "" && x.Player(alone) == nil {
			continue
		}
		piece, err := studio.Score(c.Music, nil, x.Name, nil)
		if err == nil {
			var sheet *engrave.Sheet
			if sheet, err = engrave.Prepare(piece, o); err == nil {
				sheets = append(sheets, sheet)
				notes = append(notes, sheet.Notes...)
			}
		}
		if err == nil && alone != "" && !p.Print {
			var part *hands.Part
			if part, err = hands.Build(piece, alone, c.File.Source.Name); err == nil {
				parts = append(parts, part)
				notes = append(notes, part.Notes...)
			}
		}
		if err != nil {
			return refuse("%s", diag.Clean(err.Error()))
		}
	}
	job := "score " + f.uri
	if p.Print {
		job += " to print"
	}
	ctx, end := s.newest(m, job)
	version := f.version
	go func() {
		all := engrave.Score{Pages: []string{}, Hand: p.Hand}
		var err error
		for _, sheet := range sheets {
			var one *engrave.Score
			if one, err = sheet.Draw(ctx); err != nil {
				break
			}
			all.Pages = append(all.Pages, one.Pages...)
			if all.Title == "" {
				all.Title = one.Title
			}
		}
		s.do(func() {
			switch {
			case end():
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
			case err != nil:
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
			case p.Print:
				s.answer(m.ID, object{"page": all.Page(), "pages": all.Papers()}, nil)
			default:
				s.answer(m.ID, object{"pages": all.Pages, "notes": notes, "version": version, "players": names, "player": alone, "parts": parts}, nil)
			}
		})
	}()
	return nil
}

// newest starts work that takes a while. It stops older work with the same name, and the editor
// can cancel it. Call end in the main loop when it is done: it tells whether it was stopped.
func (s *server) newest(m *message, job string) (ctx context.Context, end func() (late bool)) {
	ctx, stop := context.WithCancel(context.Background())
	id := string(m.ID)
	if before := s.stops[job]; before != nil {
		before()
	}
	s.stops[id], s.stops[job] = stop, stop
	s.started++
	turn := s.started
	s.turns[job] = turn
	return ctx, func() bool {
		late := ctx.Err() != nil
		stop()
		delete(s.stops, id)
		if s.turns[job] == turn {
			delete(s.stops, job)
			delete(s.turns, job)
		}
		return late
	}
}
