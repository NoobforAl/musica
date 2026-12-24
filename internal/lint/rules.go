package lint

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"muselang/internal/instrument"
	"muselang/internal/ir"
	"muselang/internal/theory"
	"muselang/internal/timing"
)

// Certainty says how sure a finding is.
type Certainty int

const (
	Certain Certainty = iota // nobody can play it on this instrument
	Likely                   // beyond most players
)

// Rule is one check.
type Rule struct {
	Code, Title, About, Example string
}

// Rules are all checks, by code.
var Rules = []Rule{
	{"P101", "A note is outside the range of the instrument",
		"Every instrument has a lowest and a highest note. For a piano, a guitar or a marimba both are fixed, so this is certain. For strings the lowest note is certain, but some players go above the highest. For winds, brass and voices both depend on the player.",
		"D2 on a guitar, whose lowest string is E2"},
	{"P201", "Notes need the same string",
		"Each string of a guitar or a violin sounds one note at a time. Muse tries every way to share the notes among the strings, and warns if there is none. On fretted instruments a note that should still sound also keeps its string.",
		"chord E2 F2 on a guitar: both are only on the lowest string"},
	{"P202", "Several notes at once on an instrument that plays one",
		"Winds, brass and voices make one note at a time.",
		"chord C5 E5 on a flute"},
	{"P203", "Too many notes at once for one person",
		"A pianist has two hands and ten fingers. Muse warns if the notes that start together need three hands, even if each hand spans 21 semitones, or more than ten fingers, even if one finger takes two neighbouring keys. A drummer has two hands for the drums, and two feet for the kick and the hi-hat.",
		"chord C1 C4 C7 on a piano"},
}

// Known reports whether there is a rule with this code.
func Known(code string) bool {
	return slices.ContainsFunc(Rules, func(r Rule) bool { return r.Code == code })
}

// Finding is one problem. The same problem in several measures is one finding.
type Finding struct {
	Code          string
	Message, Help string
	Why           string // what it is based on
	Certainty     Certainty
	Piece, Player string
	Measure       int // the number of the first measure with it
	Beat          string
	Count         int // how many times it is written
	Origin        ir.Origin
	Call          *ir.Instance // the use of a pattern that it comes from
}

// Piece checks whether people can play a piece.
func Piece(p *ir.Piece) []*Finding {
	var out []*Finding
	for _, x := range p.Players {
		inst := instrument.Built[x.Instrument]
		if inst == nil {
			inst = instrument.Built[x.Like]
		}
		if inst == nil {
			continue // nothing is known about it before phase 5
		}
		c := &checker{p: p, player: x, inst: inst, found: map[string]*Finding{}}
		c.run()
		out = append(out, c.out...)
	}
	return out
}

type checker struct {
	p      *ir.Piece
	player *ir.Player
	inst   *instrument.Instrument
	found  map[string]*Finding
	out    []*Finding
	allows map[string]map[int]bool // measures by code
}

// tone is one sounding pitch.
type tone struct {
	pitch theory.Pitch
	key   int
	until timing.Rat
	line  int // guitar string, if it was chosen
	from  ir.Event
}

func (c *checker) run() {
	c.allows = map[string]map[int]bool{}
	for _, a := range c.p.Allows {
		if c.allows[a.Code] == nil {
			c.allows[a.Code] = map[int]bool{}
		}
		c.allows[a.Code][a.Measure] = true
	}
	var events []ir.Event
	c.p.Events(c.player.ID, timing.Rat{}, c.p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			events = append(events, e)
		}
		return true
	})
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Less(events[j].At) })
	low, _, ranged := theory.ParsePitch(c.inst.Low)
	high, _, _ := theory.ParsePitch(c.inst.High)
	var held []tone // sounding, but struck earlier
	for i := 0; i < len(events); {
		at := events[i].At
		held = slices.DeleteFunc(held, func(t tone) bool { return !at.Less(t.until) })
		var now []tone
		var drums []ir.Event
		for ; i < len(events) && events[i].At.Cmp(at) == 0; i++ {
			e := events[i]
			if e.Note.Drum != "" {
				drums = append(drums, e)
			}
			for _, x := range e.Note.Pitches {
				t := tone{x, x.MIDI(), at.Add(e.Length), e.Note.String, e}
				if ranged && (t.key < low.MIDI() || t.key > high.MIDI()) {
					c.outside(t, low, high)
					continue
				}
				if !slices.ContainsFunc(now, func(o tone) bool { return o.key == t.key }) {
					now = append(now, t)
				}
			}
		}
		if len(now) > 0 {
			held = slices.DeleteFunc(held, func(t tone) bool {
				return slices.ContainsFunc(now, func(o tone) bool { return o.key == t.key })
			})
			c.together(now, held)
			held = append(held, now...)
		}
		if c.inst.Kind == instrument.Kit {
			c.drums(drums)
		}
	}
}

func (c *checker) together(now, held []tone) {
	switch c.inst.Kind {
	case instrument.Fretted:
		c.strings(now, held)
	case instrument.Bowed:
		c.strings(now, nil) // players break a long chord, so only notes struck together count
	case instrument.Wind:
		if all := append(slices.Clone(now), held...); len(all) > 1 {
			c.report("P202", now[0].from, Certain, fmt.Sprintf("%s plays one note at a time, but here are %s.", upper(c.a()), list(names(all))),
				"Keep one of them, or give the others to another player.", "")
		}
	case instrument.Keyboard:
		c.hands(now)
	}
}

func (c *checker) outside(t tone, low, high theory.Pitch) {
	word, limit, help := "low", low, "The lowest note is "
	if t.key > high.MIDI() {
		word, limit, help = "high", high, "The highest note is "
	}
	sure := Certain
	why := fmt.Sprintf("Certain, for %s from %s to %s.", c.a(), low, high)
	switch k := c.inst.Kind; {
	case k == instrument.Fretted:
		why = fmt.Sprintf("Certain, for %s with %d frets.", c.tuned(), c.inst.Frets)
	case k == instrument.Bowed && word == "low":
		why = "Certain, for " + c.tuned() + "."
	case k == instrument.Wind || k == instrument.Bowed:
		sure, why = Likely, "Likely: some players can go further."
	}
	c.report("P101", t.from, sure, fmt.Sprintf("%s is too %s for %s.", t.pitch, word, c.a()), help+limit.String()+". Move the note, or choose another instrument.", why)
}

func (c *checker) tuned() string {
	return c.a() + " tuned " + strings.Join(c.inst.Open, " ")
}

// strings looks for a way to give each note its own string.
func (c *checker) strings(now, held []tone) {
	all := append(slices.Clone(now), held...)
	if c.fits(all) {
		return
	}
	// Explain it with as few notes as possible.
	bad := all
	for i := 0; i < len(bad); {
		if less := slices.Delete(slices.Clone(bad), i, i+1); !c.fits(less) {
			bad = less
		} else {
			i++
		}
	}
	on := map[int]bool{} // strings that could play any of them
	for _, t := range bad {
		for s := range c.inst.Open {
			if c.reaches(t, s) {
				on[s] = true
			}
		}
	}
	ns := names(bad)
	message := fmt.Sprintf("%s cannot sound together on %s: they share %d strings.", list(ns), c.a(), len(on))
	if len(on) == 1 {
		message = fmt.Sprintf("%s cannot sound together on %s: both need the same string.", list(ns), c.a())
	}
	if len(bad) > len(c.inst.Open) {
		message = fmt.Sprintf("%s has %d strings, so it cannot play %d notes at once.", upper(c.a()), len(c.inst.Open), len(bad))
	}
	help := "Move one of them to another octave, or give it to another player."
	if slices.ContainsFunc(bad, func(t tone) bool { return t.from.At.Less(now[0].from.At) }) {
		help = "Make the earlier note shorter, or move one of them to another octave."
	}
	c.report("P201", now[0].from, Certain, message, help, "Certain, for "+c.tuned()+".")
}

func (c *checker) reaches(t tone, s int) bool {
	if t.line > 0 {
		return len(c.inst.Open)-t.line == s
	}
	open, _, _ := theory.ParsePitch(c.inst.Open[s])
	return t.key >= open.MIDI() && (c.inst.Frets == 0 || t.key <= open.MIDI()+c.inst.Frets)
}

func (c *checker) fits(tones []tone) bool {
	if len(tones) > len(c.inst.Open) {
		return false
	}
	used := make([]bool, len(c.inst.Open))
	var try func(int) bool
	try = func(i int) bool {
		if i == len(tones) {
			return true
		}
		for s := range used {
			if !used[s] && c.reaches(tones[i], s) {
				used[s] = true
				if try(i + 1) {
					return true
				}
				used[s] = false
			}
		}
		return false
	}
	return try(0)
}

// widest is more semitones than any hand reaches: a thirteenth.
const widest = 21

func (c *checker) hands(now []tone) {
	var keys []int
	for _, t := range now {
		if !slices.Contains(t.from.Note.Marks, "strum") { // rolled, so the hand can move
			keys = append(keys, t.key)
		}
	}
	slices.Sort(keys)
	hands, fingers := 0, 0
	reach, finger := -1, -1
	for _, k := range keys {
		if k > reach {
			hands++
			reach = k + widest
		}
		if k > finger {
			fingers++
			finger = k + 2
		}
	}
	const help = "Leave out some notes, or write strum to play them one after the other."
	switch {
	case hands > 2:
		c.report("P203", now[0].from, Certain, fmt.Sprintf("These notes are too far apart for two hands: %s.", list(names(now))), help, "Certain: no hand reaches further than 21 semitones.")
	case fingers > 10:
		c.report("P203", now[0].from, Certain, fmt.Sprintf("These %d notes need more than ten fingers.", len(keys)), help, "Certain, even if one finger plays two neighbouring keys.")
	}
}

func (c *checker) drums(events []ir.Event) {
	var hands []string
	for _, e := range events {
		if d := e.Note.Drum; d != "kick" && d != "hihat" && !slices.Contains(hands, d) {
			hands = append(hands, d)
		}
	}
	if len(hands) > 2 {
		c.report("P203", events[0], Certain, "A drummer has two hands, but here are "+list(hands)+".", "Leave out one of them, or use a second player.", "Certain, with the kick and the hi-hat played by the feet.")
	}
}

func (c *checker) report(code string, e ir.Event, sure Certainty, message, help, why string) {
	m := c.measure(e.At)
	if c.allows[code][m] {
		return
	}
	key := fmt.Sprint(code, e.Note.Origin.File, e.Note.Origin.Start, message)
	if f := c.found[key]; f != nil {
		f.Count++
		return
	}
	w := c.p.Timeline.Measures[m]
	beat := e.At.Sub(w.Start).Times(w.Meter.Unit).Add(timing.R(1, 1))
	f := &Finding{
		Code: code, Message: message, Help: help, Why: why, Certainty: sure, Piece: strings.Trim(c.p.Name, `"`), Player: c.called(),
		Measure: w.Number, Beat: shortBeat(beat), Count: 1, Origin: e.Note.Origin, Call: e.Call,
	}
	c.found[key] = f
	c.out = append(c.out, f)
}

func (c *checker) measure(at timing.Rat) int {
	t := c.p.Timeline.Measures
	return sort.Search(len(t), func(i int) bool { return at.Less(t[i].Start) }) - 1
}

// shortBeat shows a beat, such as 2 or 2.5.
func shortBeat(b timing.Rat) string {
	if b.Den() == 1 {
		return b.String()
	}
	return strconv.FormatFloat(float64(b.Num())/float64(b.Den()), 'g', 3, 64)
}

func (c *checker) called() string {
	if l := c.player.Label; l != "" {
		return l
	}
	if c.player.ID != c.player.Instrument {
		return c.player.ID + " (" + c.player.Instrument + ")"
	}
	return c.player.ID
}

// a is the instrument with its article: "a bass guitar".
func (c *checker) a() string {
	var out strings.Builder
	for i, r := range c.inst.Name {
		if r >= 'A' && r <= 'Z' && i > 0 {
			out.WriteByte(' ')
		}
		out.WriteRune(r)
	}
	name := strings.ToLower(out.String())
	if strings.ContainsRune("aeiou", rune(name[0])) && !strings.HasPrefix(name, "eu") && !strings.HasPrefix(name, "uk") {
		return "an " + name
	}
	return "a " + name
}

func upper(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func names(tones []tone) []string {
	slices.SortStableFunc(tones, func(a, b tone) int { return a.key - b.key })
	var out []string
	for _, t := range tones {
		out = append(out, t.pitch.String())
	}
	return out
}

func list(names []string) string {
	n := len(names)
	if n < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
}
