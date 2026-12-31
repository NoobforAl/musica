package musicxml

import (
	"fmt"
	"slices"
	"sort"
	"strings"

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
}

// directions lists the words of a measure in order.
func (t *player) directions(k int, m ir.Measure, voices [][]*sign, staff []int) (out []words) {
	if t.first {
		out = t.shared(k, m)
	}
	low := 1
	add := func(at rat, above bool, staff int, what *xml.Node, sound *xml.Node) {
		out = append(out, words{at, above, staff, []*xml.Node{what}, sound})
	}

	// A wedge ends before a new loudness word at the same place.
	inside := func(at rat) bool { return !at.Less(m.Start) && at.Less(m.End()) }
	if t.wedge {
		for _, l := range t.wedges() {
			if m.Start.Less(l.To) && !m.End().Less(l.To) {
				add(l.To.Sub(m.Start), false, low, xml.El("wedge", attr("type", "stop")), nil)
				t.wedge = false
				break
			}
		}
		if t.wedge && (k+1 == len(t.bars) || t.bars[k+1].measure != t.bars[k].measure+1) {
			add(m.Length, false, low, xml.El("wedge", attr("type", "stop")), nil) // the music jumps away
			t.wedge = false
		}
	}

	type place struct {
		*sign
		staff int
	}
	var notes []place
	for v, list := range voices {
		for _, s := range list {
			if s.note != nil && (s.first || s.at.IsZero()) {
				notes = append(notes, place{s, staff[v]})
			}
		}
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].at.Less(notes[j].at) })
	for _, n := range notes {
		at := m.Start.Add(n.at)
		loud := t.level(at)
		if n.note.With != "" && n.first {
			loud = n.note.With
		}
		if loud == "" && t.loud != "" {
			loud = "mf"
		}
		if n.first && (loud != t.loud || t.arrive[at]) {
			add(n.at, false, low, xml.El("dynamics", xml.El(loud)), xml.El("sound", attr("dynamics", loudness[loud])))
			t.loud = loud
		}
		if !n.first {
			continue
		}
		t.manner(n.sign, n.staff, "pizz.", "arco", "pizzicato", "bowed", &out)
		t.manner(n.sign, n.staff, "con sord.", "senza sord.", "muted", "", &out)
	}

	for _, l := range t.wedges() {
		if !inside(l.From) || t.wedge {
			continue
		}
		kind := map[string]string{"cresc": "crescendo", "dim": "diminuendo"}[l.Word]
		add(l.From.Sub(m.Start), false, low, xml.El("wedge", attr("type", kind)), nil)
		if l.To.Cmp(m.End()) <= 0 {
			add(l.To.Sub(m.Start), false, low, xml.El("wedge", attr("type", "stop")), nil)
		} else if k+1 == len(t.bars) || t.bars[k+1].measure != t.bars[k].measure+1 {
			add(m.Length, false, low, xml.El("wedge", attr("type", "stop")), nil)
		} else {
			t.wedge = true
		}
	}
	stops := func(w words) bool { return w.what[0].Name == "wedge" && w.what[0].Is("type") == "stop" }
	sort.SliceStable(out, func(i, j int) bool {
		if c := out[i].at.Cmp(out[j].at); c != 0 {
			return c < 0
		}
		return stops(out[i]) && !stops(out[j])
	})
	return out
}

// loudness is how strong each word is, in percent of f as MusicXML counts it.
var loudness = map[string]int{"ppp": 22, "pp": 38, "p": 53, "mp": 69, "mf": 84, "f": 102, "ff": 120, "fff": 136}

// arrivals finds where a wedge ends at a loudness word. The word is then printed even if it is
// the same as before the wedge.
func (t *player) arrivals() map[rat]bool {
	ends, out := map[rat]bool{}, map[rat]bool{}
	for _, l := range t.wedges() {
		ends[l.To] = true
	}
	for _, l := range t.p.Loudness {
		if !l.IsChange() && (l.Player == "" || l.Player == t.x.ID) && ends[l.From] {
			out[l.From] = true
		}
	}
	return out
}

// wedges lists the slow changes of loudness that a player has.
func (t *player) wedges() (out []ir.Loudness) {
	for _, l := range t.p.Loudness {
		if l.IsChange() && (l.Player == "" || l.Player == t.x.ID) && l.From.Less(l.To) {
			out = append(out, l)
		}
	}
	return out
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
	*out = append(*out, words{s.at, true, staff, []*xml.Node{xml.El("words", want)}, sound})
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
		out = append(out, words{at, true, 1, []*xml.Node{x}, xml.El("sound", attr("tempo", tempo.Decimal()))})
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
		out = append(out, words{at, true, 1, []*xml.Node{xml.El("dashes", attr("type", "stop"))}, xml.El("sound", attr("tempo", to.Decimal()))})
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
			out = append(out, words{at, true, 1, what, nil})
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
