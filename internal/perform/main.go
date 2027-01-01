package perform

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/plan"
)

// maxTracks is the most players that the engine takes.
const maxTracks = 256

// Main puts the pieces of main together. Each piece sounds as it does alone, apart from its
// start, tempo, loudness and side.
func Main(m *ir.Main, title string) (*plan.Plan, error) {
	l, problem := m.Layout()
	if problem != nil {
		return nil, fmt.Errorf("%s", problem.Message)
	}
	out := &plan.Plan{Version: plan.Version, Title: title, Length: l.End, End: l.EndAt, Tempos: l.Tempo.Steps(), Tracks: []plan.Track{}, Notes: []plan.Note{}}
	for i, b := range l.Bars {
		out.Measures = append(out.Measures, plan.Measure{Number: i + 1, Time: 1, At: b.At, Start: l.Tempo.Time(b.At), Meter: b.Meter, Key: b.Key})
	}
	out.RoomName = m.Room
	all := fade(0, l.End, m.FadeIn, m.FadeOut)
	var clips []int
	var err error
	for _, p := range l.Plays {
		first := len(out.Tracks)
		if p.Clip != "" {
			if first+len(out.Buses) >= maxTracks {
				return nil, fmt.Errorf("main needs more than %d players", maxTracks)
			}
			t := clip(out, p)
			clips = append(clips, first)
			// It has the echo of its own place already.
			mix(&t, p.Sound)
			if p.Echo == nil && p.Room == "" {
				t.Echo = 0
			}
			t.Gain, t.Pan = p.Volume, p.Pan
			t.Fades = append(fade(p.Start, p.End, p.FadeIn, p.FadeOut), all...)
			if t.Effects, err = effects(p.Effects, startsOf(p.Played), p.Time); err != nil {
				return nil, fmt.Errorf("%s: %w", t.Name, err)
			}
			out.Tracks = append(out.Tracks, t)
			continue
		}
		made, err := add(out, p.Piece, p.Played, func(n *plan.Note) bool {
			from, until, off := n.At, n.Until, n.Off
			n.Start = p.Time(from)
			end, keyed := p.Time(until), p.Time(off)
			n.At, n.Until, n.Off = p.At.Add(from), p.At.Add(until), p.At.Add(off)
			if p.Own != nil {
				n.At, n.Until, n.Off = l.Tempo.At(n.Start), l.Tempo.At(end), l.Tempo.At(keyed)
			}
			if p.Cut && end > p.End {
				end, n.Until = p.End, p.EndAt
			}
			if p.Cut && keyed > p.End {
				keyed, n.Off = p.End, p.EndAt
			}
			n.Length, n.Keyed = max(1, end-n.Start), max(1, keyed-n.Start)
			return n.Start < p.End
		})
		if err != nil {
			return nil, err
		}
		if p.Own != nil && !slices.Contains(out.Free, p.Name) {
			out.Free = append(out.Free, p.Name)
		}
		for _, list := range [][]plan.Track{out.Tracks[first:], out.Buses[made.bus:]} {
			for i := range list {
				if len(out.Tracks)-first == 1 {
					list[i].Name = p.Name
				} else {
					list[i].Name = p.Name + ", " + list[i].Name
				}
			}
		}
		strips := made.strips(out)
		mixPiece(p.Piece, strips, p.Played, p.Time)
		if err := addEffects(p.Piece, strips, p.Played, p.Time); err != nil {
			return nil, err
		}
		around := slices.Concat(fade(p.Start, p.End, p.FadeIn, p.FadeOut), all)
		bus := 0
		if len(p.Effects) > 0 {
			// Its players come together first. Each keeps their own room.
			if len(out.Tracks)+len(out.Buses) >= maxTracks {
				return nil, fmt.Errorf("main needs more than %d players", maxTracks)
			}
			x := plan.Track{Name: p.Name, Gain: p.Volume, Loud: level(voices(p.Piece)), Fades: around}
			if x.Effects, err = effects(p.Effects, startsOf(p.Played), p.Time); err != nil {
				return nil, fmt.Errorf("%s: %w", p.Name, err)
			}
			out.Buses = append(out.Buses, x)
			strips = made.strips(out) // the list of buses may have moved
			bus = len(out.Buses)
		}
		for _, s := range strips {
			t := s.track
			t.Bus = bus
			t.Pan = min(max(t.Pan+p.Pan, -1), 1)
			t.Fades = append(t.Fades, fade(p.Start, p.End, p.Piece.FadeIn, p.Piece.FadeOut)...)
			if bus == 0 {
				t.Gain *= p.Volume
				t.Fades = append(t.Fades, around...)
			}
			mixMore(t, p.Sound)
			if m.Room == "" {
				inherit(t, p.Piece.Room)
			}
		}
		for _, c := range credits(p.Piece) {
			if !slices.Contains(out.Credits, c) {
				out.Credits = append(out.Credits, c)
			}
		}
	}
	starts := []ir.Rat{}
	for _, b := range l.Bars {
		starts = append(starts, b.At)
	}
	if out.Effects, err = effects(m.Effects, starts, l.Tempo.Time); err != nil {
		return nil, fmt.Errorf("main: %w", err)
	}
	out.Gain = level(together(l.Plays))
	for _, i := range clips {
		out.Tracks[i].Gain /= out.Gain // a sound file is as loud as it was recorded
	}
	finish(out)
	return out, nil
}

// together is the most sounds that play at the same time.
func together(plays []*ir.Placed) int {
	most := 0
	for _, a := range plays {
		n := 0
		for _, b := range plays {
			if b.Start <= a.Start && (a.Start < b.End || a == b) {
				n += voices(b.Piece)
			}
		}
		most = max(most, n)
	}
	return most
}

// clip adds a sound file, once for each time it is played.
func clip(out *plan.Plan, p *ir.Placed) plan.Track {
	name := path.Base(p.Clip)
	t := plan.Track{Name: strings.TrimSuffix(name, path.Ext(name)), File: p.Clip, Gain: 1, Techniques: map[string]string{}}
	for _, m := range p.Played {
		start := p.Time(m.Start)
		end := min(p.Time(m.Start.Add(p.Piece.Timeline.Measures[m.Measure].Length)), p.End)
		if start < end {
			out.Clips = append(out.Clips, plan.Clip{Start: start, Length: end - start, Track: len(out.Tracks)})
		}
	}
	return t
}
