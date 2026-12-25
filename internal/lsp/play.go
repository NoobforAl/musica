package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/plan"
	"musicalang/internal/sounds"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/timing"
)

// playing is the music that is heard now. There is one at a time.
type playing struct {
	engine *engine.Engine
	volume float64 // for the ears only, from 0 to 1
	uri    string
	turn   int           // counts requests, so that late answers of older ones are ignored
	gone   chan struct{} // closed when the server ends
}

// halt ends the engine and waits for it.
func (p *playing) halt() {
	p.turn++
	if p.engine != nil {
		p.engine.Close()
		p.engine = nil
	}
}

// playback tells the editor what is heard now.
type playback struct {
	URI     string     `json:"uri"`
	State   string     `json:"state"` // playing or stopped
	Title   string     `json:"title,omitempty"`
	Measure int        `json:"measure,omitempty"`
	In      float64    `json:"in,omitempty"` // how far into the measure, from 0 to 1
	Seconds float64    `json:"seconds"`
	Length  float64    `json:"length,omitempty"`
	Notes   []location `json:"notes,omitempty"` // that sound now
	Problem string     `json:"problem,omitempty"`
}

// play answers when the music starts. Loading the sounds takes a moment, so that happens
// beside the main loop.
func (s *server) play(f *file, m *message) error {
	var p struct {
		Position   position `json:"position"`
		FromCursor bool     `json:"fromCursor"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	c := s.check(f)
	if !c.Fine() {
		return refuse("There are mistakes in the music. They are underlined in the text.")
	}
	src := c.File.Source
	at := offset(src, p.Position)
	piece := s.namesOf(f).pieceAt(at)
	if c.Music.Main != nil && !p.FromCursor {
		piece = ""
	} else if c.Music.Main == nil && piece == "" && len(c.Music.Pieces) > 0 {
		piece = c.Music.Pieces[0].Name
	}
	music, err := studio.Plan(c.Music, f.name, piece)
	if err != nil {
		return refuse("%s", diag.Clean(err.Error()))
	}
	from := timing.Flicks(0)
	if p.FromCursor {
		from = startAt(music, src, src.Line(at))
	}
	s.stopMusic()
	turn, uri, version, folder := s.player.turn, f.uri, f.version, ""
	if f.saved {
		folder = folderOf(f.name)
	}
	volume := s.player.volume
	marks := newMarks(s, music, c.Music.Sources)
	go func() {
		missing, err := studio.Sounds(music, folder)
		var e *engine.Engine
		if err == nil {
			studio.SetRoom(music, "")
			e, err = begin(music, from, volume, !s.Silent)
		}
		s.do(func() {
			if err != nil {
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
				return
			}
			if s.player.turn != turn {
				go e.Close()
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
				return
			}
			s.player.engine, s.player.uri = e, uri
			if s.player.volume != volume { // changed while the sounds were loading
				e.Volume(s.player.volume)
			}
			answer := object{"title": music.Title, "length": music.Length.Seconds(), "version": version, "warnings": append([]string{}, music.Warnings...)}
			if len(missing.Files) > 0 {
				answer["missing"] = object{"instruments": missing.Instruments(), "size": studio.Megabytes(missing.Size)}
			}
			s.answer(m.ID, answer, nil)
			go s.follow(e, turn, marks)
		})
	}()
	return nil
}

func folderOf(name string) string {
	return name[:max(strings.LastIndex(name, "/"), 0)]
}

func begin(p *plan.Plan, from timing.Flicks, volume float64, speakers bool) (*engine.Engine, error) {
	path, err := engine.Find()
	if err != nil {
		return nil, err
	}
	e, err := engine.Start(path)
	if err != nil {
		return nil, err
	}
	e.Volume(volume)
	if err = e.Load(p); err == nil {
		err = e.Play(from, speakers)
	}
	if err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

// setVolume changes how loud the music is heard, now and later.
func (s *server) setVolume(v float64) {
	s.player.volume = min(max(v, 0), 1)
	if e := s.player.engine; e != nil {
		e.Volume(s.player.volume)
	}
}

// stopMusic ends the music, also when it is still loading.
func (s *server) stopMusic() {
	s.player.turn++
	if e := s.player.engine; e != nil {
		s.player.engine = nil
		go e.Close()
		s.notify("musica/playback", playback{URI: s.player.uri, State: "stopped"})
	}
}

// follow tells the editor where the music is, until it ends.
func (s *server) follow(e *engine.Engine, turn int, marks *marks) {
	for m := range e.Messages() {
		m, err := e.Check(m, true)
		s.do(func() {
			if s.player.turn != turn {
				return
			}
			if err == nil && m.Type == "trouble" {
				s.notify("window/showMessage", object{"type": 2, "message": diag.Clean(m.Text)})
				return
			}
			if err == nil && m.Type != "ended" {
				if now, changed := marks.at(m.At); changed {
					now.URI = s.player.uri
					s.notify("musica/playback", now)
				}
				return
			}
			s.ending(e, err)
		})
	}
	_, err := e.Check(engine.Message{}, false) // can take a moment, so the editor does not wait for it
	s.do(func() {
		if s.player.turn == turn && s.player.engine == e {
			s.ending(e, err)
		}
	})
}

func (s *server) ending(e *engine.Engine, err error) {
	s.player.turn++
	s.player.engine = nil
	go e.Close()
	last := playback{URI: s.player.uri, State: "stopped"}
	if err != nil {
		last.Problem = "The music stopped: " + diag.Clean(err.Error())
	}
	s.notify("musica/playback", last)
}

// startAt is the measure with the first note at or below a line.
func startAt(p *plan.Plan, src *source.File, line int) timing.Flicks {
	found, start := 0, timing.Flicks(0)
	for _, n := range p.Notes { // in order of time, so the first of a line wins
		if n.File == src.Name && n.Line >= line && (found == 0 || n.Line < found) {
			found, start = n.Line, n.Start
		}
	}
	from := timing.Flicks(0)
	for _, m := range p.Measures {
		if m.Start <= start {
			from = max(from, m.Start)
		}
	}
	return from
}

// marks finds the notes that sound at a time.
type marks struct {
	plan   *plan.Plan
	places map[source.Span]map[string]location // worked out before, by place and file
	long   timing.Flicks                       // the longest note
	last   string
}

func newMarks(s *server, p *plan.Plan, files map[string]*source.File) *marks {
	m := &marks{plan: p, places: map[source.Span]map[string]location{}}
	for _, n := range p.Notes {
		m.long = max(m.long, n.Length)
		src := files[n.File]
		if src == nil {
			continue
		}
		if m.places[n.Span] == nil {
			m.places[n.Span] = map[string]location{}
		}
		if _, ok := m.places[n.Span][n.File]; !ok {
			m.places[n.Span][n.File] = s.location(src, n.Span)
		}
	}
	return m
}

func (m *marks) at(now timing.Flicks) (playback, bool) {
	notes := m.plan.Notes
	first, _ := slices.BinarySearchFunc(notes, now-m.long, func(n plan.Note, t timing.Flicks) int { return int(max(min(n.Start-t, 1), -1)) })
	out := playback{State: "playing", Title: m.plan.Title, Seconds: now.Seconds(), Length: m.plan.Length.Seconds()}
	seen := map[location]bool{}
	for _, n := range notes[first:] {
		if n.Start > now {
			break
		}
		if l, ok := m.places[n.Span][n.File]; ok && now < n.Start+n.Length && !seen[l] {
			seen[l] = true
			out.Notes = append(out.Notes, l)
		}
	}
	var start timing.Flicks
	for i, x := range m.plan.Measures {
		if x.Start <= now {
			end := m.plan.Length
			if i+1 < len(m.plan.Measures) {
				end = m.plan.Measures[i+1].Start
			}
			out.Measure, start = x.Number, x.Start
			out.In = min(1, (now-x.Start).Seconds()/max((end-x.Start).Seconds(), 1e-9))
		}
	}
	// The same place in the text can sound several times in a measure, as in a pattern.
	struck := 0
	for _, n := range notes[first:] {
		if n.Start >= start && n.Start <= now {
			struck++
		}
	}
	key := string(encode([]any{out.Notes, out.Measure, int(out.Seconds), struck}))
	changed := key != m.last
	m.last = key
	return out, changed
}

// ---- Recorded sounds ----

// getSounds downloads the recordings that a piece needs. The editor can cancel it.
func (s *server) getSounds(f *file, m *message) error {
	c := s.check(f)
	if !c.Fine() {
		return refuse("There are mistakes in the music. They are underlined in the text.")
	}
	folder, err := sounds.Folder()
	if err != nil {
		return refuse("%s", err)
	}
	wanted, err := studio.Needed(c.Music, folder)
	if err != nil {
		return refuse("%s", err)
	}
	var steps []sounds.Step
	for _, name := range sortedKeys(wanted) {
		steps = append(steps, sounds.Step{Name: name, Files: wanted[name]})
	}
	s.download(m, func(context.Context) ([]sounds.Step, error) { return steps, nil }, func() object { return object{} })
	return nil
}

// download gets recordings while the editor goes on. The editor can cancel it. find says what
// to download, and may take long; the answer comes at the end.
func (s *server) download(m *message, find func(context.Context) ([]sounds.Step, error), answer func() object) {
	folder, err := sounds.Folder()
	if err != nil {
		s.answer(m.ID, nil, refuse("%s", err))
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	id := string(m.ID)
	s.stops[id] = stop
	go func() {
		catalog := sounds.Load()
		steps, err := find(ctx)
		var total, got, shown int64
		for _, x := range steps {
			total += sounds.Size(x.Files)
		}
		for _, x := range steps {
			if err != nil {
				break
			}
			err = catalog.Get(ctx, folder, x.Name, x.Files, func(size int64) {
				if got += size; got-shown > total/200 {
					shown = got
					s.notify("musica/download", object{"instrument": x.Name, "percent": 100 * got / max(total, 1)})
				}
			})
		}
		done := object{}
		if err == nil {
			done = answer()
		}
		s.do(func() {
			stop()
			delete(s.stops, id)
			switch {
			case err == nil:
				s.answer(m.ID, done, nil)
			case ctx.Err() != nil:
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
			default:
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
			}
		})
	}()
}

// instruments lists the recorded instruments, for a person who wants to choose some.
func (s *server) instruments() (any, error) {
	folder, err := sounds.Folder()
	if err != nil {
		return nil, refuse("%s", err)
	}
	catalog := sounds.Load()
	list := []object{}
	for _, name := range catalog.Names() {
		i := catalog.Instruments[name]
		one := func(large bool) {
			missing := sounds.Size(catalog.Lacks(folder, name, large))
			x := object{"name": name, "large": large, "ready": missing == 0, "from": catalog.Sources[i.Source].Name}
			if missing > 0 {
				x["size"] = studio.Megabytes(missing)
			}
			list = append(list, x)
		}
		one(false)
		if i.Large != nil {
			one(true)
		}
	}
	return object{"instruments": list, "present": studio.Megabytes(catalog.Present(folder))}, nil
}

// getInstruments downloads whole instruments.
func (s *server) getInstruments(m *message) error {
	var p struct {
		Names []string `json:"names"`
		Large []string `json:"large"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		return &problem{badParams, err.Error()}
	}
	folder, err := sounds.Folder()
	if err != nil {
		return refuse("%s", err)
	}
	catalog := sounds.Load()
	names, err := catalog.Find(p.Names)
	if err != nil {
		return refuse("%s", err)
	}
	large, err := catalog.Find(p.Large)
	if err != nil {
		return refuse("%s", err)
	}
	s.download(m, func(context.Context) (steps []sounds.Step, err error) {
		for _, list := range [][]string{names, large} {
			for _, name := range list {
				steps = append(steps, sounds.Step{Name: name, Files: catalog.Lacks(folder, name, len(steps) >= len(names))})
			}
		}
		return steps, errors.Join(catalog.Want(folder, names, false), catalog.Want(folder, large, true))
	}, func() object { return object{} })
	return nil
}

// updateInstruments checks all recordings that are there, and brings what is new or damaged.
func (s *server) updateInstruments(m *message) error {
	folder, err := sounds.Folder()
	if err != nil {
		return refuse("%s", err)
	}
	catalog := sounds.Load()
	changed := 0
	s.download(m, func(ctx context.Context) ([]sounds.Step, error) {
		damaged, err := catalog.Check(ctx, folder, func(int64) {})
		if err != nil {
			return nil, err
		}
		steps, err := catalog.Update(folder, damaged)
		changed = len(steps)
		return steps, err
	}, func() object { return object{"changed": changed} })
	return nil
}
