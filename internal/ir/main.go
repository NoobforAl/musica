package ir

import (
	"fmt"
	"slices"
	"sort"

	"musicalang/internal/sound"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Main plays pieces together. It never changes a piece.
type Main struct {
	Tempo *Tempo        `json:"tempo,omitempty"` // without it, every piece keeps its own
	Meter *timing.Meter `json:"meter,omitempty"`
	Plays []*Play       `json:"plays"`

	Room    string `json:"room,omitempty"`
	FadeIn  Rat    `json:"fadeIn,omitzero"` // of everything, in seconds
	FadeOut Rat    `json:"fadeOut,omitzero"`

	Effects []sound.Effect `json:"effects,omitempty"` // on everything
}

// Play is one piece in main.
type Play struct {
	Name     string  `json:"name"`
	Piece    *Piece  `json:"-"`
	Made     *Piece  `json:"made,omitempty"` // the piece, if it is none of Music.Pieces
	Measure  int     `json:"startMeasure,omitempty"`
	Start    Rat     `json:"startSeconds,omitzero"`
	After    *int    `json:"after,omitempty"` // index in Plays
	Repeat   int     `json:"repeat"`
	Measures int     `json:"forMeasures,omitempty"`
	Seconds  Rat     `json:"forSeconds,omitzero"`
	Cut      bool    `json:"cut,omitempty"`
	OwnTempo bool    `json:"ownTempo,omitempty"`
	Volume   float64 `json:"volume"` // 1 changes nothing
	Pan      float64 `json:"pan"`    // -1 is left, 1 is right
	FadeIn   Rat     `json:"fadeIn,omitzero"`
	FadeOut  Rat     `json:"fadeOut,omitzero"`
	Sound
	Clip   string `json:"clip,omitempty"` // a sound file to play; Piece then only says how long it is
	Origin Origin `json:"origin"`
}

// NewClip is a piece without notes, as long as a sound file. So it can start, repeat, end
// and fade like any other.
func NewClip(name string, seconds Rat) *Piece {
	p := &Piece{Name: name, Timeline: Timeline{
		// At 60 quarter notes per minute, a quarter is a second.
		Measures: []Measure{{Number: 1, Length: seconds.Div(timing.R(4, 1)), Meter: timing.Meter{Beats: 4, Unit: 4}}},
		Tempos:   []Tempo{{From: timing.R(60, 1), To: timing.R(60, 1)}},
		Flow:     []Flow{{From: 0, To: 1}},
	}}
	p.Seal()
	return p
}

// Placed is a play with its place in time.
type Placed struct {
	*Play
	Played     []Played // its measures with every repeat, counted from its own start
	At         Rat      // where it starts in main
	Start, End timing.Flicks
	EndAt      Rat
	Own        *timing.TempoMap // nil if it follows the tempo of main
	main       *timing.TempoMap
}

// Time is when a position of the piece sounds.
func (p *Placed) Time(at Rat) timing.Flicks {
	if p.Own != nil {
		return p.Start + p.Own.Time(at)
	}
	return p.main.Time(p.At.Add(at))
}

// Bar is a measure of main.
type Bar struct {
	At, Length Rat
	Meter      timing.Meter
	Key        theory.Key
}

// Layout is main with everything in its place.
type Layout struct {
	Tempo *timing.TempoMap
	Bars  []Bar
	Plays []*Placed // in the order of Main.Plays
	End   timing.Flicks
	EndAt Rat
}

// Problem is a play that is not possible.
type Problem struct {
	Play                *Play
	Code, Message, Help string
}

// MaxPlays is the most pieces that main may play.
const MaxPlays = 256

// longest is the most time that main may take.
const longest = 12 * 60 * 60 * timing.PerSecond

// Layout works out when everything plays. Measures of main are those of its first piece,
// as played, unless main has a meter of its own.
func (m *Main) Layout() (*Layout, *Problem) {
	l := &layouter{Tempo: &timing.TempoMap{}, Plays: make([]*Placed, len(m.Plays)), m: m, open: map[int]bool{}}
	l.meter = timing.Meter{Beats: 4, Unit: 4}
	first := m.Plays[0]
	if i := slices.IndexFunc(m.Plays, func(x *Play) bool { return x.Clip == "" }); i > 0 {
		first = m.Plays[i] // a sound file has no meter or tempo to give
	}
	l.first = first
	if t := first.Piece.Timeline.Measures; len(t) > 0 {
		l.meter = t[0].Meter
	}
	if m.Meter != nil {
		l.meter = *m.Meter
	}
	switch {
	case m.Tempo != nil:
		l.Tempo.Add(Rat{}, m.Tempo.Length, m.Tempo.From, m.Tempo.To)
	default:
		played, _ := first.Piece.Timeline.Play()
		tempo := first.Piece.Timeline.TempoMap(played).First()
		l.Tempo.Add(Rat{}, Rat{}, tempo, tempo)
	}
	l.plain.Then(Rat{}, l.Tempo)
	l.moves = !slices.ContainsFunc(m.Plays, func(x *Play) bool { return x.Clip == "" && !x.Piece.Breathes() })
	for i := range m.Plays {
		if problem := l.place(i); problem != nil {
			return nil, problem
		}
	}
	for _, p := range l.Plays {
		l.End = max(l.End, p.End)
		if l.EndAt.Less(p.EndAt) {
			l.EndAt = p.EndAt
		}
	}
	for end := l.end(); end.Less(l.EndAt); end = l.end() {
		if len(l.Bars) >= MaxPlayed {
			return nil, l.tooLong(first)
		}
		l.bar()
	}
	return &l.Layout, nil
}

type layouter struct {
	Layout
	m      *Main
	first  *Play           // it gives main its meter and tempo
	meter  timing.Meter    // for measures after the last piece
	open   map[int]bool    // plays being placed, to notice circles
	played int             // measures of all pieces so far
	plain  timing.TempoMap // the tempo of main as written
	moves  bool            // the tempo may breathe, because every piece agrees
	until  Rat             // where the last piece that gave main its tempo ends
}

func (l *layouter) end() Rat {
	if n := len(l.Bars); n > 0 {
		return l.Bars[n-1].At.Add(l.Bars[n-1].Length)
	}
	return Rat{}
}

func (l *layouter) bar() {
	b := Bar{At: l.end(), Length: l.meter.Length(), Meter: l.meter}
	if n := len(l.Bars); n > 0 {
		b.Key = l.Bars[n-1].Key
	}
	l.Bars = append(l.Bars, b)
}

func (l *layouter) tooLong(p *Play) *Problem {
	return &Problem{p, "E802", "main plays too long.", fmt.Sprintf("Musica allows %d measures and 12 hours. Check the repeats and times.", MaxPlayed)}
}

func (l *layouter) place(i int) *Problem {
	if l.Plays[i] != nil {
		return nil
	}
	x := l.m.Plays[i]
	if l.open[i] {
		return &Problem{x, "E212", fmt.Sprintf("%s waits for itself, so it would never start.", x.Name), "Give one of the pieces a start."}
	}
	l.open[i] = true
	p := &Placed{Play: x, main: l.Tempo}

	// Where it starts.
	switch {
	case x.After != nil:
		if problem := l.place(*x.After); problem != nil {
			return problem
		}
		p.At, p.Start = l.Plays[*x.After].EndAt, l.Plays[*x.After].End
	case x.Measure > 0:
		if x.Measure > MaxPlayed {
			return l.tooLong(x)
		}
		for len(l.Bars) < x.Measure {
			l.bar()
		}
		p.At = l.Bars[x.Measure-1].At
		p.Start = l.Tempo.Time(p.At)
	case x.Start.Sign() > 0:
		p.Start = seconds(x.Start)
		p.At = l.Tempo.At(p.Start)
	}
	if p.Start > longest {
		return l.tooLong(x)
	}

	// Which tempo it has. Without a tempo in main, a piece that starts when the others have
	// ended gives main its own. So one piece after another stays exact in MIDI.
	once, ok := x.Piece.Timeline.Play()
	if !ok {
		return l.tooLong(x)
	}
	var length Rat
	if n := len(once); n > 0 {
		length = once[n-1].Start.Add(x.Piece.Timeline.Measures[once[n-1].Measure].Length)
	}
	own := x.Piece.Timeline.TempoMap(once)
	leads := x.Clip == "" && l.m.Tempo == nil && !p.At.Less(l.until) && (x.After != nil || x == l.first || !p.At.IsZero())
	switch {
	case x.Clip != "":
		p.Own = own
	case l.m.Tempo != nil && !x.OwnTempo, leads:
	case own.Constant() && l.plain.Constant() && own.First().Cmp(l.plain.First()) == 0:
	default:
		p.Own = own
	}

	// How often it plays.
	times, problem := l.times(x, p, once, length, own, leads)
	if problem != nil {
		return problem
	}
	// The limit is for everything in main together.
	if len(once) > 0 && times > (MaxPlayed-l.played)/len(once) {
		return l.tooLong(x)
	}
	l.played += times * len(once)
	for k := range times {
		for _, m := range once {
			p.Played = append(p.Played, Played{m.Measure, m.Start.Add(length.Times(int64(k)))})
		}
	}
	total := length.Times(int64(times))
	if x.Cut && x.Measures > 0 && x.Measures < len(p.Played) {
		total = p.Played[x.Measures].Start
		p.Played = p.Played[:x.Measures]
	}
	whole := x.Piece.Timeline.TempoMap(p.Played)
	if p.Own != nil {
		p.Own = whole
	}
	if leads && len(p.Played) > 0 {
		l.plain.Then(p.At, whole)
		if l.moves {
			whole = x.Piece.Breathing(p.Played)
		}
		l.Tempo.Then(p.At, whole)
	}
	if leads {
		l.until = p.At.Add(total)
	}
	p.End = p.Time(total)
	p.EndAt = p.At.Add(total)
	if x.Cut && x.Seconds.Sign() > 0 && p.End > p.Start+seconds(x.Seconds) {
		p.End = p.Start + seconds(x.Seconds)
		p.EndAt = l.Tempo.At(p.End)
	} else if p.Own != nil {
		p.EndAt = l.Tempo.At(p.End)
	}
	if p.End > longest {
		return l.tooLong(x)
	}
	if l.m.Meter == nil && p.Own == nil && p.At.Cmp(l.end()) == 0 {
		l.bars(p)
	}
	l.Plays[i] = p
	return nil
}

// bars gives main the measures of a piece.
func (l *layouter) bars(p *Placed) {
	t := p.Piece.Timeline
	for _, m := range p.Played {
		w := t.Measures[m.Measure]
		b := Bar{At: p.At.Add(m.Start), Length: w.Length, Meter: w.Meter, Key: t.KeyAt(w.Start)}
		if !b.At.Less(p.EndAt) {
			break
		}
		l.Bars, l.meter = append(l.Bars, b), w.Meter
	}
}

// times is how often a piece plays. With "for" it is the most complete times that fit; with
// "cut" there is one more, which is then cut.
func (l *layouter) times(x *Play, p *Placed, once []Played, length Rat, own *timing.TempoMap, leads bool) (int, *Problem) {
	if x.Measures == 0 && x.Seconds.Sign() == 0 {
		return x.Repeat, nil
	}
	if length.IsZero() {
		return 0, nil
	}
	most := MaxPlayed/len(once) + 1
	fit, limit := x.Measures/len(once), ""
	exact := x.Measures%len(once) == 0
	if x.Measures > 0 {
		limit = fmt.Sprintf("%d measures", x.Measures)
		if x.Measures == 1 {
			limit = "1 measure"
		}
	} else {
		limit = x.Seconds.Decimal() + " seconds"
		if x.Seconds == timing.R(1, 1) {
			limit = "1 second"
		}
		room := seconds(x.Seconds)
		time := func(k int) timing.Flicks {
			if p.Own != nil || leads {
				return own.Time(length) * timing.Flicks(k)
			}
			return l.Tempo.Time(p.At.Add(length.Times(int64(k)))) - p.Start
		}
		// Each time is rounded, so allow as many of the smallest units.
		fit = sort.Search(most, func(k int) bool { return time(k+1) > room+timing.Flicks(k+1) })
		exact = time(fit) >= room-timing.Flicks(fit)
	}
	if fit == 0 && !x.Cut {
		return 0, &Problem{x, "E708", fmt.Sprintf("%s is longer than %s, so it does not fit once.", x.Name, limit), fmt.Sprintf("Write for %s cut, or allow more time.", limit)}
	}
	if x.Cut && !exact {
		fit++
	}
	return fit, nil
}

func seconds(s Rat) timing.Flicks {
	whole := s.Floor()
	return timing.Flicks(whole*timing.PerSecond + s.Sub(timing.R(whole, 1)).Times(timing.PerSecond).Floor())
}

// KeyAt is the key at a written position.
func (t *Timeline) KeyAt(at Rat) theory.Key {
	k := theory.Key{}
	for _, x := range t.Keys {
		if at.Less(x.At) {
			break
		}
		k = x.Key
	}
	return k
}
