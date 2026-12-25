package musicxml

import (
	"fmt"
	"slices"
	"strconv"

	"musicalang/internal/hands"
	"musicalang/internal/ir"
	xml "musicalang/internal/musicxml"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// held is one note of a leaf, and how the player plays it.
type held struct {
	*hands.Touch
	show bool // the numbers are printed: not at a tied note, and not when the same note comes again
	name bool // the string too, because it is not the one that a reader expects
}

// playing gives each leaf what the hands do for its notes.
func (t *player) playing(list []*leaf) {
	if t.hands == nil {
		return
	}
	at := map[float64][]*hands.Touch{}
	for i := range t.hands.Steps {
		s := &t.hands.Steps[i]
		for k := range s.Touches {
			at[s.At] = append(at[s.At], &s.Touches[k])
		}
	}
	type end struct {
		at  rat
		key int
	}
	ends := map[end]*hands.Touch{} // for tied notes, which are only touched where they start
	before := map[int]*leaf{}      // the last notes of each voice
	t.held = map[*leaf][]held{}
	for _, l := range list {
		if l.note == nil || l.note.Drum != "" {
			delete(before, l.voice) // after a rest the numbers are printed again
			continue
		}
		now := float64(l.at.Num()) / float64(l.at.Den())
		out := make([]held, len(l.note.Pitches))
		for i, p := range l.note.Pitches {
			touch := take(at, now, p.MIDI(), l.note)
			if touch == nil && l.in[i] {
				touch = ends[end{l.at, p.MIDI()}]
			}
			if touch == nil || !touch.Known {
				continue
			}
			out[i] = held{Touch: touch, show: !l.in[i]}
			ends[end{l.end(), p.MIDI()}] = touch
		}
		t.held[l] = out
		last := before[l.voice]
		if last != nil && slices.EqualFunc(t.held[last], out, same) {
			for i := range out {
				out[i].show = false
			}
		}
		if t.hands.Picture == hands.Strings && t.hands.Frets == 0 {
			t.expect(out, last)
		}
		before[l.voice] = l
	}
}

// take finds the touch of a note and removes it, because two voices can have the same note.
func take(at map[float64][]*hands.Touch, now float64, key int, n *ir.Note) *hands.Touch {
	best := -1
	for i, x := range at[now] {
		if x.Key == key && (best < 0 || n.String > 0 && x.String == n.String && at[now][best].String != n.String) {
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	x := at[now][best]
	at[now] = slices.Delete(at[now], best, best+1)
	return x
}

func same(a, b held) bool {
	return a.Touch != nil && b.Touch != nil && a.Key == b.Key && a.String == b.String && a.Finger == b.Finger &&
		slices.Equal(a.Press, b.Press) && a.Slide == b.Slide
}

// expect decides where a violinist must read the string. In a low position a note is on the
// highest string that has it, and the hand stays on a string until something else is written.
func (t *player) expect(out []held, last *leaf) {
	stays := map[int]bool{}
	for _, x := range t.held[last] {
		if x.Touch != nil {
			stays[x.String] = true
		}
	}
	for i, x := range out {
		if x.Touch == nil || !x.show || x.String == 0 || stays[x.String] {
			continue
		}
		usual := 0
		for k, o := range t.hands.Open {
			if p, _, _ := theory.ParsePitch(o); p.MIDI() <= x.Key {
				usual = len(t.hands.Open) - k
			}
		}
		out[i].name = x.String != usual
	}
}

// tab reports whether the part has a second staff with tablature.
func (t *player) tab() bool {
	return t.hands != nil && t.hands.Picture == hands.Strings && t.hands.Frets > 0 && len(t.hands.Open) > 0
}

// lines is how many staves the part has on paper.
func (t *player) lines() int {
	if t.tab() {
		return t.staves + 1
	}
	return t.staves
}

// tabClef and strung say what the lines of the tablature are.
func (t *player) tabClef() *xml.Node {
	return xml.El("clef", attr("number", t.lines()), xml.El("sign", "TAB"), xml.El("line", 5))
}

func (t *player) strung() *xml.Node {
	open := t.hands.Open
	// "Alternate" is a staff that shows the notes of the staff above in another way.
	x := xml.El("staff-details", attr("number", t.lines()), xml.El("staff-type", "alternate"), xml.El("staff-lines", len(open)))
	pitch := func(i int) theory.Pitch {
		p, _, _ := theory.ParsePitch(open[i])
		return p
	}
	for i := range open {
		p, line := pitch(i), strconv.Itoa(i+1)
		if i == 0 && pitch(len(open)-1).MIDI() < p.MIDI() {
			// The short string of a banjo is higher than the last one. Verovio then takes the
			// staff for an Italian one, which is upside down, unless it finds no line "1".
			// Both ways to write the number are allowed.
			line = "+1"
		}
		y := xml.El("staff-tuning", attr("line", line), xml.El("tuning-step", p.Class()[:1]))
		if p.Alter != 0 {
			y.Add(xml.El("tuning-alter", p.Alter))
		}
		x.Add(y.Add(xml.El("tuning-octave", p.Octave)))
	}
	return x
}

// fret writes the notes of the tablature: the numbers of the frets, and nothing that the staff
// above already says, such as stems and rests.
func (t *player) fret(s *sign, voice int, printed func(theory.Pitch) theory.Pitch) []*xml.Node {
	length := xml.El("duration", t.units(s.at.Add(s.length))-t.units(s.at))
	end := func(n *xml.Node) *xml.Node {
		n.Add(xml.El("voice", voice))
		if !s.whole {
			n.Add(xml.El("type", s.kind))
			for range s.dots {
				n.Add(xml.El("dot"))
			}
			if s.scale.Cmp(timing.R(1, 1)) != 0 {
				n.Add(xml.El("time-modification", xml.El("actual-notes", s.scale.Den()), xml.El("normal-notes", s.scale.Num())))
			}
			n.Add(xml.El("stem", "none"))
		}
		return n.Add(xml.El("staff", t.lines()))
	}
	var out []*xml.Node
	for i, x := range t.held[s.leaf] {
		if x.Touch == nil || x.String == 0 {
			t.tell("Musica found no place on the strings of %s for some notes, so the tablature has gaps.", t.x.ID)
			continue
		}
		n := t.mark(xml.El("note"), s)
		if out != nil {
			n.Add(xml.El("chord"))
		}
		n.Add(pitch(printed(s.note.Pitches[i])), length)
		in, on := s.ties(i)
		signs := xml.El("notations")
		if in {
			n.Add(xml.El("tie", attr("type", "stop")))
			signs.Add(xml.El("tied", attr("type", "stop")))
		}
		if on {
			n.Add(xml.El("tie", attr("type", "start")))
			signs.Add(xml.El("tied", attr("type", "start")))
		}
		fret := x.Fret
		if x.String == 5 && fret > 0 && t.plays.Name == "Banjo" {
			fret += 5 // its short string begins at the fifth fret, and players count from the end of the neck
		}
		end(n).Add(signs.Add(xml.El("technical", xml.El("string", x.String), xml.El("fret", fret))))
		out = append(out, n)
	}
	if out == nil {
		rest := xml.El("rest")
		if s.whole {
			rest.Add(attr("measure", "yes"))
		}
		out = append(out, end(xml.El("note", attr("print-object", "no"), rest, length)))
	}
	return out
}

// fingers are the numbers at a note on the normal staff.
func (t *player) fingers(s *sign, i, voice int) *xml.Node {
	x := xml.El("technical")
	if !s.first {
		return nil
	}
	h := held{}
	if list := t.held[s.leaf]; i < len(list) {
		h = list[i]
	}
	if h.Touch == nil { // only what the composer wrote is known
		if i == 0 && s.note.String > 0 {
			return x.Add(xml.El("string", s.note.String))
		}
		return nil
	}
	text, side := "", "above"
	switch t.hands.Picture {
	case hands.Strings, hands.Keys:
		if h.Finger > 0 {
			text = strconv.Itoa(h.Finger)
		}
		if t.hands.Picture == hands.Strings {
			if h.Finger == 5 {
				text = "T"
			} else if t.hands.Frets == 0 && h.String > 0 && h.Fret == 0 {
				text = "0" // with frets, the tablature says it
			}
		}
	case hands.Valves:
		for _, p := range h.Press {
			if p == "thumb" {
				text = "T" + text
			} else {
				text += p
			}
		}
		if text == "" {
			text = "0"
		}
	case hands.Slide:
		if h.Slide > 0 {
			text = strconv.Itoa(h.Slide)
		}
	}
	if voice > 1 { // the lower voice or the lower staff
		side = "below"
	}
	if h.show && text != "" {
		x.Add(xml.El("fingering", attr("placement", side), text))
	}
	if h.name || i == 0 && s.note.String > 0 && !t.tab() {
		x.Add(xml.El("string", h.String))
	}
	if x.Kids == nil {
		return nil
	}
	return x
}

// mark gives a printed note its place in the text.
func (t *player) mark(n *xml.Node, s *sign) *xml.Node {
	if t.o.Places != "" && s.note != nil && s.note.Origin.File == t.o.Places {
		t.ids++
		n.Add(attr("id", fmt.Sprintf("m%d-%d-%d-%d", s.note.Origin.Start, s.note.Origin.End, t.number, t.ids)))
	}
	return n
}

func pitch(p theory.Pitch) *xml.Node {
	x := xml.El("pitch", xml.El("step", p.Class()[:1]))
	if p.Alter != 0 {
		x.Add(xml.El("alter", p.Alter))
	}
	return x.Add(xml.El("octave", p.Octave))
}

// ties reports whether a note is tied to the one before, and to the next.
func (s *sign) ties(i int) (in, on bool) {
	return !s.first || s.in[i], !s.last || s.out[i]
}
