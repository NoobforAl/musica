package lint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/lint/playability"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// moment is what a player starts together, and what still sounds.
type moment struct {
	at    timing.Rat
	time  float64
	now   []tone // struck here
	held  []tone
	drums []ir.Event
}

// clock gives the time of a place in the written music, without its repeats.
func clock(p *ir.Piece) func(timing.Rat) float64 {
	var all []ir.Played
	for i, m := range p.Timeline.Measures {
		all = append(all, ir.Played{Measure: i, Start: m.Start})
	}
	tempo := p.Timeline.TempoMap(all)
	return func(at timing.Rat) float64 { return tempo.Time(at).Seconds() }
}

func has(e ir.Event, mark string) bool { return slices.Contains(e.Note.Marks, mark) }

// hard looks for a way to play everything in time. Only an uncertain warning can come from it,
// because players differ.
func (c *checker) hard(moments []moment) {
	inst, l := c.inst, c.limits
	switch inst.Kind {
	case instrument.Fretted, instrument.Bowed:
		neck := playability.Neck{Frets: inst.Frets}
		for _, o := range inst.Open {
			p, _, _ := theory.ParsePitch(o)
			neck.Open = append(neck.Open, p.MIDI())
		}
		if len(neck.Open) == 0 {
			return
		}
		held := inst.Kind == instrument.Fretted
		var list []playability.Moment
		var from []moment
		for _, m := range moments {
			x := playability.Moment{Time: m.time}
			tones := m.now
			if held {
				tones = append(slices.Clone(tones), m.held...)
			}
			if len(m.now) == 0 || !c.fits(tones) {
				continue // P201 found it
			}
			for i, t := range tones {
				line := -1
				if t.line > 0 {
					line = len(inst.Open) - t.line
				}
				x.Notes = append(x.Notes, playability.Note{Key: t.key, Line: line, Held: i >= len(m.now)})
			}
			x.Pizz = has(m.now[0].from, "pizzicato")
			list, from = append(list, x), append(from, m)
		}
		c.problems(playability.Strings(neck, list, l), from)
	case instrument.Keyboard:
		if name := inst.Name + inst.Like; strings.Contains(name, "Organ") || strings.Contains(name, "Accordion") {
			return // feet and buttons help
		}
		var list []playability.Moment
		var from []moment
		for _, m := range moments {
			if len(m.now) == 0 {
				continue
			}
			x := playability.Moment{Time: m.time}
			for _, t := range m.now {
				x.Notes = append(x.Notes, playability.Note{Key: t.key})
				x.Free = x.Free || has(t.from, "strum")
			}
			for _, t := range m.held {
				x.Notes = append(x.Notes, playability.Note{Key: t.key, Held: true})
			}
			if hands, fingers := together(m.now); hands > 2 || fingers > 10 {
				x.Free = true // P203 found it
			}
			list, from = append(list, x), append(from, m)
		}
		c.problems(playability.Hands(list, l), from)
	case instrument.Wind:
		var times []float64
		var from []moment
		for _, m := range moments {
			if len(m.now) > 0 {
				times, from = append(times, m.time), append(from, m)
			}
		}
		c.problems(playability.Quick(times, inst.Voice, l), from)
	case instrument.Kit:
		var times []float64
		var hands []int
		var kick []bool
		var from []moment
		for _, m := range moments {
			n, foot := 0, false
			for _, e := range m.drums {
				switch e.Note.Drum {
				case "kick":
					foot = true
				default:
					n++
				}
			}
			if n > 2 && slices.ContainsFunc(m.drums, func(e ir.Event) bool { return e.Note.Drum == "hihat" }) {
				n-- // the foot closes it
			}
			if len(m.drums) > 0 {
				times, hands, kick, from = append(times, m.time), append(hands, n), append(kick, foot), append(from, m)
			}
		}
		c.problems(playability.Sticks(times, hands, kick, l), from)
	}
}

func (m moment) event() ir.Event {
	if len(m.now) > 0 {
		return m.now[0].from
	}
	return m.drums[0]
}

// problems reports each trouble once, not again for every note of the same passage.
func (c *checker) problems(found []playability.Problem, from []moment) {
	last := map[playability.Kind]int{}
	for _, x := range found {
		before, again := last[x.Kind]
		last[x.Kind] = x.At
		if again && x.At-before <= 2 && x.Kind != playability.Stretch && x.Kind != playability.Fingers {
			continue
		}
		c.problem(x, from[x.At], from[max(x.At-1, 0)])
	}
}

func (c *checker) problem(x playability.Problem, m, before moment) {
	who := "Likely, for " + c.level() + "."
	tones := m.now
	if x.Held || c.inst.Kind == instrument.Fretted {
		tones = append(slices.Clone(tones), m.held...)
	}
	ns := list(names(slices.Clone(tones)))
	keyboard := c.inst.Kind == instrument.Keyboard
	switch x.Kind {
	case playability.Stretch, playability.Fingers:
		message := fmt.Sprintf("%s are too far apart for one hand on %s: it would cover %d frets.", ns, c.a(), x.Far)
		help := "Move one of them to another octave, or leave one out."
		switch {
		case x.Kind == playability.Fingers && keyboard:
			message = fmt.Sprintf("%s need more fingers than two hands have where they are.", ns)
		case x.Kind == playability.Fingers:
			message = fmt.Sprintf("%s need more than four fingers on %s.", ns, c.a())
		case keyboard:
			message = fmt.Sprintf("%s are too far apart for two hands: one of them would span %d semitones.", ns, x.Far)
		case c.inst.Kind == instrument.Bowed:
			message = fmt.Sprintf("%s are too far apart for one hand on %s.", ns, c.a())
		}
		if x.Held && c.rings(m.at) {
			return // as it is written
		} else if x.Held {
			c.report("P208", m.event(), Hint, fmt.Sprintf("%s sound together only with the pedal: no two hands reach them all.", ns), "Write pedal before the earlier notes, or make them shorter.", "")
			return
		} else if keyboard {
			help = "Leave one out, or write strum to play them one after the other."
		}
		c.report("P204", m.event(), Likely, message, help, who)
	case playability.Move:
		c.report("P205", m.event(), Likely, fmt.Sprintf("There is too little time to move the hand from %s to %s: %s.", list(names(slices.Clone(before.now))), list(names(slices.Clone(m.now))), seconds(x.Time)),
			"Use a slower tempo, a rest, or notes that are closer together.", who)
	case playability.Fast:
		what := "These notes follow each other"
		switch {
		case c.inst.Kind == instrument.Kit && x.Far > 0:
			what = "The kick comes again"
		case c.inst.Kind == instrument.Kit:
			what = "Each hand must strike again"
		}
		c.report("P206", m.event(), Likely, fmt.Sprintf("%s too quickly: after %s.", what, seconds(x.Time)), "Use a slower tempo or longer notes.", who)
	}
}

// level names the player that the limits belong to.
func (c *checker) level() string {
	if c.profile == "custom" {
		return "the limits in muse.toml"
	}
	article := "a"
	if strings.ContainsRune("aeiou", rune(c.profile[0])) {
		article = "an"
	}
	return article + " " + c.profile + " player"
}

func seconds(s float64) string {
	if s >= 1 {
		return fmt.Sprintf("%.0f seconds", s)
	}
	return fmt.Sprintf("%.2f seconds", s)
}

// breath finds sound that goes on longer than the player's air. Between two notes that are not
// joined there is always time for a quick breath.
func (c *checker) breath(events []ir.Event, time func(timing.Rat) float64) {
	if c.inst.Kind != instrument.Wind {
		return
	}
	var first ir.Event
	var until timing.Rat
	joined, told := false, false
	for _, e := range events {
		if !joined || e.At.Cmp(until) != 0 {
			first, told = e, false
		}
		until = e.At.Add(e.Length)
		// A new syllable of sung text does not end the breath, but a new note without legato does.
		joined = e.Note.Tie || has(e, "legato")
		if long := time(until) - time(first.At); long > c.limits.Breath && !told {
			told = true
			help := "Leave a small gap: end a legato, or write a rest."
			if c.inst.Voice {
				help += " A choir can breathe at different times; if so, accept it with allow."
			}
			c.report("P207", first, Likely, fmt.Sprintf("%s has no place to breathe for %s.", upper(c.a()), seconds(math.Floor(long))), help, "Likely, for "+c.level()+".")
		}
	}
}
