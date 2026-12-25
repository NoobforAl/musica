package theory

import (
	"regexp"
	"strings"
)

var (
	chordForm  = regexp.MustCompile(`^([A-G](?:#|b)?)(m7|maj7|dim|sus4|m|7|)$`)
	chordNotes = map[string][]string{
		"": {"M3", "P5"}, "m": {"m3", "P5"}, "7": {"M3", "P5", "m7"}, "m7": {"m3", "P5", "m7"},
		"maj7": {"M3", "P5", "M7"}, "dim": {"m3", "dim5"}, "sus4": {"P4", "P5"},
	}
)

// ChordNotes returns the notes of a chord by its name, such as Dm7, from its root in an octave.
func ChordNotes(name string, octave int) ([]Pitch, bool) {
	m := chordForm.FindStringSubmatch(name)
	if m == nil {
		return nil, false
	}
	root, _, _ := ParsePitch(m[1])
	root.Octave = octave
	out := []Pitch{root}
	for _, d := range chordNotes[m[2]] {
		by, _ := ParseInterval(d)
		out = append(out, root.Up(by, false, Key{}))
	}
	return out, true
}

// WrittenChord writes out the notes of a chord by its name: A3 C4 E4 for Am. It returns "" for
// a name that Musica does not know.
func WrittenChord(name string) string {
	notes, _ := ChordNotes(name, 3)
	var out []string
	for _, p := range notes {
		out = append(out, p.String())
	}
	return strings.Join(out, " ")
}
