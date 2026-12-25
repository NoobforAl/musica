// Package sound describes sounds that people design themselves: the built-in synth.
package sound

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
)

// Fail reports a mistake.
type Fail func(at source.Span, code, message, help string) *diag.Diagnostic

// Units are the words after a number.
var Units = []string{"Hz", "dB", "ms", "seconds", "cents"}

// unit is what a number counts. The words are compared without capital letters.
type unit struct {
	name  string             // what is missing if there is no number: a frequency
	shown string             // Hz
	words map[string]float64 // how many of shown each word is
}

var (
	hertz    = unit{"a frequency", "Hz", map[string]float64{"hz": 1, "khz": 1000}}
	decibels = unit{"decibels", "dB", map[string]float64{"db": 1}}
	cents    = unit{"cents", "cents", map[string]float64{"cent": 1, "cents": 1}}
	millis   = unit{"a time", "ms", map[string]float64{"ms": 1, "second": 1000, "seconds": 1000}}
	percent  = unit{"a percentage", "%", nil}
	count    = unit{"a number", "", nil}
)

// examples show how each word is written.
var examples = map[string]string{
	"wave":       "wave saw 100%",
	"attack":     "attack 20 ms",
	"decay":      "decay 300 ms",
	"sustain":    "sustain 70%",
	"release":    "release 600 ms",
	"lowpass":    "lowpass 1200 Hz sharp 30%",
	"highpass":   "highpass 80 Hz",
	"vibrato":    "vibrato 5 Hz 20 cents",
	"boost":      "boost 2000 Hz 4 dB",
	"compressor": "compressor -18 dB ratio 4",
	"distortion": "distortion 30%",
	"chorus":     "chorus 30%",
	"delay":      "delay eighth 35% feedback 40%",

	"plugin": `plugin "Surge XT" { "Filter 1 Cutoff" 40% }`,

	// at a measure
	"lowpass change":    "lowpass 300 Hz to 4000 Hz",
	"highpass change":   "highpass 80 Hz to 1000 Hz",
	"boost change":      "boost 0 dB to 6 dB",
	"compressor change": "compressor -10 dB to -20 dB",
	"distortion change": "distortion 0% to 40%",
	"chorus change":     "chorus 0% to 50%",
	"delay change":      "delay 0% to 40%",
	"plugin change":     `plugin "Filter 1 Cutoff" 20% to 80%`,
}

// reader reads the values of one word from left to right. After the first mistake it stops.
type reader struct {
	p    syntax.Property
	rest []syntax.Token
	fail Fail
	bad  bool
	kind string // the word whose example is shown
	what string // the word that the number belongs to, if it is not the first one
}

func read(p syntax.Property, fail Fail) *reader {
	return &reader{p: p, rest: p.Values, fail: fail, kind: p.Name.Text}
}

func (r *reader) wrong(at source.Span, message, help string) {
	if !r.bad {
		r.fail(at, "E221", message, help)
	}
	r.bad = true
}

func (r *reader) needs(what string) {
	r.wrong(r.p.Name.Span, r.word()+" needs "+what+".", "Write "+examples[r.kind])
}

func (r *reader) word() string {
	if r.what != "" {
		return r.what
	}
	return r.p.Name.Text
}

// more reports whether there are values left to read.
func (r *reader) more() bool { return !r.bad && len(r.rest) > 0 }

// option reads the next word, which must be one of these. It returns "" if it is not.
func (r *reader) option(allowed ...string) string {
	if !r.more() {
		return ""
	}
	t := r.rest[0]
	if t.Kind == syntax.Word && slices.Contains(allowed, t.Text) {
		r.rest = r.rest[1:]
		return t.Text
	}
	help := "Remove it."
	if len(allowed) > 0 {
		help = "Write " + examples[r.kind]
	}
	words := map[string]bool{}
	for _, w := range allowed {
		words[w] = true
	}
	if c := syntax.Closest(t.Text, words); c != "" {
		help = "Did you mean " + c + "?"
	}
	r.wrong(t.Span, fmt.Sprintf("%q does not belong to %s.", t.Text, r.p.Name.Text), help)
	return ""
}

// end reports anything that is left over.
func (r *reader) end() { r.option() }

// starts reports whether a number comes next.
func (r *reader) starts() bool {
	return r.more() && (r.rest[0].Kind == syntax.Number || r.rest[0].Kind == syntax.Percent || r.rest[0].Is("-") || r.rest[0].Is("+"))
}

// amount reads a number with its unit, and checks its limits.
func (r *reader) amount(u unit, low, high float64) float64 {
	if r.bad {
		return low
	}
	sign, at := 1.0, 0
	if len(r.rest) > 0 && (r.rest[0].Is("-") || r.rest[0].Is("+")) {
		at = 1
		if r.rest[0].Is("-") {
			sign = -1
		}
	}
	kind := syntax.Number
	if u.shown == "%" {
		kind = syntax.Percent
	}
	if len(r.rest) <= at || r.rest[at].Kind != kind {
		r.needs(u.name)
		return low
	}
	n, err := strconv.ParseFloat(r.rest[at].Text, 64)
	if err != nil {
		r.needs(u.name)
		return low
	}
	last := at
	if u.words != nil {
		last++
		factor := 0.0
		if len(r.rest) > last {
			factor = u.words[strings.ToLower(r.rest[last].Text)]
		}
		if factor == 0 {
			r.wrong(r.rest[at].Span, fmt.Sprintf("Musica does not know what %s counts here.", r.rest[at].Text), fmt.Sprintf("Write the unit after it: %s %s", r.rest[at].Text, u.shown))
			return low
		}
		n *= factor
	}
	n *= sign
	if n < low || n > high {
		show := func(x float64) string {
			s := strconv.FormatFloat(x, 'f', -1, 64)
			if u.shown == "%" {
				return s + "%"
			}
			return strings.TrimSpace(s + " " + u.shown)
		}
		r.wrong(r.rest[0].Span.To(r.rest[last].Span), fmt.Sprintf("%s cannot be %s.", r.word(), show(n)), fmt.Sprintf("Write a value from %s to %s.", show(low), show(high)))
		return low
	}
	r.rest = r.rest[last+1:]
	return n
}
