package theory

import (
	"regexp"
	"strconv"
	"strings"
)

// Pitch is a note with its spelling: F# and Gb are different, though they sound the same.
type Pitch struct {
	Step   int // 0 to 6 for C D E F G A B
	Alter  int // sharps, or flats when negative
	Octave int // 4 starts at middle C
}

var (
	semitones = [7]int{0, 2, 4, 5, 7, 9, 11}
	solfege   = []string{"Do", "Re", "Mi", "Fa", "Sol", "La", "Si"}
	pitchForm = regexp.MustCompile(`^(Do|Re|Mi|Fa|Sol|La|Si|[A-G])(##|#|bb|b)?(\d*)$`)
)

// ParsePitch reads C4, F#5, Bb or Sol4. The octave text is empty when it is not written.
func ParsePitch(s string) (p Pitch, octave string, ok bool) {
	m := pitchForm.FindStringSubmatch(s)
	if m == nil {
		return p, "", false
	}
	p.Step = strings.Index("CDEFGAB", m[1])
	for i, name := range solfege {
		if m[1] == name {
			p.Step = i
		}
	}
	p.Alter = strings.Count(m[2], "#") - strings.Count(m[2], "b")
	p.Octave, _ = strconv.Atoi(m[3])
	return p, m[3], true
}

// MIDI is the key number: 60 for middle C.
func (p Pitch) MIDI() int { return 12*(p.Octave+1) + semitones[p.Step] + p.Alter }

// Class is the note name without an octave, such as F#.
func (p Pitch) Class() string {
	sign := "#"
	if p.Alter < 0 {
		sign = "b"
	}
	return "CDEFGAB"[p.Step:p.Step+1] + strings.Repeat(sign, max(p.Alter, -p.Alter))
}

func (p Pitch) String() string { return p.Class() + strconv.Itoa(p.Octave) }

// MarshalText writes the pitch in JSON as "F#5".
func (p Pitch) MarshalText() ([]byte, error) { return []byte(p.String()), nil }

// Interval is a distance. Steps counts letters, or is -1 when only semitones are known.
type Interval struct{ Semitones, Steps int }

var (
	intervalWords = map[string]string{
		"minorSecond": "m2", "majorSecond": "M2", "minorThird": "m3", "majorThird": "M3",
		"perfectFourth": "P4", "perfectFifth": "P5", "minorSixth": "m6", "majorSixth": "M6",
		"minorSeventh": "m7", "majorSeventh": "M7", "octave": "P8",
	}
	intervalForm = regexp.MustCompile(`^(m|M|P|aug|dim)([1-9]\d?)$`)
)

// ParseInterval reads perfectFifth, P5 or a number of semitones.
func ParseInterval(s string) (Interval, bool) {
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 127 {
		return Interval{n, -1}, true
	}
	if short, ok := intervalWords[s]; ok {
		s = short
	}
	m := intervalForm.FindStringSubmatch(s)
	if m == nil {
		return Interval{}, false
	}
	steps, _ := strconv.Atoi(m[2])
	steps--
	simple := steps % 7
	size := steps/7*12 + semitones[simple]
	perfect := simple == 0 || simple == 3 || simple == 4
	switch {
	case m[1] == "aug":
		size++
	case m[1] == "dim" && perfect:
		size--
	case m[1] == "dim":
		size -= 2
	case m[1] == "m" && !perfect:
		size--
	case (m[1] == "P") != perfect || m[1] == "m":
		return Interval{}, false
	}
	return Interval{size, steps}, true
}

// Up moves a pitch higher, or lower with down. A named interval always moves the same
// number of letters. For plain semitones the key chooses the spelling.
func (p Pitch) Up(by Interval, down bool, key Key) Pitch {
	semis, steps := by.Semitones, by.Steps
	if down {
		semis, steps = -semis, -steps
	}
	if by.Steps < 0 {
		return key.Spell(p.MIDI() + semis)
	}
	q := Pitch{Step: p.Step + steps, Octave: p.Octave}
	for ; q.Step < 0; q.Step += 7 {
		q.Octave--
	}
	q.Octave += q.Step / 7
	q.Step %= 7
	q.Alter = p.MIDI() + semis - q.MIDI()
	return q
}

// Mirror turns a pitch upside down around an axis. It keeps the number of letters, so the third
// above C becomes the third below it: Ab for E, not G#. A note that would need more than two
// sharps or flats gets its name from the key.
func (p Pitch) Mirror(axis Pitch, key Key) Pitch {
	midi := 2*axis.MIDI() - p.MIDI()
	step := 2*(7*axis.Octave+axis.Step) - (7*p.Octave + p.Step)
	q := Pitch{Step: ((step % 7) + 7) % 7}
	q.Octave = (step - q.Step) / 7
	if q.Alter = midi - q.MIDI(); q.Alter < -2 || q.Alter > 2 {
		return key.Spell(midi)
	}
	return q
}

// Key is a key signature.
type Key struct {
	Tonic  string
	Minor  bool
	Fifths int // sharps, or flats when negative
}

// NewKey returns the key of a tonic, such as D minor.
func NewKey(tonic Pitch, minor bool) Key {
	fifths := [7]int{0, 2, 4, -1, 1, 3, 5}[tonic.Step] + 7*tonic.Alter
	if minor {
		fifths -= 3
	}
	return Key{tonic.Class(), minor, fifths}
}

func (k Key) String() string {
	if k.Tonic == "" {
		return "C major"
	}
	if k.Minor {
		return k.Tonic + " minor"
	}
	return k.Tonic + " major"
}

// MarshalText writes the key in JSON as "D minor".
func (k Key) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// Above is the next note up in the key: E in C major for D, and F# in G major for E.
func (k Key) Above(p Pitch) Pitch {
	q := Pitch{Step: (p.Step + 1) % 7, Octave: p.Octave + (p.Step+1)/7}
	place := [7]int{1, 3, 5, 0, 2, 4, 6}[q.Step] // in the order F C G D A E B
	if place < k.Fifths {
		q.Alter = 1
	}
	if 6-place < -k.Fifths {
		q.Alter = -1
	}
	return q
}

// Below is the next note down in the key: B in C major for C, and F# in G major for G.
func (k Key) Below(p Pitch) Pitch {
	q := k.Above(Pitch{Step: (p.Step + 5) % 7})
	q.Octave = p.Octave
	if p.Step == 0 {
		q.Octave--
	}
	return q
}

// Spell names a key number the usual way in this key.
func (k Key) Spell(midi int) Pitch {
	best, cost := Pitch{}, 1000
	for step := range 7 {
		for alter := -1; alter <= 1; alter++ {
			oct := midi - semitones[step] - alter
			if ((oct%12)+12)%12 != 0 {
				continue
			}
			p := Pitch{step, alter, oct/12 - 1}
			// Place on the line of fifths; the key's own notes are Fifths-1 to Fifths+5.
			place := [7]int{0, 2, 4, -1, 1, 3, 5}[step] + 7*alter
			if d := 2*(place-k.Fifths) - 5; max(d, -d) < cost {
				best, cost = p, max(d, -d)
			}
		}
	}
	return best
}
