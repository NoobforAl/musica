package perform

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"muselang/internal/ir"
	"muselang/internal/plan"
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
	for _, p := range l.Plays {
		first := len(out.Tracks)
		if p.Clip != "" {
			if first == maxTracks {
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
			out.Tracks = append(out.Tracks, t)
			continue
		}
		players, err := add(out, p.Piece, p.Played, func(n *plan.Note) bool {
			from, until := n.At, n.Until
			n.Start = p.Time(from)
			end := p.Time(until)
			n.At, n.Until = p.At.Add(from), p.At.Add(until)
			if p.Own != nil {
				n.At, n.Until = l.Tempo.At(n.Start), l.Tempo.At(end)
			}
			if p.Cut && end > p.End {
				end, n.Until = p.End, p.EndAt
			}
			n.Length = max(1, end-n.Start)
			return n.Start < p.End
		})
		if err != nil {
			return nil, err
		}
		if p.Own != nil && !slices.Contains(out.Free, p.Name) {
			out.Free = append(out.Free, p.Name)
		}
		tracks := out.Tracks[first:]
		mixPiece(p.Piece, tracks, players, p.Played, p.Time)
		for i := range tracks {
			t := &tracks[i]
			if len(tracks) == 1 {
				t.Name = p.Name
			} else {
				t.Name = p.Name + ", " + t.Name
			}
			t.Gain *= p.Volume
			t.Pan = min(max(t.Pan+p.Pan, -1), 1)
			t.Fades = append(t.Fades, fade(p.Start, p.End, p.Piece.FadeIn, p.Piece.FadeOut)...)
			t.Fades = append(append(t.Fades, fade(p.Start, p.End, p.FadeIn, p.FadeOut)...), all...)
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
