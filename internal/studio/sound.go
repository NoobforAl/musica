package studio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"musicalang/internal/diag"
	"musicalang/internal/engine"
	"musicalang/internal/ir"
	"musicalang/internal/listening"
	"musicalang/internal/plan"
	"musicalang/internal/project"
	"musicalang/internal/timing"
)

const (
	soundRate = 32_000      // samples in a second: enough for everything up to 16,000 Hz
	mostSound = 2_000 << 20 // bytes of all players together, for a short time on the disk
	fading    = 60          // seconds: the engine lets echoes ring no longer than this
)

// ErrLong is for pieces whose sound would fill the disk.
var ErrLong = errors.New("the piece is too long, or has too many players, for the sound check")

// Listen plays a piece without speakers, and checks its sound. The plan needs its sounds and
// its room. piece is the name of the piece, or empty for main. simple names the instruments that
// have no recordings here.
func Listen(ctx context.Context, e *engine.Engine, p *plan.Plan, music *ir.Music, piece, simple string, set *project.Project, to *diag.List) (r *listening.Report, err error) {
	players := map[string]bool{}
	for _, t := range p.Tracks {
		players[p.Heard(t)] = true
	}
	if float64(len(players))*(p.Length.Seconds()+fading)*soundRate*8 > mostSound {
		return nil, ErrLong
	}
	folder, err := os.MkdirTemp("", "musica-sound-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if left := removeSlowly(folder); left != nil && r != nil {
			r.Limits = append(r.Limits, "Temporary files could not be removed. You can delete this folder: "+folder)
		}
	}()
	list := PlayerFiles(p, filepath.Join(folder, "all.wav"))
	wish := engine.Wish{Rate: soundRate, Players: map[string]string{}}
	for i := range list {
		list[i].File = filepath.Join(folder, fmt.Sprintf("%d.wav", i)) // names of players can be long
		wish.Players[list[i].Player] = list[i].File
	}
	if err := e.Load(p); err != nil {
		return nil, err
	}
	ended := make(chan bool)
	stop := context.AfterFunc(ctx, func() { // the engine cannot stop in the middle of a file
		e.Stop()
		close(ended)
	})
	said, err := e.Render(wish)
	if !stop() {
		<-ended
		return nil, ctx.Err()
	}
	if err != nil {
		e.Stop() // its unfinished files can be removed only when it is gone
		return nil, err
	}
	in := listening.Input{Plan: p, Held: said.Held, Loudness: said.Loudness, Loudest: said.Loudest, Accepted: accepted(music, piece)}
	for _, x := range list {
		f, err := os.Open(x.File)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		in.Players = append(in.Players, listening.Player{Name: x.Player, Sound: f})
	}
	if r, err = listening.Check(ctx, in); err != nil {
		return nil, err
	}
	if simple != "" {
		r.Limits = append(r.Limits, "Judged with the simple built-in sounds of "+simple+". With recorded sounds the result can be different.")
	}
	r.Limits = append(r.Limits, said.Troubles...)
	r.Findings = tell(r.Findings, titleIn(music, r.Piece), set, music.Sources, to)
	return r, nil
}

// removeSlowly removes a folder. On Windows another program, such as a virus scanner, can still
// be reading a new file for a moment.
func removeSlowly(folder string) (err error) {
	for wait := 20 * time.Millisecond; wait < 3*time.Second; wait *= 2 {
		if err = os.RemoveAll(folder); err == nil {
			return nil
		}
		time.Sleep(wait)
	}
	return err
}

// titleIn is the name of a piece, if the file has several.
func titleIn(music *ir.Music, name string) string {
	if music.Main == nil && len(music.Pieces) > 1 {
		return name
	}
	return ""
}

// accepted finds the times in which the composer accepted a rule.
func accepted(music *ir.Music, piece string) func(code string, at timing.Flicks) bool {
	type stretch struct{ from, to timing.Flicks }
	times := map[string][]stretch{}
	add := func(p *ir.Piece, played []ir.Played, time func(ir.Rat) timing.Flicks) {
		if len(p.Allows) == 0 {
			return
		}
		for _, m := range played {
			for _, a := range p.Allows {
				if a.Measure == m.Measure {
					end := m.Start.Add(p.Timeline.Measures[m.Measure].Length)
					times[a.Code] = append(times[a.Code], stretch{time(m.Start), time(end)})
				}
			}
		}
	}
	if music.Main != nil && piece == "" {
		if l, problem := music.Main.Layout(); problem == nil {
			for _, x := range l.Plays {
				if x.Clip == "" {
					add(x.Piece, x.Played, x.Time)
				}
			}
		}
	} else if p, err := choose(music, piece); err == nil {
		if played, ok := p.Timeline.Play(); ok {
			tempo := p.Timeline.TempoMap(played)
			if p.Breathes() {
				tempo = p.Breathing(played)
			}
			add(p, played, tempo.Time)
		}
	}
	return func(code string, at timing.Flicks) bool {
		for _, x := range times[code] {
			if at >= x.from && at < x.to {
				return true
			}
		}
		return false
	}
}
