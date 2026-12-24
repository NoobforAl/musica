package perform

import (
	"muselang/internal/ir"
	"muselang/internal/plan"
	"muselang/internal/timing"
)

const (
	knob = 12.0 // decibels at 100%
	// A new volume or side arrives within this time. At once would click.
	jump = timing.PerSecond / 50
)

// mix gives a track the sound of its player.
func mix(t *plan.Track, s ir.Sound) {
	t.Bass, t.Middle, t.Treble = knob*s.Bass, knob*s.Middle, knob*s.Treble
	t.Even, t.RoomName, t.Echo = s.Even, s.Room, 1
	if s.Echo != nil {
		t.Echo = *s.Echo
	}
}

// mixMore adds what play says about a whole piece.
func mixMore(t *plan.Track, s ir.Sound) {
	t.Bass += knob * s.Bass
	t.Middle += knob * s.Middle
	t.Treble += knob * s.Treble
	t.Even = 1 - (1-t.Even)*(1-s.Even)
	if s.Echo != nil {
		t.Echo *= *s.Echo
	}
	inherit(t, s.Room)
}

// inherit puts a player without a room of their own into one.
func inherit(t *plan.Track, room string) {
	if t.RoomName == "" {
		t.RoomName = room
	}
}

// changes writes how the volume or pan of a player, or of everyone, moves while the piece is
// played. It is empty if nothing changes.
func changes(p *ir.Piece, word, player string, usual float64, played []ir.Played, when func(ir.Rat) timing.Flicks) (out []plan.Point) {
	if !p.Changing(word, player) {
		return nil
	}
	add := func(at timing.Flicks, value float64) {
		if n := len(out); n > 0 {
			last := out[n-1]
			if at <= last.At && value != last.Value {
				at = last.At + jump
			}
			at = max(at, last.At)
			if n > 1 && last.Value == value && out[n-2].Value == value {
				out[n-1].At = at // nothing has changed for a while
				return
			}
		}
		out = append(out, plan.Point{At: at, Value: value})
	}
	for _, m := range played {
		w := p.Timeline.Measures[m.Measure]
		from, to := p.Mixed(word, player, w, usual)
		add(when(m.Start), from)
		add(when(m.Start.Add(w.Length)), to)
	}
	return out
}

// mixPiece gives the tracks of one piece the changes that it writes. when is the time of a
// played position.
func mixPiece(p *ir.Piece, tracks []plan.Track, players []*ir.Player, played []ir.Played, when func(ir.Rat) timing.Flicks) {
	all := changes(p, "volume", "", 1, played, when)
	for i := range tracks {
		t, x := &tracks[i], players[i]
		if all != nil {
			t.Fades = append(t.Fades, all)
		}
		volume, pan := volumeOf(x), panOf(x)
		if own := changes(p, "volume", x.ID, volume, played, when); own != nil {
			// The changes say how loud it is, in place of its usual volume.
			if volume > 0 {
				t.Gain /= volume
			}
			t.Fades = append(t.Fades, own)
		}
		t.Pans = changes(p, "pan", x.ID, pan, played, when)
		for k := range t.Pans {
			t.Pans[k].Value -= pan
		}
	}
}

// fade is the loudness between two times, with fades at the ends. Two that do not fit share
// the time.
func fade(from, to timing.Flicks, fadeIn, fadeOut ir.Rat) (out [][]plan.Point) {
	in, end := flicks(fadeIn), flicks(fadeOut)
	length := to - from
	if length <= 0 {
		return nil
	}
	if in+end > length {
		part := float64(length) / float64(in+end)
		in = timing.Flicks(float64(in) * part)
		end = min(timing.Flicks(float64(end)*part), length-in)
	}
	var points []plan.Point
	if in > 0 {
		points = append(points, plan.Point{At: from, Value: 0}, plan.Point{At: from + in, Value: 1})
	}
	if end > 0 {
		points = append(points, plan.Point{At: to - end, Value: 1}, plan.Point{At: to, Value: 0})
	}
	if points == nil {
		return nil
	}
	return [][]plan.Point{points}
}

func flicks(seconds ir.Rat) timing.Flicks {
	return timing.Flicks(seconds.Times(timing.PerSecond).Floor())
}
