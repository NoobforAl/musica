package perform

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// maxNotes is the most notes a plan may have, after tremolos and repeats.
const maxNotes = 1_000_000

// Piece turns written music into timed notes, the way a careful but plain player would:
// tempo, loudness, ties, repeats and marks. Expression comes only with a feel: see feel.go.
func Piece(p *ir.Piece) (*plan.Plan, error) {
	played, ok := p.Timeline.Play()
	if !ok {
		return nil, fmt.Errorf("%s plays too many measures", p.Name)
	}
	tempo := p.Timeline.TempoMap(played)
	if p.Breathes() {
		tempo = p.Breathing(played)
	}
	out := &plan.Plan{Version: plan.Version, Gain: level(voices(p)), Title: strings.Trim(p.Name, `"`), Tempos: tempo.Steps(), Tracks: []plan.Track{}, Notes: []plan.Note{}}
	out.Credits = credits(p)
	times := map[int]int{}
	for _, m := range played {
		w := p.Timeline.Measures[m.Measure]
		times[m.Measure]++
		out.Measures = append(out.Measures, plan.Measure{
			Number: w.Number, Time: times[m.Measure], At: m.Start, Start: tempo.Time(m.Start), Meter: w.Meter, Key: p.Timeline.KeyAt(w.Start),
		})
		out.End = m.Start.Add(w.Length)
	}
	out.Length = tempo.Time(out.End)
	made, err := add(out, p, played, func(n *plan.Note) bool {
		n.Start = tempo.Time(n.At)
		n.Length = max(1, tempo.Time(n.Until)-n.Start)
		n.Keyed = max(1, tempo.Time(n.Off)-n.Start)
		return true
	})
	if err != nil {
		return nil, err
	}
	out.RoomName = p.Room
	strips := made.strips(out)
	mixPiece(p, strips, played, tempo.Time)
	if err := addEffects(p, strips, played, tempo.Time); err != nil {
		return nil, err
	}
	for _, s := range strips {
		s.track.Fades = append(s.track.Fades, fade(0, out.Length, p.FadeIn, p.FadeOut)...)
	}
	finish(out)
	return out, nil
}

func credits(p *ir.Piece) (out []string) {
	for _, c := range p.Credits {
		out = append(out, c.Role+": "+c.Text)
	}
	return out
}

// add appends the players of a piece and their notes. place gives each note its time, or
// reports false to leave it out.
func add(out *plan.Plan, p *ir.Piece, played []ir.Played, place func(*plan.Note) bool) (m made, err error) {
	m.track, m.bus = len(out.Tracks), len(out.Buses)
	pressed := 0 // in the whole plan, also by the pieces before this one
	for _, t := range out.Tracks {
		pressed += len(t.Pedal)
	}
	f := newFeel(p)
	for _, x := range p.Players {
		pedal, err := presses(p, x, played, f)
		if err != nil {
			return m, err
		}
		notes, err := player(p, x, played, f, pedal)
		if err != nil {
			return m, err
		}
		first := len(out.Tracks)
		inst := x.Plays()
		if inst == nil {
			inst = &instrument.Instrument{Name: x.Instrument, Tone: "struck", Midi: 1}
		}
		needs := len(inst.Parts())
		if len(x.Effects) > 0 {
			needs++ // a bus
		}
		if len(out.Tracks)+len(out.Buses)+needs > maxTracks {
			return m, fmt.Errorf("%s needs more than %d players", p.Name, maxTracks)
		}
		for _, sound := range inst.Parts() {
			octave := sound.Octave
			if sound != inst {
				octave += inst.Octave
			}
			for _, n := range notes {
				n.Track = len(out.Tracks)
				n.Key += 12 * octave
				if n.Key >= 0 && n.Key <= 127 && loudEnough(sound, n.Velocity) && place(&n) {
					out.Notes = append(out.Notes, n)
				}
			}
			t := track(x, inst, sound)
			for _, x := range pedal {
				if n := (plan.Note{At: x.Down, Until: x.Up, Off: x.Up}); place(&n) {
					t.Pedal = append(t.Pedal, plan.Press{Down: n.At, Up: n.Until})
					if sound.Hums() {
						t.Pedals = append(t.Pedals, foot(t.Pedals, n.Start, n.Length))
					}
				}
			}
			if pressed += len(pedal); pressed > maxNotes {
				return m, fmt.Errorf("%s has more than %d words for the pedal, repeats included", p.Name, maxNotes)
			}
			out.Tracks = append(out.Tracks, t)
			m.players = append(m.players, x)
			if len(out.Notes) > maxNotes {
				return m, fmt.Errorf("%s plays more than %d notes", p.Name, maxNotes)
			}
		}
		if len(x.Effects) > 0 {
			addBus(out, x, first)
			m.own = append(m.own, x)
		}
	}
	return m, nil
}

// made says which tracks and buses belong to a piece, and to whom.
type made struct {
	track, bus   int          // the first ones
	players, own []*ir.Player // of each track, and of each bus
}

func finish(out *plan.Plan) {
	sort.SliceStable(out.Notes, func(i, j int) bool { return out.Notes[i].Start < out.Notes[j].Start })
}

// level leaves room for many sounds, and lets a few be heard well.
func level(sounds int) float64 { return 2.5 / math.Sqrt(float64(max(sounds, 1))) }

// voices is how many sounds play together: one for each player, or for each layer.
func voices(p *ir.Piece) (n int) {
	for _, x := range p.Players {
		if i := x.Plays(); i != nil {
			n += len(i.Parts())
		} else {
			n++
		}
	}
	return n
}

// loudEnough reports whether a layer sounds at this strength. The border between two words
// lies halfway between them.
func loudEnough(l *instrument.Instrument, velocity int) bool {
	border := func(softer string) int {
		k := instrument.Louder(softer)
		return (strengths[k] + strengths[k+1] + 1) / 2
	}
	if k := instrument.Louder(l.Softest); k > 0 && velocity < border(words[k-1]) {
		return false
	}
	return l.Loudest == "" || l.Loudest == words[len(words)-1] || velocity < border(l.Loudest)
}

func track(x *ir.Player, inst, sound *instrument.Instrument) plan.Track {
	t := plan.Track{
		Name: x.Label, Instrument: sound.Recorded, Synth: sound.Tone, Design: sound.Synth, Plugin: plan.NewPlugin(sound.Plugin), Program: sound.Midi - 1, Drums: sound.Unpitched(), Gain: 1,
		Own: sound.File, Techniques: map[string]string{},
	}
	if t.Instrument == "" {
		t.Instrument = sound.Name
	}
	for mark, file := range sound.Techniques {
		t.Techniques[style(map[string]bool{mark: true})] = file
	}
	if t.Name == "" {
		t.Name = x.ID
	}
	t.Gain, t.Pan = volumeOf(x), panOf(x)
	mix(&t, x.Sound)
	if sound.Volume > 0 {
		t.Gain *= sound.Volume
	}
	if inst != sound && inst.Volume > 0 {
		t.Gain *= inst.Volume
	}
	return t
}

// volumeOf is the volume that a player has from the start; 1 changes nothing.
func volumeOf(x *ir.Player) float64 {
	if v, err := strconv.ParseFloat(x.Volume, 64); err == nil {
		return min(v, 100) / 100
	}
	return 1
}

// panOf is the side that a player has from the start: -1 is left, 1 is right.
func panOf(x *ir.Player) float64 {
	side, amount, _ := strings.Cut(x.Pan, " ")
	pan, err := strconv.ParseFloat(amount, 64)
	if err != nil {
		pan = 50 // just "left"
	}
	switch side {
	case "left":
		return -min(pan, 100) / 100
	case "right":
		return min(pan, 100) / 100
	}
	return 0
}

// sounding is a note that may still grow through ties.
type sounding struct {
	plan.Note
	note *ir.Note
	key  theory.Key
	sung bool // starts a syllable
	held bool // the next note goes on with the same syllable
	i    int  // place in its chord, from the lowest string or key as written
	of   int

	written ir.Rat // where it starts in the source
	ties    bool   // its tie has not found a note yet
}

func player(p *ir.Piece, x *ir.Player, played []ir.Played, f *feel, pedal []plan.Press) ([]plan.Note, error) {
	// Sort what is written into measures once. Repeats then read it again without searching.
	measures := p.Timeline.Measures
	written := make([][]ir.Event, len(measures))
	p.Events(x.ID, timing.Rat{}, p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			i := sort.Search(len(measures), func(i int) bool { return e.At.Less(measures[i].Start) }) - 1
			written[i] = append(written[i], e)
		}
		return true
	})
	loud := ir.ByLine(p, x.ID, func(line int) louds { return loudness(p, x.ID, line) })
	type place struct{ voice, key int }
	tied := map[place]int{} // sounds that go on, by place in the list
	var sounds []sounding
	sings := map[int]int{} // the last sung note of each voice, by place in the list
	for _, m := range played {
		w := measures[m.Measure]
		key := p.Timeline.KeyAt(w.Start)
		for _, e := range written[m.Measure] {
			at := m.Start.Add(e.At.Sub(w.Start))
			end := at.Add(e.Length).Add(f.swung(e.At.Add(e.Length)))
			at = at.Add(f.swung(e.At))
			keys := pitches(e.Note)
			for i, k := range keys {
				here := place{e.Voice, k}
				if s, ok := tied[here]; ok && sounds[s].Until.Cmp(at) == 0 {
					sounds[s].Until, sounds[s].ties = end, e.Note.Tie
					if !e.Note.Tie {
						delete(tied, here)
					}
					continue
				}
				n := plan.Note{Key: k, Velocity: loud(e.Line).velocity(e), Line: e.Note.Origin.Line, File: e.Note.Origin.File, Span: e.Note.Origin.Span, At: at, Until: end}
				if i == 0 {
					n.Text = text(e)
				}
				if e.Note.Tie {
					tied[here] = len(sounds)
				}
				if e.Syllable != nil {
					if last, ok := sings[e.Voice]; ok && e.Syllable.Kind == "hold" && sounds[last].Until.Cmp(at) == 0 {
						sounds[last].held = true
					}
					sings[e.Voice] = len(sounds)
				}
				sounds = append(sounds, sounding{Note: n, note: x.Played(e.Note), key: key, sung: e.Syllable != nil, i: i, of: len(keys), written: e.At, ties: e.Note.Tie})
			}
			if len(sounds) > maxNotes {
				return nil, fmt.Errorf("%s plays more than %d notes", p.Name, maxNotes)
			}
		}
	}
	sounds = across(sounds)
	f.play(x, sounds)
	var out []plan.Note
	for _, s := range sounds {
		out = append(out, s.marked()...)
		if len(out) > maxNotes {
			return nil, fmt.Errorf("%s plays more than %d notes", p.Name, maxNotes)
		}
	}
	return single(ring(out, pedal)), nil
}

// across joins ties that lead into another line: to the same key, where the sound ends.
func across(sounds []sounding) []sounding {
	type place struct {
		at  ir.Rat
		key int
	}
	starts := map[place][]int{}
	for _, s := range sounds {
		if s.ties {
			starts[place{s.Until, s.Key}] = nil
		}
	}
	if len(starts) == 0 {
		return sounds
	}
	for i, s := range sounds {
		starts[place{s.At, s.Key}] = append(starts[place{s.At, s.Key}], i)
	}
	gone := map[int]bool{}
	for i := range sounds {
		for s := &sounds[i]; s.ties && !gone[i]; {
			here := place{s.Until, s.Key}
			list := starts[here]
			if len(list) == 0 {
				break
			}
			next := sounds[list[0]]
			starts[here], gone[list[0]] = list[1:], true
			s.Until, s.ties, s.held = next.Until, next.ties, next.held
		}
	}
	out := make([]sounding, 0, len(sounds))
	for i, s := range sounds {
		if !gone[i] {
			out = append(out, s)
		}
	}
	return out
}

// single makes sure that each key sounds once at a time, since a real key cannot do more.
// A key played again ends the earlier note. Struck twice at once, as in both hands of a
// piano, it is one note.
func single(notes []plan.Note) []plan.Note {
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].At.Less(notes[j].At) })
	last := map[int]int{} // by key
	out := notes[:0]
	for _, n := range notes {
		if i, ok := last[n.Key]; ok {
			before := &out[i]
			if before.At.Cmp(n.At) == 0 {
				if before.Until.Less(n.Until) {
					before.Until = n.Until
				}
				if before.Off.Less(n.Off) {
					before.Off = n.Off
				}
				before.Velocity = max(before.Velocity, n.Velocity)
				continue
			}
			if n.At.Less(before.Until) {
				before.Until = n.At
			}
			if n.At.Less(before.Off) {
				before.Off = n.At
			}
		}
		last[n.Key] = len(out)
		out = append(out, n)
	}
	return out
}

func pitches(n *ir.Note) []int {
	if n.Drum != "" {
		return []int{instrument.DrumKey(n.Drum)}
	}
	var out []int
	for _, x := range n.Pitches {
		out = append(out, x.MIDI())
	}
	return out
}

func text(e ir.Event) string {
	if e.Note.Text != "" {
		return e.Note.Text
	}
	if e.Syllable != nil && e.Syllable.Kind != "hold" {
		if e.Syllable.Kind == "begin" || e.Syllable.Kind == "middle" {
			return e.Syllable.Text + "-"
		}
		return e.Syllable.Text
	}
	return ""
}

// marked applies the marks of a note. docs/spec/playing.md lists what each one does.
func (s sounding) marked() []plan.Note {
	marks := map[string]bool{}
	for _, m := range s.note.Marks {
		marks[m] = true
	}
	n := s.Note
	length := n.Until.Sub(n.At)
	if marks["accent"] {
		n.Velocity += 16
	}
	if marks["muted"] {
		n.Velocity -= 16
	}
	n.Velocity = min(max(n.Velocity, 1), 127)
	if marks["strum"] && s.of > 1 {
		// Each string a little later, but the chord takes at most half its length.
		step := timing.R(1, 128)
		if most := length.Div(timing.R(int64(2*s.of), 1)); most.Less(step) {
			step = most
		}
		n.At = n.At.Add(step.Times(int64(s.i)))
		length = n.Until.Sub(n.At)
	}
	n.Style = style(marks)
	step := timing.Rat{}
	switch {
	case marks["trill"]:
		step = timing.R(1, 32)
	case marks["tremolo"]:
		step = timing.R(1, 16)
	}
	if !step.IsZero() && step.Less(length) {
		other := n.Key
		if marks["trill"] && s.i < len(s.note.Pitches) {
			other = s.key.Above(s.note.Pitches[s.i]).MIDI()
		}
		var out []plan.Note
		for at, k := n.At, 0; at.Less(n.Until); at, k = at.Add(step), k+1 {
			x := n
			x.At = at
			if x.Until = at.Add(step); n.Until.Less(x.Until) {
				x.Until = n.Until
			}
			if k%2 == 1 {
				x.Key = other
			}
			if k > 0 {
				x.Text = ""
				x.Again = marks["tremolo"] && !marks["trill"]
			}
			out = append(out, x)
			if len(out) > maxNotes {
				break
			}
		}
		return out
	}
	switch {
	case marks["staccato"] || marks["muted"]:
		n.Until = n.At.Add(length.Mul(timing.R(1, 2)))
	case marks["tenuto"] || marks["legato"]:
	case s.held: // one syllable on several notes has no gaps
	case s.sung: // a breath of time, where a singer would say the next consonant
		gap := length.Div(timing.R(6, 1))
		if most := timing.R(1, 32); most.Less(gap) {
			gap = most
		}
		n.Until = n.Until.Sub(gap)
	default: // a small gap, so that repeated notes are heard as two
		n.Until = n.At.Add(length.Mul(timing.R(19, 20)))
	}
	return []plan.Note{n}
}

// style names the way to play that a recording may exist for.
func style(marks map[string]bool) string {
	switch {
	case marks["trill"]:
		return "smooth"
	case marks["tremolo"]:
		return "tremolo"
	case marks["pizzicato"]:
		return "pluck"
	case marks["muted"]:
		return "muted"
	case marks["staccato"]:
		return "short"
	case marks["legato"], marks["tenuto"]:
		return "smooth"
	}
	return ""
}

// ---- Loudness ----

var (
	words      = strings.Fields("ppp pp p mp mf f ff fff")
	strengths  = []int{20, 34, 48, 62, 76, 92, 108, 122}
	velocities = map[string]int{}
)

func init() {
	for i, w := range words {
		velocities[w] = strengths[i]
	}
}

// louds are the loudness words that reach one line of a player, by start.
type louds struct {
	levels  []ir.Loudness
	changes []change
}

// change is a cresc or dim with the strength where it begins and ends.
type change struct {
	ir.Loudness
	from, to int
}

// loudness finds how each cresc and dim moves: evenly towards the next loudness word, or by
// two steps if that word is missing or does not fit. A change that follows another at once
// begins where that one ended, so cresc and then dim is a swell.
func loudness(p *ir.Piece, player string, line int) (l louds) {
	for _, x := range p.LoudnessFor(player, line) {
		if x.IsChange() {
			l.changes = append(l.changes, change{Loudness: x})
		} else {
			l.levels = append(l.levels, x)
		}
	}
	level := p.Level(player, line)
	for i := range l.changes {
		c := &l.changes[i]
		if i > 0 && l.changes[i-1].To.Cmp(c.From) == 0 && len(l.words(c.From)) == 0 {
			c.from = l.changes[i-1].to
		} else if w := level(c.From); w != "" {
			c.from = velocities[w]
		} else {
			c.from = velocities["mf"]
		}
		step := 30
		if c.Word == "dim" {
			step = -30
		}
		c.to = c.from + step
		for _, w := range l.words(c.To) { // in "cresc C4 f p D4" it leads to f
			if v := velocities[w]; v != c.from && (v > c.from) == (step > 0) {
				c.to = v
				break
			}
		}
	}
	return l
}

// words are the loudness words that count from a position, without those that a narrower one
// replaces at once.
func (l louds) words(at timing.Rat) (out []string) {
	end := sort.Search(len(l.levels), func(i int) bool { return at.Less(l.levels[i].From) })
	for i := end - 1; i >= 0 && l.levels[i].From.Cmp(at) == 0 && l.levels[i].Narrow == l.levels[end-1].Narrow; i-- {
		out = append(out, l.levels[i].Word)
	}
	slices.Reverse(out)
	return out
}

// velocity is how hard a note is struck.
func (l louds) velocity(e ir.Event) int {
	i := sort.Search(len(l.changes), func(i int) bool { return e.At.Less(l.changes[i].From) }) - 1
	if e.Note.With != "" || i < 0 || !e.At.Less(l.changes[i].To) {
		return velocities[e.Loud]
	}
	c := l.changes[i]
	part := e.At.Sub(c.From).Div(c.To.Sub(c.From))
	return c.from + int(part.Times(int64(c.to-c.from)).Floor())
}
