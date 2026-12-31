package importer

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/timing"
)

// writer writes a song as Musica source, measure by measure.
type writer struct {
	made  int // notes and rests so far
	s     *song
	b     strings.Builder
	meter timing.Meter
	loud  map[string]string         // the loudness of each player now
	again map[string]bool           // it must be written again, because a section began
	open  map[string]map[string]int // the voices that are tied to the next measure, and their place
	signs []int                     // the measures with a sign for a repeat, from here on
	width int                       // of the longest short name
}

func (w *writer) line(text string) { w.b.WriteString(text + "\n") }

func (w *writer) write() string {
	w.loud, w.again, w.open = map[string]string{}, map[string]bool{}, map[string]map[string]int{}
	w.s.check()
	used := map[string]bool{}
	for _, p := range w.s.parts {
		p.id = short(p.label, p.instrument, used)
		w.width = max(w.width, len(p.id))
		setup := ""
		if p.label != "" && p.label != p.instrument && p.label != spaced(p.instrument) {
			setup = " { label " + quote(p.label) + " }"
		}
		w.line("use " + p.instrument + " as " + p.id + setup)
	}
	title := strings.Trim(quote(w.s.title), `"`)
	if title == "" {
		title = "Imported"
	}
	w.line("")
	w.line("composition " + quote(title) + " {")
	w.credits()
	if l := w.s.language; l != "" {
		w.line("language " + l)
	}

	list := w.s.measures
	for i, m := range list {
		if m.forward || m.back > 0 || len(m.ending) > 0 {
			w.signs = append(w.signs, i)
		}
	}
	if len(list) > 1 && list[0].length.Less(list[0].meter.Length()) {
		if l := word(list[0].length); l != "" {
			w.meter = list[0].meter
			w.line("meter " + w.meter.String())
			w.line("pickup " + l)
		}
	}
	first := 1
	if w.meter.Unit != 0 {
		first = 0
	}
	section := false
	for i := 0; i < len(list); {
		if list[i].section != "" {
			if section {
				w.line("}")
			}
			w.line("")
			w.line("section " + quote(list[i].section) + " {")
			section = true
			for _, p := range w.s.parts {
				w.again[p.id] = w.loud[p.id] != ""
			}
		}
		i = w.block(i, first)
	}
	if section {
		w.line("}")
	}
	w.line("}")
	return w.b.String()
}

func (w *writer) credits() {
	if len(w.s.credits) == 0 && w.s.basedOn == "" {
		return
	}
	w.line("credits {")
	for _, c := range w.s.credits {
		w.line(c[0] + " " + quote(c[1]))
	}
	if w.s.basedOn != "" {
		w.line("based on " + quote(w.s.basedOn) + " {")
		for _, c := range w.s.based {
			w.line(c[0] + " " + quote(c[1]))
		}
		w.line("}")
	}
	w.line("}")
}

// block writes a repeat or a single measure, and returns the measure after it.
func (w *writer) block(i, first int) int {
	list := w.s.measures
	r := w.repeat(i)
	if r == nil {
		w.measure(i, first)
		return i + 1
	}
	if r.flat {
		for k := i; k < r.to; k++ {
			w.measure(k, first)
		}
		return r.to
	}
	w.line(fmt.Sprintf("repeat %d {", r.times))
	for k := i; k < r.body; k++ {
		w.measure(k, first)
	}
	for _, e := range r.endings {
		w.line(fmt.Sprintf("ending %d {", e.time))
		for k := e.from; k < e.to; k++ {
			w.measure(k, first)
		}
		w.line("}")
	}
	w.line("}")
	for k := i + 1; k < r.to; k++ {
		if s := list[k].section; s != "" {
			w.s.tell("a section cannot begin inside a repeat, so the name "+quote(s)+" is left out.", k+1)
		}
	}
	return r.to
}

type ending struct{ time, from, to int }

type repeated struct {
	times, body, to int
	endings         []ending
	flat            bool // written without the repeat
}

// repeat finds the repeat that begins at a measure, or nil.
func (w *writer) repeat(i int) *repeated {
	list := w.s.measures
	r := &repeated{body: -1}
	for len(w.signs) > 0 && w.signs[0] < i {
		w.signs = w.signs[1:]
	}
	skip := i
	for _, k := range w.signs {
		if k < skip {
			continue
		}
		m := list[k]
		if k > i && m.forward {
			return nil
		}
		if len(m.ending) > 0 {
			if r.body < 0 {
				r.body = k
			}
			end := k + 1
			for end < len(list) && !list[end-1].closes && list[end-1].back == 0 && len(list[end].ending) == 0 && !list[end].forward {
				end++
			}
			for _, time := range m.ending {
				r.endings = append(r.endings, ending{time, k, end})
				r.times = max(r.times, time)
			}
			r.to = end
			if end < len(list) && len(list[end].ending) > 0 && !slices.Contains(list[end].ending, 1) {
				skip = end
				continue
			}
			break
		}
		if m.back > 0 {
			r.body, r.to, r.times = k+1, k+1, m.back
			break
		}
	}
	if r.body < 0 {
		return nil
	}
	if r.times < 2 || r.times > 100 {
		w.s.tell("this repeat is not possible, so it is written without a repeat.", i+1)
		r.flat = true
		return r
	}
	slices.SortStableFunc(r.endings, func(a, b ending) int { return a.time - b.time })
	// An ending also holds for the later times that have none of their own.
	short := r.endings[:0]
	for _, e := range r.endings {
		if len(short) > 0 && (short[len(short)-1].time == e.time || short[len(short)-1].from == e.from) {
			continue
		}
		short = append(short, e)
	}
	r.endings = short
	if len(r.endings) > 0 && r.endings[0].time != 1 {
		r.endings[0].time = 1
	}
	r.flat = !w.ordered(r)
	return r
}

// ordered reports whether every measure is written exactly once.
func (w *writer) ordered(r *repeated) bool {
	at := r.body
	for _, e := range r.endings {
		if e.from != at {
			w.s.tell("the endings of a repeat are in an unusual order, so it is written without a repeat.", at+1)
			return false
		}
		at = e.to
	}
	return at == r.to
}

func (w *writer) measure(i, first int) {
	list := w.s.measures
	m := list[i]
	if i > 0 {
		w.line("")
	}
	meter := m.meter
	if m.length.Cmp(meter.Length()) != 0 && (i != 0 || first != 0) {
		meter = near(m.length, meter)
		w.s.tell("this measure does not have the length of its meter, so it has a meter of its own.", i+1)
	}
	if meter != w.meter {
		w.meter = meter
		w.line("meter " + meter.String())
	}
	if m.key != "" {
		w.line("key " + m.key)
	}
	if m.tempo.Sign() > 0 {
		if m.lasts > 1 {
			w.line(fmt.Sprintf("at measure %d to %d tempo %s", i+first, i+first+m.lasts-1, w.tempo(i)))
		} else {
			w.line("tempo " + w.tempo(i))
		}
	}
	w.line(fmt.Sprintf("measure %d {", i+first))
	defer w.line("}")
	for _, p := range w.s.parts {
		if i >= len(p.music) {
			continue
		}
		if i == 0 && !slices.ContainsFunc(p.music, func(list []*voice) bool {
			return slices.ContainsFunc(list, func(v *voice) bool { return slices.ContainsFunc(v.items, func(n *note) bool { return !n.rest() }) })
		}) {
			w.line(p.id + ". " + strings.Join(w.items(fill(nil, m.length), m.meter.Unit), "  ")) // it stays on the page
			continue
		}
		for k, v := range w.places(p, p.music[i], m) {
			w.voice(p, v, m, k)
		}
	}
}

// near writes any length as a meter.
func near(l rat, m timing.Meter) timing.Meter {
	unit := max(m.Unit, l.Den())
	return timing.Meter{Beats: l.Num() * (unit / l.Den()), Unit: unit}
}

func (w *writer) tempo(i int) string {
	m := w.s.measures[i]
	text := func(t rat) string { return t.Decimal() }
	out := ""
	unit := word(m.unit)
	if unit != "" && unit != "quarter" {
		out = unit + " = "
		text = func(t rat) string { return t.Div(m.unit.Times(4)).Decimal() }
	}
	out += text(m.tempo)
	if m.lasts > 1 {
		return out + " to " + text(m.to)
	}
	if m.gradual && i+1 < len(w.s.measures) {
		if next := w.s.measures[i+1].tempo; next.Sign() > 0 {
			out += " to " + text(next)
		}
	}
	return out
}

// places puts the voices of a player in order. A tie continues in the same line of the next
// measure, so such a voice keeps its place. Silent voices are only written to hold a place.
func (w *writer) places(p *part, voices []*voice, m *measure) (out []*voice) {
	if w.made > maxRests {
		return nil
	}
	open := w.open[p.id]
	w.open[p.id] = map[string]int{}
	var free []*voice
	put := func(k int, v *voice) {
		for len(out) <= k {
			out = append(out, nil)
		}
		out[k] = v
	}
	for _, v := range voices {
		if k, tied := open[v.name]; tied {
			v.held = true
			put(k, v)
		} else if slices.ContainsFunc(v.items, func(n *note) bool { return !n.rest() }) {
			free = append(free, v)
		}
	}
	for k := 0; len(free) > 0; k++ {
		if k == len(out) || out[k] == nil {
			put(k, free[0])
			free = free[1:]
		}
	}
	for k, v := range out {
		if v == nil {
			v = &voice{}
			out[k] = v
		}
		v.items = fill(v.items, m.length)
		// One held note can keep a high place, with silent voices below it, in every measure.
		if w.made += len(v.items) + 1; w.made > maxRests {
			return nil
		}
		if n := len(v.items); n > 0 && v.items[n-1].tie {
			w.open[p.id][v.name] = k
		}
	}
	return out
}

func (w *writer) voice(p *part, v *voice, m *measure, place int) {
	items := v.items
	start := fmt.Sprintf("%-*s ", w.width+1, p.id+".")
	if place > 0 {
		start = "also " + start
	}
	for _, n := range items {
		for _, l := range n.before {
			if l != "cresc" && l != "dim" {
				w.loud[p.id] = l
				w.again[p.id] = false
			}
		}
		if !n.rest() {
			if w.again[p.id] { // a section forgets the loudness before it
				n.before = append([]string{w.loud[p.id]}, n.before...)
			}
			w.again[p.id] = false
			break
		}
	}
	for _, n := range items {
		for _, l := range n.before {
			if l != "cresc" && l != "dim" {
				w.loud[p.id] = l
			}
		}
	}
	w.line(start + strings.Join(w.items(items, m.meter.Unit), "  "))
	w.sings(v, items, len(start)-1)
}

func head(n *note) string {
	switch {
	case n.rest():
		return "rest"
	case n.drum != "":
		return n.drum
	case len(n.pitches) == 1:
		return n.pitches[0].String()
	}
	out := "chord"
	for _, p := range n.pitches {
		out += " " + p.String()
	}
	return out
}

func tail(n *note) (out string) {
	for _, m := range n.marks {
		out += " " + m
	}
	if n.tie {
		out += " tie"
	}
	return out
}

func before(n *note) (out string) {
	for _, l := range n.before {
		out += l + " "
	}
	return out
}

// items writes the notes of a line. Notes of the same length share one "each".
func (w *writer) items(list []*note, beat int64) (out []string) {
	for i := 0; i < len(list); {
		n := list[i]
		if n.ratio.Sign() > 0 || say(n.length, beat) == "" {
			end := together(list, i, beat)
			out = append(out, w.group(list[i:end], beat))
			i = end
			continue
		}
		long := say(n.length, beat)
		end := i + 1
		plain := func(n *note) bool {
			return !n.rest() && len(n.pitches) < 2 && n.ratio.Sign() == 0
		}
		if plain(n) && !n.tie {
			for end < len(list) && plain(list[end]) && !list[end].tie && len(list[end].before) == 0 &&
				list[end].length.Cmp(n.length) == 0 && sameMarks(n, list[end]) {
				end++
			}
		}
		if end == i+1 {
			out = append(out, before(n)+head(n)+" "+long+tail(n))
			i = end
			continue
		}
		text := before(n)
		for k := i; k < end; {
			same := k + 1
			for same < end && head(list[same]) == head(list[k]) {
				same++
			}
			if same-k > 2 {
				text += head(list[k]) + " x" + strconv.Itoa(same-k) + " "
			} else {
				for ; k < same; k++ {
					text += head(list[k]) + " "
				}
			}
			k = same
		}
		out = append(out, text+"each "+long+tail(n))
		i = end
	}
	return out
}

// together finds the end of a tuplet: where the lengths make a plain length again.
func together(list []*note, i int, beat int64) int {
	var sum rat
	best := -1
	for k := i; k < len(list); k++ {
		sum = sum.Add(list[k].length)
		if k > i && say(sum, beat) != "" {
			if word(sum) != "" && (list[k].stops || !slices.ContainsFunc(list[i:k+1], func(n *note) bool { return n.stops })) || list[k].stops {
				return k + 1
			}
			if best < 0 {
				best = k + 1
			}
		}
	}
	if best < 0 {
		return len(list)
	}
	return best
}

// group writes notes in { }, which share a length.
func (w *writer) group(list []*note, beat int64) string {
	var sum rat
	one := list[0].ratio
	equal := true
	for _, n := range list {
		sum = sum.Add(n.length)
		if n.ratio.Cmp(one) != 0 {
			one = rat{}
		}
		equal = equal && n.length.Cmp(list[0].length) == 0
	}
	inside := func(n *note) string { return "" }
	if !equal {
		words := one.Sign() > 0
		for _, n := range list {
			words = words && word(n.length.Div(one)) != ""
		}
		if words {
			inside = func(n *note) string { return " " + word(n.length.Div(one)) }
		} else {
			many := int64(1)
			for _, n := range list {
				d := n.length.Div(sum).Den()
				many = many / gcd(many, d) * d
			}
			inside = func(n *note) string { return " " + n.length.Div(sum).Times(many).Decimal() }
		}
	}
	text := "{ "
	for _, n := range list {
		text += before(n) + head(n) + inside(n) + tail(n) + " "
	}
	long := say(sum, beat)
	if long == "" {
		w.s.tell("a tuplet is not complete, so its rhythm may be wrong.", 0)
		long = "quarter"
	}
	return text + "} " + long
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// sings writes the words under a line.
func (w *writer) sings(v *voice, items []*note, start int) {
	verses := map[int]bool{}
	for _, n := range items {
		for verse := range n.words {
			verses[verse] = true
		}
	}
	for _, verse := range slices.Sorted(maps.Keys(verses)) {
		text, empty := "", true
		for i, n := range items {
			if n.words[verse] != "" && v.continues(items, i) {
				w.s.tell("there is a syllable under a note that is only held, so it is left out.", 0)
			}
			if n.rest() || v.continues(items, i) {
				continue
			}
			s := n.words[verse]
			if s == "" {
				s = "_"
			}
			if text != "" && (!strings.HasSuffix(text, "-") || s == "_") {
				text += " "
			}
			text += s
			empty = empty && s == "_"
		}
		if empty {
			continue
		}
		which := ""
		if verse > 1 {
			which = " verse " + strconv.Itoa(verse)
		}
		w.line(fmt.Sprintf("%-*s %s", max(5, start), "sings"+which, quote(text)))
	}
}

// continues reports whether a note only continues the one before it.
func (v *voice) continues(items []*note, i int) bool {
	if i > 0 {
		return items[i-1].tie
	}
	return v.held
}

// spaced writes TenorSax as Tenor Sax.
func spaced(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}
