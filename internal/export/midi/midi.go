package midi

import (
	"io"
	"math"
	"sort"

	gomidi "gitlab.com/gomidi/midi/v2"
	"gitlab.com/gomidi/midi/v2/smf"

	"muselang/internal/plan"
	"muselang/internal/timing"
)

// perQuarter is the number of ticks in a quarter note.
const perQuarter = 960

// tick converts from the exact position each time, so rounding never adds up.
func tick(at timing.Rat) int64 {
	return at.Times(4 * perQuarter * 2).Add(timing.R(1, 1)).Div(timing.R(2, 1)).Floor()
}

type event struct {
	at    int64
	order int // at the same tick: settings, note ends, words, note starts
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
		ch := channels[i]
		events := []event{
			{0, 0, smf.MetaTrackSequenceName(t.Name)},
			{0, 0, smf.MetaInstrument(t.Instrument)},
			{0, 0, smf.Message(gomidi.ProgramChange(ch, uint8(t.Program)))},
			{0, 0, smf.Message(gomidi.ControlChange(ch, 7, uint8(min(127, math.Round(100*math.Sqrt(t.Gain))))))},
			{0, 0, smf.Message(gomidi.ControlChange(ch, 10, uint8(math.Round(64+63*t.Pan))))},
		}
		events = append(events, fades(ch, t.Fade, p)...)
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
				event{max(tick(n.Until), at+1), 1, smf.Message(gomidi.NoteOff(ch, uint8(n.Key)))})
		}
		if err := s.Add(track(events, end)); err != nil {
			return 0, err
		}
	}
	_, err = s.WriteTo(w)
	return shared, err
}

// fades writes a change of loudness as small steps of the expression controller.
func fades(ch uint8, points []plan.Point, p *plan.Plan) (out []event) {
	const steps = 32
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if a.Gain == b.Gain {
			continue
		}
		for k := range steps + 1 {
			part := float64(k) / steps
			at := a.At + timing.Flicks(part*float64(b.At-a.At))
			gain := a.Gain + part*(b.Gain-a.Gain)
			out = append(out, event{tick(position(p, at)), 0, smf.Message(gomidi.ControlChange(ch, 11, uint8(math.Round(127*math.Sqrt(gain)))))})
		}
	}
	return out
}

// position is the musical position of a time, worked out from the tempos.
func position(p *plan.Plan, at timing.Flicks) timing.Rat {
	var m timing.TempoMap
	for _, t := range p.Tempos {
		tempo := timing.R(int64(math.Round(t.QPM*1000)), 1000)
		m.Add(t.At, timing.Rat{}, tempo, tempo)
	}
	return m.At(at)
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
