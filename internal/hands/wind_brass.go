package hands

// Brass. A tube gives a row of open notes, and the valves or the slide make the tube longer
// and the note lower. The usual way to play a note is from the nearest open note above it, if
// one leaves out the open notes that are out of tune or that players avoid.
//
// Checked against:
//   https://www.yamaha.com/en/musical_instrument_guide/common/images/trumpet/fingering.pdf
//   https://www.yamaha.com/en/musical_instrument_guide/common/images/horn/fingering.pdf
//   https://www.yamaha.com/en/musical_instrument_guide/common/images/trombone/fingering.pdf
//   https://www.yamaha.com/en/musical_instrument_guide/tuba/play/play002.html
//   https://www.yamaha.com/en/musical_instrument_guide/tuba/play/play004.html
//   https://pressbooks.palni.org/brasstechniquesandpedagogy/ (tuba, euphonium, trombone)
//   https://en.wikibooks.org/wiki/Trombone/Slide_Positions

var brasses = map[string]func(p *Part){
	"Trumpet": func(p *Part) {
		p.Picture, p.Valves = Valves, 3
		p.press(tube{open: []string{"Bb3", "F4", "Bb4", "D5", "F5", "Bb5"}, valves: three}.fingers)
	},
	"Horn": func(p *Part) {
		p.Picture, p.Valves = Valves, 3
		p.Notes = append(p.Notes, "This is a double horn in F and Bb. The thumb changes to the Bb side, from a written G#4 up.")
		// These are sounding notes. The horn is written a fifth higher.
		f := tube{open: []string{"F2", "C3", "F3", "A3", "C4"}, valves: three}
		bb := tube{open: []string{"F4", "Bb4", "C5", "F5"}, valves: three}
		p.press(func(key int) ([]string, bool) {
			if key < midi("C#4") {
				return f.fingers(key)
			}
			press, ok := bb.fingers(key)
			if !ok {
				return nil, false
			}
			return append([]string{"thumb"}, press...), true
		})
	},
	"Euphonium": func(p *Part) {
		p.Picture, p.Valves = Valves, 4
		p.Notes = append(p.Notes, "This is a euphonium with four valves. With three, press 1 and 3 for 4, and 1, 2 and 3 for 2 and 4.")
		p.press(tube{open: []string{"Bb2", "F3", "Bb3", "D4", "F4", "Bb4"}, valves: four}.fingers)
	},
	"Tuba": func(p *Part) {
		p.Picture, p.Valves = Valves, 4
		p.Notes = append(p.Notes, "This is a tuba in BBb with four valves. A tuba in C, Eb or F has other fingerings.",
			"The notes below E1 depend on the tuba: many players press 2, 3 and 4 for D1.")
		// The charts end at Bb3. D4 and F4 are the next open notes.
		p.press(tube{open: []string{"Bb1", "F2", "Bb2", "D3", "F3", "Bb3", "D4", "F4"}, valves: four}.fingers)
	},
	"Trombone": func(p *Part) {
		p.Picture = Slide
		p.slide(nil)
	},
	"BassTrombone": func(p *Part) {
		p.Picture = Slide
		p.Notes = append(p.Notes, "The thumb is the F trigger. With it the positions are longer than without it.",
			"B1 needs a second trigger, and those differ, so Musica shows no position for it.")
		p.slide(trigger)
	},
}

// The valves that make a note lower by 0, 1, 2 and more semitones.
var (
	three = []string{"", "2", "1", "12", "23", "13", "123"}
	four  = []string{"", "2", "1", "12", "23", "4", "24", "14", "124"}
)

// tube is a brass instrument with valves: the open notes that players use, as they sound,
// from the lowest up.
type tube struct {
	open   []string
	valves []string
}

func (b tube) fingers(key int) ([]string, bool) {
	down, ok := below(b.open, key)
	if !ok || down >= len(b.valves) {
		return nil, false
	}
	return keysOf(b.valves[down]), true
}

// below is how many semitones a note is under the nearest open note above it.
func below(open []string, key int) (int, bool) {
	for _, o := range open {
		if m := midi(o); m >= key {
			return m - key, true
		}
	}
	return 0, false
}

type position struct {
	slide int
	press []string
}

var (
	// The open Ab4 is flat. It is no good in the first position, but it is for these two,
	// where the slide can go a little higher.
	short = map[string]position{"F#4": {slide: 3}, "G4": {slide: 2}}

	// With the F trigger. C2 is only just within reach.
	trigger = map[string]position{
		"A#1": {slide: 1}, // the lowest note of the open tube
		"B1":  {},
		"C2":  {7, []string{"thumb"}}, "C#2": {6, []string{"thumb"}}, "D2": {5, []string{"thumb"}},
		"D#2": {3, []string{"thumb"}}, "E2": {2, []string{"thumb"}}, "F2": {1, []string{"thumb"}},
		"B2": {2, []string{"thumb"}}, "C3": {1, []string{"thumb"}},
	}
)

// slide finds the positions of a trombone. also has the notes that it plays in another way.
func (p *Part) slide(also map[string]position) {
	open := []string{"Bb2", "F3", "Bb3", "D4", "F4", "Bb4"}
	for i := range p.Steps {
		for k := range p.Steps[i].Touches {
			t := &p.Steps[i].Touches[k]
			at, ok := also[noteName(t.Key)]
			if !ok {
				at, ok = short[noteName(t.Key)]
			}
			if !ok {
				if down, found := below(open, t.Key); found && down < 7 {
					at.slide = down + 1
				}
			}
			t.Slide, t.Press, t.Known = at.slide, at.press, at.slide > 0
		}
	}
}
