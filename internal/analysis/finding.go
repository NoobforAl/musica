package analysis

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"musicalang/internal/ir"
	"musicalang/internal/lint"
	"musicalang/internal/timing"
)

// Kind says how a finding is meant.
type Kind string

const (
	Fact           Kind = "fact"           // it can be read in the notes
	Observation    Kind = "observation"    // a named rule of music finds it
	Interpretation Kind = "interpretation" // others can hear it in another way
)

// Rules are all findings, by code. They have the same form as the rules of musica lint.
var Rules = []lint.Rule{
	{Code: "M101", Title: "A dissonance comes and goes by leap",
		About:   "A note that does not belong to its chord sounds natural when a step leads to it, or away from it, or when it was held from the chord before. This one has none of these, and it rubs against another note by a semitone. It counts in the styles general, classical, baroque and romantic.",
		Example: "C4 E4 G4 in the piano, while the violin leaps from C5 to F#5 and on to C5"},
	{Code: "M102", Title: "The music moves to another key",
		About:   "The notes of these measures fit another key clearly better than the key of the piece. Four measures or more are needed. Musica compares them with what listeners found usual in each key (Krumhansl and Kessler, 1982).",
		Example: "eight measures with F# and D major chords in a piece in C major"},
	{Code: "M103", Title: "Two parts move in parallel fifths or octaves",
		About:   "Two independent parts lose their independence for a moment. When one of them doubles the other on purpose, as an instrument that plays along with a singer, Musica says nothing about octaves. It counts in the styles classical and baroque, and never between guitars.",
		Example: "C4 D4 in one voice, and G4 A4 in another"},
	{Code: "M104", Title: "A high voice is below a lower one",
		About:   "When singers cross, listeners can lose the melody. It counts in the styles classical and baroque.",
		Example: "an alto on C5 while the soprano sings A4"},
	{Code: "M105", Title: "The chord stays the same for a long time",
		About:   "One chord lasts for eight measures or more. In the styles minimalist, contemporary and experimental that is usual, and Musica says nothing.",
		Example: "ten measures on C major"},
	{Code: "M106", Title: "The end does not come to rest",
		About:   "The last chord is not the home chord of the key. An open end can be meant.",
		Example: "a piece in C major that ends with G B D"},
	{Code: "M107", Title: "The notes fit another key better than the written one",
		About:   "The written key decides how sharps and flats are printed. If another key fits the notes of the whole piece much better, the score is harder to read.",
		Example: "key C major, but nearly every F is F#"},
	{Code: "M201", Title: "Large leaps follow each other",
		About:   "Three large leaps in a row are hard to follow, and hard to sing. For singers a leap is large from a minor sixth, for keyboards from more than an octave, and for others from a major sixth. Broken chords, a bass and other accompaniment do not count.",
		Example: "C4 A5 C5 B5 for a violin"},
	{Code: "M202", Title: "A wide leap is not balanced",
		About:   "After a leap of more than an octave, melodies usually turn back. This one goes on in the same direction.",
		Example: "C4 E5 G5"},
	{Code: "M203", Title: "The melody uses only a few notes",
		About:   "The highest melody moves sixteen times or more within a major third. In the styles minimalist and experimental that is usual, and Musica says nothing.",
		Example: "C4 D4 C4 D4 for four measures"},
	{Code: "M204", Title: "An idea comes back",
		About:   "A group of notes that returns holds a melody together. Musica finds it by its steps and lengths, also higher or lower, upside down, backwards, or with one note changed.",
		Example: "the four notes at the start of Beethoven's fifth symphony"},
	{Code: "M301", Title: "Everybody keeps the same rhythm for long",
		About:   "All players with a pitch repeat the same rhythm for eight measures or more. Drums do not count, because a steady beat is their task. In the style minimalist that is usual, and Musica says nothing.",
		Example: "eight measures in which everybody plays four quarters"},
	{Code: "M302", Title: "Three against two",
		About:   "One player divides the beat in three while another divides it in two. It is a fine effect, and needs care in rehearsal.",
		Example: "a triplet in the right hand over two eighths in the left"},
	{Code: "M303", Title: "The accents fall between the beats",
		About:   "In these measures most notes start on a weak place and last over a strong one. Musica counts it as Longuet-Higgins and Lee did (1984).",
		Example: "eighth quarter quarter quarter eighth"},
	{Code: "M304", Title: "The number of notes changes suddenly",
		About:   "From one measure to the next there are at least four times as many notes in a second, or four times fewer. It is a strong effect, at the start of a section for example.",
		Example: "a measure with one chord, then one full of sixteenths"},
	{Code: "M401", Title: "A passage returns",
		About:   "Two measures or more come back with the same notes, or all of them higher or lower.",
		Example: "measures 1 to 4 again in measures 9 to 12"},
	{Code: "M402", Title: "A new part seems to begin",
		About:   "The music before and after this place differs clearly, and each side is alike in itself (Foote, 2000). Musica looks for it only if the piece has no sections.",
		Example: "eight calm measures, then eight quick ones"},
	{Code: "M501", Title: "The tension is highest here",
		About:   "Musica adds up dissonance, distance from the key, height, number of notes, loudness and changes of chord. It is a formula, not a measurement of feelings.",
		Example: "loud, high and dense music with many dissonances"},
	{Code: "M502", Title: "The tension hardly changes",
		About:   "In a piece of 16 measures or more, all measures have about the same tension. In the styles minimalist and experimental that is usual, and Musica says nothing.",
		Example: "sixteen measures, all equally loud, high and dense"},
	{Code: "M601", Title: "A section has little in common with the others",
		About:   "None of its measures is like a measure of another section, and it uses none of the ideas that come back.",
		Example: "a middle part with new notes, rhythms and chords"},
}

// Known reports whether there is a finding with this code.
func Known(code string) bool {
	return slices.ContainsFunc(Rules, func(r lint.Rule) bool { return r.Code == code })
}

// Place is a place in the music and in the source.
type Place struct {
	Label   string       `json:"label,omitempty"`
	Measure int          `json:"measure"`      // the number that is written
	To      int          `json:"to,omitempty"` // the last measure, if there are several
	Beat    string       `json:"beat,omitempty"`
	Player  string       `json:"player,omitempty"`
	Origin  ir.Origin    `json:"origin"`
	Call    *ir.Instance `json:"-"` // the use of a pattern that it comes from

	at int // the index of the measure
}

// Finding is one thing that Musica noticed.
type Finding struct {
	Code       string   `json:"code"`
	Kind       Kind     `json:"kind"`
	Severity   string   `json:"severity,omitempty"` // as in the messages of Musica
	Title      string   `json:"title"`
	Message    string   `json:"message"`
	Evidence   []string `json:"evidence"`             // what was measured
	Confidence float64  `json:"confidence,omitempty"` // from 0 to 1, only where it is calculated
	Place      Place    `json:"place"`
	Also       []Place  `json:"also,omitempty"`
	More       int      `json:"more,omitempty"` // how many more like this were left out
}

// Where names the place: measure 8, beat 2, vi.
func (p *Place) Where() string {
	w := fmt.Sprintf("measure %d", p.Measure)
	if p.To > p.Measure {
		w = fmt.Sprintf("measures %d to %d", p.Measure, p.To)
	} else if p.Beat != "" {
		w += ", beat " + p.Beat
	}
	if p.Player != "" {
		w += ", " + p.Player
	}
	return w
}

// most is how many findings with one code are shown.
const most = 5

func (a *analyzer) add(f Finding) {
	if a.style.quiet[f.Code] || a.allows[f.Code][f.Place.at] {
		return
	}
	for _, r := range Rules {
		if r.Code == f.Code {
			f.Title = r.Title
		}
	}
	a.found = append(a.found, &f)
}

// findings are in the order of the music. Too many of one kind would hide the others.
func (a *analyzer) findings() []*Finding {
	slices.SortStableFunc(a.found, func(x, y *Finding) int {
		return cmp.Or(x.Place.at-y.Place.at, strings.Compare(x.Code, y.Code))
	})
	last := map[string]*Finding{}
	count := map[string]int{}
	out := []*Finding{}
	for _, f := range a.found {
		if count[f.Code]++; count[f.Code] > most {
			last[f.Code].More++
			continue
		}
		last[f.Code] = f
		out = append(out, f)
	}
	return out
}

// allowed reports whether the composer accepted a rule at a position.
func (a *analyzer) allowed(code string, bar int) bool { return a.allows[code][bar] }

func (a *analyzer) at(l *line, e *event) Place {
	b := a.bars[e.bar]
	return Place{Measure: b.Number, Beat: lint.Beat(b.Measure, e.At), Player: l.name(), Origin: e.Note.Origin, Call: e.Call, at: e.bar}
}

// span is a place of whole measures. It points to the first note in them.
func (a *analyzer) span(from, to int) Place {
	p := Place{Measure: a.bars[from].Number, To: a.bars[to-1].Number, at: from}
	if to-1 == from {
		p.To = 0
	}
	if e := a.first(from, to); e != nil {
		p.Origin, p.Call = e.Note.Origin, e.Call
	}
	return p
}

// first is the first note in some measures.
func (a *analyzer) first(from, to int) *event {
	var best *event
	start, end := a.bars[from].Start, a.bars[to-1].End()
	for _, l := range a.lines {
		i, _ := slices.BinarySearchFunc(l.events, start, func(e event, at timing.Rat) int { return e.At.Cmp(at) })
		if i < len(l.events) && l.events[i].At.Less(end) && (best == nil || l.events[i].At.Less(best.At)) {
			best = &l.events[i]
		}
	}
	if best != nil {
		return best
	}
	for _, l := range a.lines { // nothing starts here, so it is a note that goes on, or the last one
		i, _ := slices.BinarySearchFunc(l.events, start, func(e event, at timing.Rat) int { return e.At.Cmp(at) })
		if i > 0 && (best == nil || best.At.Less(l.events[i-1].At)) {
			best = &l.events[i-1]
		}
	}
	return best
}

func beatAt(b *bar, at timing.Rat) string { return lint.Beat(b.Measure, at) }
