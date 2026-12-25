package hands

import (
	"slices"
	"strings"

	"musicalang/internal/theory"
)

// wind finds the valves, the slide or the holes for each note, and sets the picture. It
// reports false for an instrument that it does not know. kind is the instrument of the
// library, such as Flute.
func (p *Part) wind(kind string) bool {
	if brass, ok := brasses[kind]; ok {
		brass(p)
		return true
	}
	w, ok := woodwinds[kind]
	if !ok {
		return false
	}
	p.Picture, p.Chart, p.Parts = Holes, w.chart, w.parts
	p.Notes = append(p.Notes, w.notes...)
	p.press(func(key int) ([]string, bool) { return w.fingers(key) })
	return true
}

// press asks find for the keys of every note.
func (p *Part) press(find func(key int) ([]string, bool)) {
	for i := range p.Steps {
		for k := range p.Steps[i].Touches {
			t := &p.Steps[i].Touches[k]
			t.Press, t.Known = find(t.Key)
		}
	}
}

// woodwind is how to finger one instrument. Players learn written notes, so the table has
// them and up says how far they are from the sound.
type woodwind struct {
	chart string
	parts []string
	up    int // semitones from the sounding note to the written one
	table map[string]string
	also  map[string]string // where this instrument differs from the table; "?" is unknown
	notes []string
}

var woodwinds = map[string]woodwind{
	"Flute":   {chart: "flute", parts: fluteParts, table: flute},
	"Piccolo": {chart: "flute", parts: fluteParts, up: -12, table: flute},

	"Oboe":        {chart: "oboe", parts: oboeParts, table: oboe},
	"EnglishHorn": {chart: "oboe", parts: oboeParts, up: 7, table: oboe},

	"Clarinet": {chart: "clarinet", parts: clarinetParts, up: 2, table: clarinet},
	"BassClarinet": {
		chart: "clarinet", parts: append(slices.Clone(clarinetParts), "low Eb key"), up: 14,
		table: clarinet, also: bassClarinet,
	},

	"Bassoon": {chart: "bassoon", parts: bassoonParts, table: bassoon},
	"Contrabassoon": {
		chart: "bassoon", parts: contraParts, up: 12, table: contrabassoon,
		notes: []string{"Contrabassoons differ from each other. Musica shows only the notes on which two charts agree."},
	},

	"SopranoRecorder": {
		chart: "recorder", parts: recorderParts, up: -12, table: recorder, notes: []string{baroque},
	},
	// The table is for a recorder in C. An alto has the same holes a fifth lower.
	"AltoRecorder": {
		chart: "recorder", parts: recorderParts, up: -5, table: recorder, notes: []string{baroque},
	},

	"SopranoSax":  {chart: "sax", parts: saxParts, up: 2, table: sax},
	"AltoSax":     {chart: "sax", parts: saxParts, up: 9, table: sax},
	"TenorSax":    {chart: "sax", parts: saxParts, up: 14, table: sax},
	"BaritoneSax": {chart: "sax", parts: saxParts, up: 21, table: sax},
}

const baroque = "These are the fingerings of a baroque (English) recorder, not of a German one."

// fingers finds the keys for a sounding note.
func (w woodwind) fingers(key int) ([]string, bool) {
	name := noteName(key + w.up)
	f, ok := w.also[name]
	if !ok {
		f, ok = w.table[name]
	}
	if !ok || f == "?" {
		return nil, false
	}
	return keysOf(f), true
}

var noteNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// noteName spells a MIDI key as the tables do, with sharps.
func noteName(key int) string {
	if key < 12 || key > 127 {
		return ""
	}
	return noteNames[key%12] + string(rune('0'+key/12-1))
}

// keysOf reads an entry of a table: names with commas, where 123 stands for 1, 2 and 3.
func keysOf(entry string) (out []string) {
	for name := range strings.SplitSeq(entry, ", ") {
		if strings.Trim(name, "01234567") != "" {
			out = append(out, name)
			continue
		}
		out = append(out, strings.Split(name, "")...)
	}
	return out
}

func midi(note string) int {
	x, _, _ := theory.ParsePitch(note)
	return x.MIDI()
}
