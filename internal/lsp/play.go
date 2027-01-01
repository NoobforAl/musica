package lsp

import (
	"encoding/json"
	"slices"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/plan"
	"musicalang/internal/source"
	"musicalang/internal/studio"
	"musicalang/internal/timing"
)

// playing is the music that is heard now. There is one at a time.
type playing struct {
	engine *engine.Engine
	volume float64 // for the ears only, from 0 to 1
	uri    string
	length timing.Flicks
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
		Piece      string   `json:"piece"`   // only this one
		Pattern    string   `json:"pattern"` // or only this one
		Seconds    float64  `json:"seconds"` // begin here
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
	if p.Pattern != "" {
		if c = s.patternAlone(f, c, p.Pattern); c == nil {
			return refuse("Musica does not know how to play %s alone. Use it once in a composition, then try again.", p.Pattern)
		}
		piece = ""
	} else if p.Piece != "" {
		piece = p.Piece
	} else if c.Music.Main != nil && !p.FromCursor {
		piece = ""
	} else if c.Music.Main == nil && piece == "" && len(c.Music.Pieces) > 0 {
		piece = c.Music.Pieces[0].Name
	}
	music, err := studio.Plan(c.Music, f.name, piece)
	if err != nil {
		return refuse("%s", diag.Clean(err.Error()))
	}
	from := flicks(p.Seconds, music.Length)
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
			if s.player.turn != turn { // also if it failed: the user hears something else by now
				if e != nil {
					go e.Close()
				}
				s.answer(m.ID, nil, &problem{cancelled, "stopped"})
				return
			}
			if err != nil {
				s.answer(m.ID, nil, refuse("%s", diag.Clean(err.Error())))
				return
			}
			s.player.engine, s.player.uri, s.player.length = e, uri, music.Length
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

// seek goes to another time in the music that is heard now.
func (s *server) seek(seconds float64) {
	if e := s.player.engine; e != nil {
		e.Seek(flicks(seconds, s.player.length))
	}
}

// flicks is a time that lies inside the music.
func flicks(seconds float64, length timing.Flicks) timing.Flicks {
	return timing.Flicks(min(max(seconds/max(length.Seconds(), 1e-9), 0), 1) * float64(length))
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
		if l, ok := m.places[n.Span][n.File]; ok && now < n.Start+n.Keyed && !seen[l] {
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
