package musicxml

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"musicalang/internal/instrument"
	"musicalang/internal/ir"
	xml "musicalang/internal/musicxml"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// words are printed above or below the staff at a moment, such as a tempo.
type words struct {
	at    rat
	above bool
	staff int
	what  []*xml.Node // direction-type elements
	sound *xml.Node
	voice int // 0 for all lines
}

// wedge is an open cresc or dim on the page.
type wedge struct {
	ir.Loudness
	staff, voice, number int
}

// directions lists the words of a measure in order.
func (t *player) directions(k int, m ir.Measure, voices [][]*sign, staff, numbers []int) (out []words) {
	if t.first {
		out = t.shared(k, m)
	}
	// voice is 0 for words that are for all lines. Those stand below the first staff.
	add := func(at rat, staff, voice int, what, sound *xml.Node) {
		out = append(out, words{at: at, staff: staff, voice: voice, what: []*xml.Node{what}, sound: sound})
	}
	stop := func(w wedge, at rat) {
		add(at, w.staff, w.voice, numbered(xml.El("wedge", attr("type", "stop")), w.number), nil)
	}

	// A wedge ends before a new loudness word at the same place.
	jumps := k+1 == len(t.bars) || t.bars[k+1].measure != t.bars[k].measure+1
	t.wedges = slices.DeleteFunc(t.wedges, func(w wedge) bool {
		switch {
		case m.Start.Less(w.To) && !m.End().Less(w.To):
			stop(w, w.To.Sub(m.Start))
		case jumps:
			stop(w, m.Length) // the music jumps away
		default:
			return false
		}
		return true
	})

	type place struct {
		*sign
		staff, voice int
	}
	var notes []place
	lines := map[int]place{0: {staff: 1}} // where each line stands
	for v, list := range voices {
		for _, s := range list {
			if s.own > 0 {
				lines[s.own] = place{staff: staff[v], voice: numbers[v]}
			}
			if s.note != nil && (s.first || s.at.IsZero()) {
				notes = append(notes, place{s, staff[v], numbers[v]})
			}
		}
	}
	order := slices.Sorted(maps.Keys(lines))
	sort.SliceStable(notes, func(i, j int) bool {
		if c := notes[i].at.Cmp(notes[j].at); c != 0 {
			return c < 0
		}
		return notes[i].own == 0 && notes[j].own > 0 // what is for all comes first
	})
	// everyone reports whether a word can stand for all lines, without ending a wedge of one.
	everyone := func(at rat) bool {
		for _, line := range order {
			l := t.loudness(line)
			if l.level(at) != t.loudness(0).level(at) || slices.ContainsFunc(l.changes, func(c ir.Loudness) bool {
				return c.From.Less(at) && (at.Less(c.To) || at.Cmp(c.To) == 0 && line > 0 && !t.covered(c))
			}) {
				return false
			}
		}
		return true
	}
	done := map[int]rat{} // where each voice got its last word; 0 is for all
	for _, n := range notes {
		at := m.Start.Add(n.at)
		line := t.loudness(n.own)
		loud := line.level(at)
		if n.note.With != "" && n.first {
			loud = n.note.With
		}
		now, own := t.louder[n.voice]
		if !own {
			now = t.loud
		}
		if loud == "" && now != "" {
			loud = "mf"
		}
		if n.first {
			what := []string{loud}
			same := loud == now
			aim := line.arrive[at]
			if aim != "" && aim != loud && n.note.With == "" {
				what = []string{aim, loud}
			}
			if same && aim != "" {
				last, was := done[n.voice]
				if !was {
					last, was = done[0]
				}
				same = was && last.Cmp(n.at) == 0
			}
			if !same {
				staff, voice := 1, 0
				if t.ownLoud && n.own > 0 && (n.note.With != "" || !everyone(at)) {
					staff, voice = n.staff, n.voice
					t.louder[voice] = loud
				} else {
					t.loud = loud
					clear(t.louder)
				}
				done[voice] = n.at
				for _, w := range what {
					add(n.at, staff, voice, xml.El("dynamics", xml.El(w)), xml.El("sound", attr("dynamics", loudness[w])))
				}
			}
		}
		if !n.first {
			continue
		}
		t.manner(n.sign, n.staff, "pizz.", "arco", "pizzicato", "bowed", &out)
		t.manner(n.sign, n.staff, "con sord.", "senza sord.", "muted", "", &out)
	}

	for _, line := range order {
		for _, l := range t.loudness(line).changes {
			if l.From.Less(m.Start) || !l.From.Less(m.End()) || line > 0 && t.covered(l) ||
				line >= maxWedges || slices.ContainsFunc(t.wedges, func(w wedge) bool { return w.number == line+1 }) {
				continue
			}
			w := wedge{l, lines[line].staff, lines[line].voice, line + 1}
			kind := map[string]string{"cresc": "crescendo", "dim": "diminuendo"}[l.Word]
			add(l.From.Sub(m.Start), w.staff, w.voice, numbered(xml.El("wedge", attr("type", kind)), w.number), nil)
			switch {
			case l.To.Cmp(m.End()) <= 0:
				stop(w, l.To.Sub(m.Start))
			case jumps:
				stop(w, m.Length)
			default:
				t.wedges = append(t.wedges, w)
			}
		}
	}
	t.foot(k, m, func(at rat, kind string) {
		// With both hands it stands below the lower one.
		add(at, t.staves, 0, xml.El("pedal", attr("type", kind), attr("line", "yes"), attr("sign", "yes")), nil)
	})
	stops := func(w words) bool { return w.what[0].Name == "wedge" && w.what[0].Is("type") == "stop" }
	sort.SliceStable(out, func(i, j int) bool {
		if c := out[i].at.Cmp(out[j].at); c != 0 {
			return c < 0
		}
		return stops(out[i]) && !stops(out[j])
	})
	return out
}

// readPedal keeps one word for the pedal at each place. Of several, the last one counts.
func (t *player) readPedal() {
	t.pedals = map[int][]ir.PedalWord{}
	if !t.plays.HasPedal() {
		return
	}
	for _, x := range t.p.PedalWords(t.x.ID) {
		list := t.pedals[x.Measure]
		if n := len(list); n > 0 && list[n-1].Into.Cmp(x.Into) == 0 {
			list = list[:n-1]
		}
		t.pedals[x.Measure] = append(list, x)
	}
}

// foot says where the pedal goes down, changes and goes up in a measure on the page.
func (t *player) foot(k int, m ir.Measure, sign func(at rat, kind string)) {
	for _, x := range t.pedals[t.bars[k].measure] {
		switch {
		case !x.Up && t.pedal:
			sign(x.Into, "change")
		case !x.Up:
			sign(x.Into, "start")
		case t.pedal:
			sign(x.Into, "stop")
		}
		t.pedal = !x.Up
	}
	if t.pedal && k+1 == len(t.bars) {
		sign(m.Length, "stop")
	}
}

// maxWedges is how many wedges MusicXML can tell apart.
const maxWedges = 16

// numbered tells a wedge from others at the same time. Without a number it is 1.
func numbered(x *xml.Node, number int) *xml.Node {
	if number > 1 {
		x.Add(attr("number", number))
	}
	return x
}

// loudness is how strong each word is, in percent of f as MusicXML counts it.
var loudness = map[string]int{"ppp": 22, "pp": 38, "p": 53, "mp": 69, "mf": 84, "f": 102, "ff": 120, "fff": 136}

// lineLoudness is the loudness of one line.
type lineLoudness struct {
	level   func(rat) string
	changes []ir.Loudness
	// arrive has the word that each wedge leads to, by place. It is printed even if it is the
	// same as before the wedge.
	arrive map[rat]string
}

func (t *player) readLoudness(line int) *lineLoudness {
	l := &lineLoudness{level: t.p.Level(t.x.ID, line), arrive: map[rat]string{}}
	words := map[rat][]ir.Loudness{}
	for _, x := range t.p.LoudnessFor(t.x.ID, line) {
		if !x.IsChange() {
			if at := words[x.From]; len(at) > 0 && at[0].Narrow != x.Narrow {
				words[x.From] = nil // a narrower one replaces it at once
			}
			words[x.From] = append(words[x.From], x)
		} else if x.From.Less(x.To) {
			l.changes = append(l.changes, x)
		}
	}
	for _, c := range l.changes {
		from := l.level(c.From)
		if from == "" {
			from = "mf"
		}
		for _, x := range words[c.To] { // in "cresc C4 f p D4" it leads to f
			l.arrive[c.To] = x.Word
			higher := instrument.Louder(x.Word) - instrument.Louder(from)
			if c.Word == "cresc" && higher > 0 || c.Word == "dim" && higher < 0 {
				break
			}
		}
	}
	return l
}

// covered reports whether the wedge that is for all lines already shows this one. A word of the
// line itself can end it earlier.
func (t *player) covered(l ir.Loudness) bool {
	return slices.ContainsFunc(t.loudness(0).changes, func(x ir.Loudness) bool {
		return x.Word == l.Word && x.From.Cmp(l.From) == 0 && !x.To.Less(l.To)
	})
}

// manner prints a word where a way of playing begins, and another one where it ends.
func (t *player) manner(s *sign, staff int, on, off, mark, back string, out *[]words) {
	want := ""
	if slices.Contains(s.note.Marks, mark) {
		want = on
	} else if t.style[mark] == on {
		want = off
	} else if back != "" && slices.Contains(s.note.Marks, back) {
		want = off
	}
	if want == "" || want == t.style[mark] {
		return
	}
	t.style[mark] = want
	var sound *xml.Node
	if mark == "pizzicato" {
		sound = xml.El("sound", attr("pizzicato", map[bool]string{true: "yes", false: "no"}[want == on]))
	}
	*out = append(*out, words{at: s.at, above: true, staff: staff, what: []*xml.Node{xml.El("words", want)}, sound: sound})
}

// shared gives the words for everyone, which stand above the first part: tempo and sections.
func (t *player) shared(k int, m ir.Measure) (out []words) {
	b := t.bars[k]
	for _, s := range t.p.Timeline.Sections {
		if s.From == b.measure && s.From < s.To {
			out = append(out, words{above: true, staff: 1, what: []*xml.Node{xml.El("rehearsal", s.Name)}})
		}
	}
	if b.begin {
		for _, end := range t.bars[k:] {
			if end.again > 2 && end.closes == nil {
				out = append(out, words{above: true, staff: 1, what: []*xml.Node{xml.El("words", fmt.Sprintf("Play %d times", end.again))}})
			}
			if end.again > 0 || end.closes != nil {
				break
			}
		}
	}
	if k == 0 && t.p.Swing {
		out = append(out, words{above: true, staff: 1, what: []*xml.Node{xml.El("words", "Swing")}})
	}
	var before *ir.Tempo
	for i := range t.p.Timeline.Tempos {
		x := &t.p.Timeline.Tempos[i]
		if x.At.Cmp(m.Start) <= 0 {
			before = x
		}
	}
	mark := func(at, tempo, counted rat) {
		if tempo.Cmp(t.tempo) == 0 {
			return
		}
		t.tempo = tempo
		if counted.IsZero() {
			switch {
			case m.Meter.Unit == 8 && m.Meter.Beats%3 == 0:
				counted = timing.R(3, 8)
			case m.Meter.Unit == 2:
				counted = timing.R(1, 2)
			}
			if !counted.IsZero() && tempo.Div(counted.Times(4)).Den() != 1 {
				counted = rat{}
			}
		}
		if counted.IsZero() {
			counted = timing.R(1, 4)
		}
		unit, dots, shown := "quarter", 0, tempo
		if _, w, err := spell(counted, timing.R(1, 1)); err == nil && len(w) == 1 {
			unit, dots, shown = w[0].kind, w[0].dots, tempo.Div(counted.Times(4))
		}
		x := xml.El("metronome", xml.El("beat-unit", unit))
		for range dots {
			x.Add(xml.El("beat-unit-dot"))
		}
		x.Add(xml.El("per-minute", shown.Decimal()))
		out = append(out, words{at: at, above: true, staff: 1, what: []*xml.Node{x}, sound: xml.El("sound", attr("tempo", tempo.Decimal()))})
	}
	// A change over several measures has a dashed line after its word, up to where it ends.
	jumps := k+1 == len(t.bars) || t.bars[k+1].measure != b.measure+1
	stop := func(x *ir.Tempo) {
		at := m.Length
		if x.End().Less(m.End()) {
			at = x.End().Sub(m.Start)
		} else if m.End().Less(x.End()) && !jumps {
			return
		}
		t.dashes = false
		to := x.Value(m.Start.Add(at))
		out = append(out, words{at: at, above: true, staff: 1, what: []*xml.Node{xml.El("dashes", attr("type", "stop"))}, sound: xml.El("sound", attr("tempo", to.Decimal()))})
	}
	start := func(x *ir.Tempo, at rat) {
		mark(at, x.Value(m.Start.Add(at)), x.Unit)
		if x.From.Cmp(x.To) != 0 {
			word := "accel."
			if x.To.Less(x.From) {
				word = "rit."
			}
			what := []*xml.Node{xml.El("words", word)}
			if long := m.End().Less(x.End()); long || x.At.Less(m.Start) {
				what = append(what, xml.El("dashes", attr("type", "start")))
				t.dashes = true
			}
			out = append(out, words{at: at, above: true, staff: 1, what: what})
			if t.dashes {
				stop(x)
			}
			t.tempo = rat{} // it moves, so the next tempo is printed, even the same as before
		}
	}
	if before != nil {
		if before.At.Cmp(m.Start) == 0 || m.Start.Less(before.End()) && !t.dashes {
			start(before, rat{}) // or the music jumps into the middle of it
		} else if t.dashes {
			stop(before)
		} else if !m.Start.Less(before.At.Add(before.Length)) {
			mark(rat{}, before.To, before.Unit)
		}
	}
	for i := range t.p.Timeline.Tempos {
		x := &t.p.Timeline.Tempos[i]
		if m.Start.Less(x.At) && x.At.Less(m.End()) {
			start(x, x.At.Sub(m.Start))
		}
	}
	return out
}

func (t *player) direction(d words, now rat) *xml.Node {
	place := "below"
	if d.above {
		place = "above"
	}
	out := xml.El("direction", attr("placement", place))
	for _, w := range d.what {
		out.Add(xml.El("direction-type", w))
	}
	if d.at.Less(now) { // it stands in the middle of the note before
		out.Add(xml.El("offset", t.units(d.at)-t.units(now)))
	}
	if d.voice > 0 {
		out.Add(xml.El("voice", d.voice))
	}
	if t.lines() > 1 {
		out.Add(xml.El("staff", d.staff))
	}
	return out.Add(d.sound)
}

// drumPlaces is where the drums of a kit stand on the staff. The others are spread over it.
var drumPlaces = map[string]string{
	"kick": "F4", "snare": "C5", "rim": "C5x", "tom1": "E5", "tom2": "D5", "tom3": "A4", "hihat": "G5x", "openhat": "G5o",
	"ride": "F5x", "crash": "A5x", "cymbals": "A5x", "suspended": "A5x", "triangle": "G5x", "tambourine": "F5x", "bassdrum": "F4",
}

// drumPlace gives the line for a drum, and the head of the note.
func drumPlace(drum string, all []string) (step, octave, head string) {
	x := drumPlaces[drum]
	if x == "" {
		free := []string{"E4", "G4", "B4", "D5", "F5", "A5", "D4", "B5"}
		x = free[max(0, slices.Index(all, drum))%len(free)]
	}
	head = map[string]string{"x": "x", "o": "circle-x"}[x[2:]]
	return x[:1], x[1:2], head
}

func (t *player) note(s *sign, voice, staff int, printed func(theory.Pitch) theory.Pitch) []*xml.Node {
	end := func(n *xml.Node) *xml.Node {
		if t.lines() > 1 {
			n.Add(xml.El("staff", staff))
		}
		return n
	}
	length := xml.El("duration", t.units(s.at.Add(s.length))-t.units(s.at))
	if s.whole {
		return []*xml.Node{end(xml.El("note", xml.El("rest", attr("measure", "yes")), length, xml.El("voice", voice)))}
	}
	heads := 1
	if s.note != nil {
		heads = max(1, len(s.note.Pitches))
	}
	var out []*xml.Node
	for i := range heads {
		n := t.mark(xml.El("note"), s)
		if i > 0 {
			n.Add(xml.El("chord"))
		}
		head := ""
		var in, on bool // tied to the note before, and to the next
		switch {
		case s.note == nil:
			n.Add(xml.El("rest"))
		case s.note.Drum != "":
			step, octave, h := drumPlace(s.note.Drum, t.plays.Drums)
			head = h
			n.Add(xml.El("unpitched", xml.El("display-step", step), xml.El("display-octave", octave)))
			in, on = !s.first, !s.last
		default:
			n.Add(pitch(printed(s.note.Pitches[i])))
			in, on = s.ties(i)
		}
		n.Add(length)
		if in {
			n.Add(xml.El("tie", attr("type", "stop")))
		}
		if on {
			n.Add(xml.El("tie", attr("type", "start")))
		}
		if s.note != nil && s.note.Drum != "" {
			n.Add(xml.El("instrument", attr("id", t.id+"-"+s.note.Drum)))
		}
		n.Add(xml.El("voice", voice), xml.El("type", s.kind))
		for range s.dots {
			n.Add(xml.El("dot"))
		}
		if s.note != nil && s.note.Drum == "" && s.accidental[i] != "" {
			n.Add(xml.El("accidental", s.accidental[i]))
		}
		if s.scale.Cmp(timing.R(1, 1)) != 0 {
			n.Add(xml.El("time-modification", xml.El("actual-notes", s.scale.Den()), xml.El("normal-notes", s.scale.Num())))
		}
		if head != "" {
			n.Add(xml.El("notehead", head))
		}
		end(n)
		if i == 0 {
			for level, b := range s.beams {
				n.Add(xml.El("beam", attr("number", level+1), b))
			}
		}
		n.Add(t.notations(s, i, in, on, voice))
		if i == 0 && s.first {
			for _, w := range s.words {
				x := xml.El("lyric", attr("number", w.verse), xml.El("syllabic", w.Kind), xml.El("text", w.Text))
				if w.long {
					x.Add(xml.El("extend"))
				}
				n.Add(x)
			}
		}
		out = append(out, n)
	}
	return out
}

// notations are the signs at a note: ties, slurs, tuplets and how to play it.
func (t *player) notations(s *sign, i int, in, on bool, voice int) *xml.Node {
	x := xml.El("notations")
	if in {
		x.Add(xml.El("tied", attr("type", "stop")))
	}
	if on {
		x.Add(xml.El("tied", attr("type", "start")))
	}
	if i == 0 {
		if s.last && strings.HasPrefix(s.slur, "stop") {
			x.Add(xml.El("slur", attr("type", "stop"), attr("number", (voice-1)%6+1)))
		}
		if s.first && strings.HasSuffix(s.slur, "start") {
			x.Add(xml.El("slur", attr("type", "start"), attr("number", (voice-1)%6+1)))
		}
		for _, level := range s.begin {
			r := s.tuplets[level].ratio
			x.Add(xml.El("tuplet", attr("type", "start"), attr("number", level+1),
				xml.El("tuplet-actual", xml.El("tuplet-number", r.Den())), xml.El("tuplet-normal", xml.El("tuplet-number", r.Num()))))
		}
		for _, level := range slices.Backward(s.stop) {
			x.Add(xml.El("tuplet", attr("type", "stop"), attr("number", level+1)))
		}
	}
	if s.note != nil {
		has := func(mark string) bool { return slices.Contains(s.note.Marks, mark) }
		if i == 0 {
			o := xml.El("ornaments")
			if has("trill") && s.first {
				o.Add(xml.El("trill-mark"))
			}
			if has("tremolo") {
				o.Add(xml.El("tremolo", attr("type", "single"), max(1, 3-s.flags)))
			}
			if o.Kids != nil {
				x.Add(o)
			}
		}
		x.Add(t.fingers(s, i, voice))
		if i == 0 {
			a := xml.El("articulations")
			if s.first {
				for _, mark := range []string{"accent", "staccato", "tenuto"} {
					if has(mark) {
						a.Add(xml.El(mark))
					}
				}
			}
			if a.Kids != nil {
				x.Add(a)
			}
			if has("hold") && s.last {
				x.Add(xml.El("fermata"))
			}
		}
		if has("strum") && s.first {
			x.Add(xml.El("arpeggiate"))
		}
	}
	if x.Kids == nil {
		return nil
	}
	return x
}
