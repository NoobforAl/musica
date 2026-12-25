package sound

import (
	"fmt"
	"slices"
	"strings"

	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

// maxEffects is the most that a player, a piece or main can have. The engine checks it too.
const maxEffects = 16

// Effect changes a sound: a filter, a compressor, an echo.
type Effect struct {
	Kind   string             `json:"kind"`
	Name   string             `json:"name,omitempty"` // to tell two of a kind apart
	Values map[string]float64 `json:"values"`         // by the names of the plan; times are in seconds
	Plugin *Plugin            `json:"plugin,omitempty"`
	Length timing.Rat         `json:"length,omitzero"` // of a delay that is a note, in place of its seconds
}

// value is one number of an effect.
type value struct {
	name      string // in the plan
	word      string // that stands before it, or empty for those that come first
	unit      unit
	low, high float64
	usual     float64 // if it is not written
	needed    bool
	scale     float64 // from what is written to what the plan has
}

var effects = map[string][]value{
	"lowpass":  {{"hertz", "", hertz, lowest, highest, 0, true, 1}, {"sharp", "sharp", percent, 0, 100, 0, false, 0.01}},
	"highpass": {{"hertz", "", hertz, lowest, highest, 0, true, 1}, {"sharp", "sharp", percent, 0, 100, 0, false, 0.01}},
	"boost":    {{"hertz", "", hertz, lowest, highest, 0, true, 1}, {"decibels", "", decibels, -24, 24, 0, true, 1}},
	"compressor": {
		{"decibels", "", decibels, -60, 0, 0, true, 1}, {"ratio", "ratio", count, 1, 20, 4, false, 1},
		{"attack", "attack", millis, 0, 1000, 10, false, 0.001}, {"release", "release", millis, 0, 5000, 120, false, 0.001},
		{"gain", "gain", decibels, 0, 24, 0, false, 1},
	},
	"distortion": {{"amount", "", percent, 0, 100, 0, true, 0.01}},
	"chorus":     {{"amount", "", percent, 0, 100, 0, true, 0.01}},
	"plugin":     nil,
	"delay": {
		{"seconds", "", millis, 1, LongestDelay * 1000, 0, true, 0.001}, {"amount", "", percent, 0, 100, 40, false, 0.01},
		{"feedback", "feedback", percent, 0, 95, 0, false, 0.01},
	},
}

// LongestDelay is the longest time between two echoes, in seconds.
const LongestDelay = 4

// Options are the words that can follow an effect, such as sharp after lowpass.
func Options(effect string) (out []string) {
	for _, v := range effects[effect] {
		if v.word != "" {
			out = append(out, v.word)
		}
	}
	return out
}

// ReadEffects reads effects { }. What is written wrongly is reported and left out.
func ReadEffects(block syntax.Property, fail Fail) (out []Effect) {
	for _, p := range block.Block {
		if e, ok := readEffect(p, fail); ok {
			out = append(out, e)
		}
	}
	if len(block.Block) > maxEffects {
		fail(block.Name.Span, "E221", fmt.Sprintf("There are %d effects here, but Musica uses %d at most.", len(block.Block), maxEffects), "Remove some of them.")
		return nil
	}
	seen := map[string]bool{}
	for i, e := range out {
		if e.Name != "" && seen[e.Name] {
			fail(block.Block[i].Name.Span, "E221", "There are two effects called "+e.Name+".", "Choose another name for one of them.")
		}
		seen[e.Name] = true
	}
	return out
}

func readEffect(p syntax.Property, fail Fail) (Effect, bool) {
	r := read(p, fail)
	e := Effect{Kind: p.Name.Text, Values: map[string]float64{}}
	if e.Kind == "plugin" {
		e.Plugin = r.plugin()
	}
	var options []value
	for _, v := range effects[e.Kind] {
		e.Values[v.name] = v.usual * v.scale
		if v.word != "" {
			options = append(options, v)
			continue
		}
		if v.name == "seconds" && r.length(&e.Length) {
			delete(e.Values, "seconds")
			continue
		}
		if v.needed || r.starts() {
			e.Values[v.name] = r.amount(v.unit, v.low, v.high) * v.scale
		}
	}
	seen := map[string]bool{}
	for r.more() {
		at := r.rest[0].Span
		if r.rest[0].Is("as") {
			r.name(&e)
			continue
		}
		word := r.option(Options(e.Kind)...)
		if seen[word] {
			r.wrong(at, word+" is here twice.", "Remove one of them.")
		}
		seen[word] = true
		if i := slices.IndexFunc(options, func(v value) bool { return v.word == word }); i >= 0 {
			r.what = word
			e.Values[options[i].name] = r.amount(options[i].unit, options[i].low, options[i].high) * options[i].scale
			r.what = ""
		}
	}
	return e, !r.bad
}

// name reads as sweep.
func (r *reader) name(e *Effect) {
	if len(r.rest) < 2 || r.rest[1].Kind != syntax.Word {
		r.wrong(r.rest[0].Span, "A name is missing here.", "Write one after as, such as lowpass 300 Hz as sweep")
		return
	}
	t := r.rest[1]
	_, taken := effects[t.Text]
	if taken || syntax.Taken(t.Text) != "" || slices.Contains(syntax.Words("setup"), t.Text) {
		r.wrong(t.Span, fmt.Sprintf("%q cannot be the name of an effect, because it is a Musica word.", t.Text), "Choose another, such as sweep.")
		return
	}
	e.Name, r.rest = t.Text, r.rest[2:]
}

// Find looks for the effect that a word means: its name, or its kind if there is only one of
// that kind. It returns -1 if there is none, and -2 if there are several.
func Find(list []Effect, word string) int {
	found := -1
	for i, e := range list {
		switch {
		case e.Name == word:
			return i
		case e.Kind == word && found != -1:
			found = -2
		case e.Kind == word:
			found = i
		}
	}
	return found
}

// ReadChange reads what an effect changes to, such as 300 Hz to 4000 Hz, or feedback 20%.
// value is the name of the number that changes.
func ReadChange(p syntax.Property, kind string, fail Fail) (value string, from, to float64, ok bool) {
	r := read(p, fail)
	r.kind = kind + " change"
	var word string
	if r.more() && r.rest[0].Kind == syntax.Word && !syntax.IsLength(r.rest[0].Text) {
		if word = r.option(Options(kind)...); word == "" {
			return "", 0, 0, false
		}
		r.what = word
	}
	for _, v := range effects[kind] {
		if v.word != word || word == "" && !r.fits(v.unit) && kind == "boost" {
			continue
		}
		if v.name == "seconds" {
			if r.more() && r.rest[0].Kind != syntax.Percent {
				r.wrong(p.Name.Span, "The time of a delay always stays the same.", "Change how loud it is: "+examples[r.kind])
			}
			continue
		}
		from = r.amount(v.unit, v.low, v.high) * v.scale
		if to = from; r.more() && r.option("to") != "" {
			to = r.amount(v.unit, v.low, v.high) * v.scale
		}
		r.end()
		return v.name, from, to, !r.bad
	}
	r.needs("a value")
	return "", 0, 0, false
}

// fits reports whether the next number has this unit.
func (r *reader) fits(u unit) bool {
	at := 0
	if len(r.rest) > 0 && (r.rest[0].Is("-") || r.rest[0].Is("+")) {
		at = 1
	}
	return len(r.rest) > at+1 && u.words[strings.ToLower(r.rest[at+1].Text)] != 0
}

// length reads the length of a note, such as eighth.
func (r *reader) length(to *timing.Rat) bool {
	if !r.more() || r.rest[0].Kind != syntax.Word || !syntax.IsLength(r.rest[0].Text) {
		return false
	}
	x, ok := timing.ParseLength(r.rest[0].Text)
	if ok {
		*to, r.rest = x, r.rest[1:]
	}
	return ok
}
