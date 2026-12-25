package perform

import (
	"fmt"
	"maps"
	"math"

	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/sound"
	"musicalang/internal/timing"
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
	for word, points := range t.Changes {
		for i := range points {
			v := &points[i].Value
			switch word {
			case "bass":
				*v += knob * s.Bass
			case "middle":
				*v += knob * s.Middle
			case "treble":
				*v += knob * s.Treble
			case "even":
				*v = 1 - (1-*v)*(1-s.Even)
			case "echo":
				if s.Echo != nil {
					*v *= *s.Echo
				}
			}
		}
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
func mixPiece(p *ir.Piece, strips []strip, played []ir.Played, when func(ir.Rat) timing.Flicks) {
	all := changes(p, "volume", "", 1, played, when)
	for _, s := range strips {
		t, x := s.track, s.player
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

// strip is what one player sounds like as a whole: a track, or a bus with all their tracks.
type strip struct {
	track  *plan.Track
	player *ir.Player
}

// strips lists what goes into the whole, from a track and a bus on.
func (m made) strips(out *plan.Plan) (all []strip) {
	for i := range out.Tracks[m.track:] {
		if t := &out.Tracks[m.track+i]; t.Bus == 0 {
			all = append(all, strip{t, m.players[i]})
		}
	}
	for i, x := range m.own {
		all = append(all, strip{&out.Buses[m.bus+i], x})
	}
	return all
}

// alone is how much louder a single player is played, so that effects hear them like that.
var alone = level(1)

// addBus joins the tracks of a player who has effects, from one on. Volume, side and room come
// after the effects.
func addBus(out *plan.Plan, x *ir.Player, first int) {
	out.Buses = append(out.Buses, plan.Track{Name: out.Tracks[first].Name, Gain: volumeOf(x), Pan: panOf(x), Loud: alone})
	b := &out.Buses[len(out.Buses)-1]
	mix(b, x.Sound)
	for i := range out.Tracks[first:] {
		t := &out.Tracks[first+i]
		if b.Gain > 0 {
			t.Gain /= b.Gain
		} else {
			t.Gain = 0 // nobody hears it
		}
		t.Pan, t.Bass, t.Middle, t.Treble, t.Even, t.Echo, t.RoomName = 0, 0, 0, 0, 0, 0, ""
		t.Bus = len(out.Buses)
	}
}

// effects gives effects their place in time. A delay that is a note follows the tempo: its
// seconds are counted again at each of the starts, which are those of the measures.
func effects(list []sound.Effect, starts []ir.Rat, when func(ir.Rat) timing.Flicks) (out []plan.Effect, err error) {
	for _, e := range list {
		x := plan.Effect{Kind: e.Kind, Values: maps.Clone(e.Values), Plugin: plan.NewPlugin(e.Plugin)}
		if e.Length.Sign() > 0 {
			var points []plan.Point
			for _, at := range starts {
				from := when(at)
				value := float64(when(at.Add(e.Length))-from) / float64(timing.PerSecond)
				if value > sound.LongestDelay {
					return nil, fmt.Errorf("a delay of this note lasts longer than %d seconds at this tempo. Choose a shorter one", sound.LongestDelay)
				}
				if n := len(points); n == 0 || math.Abs(points[n-1].Value-value) > 1e-6 {
					if n > 0 { // it changes at once
						points = append(points, plan.Point{At: max(points[n-1].At, from-1), Value: points[n-1].Value})
					}
					points = append(points, plan.Point{At: from, Value: value})
				}
			}
			if len(points) == 0 {
				points = []plan.Point{{Value: 0.5}}
			}
			x.Values["seconds"] = points[0].Value
			if len(points) > 1 {
				x.Changes = map[string][]plan.Point{"seconds": points}
			}
		}
		out = append(out, x)
	}
	return out, nil
}

// startsOf are the places where the measures of a piece begin.
func startsOf(played []ir.Played) (out []ir.Rat) {
	for _, m := range played {
		out = append(out, m.Start)
	}
	return out
}

// addEffects gives the players their effects, and everything about their sound that changes
// during the piece.
func addEffects(p *ir.Piece, strips []strip, played []ir.Played, when func(ir.Rat) timing.Flicks) error {
	for _, s := range strips {
		var err error
		if s.track.Effects, err = effects(s.player.Effects, startsOf(played), when); err != nil {
			return fmt.Errorf("%s: %w", s.track.Name, err)
		}
		for i, e := range s.track.Effects {
			for name, usual := range e.Values {
				if points := changes(p, ir.EffectWord(i, name), s.player.ID, usual, played, when); points != nil {
					if e.Changes == nil {
						e.Changes = map[string][]plan.Point{}
						s.track.Effects[i].Changes = e.Changes
					}
					e.Changes[name] = points
				}
			}
		}
		for i, e := range s.track.Effects {
			if e.Plugin == nil {
				continue
			}
			for k := range e.Plugin.Params {
				x := &e.Plugin.Params[k]
				x.Changes = changes(p, ir.EffectWord(i, sound.Set(k)), s.player.ID, x.Value, played, when)
			}
		}
		t := s.track
		for _, x := range []struct {
			word, name string
			usual, by  float64
		}{
			{"bass", "bass", t.Bass, knob}, {"middle", "middle", t.Middle, knob}, {"treble", "treble", t.Treble, knob},
			{"even", "even", t.Even, 1}, {"room", "echo", t.Echo, 1},
		} {
			points := changes(p, x.word, s.player.ID, x.usual/x.by, played, when)
			if points == nil {
				continue
			}
			for i := range points {
				points[i].Value *= x.by
			}
			if t.Changes == nil {
				t.Changes = map[string][]plan.Point{}
			}
			t.Changes[x.name] = points
		}
	}
	return nil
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
