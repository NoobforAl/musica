package midi

import (
	"io"
	"math"
	"slices"
	"sort"

	gomidi "gitlab.com/gomidi/midi/v2"
	"gitlab.com/gomidi/midi/v2/smf"

	"musicalang/internal/plan"
	"musicalang/internal/timing"
)

// perQuarter is the number of ticks in a quarter note.
const perQuarter = 960

// tick converts from the exact position each time, so rounding never adds up.
func tick(at timing.Rat) int64 {
	return at.Times(4 * perQuarter * 2).Add(timing.R(1, 1)).Div(timing.R(2, 1)).Floor()
}

type event struct {
	at    int64
	order int // at the same tick: settings and the pedal going up, note ends, words and the pedal going down, note starts
	msg   smf.Message
}

// Write writes a plan as a standard MIDI file: one track for tempo and meter, then one for
// each player. It returns how many players had to share a channel with a different
// instrument, because MIDI has only 16.
func Write(w io.Writer, p *plan.Plan) (shared int, err error) {
	s := smf.NewSMF1()
	s.TimeFormat = smf.MetricTicks(perQuarter)

	head := []event{{0, 0, smf.MetaTrackSequenceName(p.Title)}}
	for _, c := range p.Credits {
		head = append(head, event{0, 0, smf.MetaText(c)})
	}
	for _, t := range p.Tempos {
		head = append(head, event{tick(t.At), 0, tempo(t.QPM)})
	}
	for i, m := range p.Measures {
		if i == 0 || m.Meter != p.Measures[i-1].Meter {
			head = append(head, event{tick(m.At), 0, smf.MetaTimeSig(uint8(m.Meter.Beats), uint8(m.Meter.Unit), 24, 8)})
		}
		if k := m.Key.Fifths; (i == 0 || m.Key != p.Measures[i-1].Key) && k >= -7 && k <= 7 {
			head = append(head, event{tick(m.At), 0, smf.MetaKey(0, !m.Key.Minor, uint8(max(k, -k)), k < 0)})
		}
	}
	end := tick(p.End)
	if err := s.Add(track(head, end)); err != nil {
		return 0, err
	}

	channels, shared := assign(p.Tracks)
	for i, t := range p.Tracks {
		if t.File != "" {
			continue // MIDI has no place for sound files
		}
		t = p.Whole(t)
		ch := channels[i]
		events := []event{
			{0, 0, smf.MetaTrackSequenceName(t.Name)},
			{0, 0, smf.MetaInstrument(t.Instrument)},
			{0, 0, smf.Message(gomidi.ProgramChange(ch, uint8(t.Program)))},
			{0, 0, smf.Message(gomidi.ControlChange(ch, 7, uint8(min(127, math.Round(100*math.Sqrt(t.Gain))))))},
			{0, 0, smf.Message(gomidi.ControlChange(ch, 10, uint8(math.Round(64+63*t.Pan))))},
		}
		events = append(events, moves(p, t.Fades, func(at timing.Flicks) smf.Message {
			gain := 1.0
			for _, f := range t.Fades {
				gain *= plan.Value(f, at, 1)
			}
			return smf.Message(gomidi.ControlChange(ch, 11, uint8(math.Round(127*math.Sqrt(gain)))))
		})...)
		events = append(events, moves(p, [][]plan.Point{t.Pans}, func(at timing.Flicks) smf.Message {
			pan := min(max(t.Pan+plan.Value(t.Pans, at, 0), -1), 1)
			return smf.Message(gomidi.ControlChange(ch, 10, uint8(math.Round(64+63*pan))))
		})...)
		for _, x := range t.Pedal {
			// Keys that go up just then have to end, so their ends stand between up and down.
			if down, up := tick(x.Down), tick(x.Up); down < up {
				events = append(events, event{down, 2, smf.Message(gomidi.ControlChange(ch, 64, 127))},
					event{up, 0, smf.Message(gomidi.ControlChange(ch, 64, 0))})
			}
		}
		last := map[int]int64{} // where each key was last struck
		for _, n := range p.Notes {
			at := tick(n.At)
			if n.Track != i {
				continue
			}
			if before, ok := last[n.Key]; ok && before == at {
				continue // closer together than MIDI can tell
			}
			last[n.Key] = at
			if n.Text != "" {
				events = append(events, event{at, 2, smf.MetaLyric(n.Text)})
			}
			events = append(events, event{at, 3, smf.Message(gomidi.NoteOn(ch, uint8(n.Key), uint8(n.Velocity)))},
				event{max(tick(n.Off), at+1), 1, smf.Message(gomidi.NoteOff(ch, uint8(n.Key)))})
		}
		if err := s.Add(track(events, end)); err != nil {
			return 0, err
		}
	}
	_, err = s.WriteTo(w)
	return shared, err
}

// moves writes gradual changes as small steps of a controller. say is the message for a time.
func moves(p *plan.Plan, curves [][]plan.Point, say func(timing.Flicks) smf.Message) (out []event) {
	const steps = 32
	var times []timing.Flicks
	for _, points := range curves {
		for i, b := range points {
			if i == 0 {
				times = append(times, 0, b.At)
				continue
			}
			for k := 1; k <= steps && points[i-1].Value != b.Value; k++ {
				times = append(times, points[i-1].At+timing.Flicks(float64(k)/steps*float64(b.At-points[i-1].At)))
			}
		}
	}
	slices.Sort(times)
	tempos := tempoMap(p)
	var last smf.Message
	for _, at := range slices.Compact(times) {
		msg := say(at)
		if slices.Equal(msg, last) {
			continue
		}
		last = msg
		when := tick(tempos.At(at))
		if n := len(out); n > 0 && out[n-1].at == when {
			out[n-1].msg = msg // closer together than MIDI can tell
			continue
		}
		out = append(out, event{when, 0, msg})
	}
	return out
}

// tempoMap finds the musical position of a time.
func tempoMap(p *plan.Plan) *timing.TempoMap {
	m := &timing.TempoMap{}
	for _, t := range p.Tempos {
		tempo := timing.R(int64(math.Round(t.QPM*1000)), 1000)
		m.Add(t.At, timing.Rat{}, tempo, tempo)
	}
	return m
}

// tempo writes a tempo. MIDI has no room for one below 3.6 quarter notes per minute.
func tempo(qpm float64) smf.Message { return smf.MetaTempo(max(qpm, 3.6)) }

func track(events []event, end int64) smf.Track {
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].at != events[j].at {
			return events[i].at < events[j].at
		}
		return events[i].order < events[j].order
	})
	var t smf.Track
	now := int64(0)
	for _, e := range events {
		t.Add(uint32(e.at-now), e.msg)
		now = e.at
	}
	t.Close(uint32(max(0, end-now)))
	return t
}

// assign gives each player a channel. Channel 10 (9 here) is only for drums.
func assign(tracks []plan.Track) (channels []uint8, shared int) {
	next := 0
	used := map[int]uint8{} // by program, for when the channels run out
	for _, t := range tracks {
		switch {
		case t.File != "": // it is left out, and needs no channel
			channels = append(channels, 0)
		case t.Drums:
			channels = append(channels, 9)
			continue
		case next < 15:
			ch := uint8(next)
			if ch >= 9 {
				ch++
			}
			next++
			channels = append(channels, ch)
			used[t.Program] = ch
		default:
			ch, ok := used[t.Program]
			if !ok {
				shared++
			}
			channels = append(channels, ch)
		}
	}
	return channels, shared
}
