package instrument

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/diag"
	"musicalang/internal/sound"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/theory"
)

// maxLayers is the most sounds that one instrument may have.
const maxLayers = 16

// Fail reports a mistake in an instrument block.
type Fail func(at source.Span, code, message, help string) *diag.Diagnostic

// loudWords are the loudness words from soft to loud.
var loudWords = strings.Fields("ppp pp p mp mf f ff fff")

// Louder is the place of a loudness word, counted from the softest.
func Louder(word string) int { return slices.Index(loudWords, word) }

// Define makes an instrument from its block. base is what it is like, or nil. find looks for
// the instruments that its layers name. Files are counted from folder.
func Define(d *syntax.Instrument, base *Instrument, folder string, find func(syntax.Name) *Instrument, fail Fail) *Instrument {
	i := &Instrument{Name: d.Name.Text, Tone: "struck", Midi: 1}
	if base != nil {
		*i = *base // the lists are replaced as a whole, never changed, so they can be shared
		i.Name = d.Name.Text
		if i.Like = base.Like; i.Like == "" {
			i.Like = base.Name
		}
	}
	i.properties(d.Properties, folder, fail)
	if len(d.Layers) > 0 {
		i.Layers = nil
	}
	if len(d.Layers) > maxLayers {
		fail(d.Name.Span, "E217", fmt.Sprintf("%s has %d layers, but Musica plays %d at most.", i.Name, len(d.Layers), maxLayers), "Remove some of them.")
		return i
	}
	for _, l := range d.Layers {
		of := find(l.Name)
		layer := &Instrument{Name: l.Name.Text, Tone: i.Tone, Midi: i.Midi}
		if of != nil {
			layer = &Instrument{Name: of.Name, Like: of.Like, Drums: of.Drums, Kind: of.Kind, Sound: of.Sound}
			if len(of.Layers) > 0 {
				fail(l.Name.Span, "E217", of.Name+" has layers itself, so it cannot be a layer.", "Write its layers here instead.")
			}
		} else if !slices.ContainsFunc(l.Properties, func(p syntax.Property) bool {
			return p.Name.Text == "sound" || p.Name.Text == "tone" || p.Name.Text == "synth"
		}) {
			fail(l.Name.Span, "E217", "Musica does not know what the layer "+l.Name.Text+" sounds like.", "Name an instrument, such as layer Violin { }, or write tone bowed inside it.")
		}
		layer.properties(l.Properties, folder, fail)
		i.Layers = append(i.Layers, layer)
	}
	i.gaps(d, fail)
	return i
}

// gaps looks for loudness words at which no layer sounds.
func (i *Instrument) gaps(d *syntax.Instrument, fail Fail) {
	if len(d.Layers) == 0 {
		return
	}
	for k, word := range loudWords {
		if !slices.ContainsFunc(i.Layers, func(l *Instrument) bool { return l.plays(k) }) {
			fail(d.Name.Span, "E218", fmt.Sprintf("%s would be silent at %s, because no layer plays then.", i.Name, word), "Let one layer reach further, such as loudness ppp to mf.")
			return
		}
	}
}

func (i *Instrument) plays(loud int) bool {
	return (i.Softest == "" || Louder(i.Softest) <= loud) && (i.Loudest == "" || loud <= Louder(i.Loudest))
}

func (i *Instrument) properties(list []syntax.Property, folder string, fail Fail) {
	for _, p := range list {
		if help := i.property(p, folder, fail); help != "" {
			fail(p.Name.Span, "E215", "Musica does not understand "+p.Name.Text+" "+strings.Join(texts(p), " ")+".", help)
		}
	}
}

func texts(p syntax.Property) (out []string) {
	for _, v := range p.Values {
		out = append(out, v.Text)
	}
	return out
}

// styles are the marks that can have a sound of their own.
var styles = strings.Fields("staccato pizzicato tremolo muted legato tenuto")

// property applies one property. If it is written wrongly, it returns an example.
func (i *Instrument) property(p syntax.Property, folder string, fail Fail) (help string) {
	v := texts(p)
	pitch := func(s string) int {
		x, octave, ok := theory.ParsePitch(s)
		if !ok || octave == "" {
			return -1
		}
		return x.MIDI()
	}
	one := func(allowed ...string) bool { return len(v) == 1 && slices.Contains(allowed, v[0]) }
	switch p.Name.Text {
	case "range":
		if len(v) != 3 || v[1] != "to" || pitch(v[0]) < 0 || pitch(v[2]) < pitch(v[0]) {
			return "Write the lowest note first: range G3 to A7"
		}
		i.Low, i.High = v[0], v[2]
	case "clef":
		if !one("treble", "alto", "tenor", "bass", "percussion") {
			return "Write treble, alto, tenor, bass or percussion."
		}
		i.Clef = v[0]
	case "written":
		if len(v) != 2 || v[0] != "up" && v[0] != "down" {
			return "Write how it is printed, such as written up M2"
		}
		if _, ok := theory.ParseInterval(v[1]); !ok && v[1] != "octave" {
			return "Write how it is printed, such as written up M2"
		}
		i.Written = strings.Replace(strings.Join(v, " "), "octave", "P8", 1)
	case "kind":
		if !one("keyboard", "fretted", "bowed", "wind", "fixed", "drums", "singer") {
			return "Write fretted, bowed, keyboard, wind, fixed, drums or singer."
		}
		i.Kind, i.Voice = Kind(v[0]), v[0] == "singer"
		if i.Voice {
			i.Kind = Wind
		}
	case "strings":
		if len(v) > 24 || slices.ContainsFunc(v, func(s string) bool { return pitch(s) < 0 }) {
			return "Write the open strings, such as strings E2 A2 D3 G3 B3 E4"
		}
		i.Open = v
	case "frets":
		n, err := strconv.Atoi(v[0])
		if err != nil || len(v) != 1 || n < 0 || n > 48 {
			return "Write how many frets there are, such as frets 22"
		}
		i.Frets = n
	case "names":
		for _, n := range v {
			if _, ok := drumKeys[n]; !ok {
				return "The drums that Musica knows are: " + strings.Join(DrumNames(), ", ") + "."
			}
		}
		i.Drums = v
	case "tone":
		if !one(Tones...) {
			return "Write one of: " + strings.Join(Tones, ", ") + "."
		}
		i.Tone, i.Synth, i.Recorded, i.File, i.Techniques = v[0], nil, "", "", nil
	case "synth":
		if s := sound.ReadSynth(p, sound.Fail(fail)); s != nil {
			i.Synth, i.Recorded, i.File, i.Techniques = s, "", "", nil
		}
	case "plugin": // the tone or synth is for computers without it
		if x := sound.ReadPlugin(p, sound.Fail(fail)); x != nil {
			i.Plugin = x
		}
	case "midi":
		n, err := strconv.Atoi(v[0])
		if err != nil || len(v) != 1 || n < 1 || n > 128 {
			return "Write a General MIDI number from 1 to 128, such as midi 41 for a violin."
		}
		i.Midi = n
	case "sound":
		if len(v) != 1 || p.Values[0].Kind != syntax.String {
			return "Write the name of a sound file, such as sound \"guitar.sfz\""
		}
		file, ok := soundFile(p.Values[0], folder, fail)
		if ok {
			i.File, i.Recorded, i.Techniques = file, "", nil
		}
	case "technique":
		if len(v) != 2 || !slices.Contains(styles, v[0]) || p.Values[1].Kind != syntax.String {
			return "Write a mark and a sound file, such as technique muted \"palm.sfz\". The marks are: " + strings.Join(styles, ", ") + "."
		}
		file, ok := soundFile(p.Values[1], folder, fail)
		if ok {
			all := map[string]string{v[0]: file}
			for mark, f := range i.Techniques {
				if mark != v[0] {
					all[mark] = f
				}
			}
			i.Techniques = all
		}
	case "volume":
		n, err := strconv.ParseFloat(strings.TrimSuffix(v[0], "%"), 64)
		if err != nil || len(v) != 1 || p.Values[0].Kind != syntax.Percent || !(n > 0 && n <= 400) {
			return "Write a volume from 1% to 400%, such as volume 80%"
		}
		i.Volume = n / 100
	case "octave":
		n, err := strconv.Atoi(strings.Join(v, ""))
		if err != nil || n < -4 || n > 4 {
			return "Write how many octaves to move, from -4 to 4, such as octave -1"
		}
		i.Octave = n
	case "loudness":
		if len(v) != 3 || v[1] != "to" || Louder(v[0]) < 0 || Louder(v[2]) < Louder(v[0]) {
			return "Write the softest word first: loudness ppp to mf"
		}
		i.Softest, i.Loudest = v[0], v[2]
	}
	return ""
}

func soundFile(t syntax.Token, folder string, fail Fail) (string, bool) {
	name := strings.ReplaceAll(t.Text, `\`, "/")
	if strings.Contains(name, ":") || !filepath.IsLocal(filepath.FromSlash(name)) {
		fail(t.Span, "E209", "Musica only uses files in the folder of this piece, or in folders inside it.", "Copy the sound there, then write its name: sound \"sounds/guitar.sfz\"")
		return "", false
	}
	if ext := strings.ToLower(path.Ext(name)); ext != ".sfz" && ext != ".sf2" && ext != ".sf3" {
		fail(t.Span, "E219", "Musica cannot read "+t.Text+" as an instrument.", "Use an SFZ, SF2 or SF3 file, such as sound \"guitar.sfz\"")
		return "", false
	}
	return path.Join(folder, name), true
}
