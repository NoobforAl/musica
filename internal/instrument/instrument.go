// Package instrument lists the built-in instruments. Phase 5 replaces the list
// with instrument packages. The figures come from docs/spec/instruments.md.
package instrument

import (
	"strconv"
	"strings"
)

// Instrument is what the compiler needs to know about an instrument.
type Instrument struct {
	Name      string
	Like      string   // the built-in instrument it was made from, if any
	Low, High string   // sounding range; empty when it has no pitches
	Strings   []string // for plucking chord shapes: lowest string first
	Drums     []string // names used in place of pitches
	Voice     bool
	Kind      Kind
	Open      []string // the open strings of a fretted or bowed instrument
	Frets     int
}

// Kind is how an instrument makes its notes, as far as it limits what one person can play.
type Kind string

const (
	Keyboard Kind = "keyboard" // two hands on keys
	Fretted  Kind = "fretted"
	Bowed    Kind = "bowed"
	Wind     Kind = "wind"  // one note at a time; also voices
	Fixed    Kind = "fixed" // has only its own notes, such as a harp or a marimba
	Kit      Kind = "kit"   // drums for two hands and two feet
)

// Built lists the built-in instruments by name.
var Built = map[string]*Instrument{}

func init() {
	add := func(voice bool, rows string) {
		for row := range strings.Lines(strings.TrimSpace(rows)) {
			f := strings.Fields(row)
			i := &Instrument{Name: f[0], Voice: voice}
			if len(f) > 2 {
				i.Low, i.High = f[1], f[2]
			}
			Built[f[0]] = i
		}
	}
	add(false, `
Violin G3 A7
Violins G3 A7
Viola C3 E6
Cello C2 C6
Contrabass E1 G4
Harp C1 G7
Piccolo D5 C8
Flute C4 C7
Oboe Bb3 G6
EnglishHorn E3 A5
Clarinet D3 Bb6
BassClarinet Db2 F5
Bassoon Bb1 Eb5
Contrabassoon Bb0 Bb3
SopranoRecorder C5 D7
AltoRecorder F4 G6
Horn B1 F5
Trumpet E3 Bb5
Trombone E2 Bb4
BassTrombone Bb1 Bb4
Euphonium E2 Bb4
Tuba D1 F4
SopranoSax Ab3 Eb6
AltoSax Db3 Ab5
TenorSax Ab2 Eb5
BaritoneSax Db2 Ab4
Guitar E2 B5
ElectricGuitar E2 D6
BassGuitar E1 D#4
Ukulele C4 A5
Mandolin G3 A6
Banjo D3 C6
Piano A0 C8
UprightPiano A0 C8
ElectricPiano E1 E7
Harpsichord F1 F6
Organ C2 C7
Celesta C4 C8
Accordion F3 A6
Timpani D2 C4
Marimba C2 C7
Vibraphone F3 F6
Xylophone F4 C8
Glockenspiel G5 C8
TubularBells C4 F5
SteelDrum C4 F6
DrumKit
OrchestralPercussion
LatinPercussion
HandDrums
SynthLead
SynthBass
SynthPad
SynthPluck`)
	add(true, `
Soprano C4 C6
MezzoSoprano A3 A5
Alto F3 F5
Tenor C3 C5
Baritone G2 G4
Bass E2 E4`)
	Built["Guitar"].Strings = []string{"E2", "A2", "D3", "G3", "B3", "E4"}
	Built["ElectricGuitar"].Strings = Built["Guitar"].Strings
	kinds := map[Kind]string{
		Keyboard: "Piano UprightPiano ElectricPiano Harpsichord Celesta",
		Wind: `Piccolo Flute Oboe EnglishHorn Clarinet BassClarinet Bassoon Contrabassoon SopranoRecorder AltoRecorder
			Horn Trumpet Trombone BassTrombone Euphonium Tuba SopranoSax AltoSax TenorSax BaritoneSax
			Soprano MezzoSoprano Alto Tenor Baritone Bass`,
		Fixed: "Harp Organ Accordion Timpani Marimba Vibraphone Xylophone Glockenspiel TubularBells SteelDrum",
		Kit:   "DrumKit",
	}
	for kind, names := range kinds {
		for n := range strings.FieldsSeq(names) {
			Built[n].Kind = kind
		}
	}
	for row := range strings.Lines(`Violin 0 G3 D4 A4 E5
Violins 0 G3 D4 A4 E5
Viola 0 C3 G3 D4 A4
Cello 0 C2 G2 D3 A3
Contrabass 0 E1 A1 D2 G2
Guitar 19 E2 A2 D3 G3 B3 E4
ElectricGuitar 22 E2 A2 D3 G3 B3 E4
BassGuitar 20 E1 A1 D2 G2
Ukulele 12 G4 C4 E4 A4
Mandolin 17 G3 D4 A4 E5
Banjo 22 G4 D3 G3 B3 D4`) {
		f := strings.Fields(row)
		i := Built[f[0]]
		i.Open, i.Kind = f[2:], Bowed
		if i.Frets, _ = strconv.Atoi(f[1]); i.Frets > 0 {
			i.Kind = Fretted
		}
	}
	Built["DrumKit"].Drums = strings.Fields("kick snare rim tom1 tom2 tom3 hihat openhat ride crash")
}

// Unpitched reports whether the instrument uses drum names in place of pitches.
func (i *Instrument) Unpitched() bool {
	return i.Name == "DrumKit" || strings.HasSuffix(i.Name, "Percussion") || i.Name == "HandDrums"
}

// Voice returns the voice for human(who, height), or "" if there is none.
func Voice(who, height string) string {
	names := map[string][3]string{
		"woman": {"Soprano", "MezzoSoprano", "Alto"},
		"man":   {"Tenor", "Baritone", "Bass"},
	}[who]
	switch height {
	case "high":
		return names[0]
	case "", "middle":
		return names[1]
	case "low":
		return names[2]
	}
	return ""
}

// Shapes are guitar chords in standard tuning, lowest string first; x is not played.
var Shapes = map[string]string{
	"A": "x02220", "Am": "x02210", "A7": "x02020", "B7": "x21202", "Bm": "x24432",
	"C": "x32010", "C7": "x32310", "D": "xx0232", "Dm": "xx0231", "D7": "xx0212",
	"E": "022100", "Em": "022000", "E7": "020100", "F": "133211", "G": "320003", "G7": "320001",
}
