package perform

import (
	"fmt"
	"slices"

	"muselang/internal/ir"
	"muselang/internal/plan"
	"muselang/internal/timing"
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
	for _, p := range l.Plays {
		first := len(out.Tracks)
		err := add(out, p.Piece, p.Played, func(n *plan.Note) bool {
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
		if len(out.Tracks) > maxTracks {
			return nil, fmt.Errorf("main has more than %d players", maxTracks)
		}
		if p.Own != nil && !slices.Contains(out.Free, p.Name) {
			out.Free = append(out.Free, p.Name)
		}
		tracks := out.Tracks[first:]
		for i := range tracks {
			t := &tracks[i]
			if len(tracks) == 1 {
				t.Name = p.Name
			} else {
				t.Name = p.Name + ", " + t.Name
			}
			t.Gain *= p.Volume
			t.Pan = min(max(t.Pan+p.Pan, -1), 1)
			t.Fade = fade(p)
		}
		for _, c := range credits(p.Piece) {
			if !slices.Contains(out.Credits, c) {
				out.Credits = append(out.Credits, c)
			}
		}
	}
	out.Gain = level(together(l.Plays))
	finish(out)
	return out, nil
}

// together is the most players that play at the same time.
func together(plays []*ir.Placed) int {
	most := 0
	for _, a := range plays {
		n := 0
		for _, b := range plays {
			if b.Start <= a.Start && (a.Start < b.End || a == b) {
				n += len(b.Piece.Players)
			}
		}
		most = max(most, n)
	}
	return most
}

// fade is the loudness of a play over time. Two fades that do not fit share the time.
func fade(p *ir.Placed) []plan.Point {
	in, out := flicks(p.FadeIn), flicks(p.FadeOut)
	length := p.End - p.Start
	if in == 0 && out == 0 || length <= 0 {
		return nil
	}
	if in+out > length {
		part := float64(length) / float64(in+out)
		in = timing.Flicks(float64(in) * part)
		out = min(timing.Flicks(float64(out)*part), length-in)
	}
	var points []plan.Point
	if in > 0 {
		points = append(points, plan.Point{At: p.Start, Gain: 0}, plan.Point{At: p.Start + in, Gain: 1})
	}
	if out > 0 {
		points = append(points, plan.Point{At: p.End - out, Gain: 1}, plan.Point{At: p.End, Gain: 0})
	}
	return points
}

func flicks(seconds ir.Rat) timing.Flicks {
	return timing.Flicks(seconds.Times(timing.PerSecond).Floor())
}
