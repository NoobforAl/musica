package analysis

import (
	"context"
	"slices"
	"sort"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/lint"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// maxNotes is how many notes are read. Longer pieces are judged up to there, and the report says so.
const maxNotes = 200_000

// maxTones is how many tones all slices together can hold: a note counts once for each slice in
// which it sounds.
const maxTones = 3_000_000

// score is the piece in the form that all parts of the check use. It is built once.
type score struct {
	p      *ir.Piece
	parts  []*part
	lines  []*line
	times  []timing.Rat // every start and end of a note with a pitch, in order
	beats  []float64    // the same, in quarter notes
	slices []slice      // between two neighbouring times
	bars   []bar
	cut    bool  // there was more than maxNotes
	main   *line // the highest melody, or nil
	single bool  // hardly any notes sound together, so chords would only be a guess
}

// part is a player.
type part struct {
	index  int
	player *ir.Player
	inst   *instrument.Instrument // never nil
	drums  bool
	lines  []*line
}

// line is one voice of a player, such as one hand of a pianist.
type line struct {
	part   *part
	index  int // in score.lines
	voice  int
	events []event
	role   role
	broken bool // its notes are the notes of chords, one after the other
}

// event is a note, a chord or a drum, with the notes that are tied to it.
type event struct {
	ir.Event
	end      timing.Rat
	from, to int            // indexes of times; both 0 for drums
	start    float64        // in quarter notes
	quarters float64        // its length
	pitches  []theory.Pitch // from low to high
	bar      int
}

// top is the highest note.
func (e *event) top() theory.Pitch { return e.pitches[len(e.pitches)-1] }

// bar is a measure as written.
type bar struct {
	ir.Measure
	start    float64 // in quarter notes
	quarters float64
	tempo    float64 // quarter notes per minute
	key      theory.Key
	written  bool // the key was written
	from, to int  // slices
}

func (b *bar) seconds() float64 { return b.quarters * 60 / b.tempo }

// slice is a time in which no note starts or ends.
type slice struct {
	quarters float64
	bar      int
	tones    []tone // from low to high
}

type tone struct {
	key   int
	pitch theory.Pitch
	line  *line
	event int
}

func quarters(r timing.Rat) float64 { return 4 * float64(r.Num()) / float64(r.Den()) }

// read builds the score. Repeats of whole measures are read once, as they are written.
func read(ctx context.Context, p *ir.Piece) (*score, error) {
	s := &score{p: p}
	keys, tempos := p.Timeline.Keys, p.Timeline.Tempos
	for _, m := range p.Timeline.Measures {
		b := bar{Measure: m, start: quarters(m.Start), quarters: quarters(m.Length), tempo: 120}
		if i := sort.Search(len(keys), func(i int) bool { return m.Start.Less(keys[i].At) }) - 1; i >= 0 {
			b.key, b.written = keys[i].Key, true
		}
		if i := sort.Search(len(tempos), func(i int) bool { return m.Start.Less(tempos[i].At) }) - 1; i >= 0 {
			if b.tempo = quarters(tempos[i].To) / 4; tempos[i].At.Cmp(m.Start) == 0 {
				b.tempo = quarters(tempos[i].From) / 4
			}
		}
		s.bars = append(s.bars, b)
	}
	total, seen := 0, 0 // a chord counts each of its notes
	for i, x := range p.Players {
		inst := x.Plays()
		if inst == nil {
			inst = &instrument.Instrument{Name: x.Instrument}
		}
		pt := &part{index: i, player: x, inst: inst, drums: inst.Unpitched()}
		s.parts = append(s.parts, pt)
		voices := map[int]*line{}
		p.Events(x.ID, timing.Rat{}, p.End(), func(e ir.Event) bool {
			if e.Note == nil {
				return true
			}
			seen++
			if total += max(1, len(e.Note.Pitches)); total > maxNotes || seen%4096 == 0 && ctx.Err() != nil {
				s.cut = true
				return false
			}
			l := voices[e.Voice]
			if l == nil {
				l = &line{part: pt, voice: e.Voice}
				voices[e.Voice] = l
				pt.lines = append(pt.lines, l)
			}
			l.add(e)
			return true
		})
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		slices.SortFunc(pt.lines, func(a, b *line) int { return a.voice - b.voice })
		for _, l := range pt.lines {
			l.index = len(s.lines)
			s.lines = append(s.lines, l)
			// Voices inside a measure, such as { } and { }, can start together.
			slices.SortStableFunc(l.events, func(a, b event) int { return a.At.Cmp(b.At) })
			l.join()
			for i := range l.events {
				e := &l.events[i]
				e.start, e.quarters, e.bar = quarters(e.At), quarters(e.end.Sub(e.At)), p.At(e.At)
			}
		}
	}
	if err := s.divide(ctx); err != nil {
		return nil, err
	}
	s.cast()
	return s, ctx.Err()
}

func (l *line) add(e ir.Event) {
	pitches := slices.Clone(e.Note.Pitches)
	slices.SortStableFunc(pitches, func(a, b theory.Pitch) int { return a.MIDI() - b.MIDI() })
	l.events = append(l.events, event{Event: e, end: e.At.Add(e.Length), pitches: pitches})
}

// join makes one note of those that are tied, and one chord of notes of a line that start and end
// together.
func (l *line) join() {
	var out []event
	open := map[int]int{} // by key: a note that is tied to the next one
	for _, e := range l.events {
		if len(e.pitches) == 0 {
			out = append(out, e)
			continue
		}
		if i, ok := open[e.pitches[0].MIDI()]; ok && out[i].end.Cmp(e.At) == 0 && slices.Equal(out[i].pitches, e.pitches) {
			out[i].end = e.end
			if !e.Note.Tie {
				delete(open, e.pitches[0].MIDI())
			}
			continue
		}
		if n := len(out) - 1; n >= 0 && len(out[n].pitches) > 0 && out[n].At.Cmp(e.At) == 0 && out[n].end.Cmp(e.end) == 0 && !out[n].Note.Tie && !e.Note.Tie {
			both := slices.Clone(out[n].pitches)
			for _, q := range e.pitches { // a key that is there already adds nothing
				if !slices.ContainsFunc(both, func(p theory.Pitch) bool { return p.MIDI() == q.MIDI() }) {
					both = append(both, q)
				}
			}
			slices.SortStableFunc(both, func(a, b theory.Pitch) int { return a.MIDI() - b.MIDI() })
			out[n].pitches = both
			continue
		}
		if e.Note.Tie {
			open[e.pitches[0].MIDI()] = len(out)
		}
		out = append(out, e)
	}
	l.events = out
}

// divide cuts the time wherever a note starts or ends.
func (s *score) divide(ctx context.Context) error {
	for _, l := range s.lines {
		for i := range l.events {
			if e := &l.events[i]; len(e.pitches) > 0 {
				s.times = append(s.times, e.At, e.end)
			}
		}
	}
	for _, b := range s.bars { // a chord can always change with a measure
		s.times = append(s.times, b.Start)
	}
	s.times = append(s.times, s.p.End())
	slices.SortFunc(s.times, timing.Rat.Cmp)
	s.times = slices.CompactFunc(s.times, func(a, b timing.Rat) bool { return a.Cmp(b) == 0 })
	place := make(map[timing.Rat]int, len(s.times))
	for i, t := range s.times {
		place[t] = i
		s.beats = append(s.beats, quarters(t))
	}
	if len(s.times) < 2 {
		return nil
	}
	s.slices = make([]slice, len(s.times)-1)
	b := 0
	for i := range s.slices {
		for b+1 < len(s.bars) && !s.times[i].Less(s.bars[b+1].Start) {
			b++
			s.bars[b].from = i
		}
		s.bars[b].to = i + 1
		s.slices[i] = slice{quarters: s.beats[i+1] - s.beats[i], bar: b}
	}
	tones := 0 // long notes sound in many slices, so they are counted before they are copied
	for _, l := range s.lines {
		for i := range l.events {
			if e := &l.events[i]; len(e.pitches) > 0 {
				e.from, e.to = place[e.At], place[e.end]
				if tones += (e.to - e.from) * len(e.pitches); tones > maxTones {
					return ErrLarge
				}
			}
		}
	}
	for _, l := range s.lines {
		for i := range l.events {
			e := &l.events[i]
			if len(e.pitches) == 0 {
				continue
			}
			if i%1024 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			for k := e.from; k < e.to; k++ {
				for _, q := range e.pitches {
					s.slices[k].tones = append(s.slices[k].tones, tone{q.MIDI(), q, l, i})
				}
			}
		}
	}
	for i := range s.slices {
		slices.SortStableFunc(s.slices[i].tones, func(a, b tone) int { return a.key - b.key })
	}
	return nil
}

// role is what a line does in the piece. The rules of melody count only for melodies.
type role int

const (
	melody  role = iota
	chords       // chords, or their notes one after the other
	bass         // the lowest line, with the leaps of a bass
	held         // long notes behind the others
	beat         // drums
	between      // notes of its own, but neither the highest nor a singer
)

func (r role) String() string {
	return [...]string{"melody", "chords", "bass", "held notes", "drums", "middle voice"}[r]
}

// cast finds the role of each line from its notes.
func (s *score) cast() {
	type shape struct{ top, bottom, steps, leaps, chord, even, long float64 }
	shapes := make([]shape, len(s.lines))
	lowest, bottom := -1, 1e9
	pitched := 0
	for i, l := range s.lines {
		if l.part.drums || len(l.events) == 0 || len(l.events[0].pitches) == 0 {
			l.role = beat
			continue
		}
		pitched++
		x, n, moves := &shapes[i], float64(len(l.events)), 0.0
		lengths := map[float64]int{}
		for k := range l.events {
			e := &l.events[k]
			x.top += float64(e.top().MIDI()) / n
			x.bottom += float64(e.pitches[0].MIDI()) / n
			if len(e.pitches) > 2 {
				x.chord += 1 / n
			}
			if e.quarters >= s.bars[e.bar].quarters {
				x.long += 1 / n
			}
			lengths[e.quarters]++
			if k > 0 {
				d := e.top().MIDI() - l.events[k-1].top().MIDI()
				if d = max(d, -d); d > 0 {
					moves++
					if d <= 2 {
						x.steps++
					} else {
						x.leaps++
					}
				}
			}
		}
		for _, c := range lengths {
			x.even = max(x.even, float64(c)/n)
		}
		if moves > 0 {
			x.steps, x.leaps = x.steps/moves, x.leaps/moves
		}
		if x.bottom < bottom {
			lowest, bottom = i, x.bottom
		}
	}
	for i, l := range s.lines {
		x := shapes[i]
		if l.role == beat {
			continue
		}
		l.broken = x.leaps > 0.6 && x.even > 0.6 && len(l.events) >= 8
		switch {
		case l.part.inst.Voice:
			l.role, l.broken = melody, false
		case pitched == 1:
			l.role = melody
		case x.chord > 0.5:
			l.role = chords
		case i == lowest && x.top < 55 && x.steps < 0.5: // G3
			l.role = bass
		case x.long > 0.6:
			l.role = held
		case l.broken:
			l.role = chords
		default:
			l.role = melody
		}
	}
	// Without a melody, the highest line has it.
	top := -1
	for i, l := range s.lines {
		if l.role == melody {
			top = -1
			break
		}
		if l.role != beat && l.role != bass && (top < 0 || shapes[i].top > shapes[top].top) {
			top = i
		}
	}
	if top >= 0 {
		s.lines[top].role = melody
	}
	best := 0.0
	for i, l := range s.lines {
		if l.role == melody && shapes[i].top > best {
			s.main, best = l, shapes[i].top
		}
	}
	s.single = s.thin()
	// A line that is not sung and stays below the melodies is a middle voice.
	high := 0.0
	for i, l := range s.lines {
		if l.role == melody {
			high = max(high, shapes[i].top)
		}
	}
	for i, l := range s.lines {
		if l.role == melody && !l.part.inst.Voice && shapes[i].top < high-7 {
			l.role = between
		}
	}
}

// thin reports whether the piece is one melody without chords, also without broken ones.
func (s *score) thin() bool {
	for _, l := range s.lines {
		if l.broken {
			return false
		}
	}
	together, all := 0.0, 0.0
	for _, x := range s.slices {
		if len(x.tones) == 0 {
			continue
		}
		all += x.quarters
		for _, t := range x.tones {
			if t.key%12 != x.tones[0].key%12 {
				together += x.quarters
				break
			}
		}
	}
	return together < all/4
}

// tune reports whether the rules of melody count for a line. The second hand on a keyboard
// jumps between a bass and chords, so it is left out.
func (l *line) tune() bool {
	return !l.broken && (l.role == melody || l.role == between && l.part.inst.Kind != instrument.Keyboard)
}

// name is how messages name the line.
func (l *line) name() string {
	n := lint.Called(l.part.player)
	if len(l.part.lines) > 1 {
		n += []string{", first line", ", second line", ", third line", ", another line"}[min(l.voice, 3)]
	}
	return n
}
