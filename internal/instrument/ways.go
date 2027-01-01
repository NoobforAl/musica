package instrument

import "slices"

// Ignored lists the marks of a note that mean nothing on this instrument, such as pizzicato on
// a piano. The sound, the score and the warning P209 all ask here, so they always agree.
func (i *Instrument) Ignored(marks []string) (out []string) {
	if i == nil {
		return nil
	}
	for _, m := range marks {
		if !slices.ContainsFunc(append([]*Instrument{i}, i.Layers...), func(x *Instrument) bool { return x.has(m, marks) }) {
			out = append(out, m)
		}
	}
	return out
}

// HasPedal reports whether the instrument has a pedal that lets its notes ring on.
func (i *Instrument) HasPedal() bool {
	if i == nil {
		return false
	}
	return i.Kind == Keyboard && i.Tone != "plucked" || i.Name == "Vibraphone" || i.Like == "Vibraphone"
}

// Hums reports whether its strings hum along while the pedal is down: those of a piano, unless
// someone brought another sound for it.
func (i *Instrument) Hums() bool {
	if i.Synth != nil || i.Plugin != nil || i.File != "" {
		return false
	}
	piano := func(name string) bool { return name == "Piano" || name == "UprightPiano" }
	return piano(i.Name) || piano(i.Like)
}

// has reports whether a mark means something here. with has all marks of the note.
func (i *Instrument) has(mark string, with []string) bool {
	if i.Techniques[mark] != "" { // it has its own sound for it
		return true
	}
	switch mark {
	case "pizzicato":
		return i.Kind == Bowed
	case "bowed":
		return i.Kind == Bowed || i.Kind == Fixed || i.Kind == Kit // also a vibraphone or a cymbal
	case "strum":
		// The notes of a chord one after the other. Strings under a bow can be strummed with the fingers.
		return i.Kind == Fretted || i.Kind == Keyboard || i.Kind == Fixed || i.Kind == "" ||
			i.Kind == Bowed && slices.Contains(with, "pizzicato")
	}
	return true
}
