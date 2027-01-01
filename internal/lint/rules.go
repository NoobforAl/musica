package lint

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	"musicalang/internal/lint/playability"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// Certainty says how sure a finding is.
type Certainty int

const (
	Certain Certainty = iota // nobody can play it on this instrument
	Likely                   // beyond the player of the chosen profile
	Hint                     // a rule of thumb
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
		"Each string of a guitar or a violin sounds one note at a time. Musica tries every way to share the notes among the strings, and warns if there is none. On fretted instruments a note that should still sound also keeps its string.",
		"chord E2 F2 on a guitar: both are only on the lowest string"},
	{"P202", "Several notes at once on an instrument that plays one",
		"Winds, brass and voices make one note at a time.",
		"chord C5 E5 on a flute"},
	{"P203", "Too many notes at once for one person",
		"A pianist has two hands and ten fingers. Musica warns if the notes that start together need three hands, even if each hand spans 21 semitones, or more than ten fingers, even if one finger takes two neighbouring keys. A drummer has two hands for the drums, and two feet for the kick and the hi-hat.",
		"chord C1 C4 C7 on a piano"},
	{"P204", "The notes are too far apart for the hand",
		"Musica tries every way to share the notes among the strings, or between two hands on a piano, and warns if the hand is too small for all of them, or has too few fingers. How far a hand reaches depends on the player: choose a profile in muse.toml, or with musica lint --profile.",
		"chord F2 E5 on a guitar: the hand would cover eleven frets"},
	{"P205", "There is no time to move the hand",
		"The hand needs time to jump along a neck or a keyboard. Musica follows every fingering and warns if the hand is late with all of them.",
		"from the first fret to the seventeenth within a sixteenth"},
	{"P206", "The notes follow each other too quickly",
		"Fingers, tongues, bows and sticks have a highest speed. The tempo of the piece counts.",
		"a snare that is struck forty times a second"},
	{"P207", "There is no place to breathe",
		"Winds, brass and voices need air. Between two notes there is time for a quick breath, but not inside a long note, a tie or a legato.",
		"a note of thirty seconds on a flute"},
	{"P208", "The pedal is needed",
		"Some notes on a piano must still sound while the hands play far away from them. That is common and beautiful, with the pedal. It is only a note, because an organ or a harpsichord has no such pedal.",
		"C1 for a whole measure, and after it chord C4 C7"},
	{"P209", "A way of playing that the instrument does not have",
		"Some words mean something only on some instruments: pizzicato is for strings that are played with a bow, and strum is for the chords of a guitar, a harp or a keyboard. Elsewhere Musica ignores the word, in the sound and in the score, and plays the note as usual. An instrument of your own can have a sound for it, with technique.",
		"D4 pizzicato on a piano, or a chord with strum on a violin"},
	{"A101", "Low notes are close together",
		"Below C3, notes closer than a fourth blur into each other. It is only a hint, and is off until muse.toml has rules = [\"playability\", \"arrangement\"].",
		"chord C2 E2 G2 for a piano, or for a cello and a contrabass together"},
	{"T101", "Two parts move in parallel fifths or octaves",
		"In classical harmony each part should be independent, so two of them do not move in fifths or octaves. When they do so for longer, one doubles the other on purpose, and Musica says nothing. It is off until muse.toml has rules = [\"playability\", \"theory\"].",
		"C4 D4 in one voice, and G4 A4 in another"},
	{"T102", "A note does not belong to the key",
		"Such notes are often wanted; this helps to find those that are not. In minor, the raised sixth and seventh belong to the key. It needs a key, such as key D minor, and is off until muse.toml has rules = [\"playability\", \"theory\"].",
		"F4 in D major"},
	{"T103", "A wide leap for a singer",
		"A leap of more than an octave is hard to sing in tune. It is off until muse.toml has rules = [\"playability\", \"theory\"].",
		"C4 E5 for a soprano"},
	{"T104", "A high voice is below a lower one",
		"When voices cross, listeners can lose the melody. It is off until muse.toml has rules = [\"playability\", \"theory\"].",
		"an alto on C5 while the soprano sings A4"},
}

// Options are how strict the checks are.
type Options struct {
	Profile string // a name from playability.Profiles, or "custom"; "" is the usual one
	Limits  playability.Limits
	Sets    []string // which rules, from Sets; none means playability
}

// Sets are the groups of rules that a project can choose.
var Sets = []string{"playability", "arrangement", "theory"}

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
func Piece(p *ir.Piece, o Options) []*Finding {
	var out []*Finding
	if o.Profile == "" {
		o.Profile = playability.Usual
	}
	if o.Profile != "custom" {
		o.Limits = playability.Profiles[o.Profile]
	}
	if o.Sets == nil {
		o.Sets = Sets[:1]
	}
	time := clock(p)
	var all []*checker
	for _, x := range p.Players {
		inst := x.Plays()
		if inst == nil {
			continue
		}
		c := &checker{p: p, player: x, inst: inst, profile: o.Profile, limits: o.Limits, found: map[string]*Finding{}}
		c.read()
		if slices.Contains(o.Sets, "playability") {
			c.run(time)
		}
		all = append(all, c)
	}
	if slices.Contains(o.Sets, "arrangement") {
		crowded(all)
	}
	if slices.Contains(o.Sets, "theory") {
		theoryRules(p, all)
	}
	for _, c := range all {
		out = append(out, c.out...)
	}
	return out
}

type checker struct {
	steps   int // of the search for strings
	p       *ir.Piece
	player  *ir.Player
	events  []ir.Event // its notes, in the order of time
	inst    *instrument.Instrument
	profile string
	limits  playability.Limits
	found   map[string]*Finding
	out     []*Finding
	allows  map[string]map[int]bool // measures by code
	rings   func(timing.Rat) bool   // whether the pedal holds earlier notes there
}

// tone is one sounding pitch.
type tone struct {
	pitch theory.Pitch
	key   int
	until timing.Rat
	line  int // guitar string, if it was chosen
	from  ir.Event
}

// read collects the notes of the player, and the warnings that the composer accepted.
func (c *checker) read() {
	c.allows = map[string]map[int]bool{}
	for _, a := range c.p.Allows {
		if c.allows[a.Code] == nil {
			c.allows[a.Code] = map[int]bool{}
		}
		c.allows[a.Code][a.Measure] = true
	}
	c.p.Events(c.player.ID, timing.Rat{}, c.p.End(), func(e ir.Event) bool {
		if e.Note != nil {
			c.events = append(c.events, e)
		}
		return true
	})
	sort.SliceStable(c.events, func(i, j int) bool { return c.events[i].At.Less(c.events[j].At) })
}

func (c *checker) run(time func(timing.Rat) float64) {
	events := c.events
	low, _, ranged := theory.ParsePitch(c.inst.Low)
	high, _, _ := theory.ParsePitch(c.inst.High)
	if n := len(c.inst.Open); c.inst.Kind == instrument.Bowed && n > 0 {
		// The range is where the instrument sounds well. Players go two and a half octaves up
		// the highest string, as cellists do in Beethoven's quartets.
		top, _, _ := theory.ParsePitch(c.inst.Open[n-1])
		if up := theory.NewKey(top, false).Spell(top.MIDI() + 30); up.MIDI() > high.MIDI() {
			high = up
		}
	}
	var held []tone // sounding, but struck earlier
	var moments []moment
	tied := map[int]timing.Rat{} // keys that go on, and until when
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
		if m := (moment{at: at, time: time(at), held: slices.Clone(held), drums: drums}); len(now) > 0 || len(drums) > 0 {
			for _, t := range now {
				if end, ok := tied[t.key]; ok && end.Cmp(at) == 0 {
					m.held = append(m.held, t)
				} else {
					m.now = append(m.now, t)
				}
				delete(tied, t.key)
				if t.from.Note.Tie {
					tied[t.key] = t.until
				}
			}
			m.held = slices.DeleteFunc(m.held, func(t tone) bool {
				return slices.ContainsFunc(m.now, func(o tone) bool { return o.key == t.key })
			})
			moments = append(moments, m)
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
	c.rings = c.p.PedalHolds(c.player.ID)
	c.hard(moments)
	c.breath(events, time)
	c.ways()
}

// ways reports words such as pizzicato on a piano. A word that stands for many notes of a line
// is one finding.
func (c *checker) ways() {
	if !c.inst.HasPedal() {
		for _, w := range c.p.PedalWords(c.player.ID) {
			at := ir.Event{At: w.At, Note: &ir.Note{Origin: w.Origin}}
			c.report("P209", at, Certain, fmt.Sprintf("pedal does nothing on %s, so Musica ignores this word.", c.a()), "Leave it out. To join the notes, write legato.", "")
		}
	}
	first := map[string]*Finding{}
	for _, e := range c.events {
		for _, mark := range c.inst.Ignored(e.Note.Marks) {
			key := fmt.Sprint(mark, " ", e.Note.Origin.File, " ", e.Note.Origin.Line)
			if f := first[key]; f != nil {
				if !c.allows["P209"][c.p.At(e.At)] {
					f.Count++
				}
				continue
			}
			n := len(c.out)
			c.report("P209", e, Certain, fmt.Sprintf("%s does nothing on %s, so Musica ignores this word.", mark, c.a()), c.instead(mark), "")
			if len(c.out) > n {
				first[key] = c.out[n]
			}
		}
	}
}

// instead suggests what to write in place of a word that the instrument does not have.
func (c *checker) instead(mark string) string {
	switch {
	case mark == "strum" && c.inst.Kind == instrument.Bowed:
		return "To strum the strings with the fingers, write pizzicato strum."
	case mark == "pizzicato" && c.inst.Tone == "plucked":
		return "Leave it out. " + upper(c.a()) + " is always plucked."
	case mark == "pizzicato" && c.inst.Kind != instrument.Kit:
		return "For short notes, write staccato."
	}
	return "Leave it out."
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

// maxSteps ends the search for one player. After it, everything counts as playable.
const maxSteps = 20_000_000

func (c *checker) fits(tones []tone) bool {
	if len(tones) > len(c.inst.Open) {
		return false
	}
	used := make([]bool, len(c.inst.Open))
	var try func(int) bool
	try = func(i int) bool {
		if c.steps++; c.steps > maxSteps {
			return true
		}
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

// together counts the hands and fingers that notes on a keyboard need at least.
func together(now []tone) (hands, fingers int) {
	var keys []int
	for _, t := range now {
		if !slices.Contains(t.from.Note.Marks, "strum") { // rolled, so the hand can move
			keys = append(keys, t.key)
		}
	}
	slices.Sort(keys)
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
	return hands, fingers
}

func (c *checker) hands(now []tone) {
	hands, fingers := together(now)
	const help = "Leave out some notes, or write strum to play them one after the other."
	switch {
	case hands > 2:
		c.report("P203", now[0].from, Certain, fmt.Sprintf("These notes are too far apart for two hands: %s.", list(names(now))), help, "Certain: no hand reaches further than 21 semitones.")
	case fingers > 10:
		c.report("P203", now[0].from, Certain, fmt.Sprintf("These %d notes need more than ten fingers.", len(now)), help, "Certain, even if one finger plays two neighbouring keys.")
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
	m := c.p.At(e.At)
	if c.allows[code][m] {
		return
	}
	key := fmt.Sprint(code, e.Note.Origin.File, e.Note.Origin.Start, message)
	if f := c.found[key]; f != nil {
		f.Count++
		return
	}
	w := c.p.Timeline.Measures[m]
	f := &Finding{
		Code: code, Message: message, Help: help, Why: why, Certainty: sure, Piece: strings.Trim(c.p.Name, `"`), Player: c.called(),
		Measure: w.Number, Beat: Beat(w, e.At), Count: 1, Origin: e.Note.Origin, Call: e.Call,
	}
	c.found[key] = f
	c.out = append(c.out, f)
}

// Beat is the beat of a position in its measure, such as 2 or 2.5.
func Beat(w ir.Measure, at timing.Rat) string {
	b := at.Sub(w.Start).Times(w.Meter.Unit).Add(timing.R(1, 1))
	if b.Den() == 1 {
		return b.String()
	}
	return strconv.FormatFloat(float64(b.Num())/float64(b.Den()), 'g', 3, 64)
}

func (c *checker) called() string { return Called(c.player) }

// Called is how messages name a player.
func Called(p *ir.Player) string {
	if p.Label != "" {
		return p.Label
	}
	if p.ID != p.Instrument {
		return p.ID + " (" + p.Instrument + ")"
	}
	return p.ID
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
