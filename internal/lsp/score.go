package lsp

import (
	"context"
	"encoding/json"

	"muselang/internal/diag"
	"muselang/internal/engrave"
	"muselang/internal/export/musicxml"
	"muselang/internal/studio"
)

// maxDrawn is how many pieces of one file are drawn.
const maxDrawn = 12

// score draws the pieces of a file as sheet music. Only the newest request for a file is
// drawn, because someone who types asks again and again.
func (s *server) score(f *file, m *message) error {
	var p struct {
		Print bool `json:"print"` // a page to print, in place of pictures for a panel
		Hand  bool `json:"hand"`  // as if someone wrote it with a pen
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
	o := engrave.Options{Options: musicxml.Options{Places: c.File.Source.Name}, Narrow: true, Hand: p.Hand}
	if p.Print {
		o.Places, o.Sheets = "", true // the same lines as in the panel
	}
	var sheets []*engrave.Sheet
	notes := []string{}
	for i, x := range c.Music.Pieces {
		if i == maxDrawn {
			notes = append(notes, "Only the first pieces of this file are shown.")
			break
		}
		if len(x.Players) == 0 {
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
		if err != nil {
			return refuse("%s", diag.Clean(err.Error()))
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	id, job := string(m.ID), "score "+f.uri
	if p.Print {
		job += " to print"
	}
	if before := s.stops[job]; before != nil {
		before()
	}
	s.stops[id], s.stops[job] = stop, stop
	s.drawn++
	turn := s.drawn
	s.turns[job] = turn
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
			late := ctx.Err() != nil
			stop()
			delete(s.stops, id)
			if s.turns[job] == turn {
				delete(s.stops, job)
				delete(s.turns, job)
			}
			switch {
			case late:
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
			case err != nil:
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
			case p.Print:
				s.answer(m.ID, object{"page": all.Page(), "pages": all.Papers()}, nil)
			default:
				s.answer(m.ID, object{"pages": all.Pages, "notes": notes, "version": version}, nil)
			}
		})
	}()
	return nil
}
