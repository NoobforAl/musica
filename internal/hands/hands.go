// Package hands finds out how one player plays a part: which string, fret and finger, which
// keys and holes, which valves. People play differently, so this is a good way and not the
// only one. What the composer wrote, such as a guitar string, always counts first.
package hands

import (
	"fmt"
	"slices"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Picture is what a reader sees of an instrument.
type Picture string

const (
	Strings Picture = "strings" // a neck, with or without frets
	Keys    Picture = "keys"    // a keyboard
	Valves  Picture = "valves"  // trumpet, horn, tuba, euphonium
	Slide   Picture = "slide"   // trombone
	Holes   Picture = "holes"   // woodwinds
	Bars    Picture = "bars"    // marimba, timpani, harp: each note has its own place
	Drums   Picture = "drums"
	Range   Picture = "range" // singers, and everything that Musica has no picture for
)

// Part is the music of one player, step by step.
type Part struct {
	Player     string   `json:"player"`
	Instrument string   `json:"instrument"`
	Picture    Picture  `json:"picture"`
	Low        string   `json:"low,omitempty"` // the sounding range
	High       string   `json:"high,omitempty"`
	Open       []string `json:"open,omitempty"`   // Strings: the open strings, in the order they are strung
	Frets      int      `json:"frets,omitempty"`  // Strings: 0 for a violin
	Chart      string   `json:"chart,omitempty"`  // Holes: flute, oboe, clarinet, bassoon, sax or recorder
	Valves     int      `json:"valves,omitempty"` // Valves: 3 or 4; a double horn has 3 and the thumb
	Parts      []string `json:"parts,omitempty"`  // Holes: every key and hole of the chart, from the mouth down
	Drums      []string `json:"drums,omitempty"`
	Steps      []Step   `json:"steps"`
	Notes      []string `json:"notes,omitempty"` // for the reader: what is not certain here
}

// Step is everything that starts at one moment.
type Step struct {
	At      float64 `json:"at"`     // in whole notes from the start of the written music
	Length  float64 `json:"length"` // of its longest note
	Seconds float64 `json:"-"`      // when it is heard, without repeats
	Measure int     `json:"measure"`
	In      float64 `json:"in"` // how far into the measure, from 0 to 1
	Touches []Touch `json:"touches"`
}

// Touch is one note, and what the hands do for it.
type Touch struct {
	Name   string   `json:"name"` // F#4, or the drum
	Key    int      `json:"key"`  // the MIDI key; 0 for a drum
	From   int      `json:"from"` // the place of the note in the text, in bytes
	To     int      `json:"to"`
	Marks  []string `json:"marks,omitempty"`  // staccato, pizzicato and so on
	String int      `json:"string,omitempty"` // as players count: 1 is the last in Open; 0 is unknown
	Fret   int      `json:"fret"`             // semitones above the open string; 0 is the open string
	Finger int      `json:"finger,omitempty"` // strings: 1 index to 4 little finger, 5 thumb; keys: 1 thumb to 5
	Hand   string   `json:"hand,omitempty"`   // left or right, for keys, bars and drums
	Press  []string `json:"press,omitempty"`  // Valves: "1", "2", "3", "4", "thumb"; Holes: names from Part.Parts, with "half " before a half open one
	Slide  int      `json:"slide,omitempty"`  // Slide: the position, 1 to 7
	Known  bool     `json:"known"`            // false if Musica found no way to play it
	Voice  int      `json:"-"`                // the line of the composer, from 0: notes of one line belong together
	Length float64  `json:"-"`                // in whole notes; Step.Length is that of the longest

}

// Build makes the part of a player. file is the one whose places count; notes from another
// file have none.
func Build(p *ir.Piece, player, file string) (*Part, error) {
	who := p.Player(player)
	if who == nil {
		return nil, fmt.Errorf("there is no player called %s", player)
	}
	inst := who.Plays()
	if inst == nil {
		return nil, fmt.Errorf("Musica does not know the instrument %s", who.Instrument) //nolint:staticcheck // a name
	}
	part := &Part{Player: player, Instrument: inst.Name, Low: inst.Low, High: inst.High, Steps: []Step{}}
	part.steps(p, player, file)
	kind := inst.Name
	if inst.Like != "" {
		kind = inst.Like
	}
	switch {
	case inst.Kind == instrument.Kit:
		part.Picture, part.Drums = Drums, inst.Drums
	case (inst.Kind == instrument.Fretted || inst.Kind == instrument.Bowed) && len(inst.Open) > 0:
		part.Picture, part.Open, part.Frets = Strings, inst.Open, inst.Frets
		part.strings(inst)
	case inst.Kind == instrument.Keyboard:
		part.Picture = Keys
		part.keys(kind)
	case inst.Kind == instrument.Fixed:
		part.Picture = Bars
		part.known()
	case inst.Kind == instrument.Wind && !inst.Voice && part.wind(kind):
	default:
		part.Picture = Range
		part.known()
	}
	if part.Picture == Drums {
		part.known()
	}
	return part, nil
}

// known says that every note can be played as it is.
func (p *Part) known() {
	for i := range p.Steps {
		for k := range p.Steps[i].Touches {
			p.Steps[i].Touches[k].Known = true
		}
	}
}

func number(r timing.Rat) float64 { return float64(r.Num()) / float64(r.Den()) }

// strike is a key and when it is played.
type strike struct {
	key int
	at  timing.Rat
}

// across counts the ties that lead into another line, by where they lead.
func across(piece *ir.Piece, player string) map[strike]int {
	type own struct {
		strike
		voice int
	}
	starts, ties := map[own]bool{}, []own{}
	piece.Events(player, timing.Rat{}, piece.End(), func(e ir.Event) bool {
		if e.Note != nil {
			for _, x := range e.Note.Pitches {
				starts[own{strike{x.MIDI(), e.At}, e.Voice}] = true
				if e.Note.Tie {
					ties = append(ties, own{strike{x.MIDI(), e.At.Add(e.Length)}, e.Voice})
				}
			}
		}
		return true
	})
	out := map[strike]int{}
	for _, t := range ties {
		if !starts[t] {
			out[t.strike]++
		}
	}
	return out
}

// steps collects the notes by the moment at which they start. A tied note is played once.
func (p *Part) steps(piece *ir.Piece, player, file string) {
	var all []ir.Played
	for i, m := range piece.Timeline.Measures {
		all = append(all, ir.Played{Measure: i, Start: m.Start})
	}
	tempo := piece.Timeline.TempoMap(all)
	type tied struct {
		voice, key int
	}
	open := map[tied]timing.Rat{} // where a tied note ends
	others := across(piece, player)
	at := map[string]int{}
	piece.Events(player, timing.Rat{}, piece.End(), func(e ir.Event) bool {
		if e.Note == nil {
			return true
		}
		add := func(t Touch) {
			i, ok := at[e.At.String()]
			if !ok {
				i = len(p.Steps)
				at[e.At.String()] = i
				m := piece.Timeline.Measures[piece.At(e.At)]
				p.Steps = append(p.Steps, Step{
					At: number(e.At), Seconds: tempo.Time(e.At).Seconds(), Measure: m.Number,
					In: number(e.At.Sub(m.Start)) / max(number(m.Length), 1e-9),
				})
			}
			s := &p.Steps[i]
			s.Length = max(s.Length, number(e.Length))
			if e.Note.Origin.File == file {
				t.From, t.To = e.Note.Origin.Start, e.Note.Origin.End
			}
			t.Marks, t.Voice, t.Length = piece.Player(player).Played(e.Note).Marks, e.Voice, number(e.Length)
			s.Touches = append(s.Touches, t)
		}
		if e.Note.Drum != "" {
			add(Touch{Name: e.Note.Drum})
			return true
		}
		for _, x := range e.Note.Pitches {
			k := tied{e.Voice, x.MIDI()}
			end, goes := open[k]
			delete(open, k)
			if e.Note.Tie {
				open[k] = e.At.Add(e.Length)
			}
			if goes && end.Cmp(e.At) == 0 {
				continue
			}
			if here := (strike{x.MIDI(), e.At}); others[here] > 0 {
				others[here]--
				continue
			}
			add(Touch{Name: x.String(), Key: x.MIDI(), String: e.Note.String})
		}
		return true
	})
	slices.SortStableFunc(p.Steps, func(a, b Step) int {
		switch {
		case a.At < b.At:
			return -1
		case a.At > b.At:
			return 1
		}
		return 0
	})
	for i := range p.Steps {
		slices.SortStableFunc(p.Steps[i].Touches, func(a, b Touch) int { return a.Key - b.Key })
	}
}

// openKeys are the keys of the open strings, in the order they are strung.
func openKeys(open []string) (out []int) {
	for _, o := range open {
		x, _, _ := theory.ParsePitch(o)
		out = append(out, x.MIDI())
	}
	return out
}
