package syntax

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"musicalang/internal/theory"
)

func set(words string) map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(words) {
		m[w] = true
	}
	return m
}

var (
	blockWords       = set("composition section part measure repeat ending pattern main play instrument layer ensemble credits")
	settingWords     = set("instrument players tempo meter key pickup language by feel volume pan room fade")
	loudWords        = set("ppp pp p mp mf f ff fff")
	markWords        = set("tie tremolo trill staccato accent tenuto legato pizzicato bowed muted hold strum")
	lineWords        = set("then also sings verse each rest chord same pluck cresc dim with")
	creditWords      = set("composer words completed arranger editor typesetter publisher source address license changes remark")
	optionWords      = set("start after pan volume repeat for own fade room bass middle treble even effects")
	setupWords       = set("label volume pan room bass middle treble even effects")
	makeWords        = set("range clef written kind strings frets names tone midi sound technique volume octave loudness synth plugin")
	synthWords       = set("wave attack decay sustain release lowpass highpass vibrato")
	synthValueWords  = set("sine triangle saw square noise octave detune sharp Hz ms cents")
	effectWords      = set("lowpass highpass boost compressor distortion chorus delay plugin")
	effectValueWords = set("sharp ratio attack release gain feedback Hz dB ms")
	otherWords       = set("use as at order allow human to on up down reversed mirrored stretched label major minor")
	kindWords        = set("note notes chord rhythm number") // only at the top of a file
	changeWords      = set("up down reversed mirrored stretched")
	laterWords       = set("pedal") // older pieces may use them as names, so Taken does not know them
	lengthWords      = set("whole half quarter eighth sixteenth thirtysecond")

	// ownBlocks are words with a block of more words, inside another block.
	ownBlocks = map[string]map[string]bool{"synth": synthWords, "effects": effectWords}

	letterLength = map[string]string{"w": "whole", "h": "half", "q": "quarter", "e": "eighth", "s": "sixteenth", "t": "thirtysecond"}
	timesForm    = regexp.MustCompile(`^x[0-9]+$`)
	otherNote    = regexp.MustCompile(`^[H-Z](##|#|bb|b)?[0-9]?$`)
	codeForm     = regexp.MustCompile(`^[PTAMS][0-9]{3}$`)
)

// Taken explains why a word cannot be used as a name, or returns "".
func Taken(word string) string {
	if long := letterLength[word]; long != "" {
		return "it means " + long
	}
	for _, m := range []map[string]bool{blockWords, settingWords, loudWords, markWords, lineWords, creditWords, otherWords, lengthWords} {
		if m[word] {
			return "it is a Musica word"
		}
	}
	if timesForm.MatchString(word) {
		return "it means " + word[1:] + " times"
	}
	if _, _, ok := theory.ParsePitch(word); ok {
		return "it is a note"
	}
	if _, ok := theory.ParseInterval(word); ok {
		return "it is a distance"
	}
	return ""
}

// Words lists the words of a group, for editors.
func Words(group string) []string {
	return slices.Sorted(maps.Keys(map[string]map[string]bool{
		"block": blockWords, "setting": settingWords, "loudness": loudWords, "mark": markWords, "credit": creditWords,
		"option": optionWords, "setup": setupWords, "make": makeWords, "synth": synthWords, "synthValue": synthValueWords, "effect": effectWords, "effectValue": effectValueWords, "length": lengthWords, "line": lineWords, "later": laterWords, "other": otherWords, "kind": kindWords,
	}[group]))
}

// Inside lists the blocks that may stand in a block, such as measure in a composition.
func Inside(block string) []string { return slices.Sorted(maps.Keys(inside[block])) }

// OwnBlock reports whether a word has a block of its own inside another block, such as synth.
func OwnBlock(word string) bool { return ownBlocks[word] != nil }

// saidAs lists words that musicians or other programs use for a word of Musica.
var saidAs = map[string]string{
	"semibreve": "whole", "minim": "half", "crotchet": "quarter", "quaver": "eighth", "semiquaver": "sixteenth", "demisemiquaver": "thirtysecond",
	"crescendo": "cresc", "decrescendo": "dim", "diminuendo": "dim", "decresc": "dim",
	"pianissimo": "pp", "piano": "p", "mezzopiano": "mp", "mezzoforte": "mf", "forte": "f", "fortissimo": "ff",
	"slur": "legato", "slurred": "legato", "tied": "tie", "fermata": "hold", "arco": "bowed", "pizz": "pizzicato", "stacc": "staccato", "trem": "tremolo", "ped": "pedal",
	"pause": "rest", "silence": "rest", "bar": "measure", "song": "composition", "piece": "composition", "import": "use", "include": "use",
	"loop": "repeat", "verse": "section", "chorus": "section", "bpm": "tempo", "signature": "meter",
}

// notYet has signs of music that Musica does not know yet, and what to do instead. The spelling is
// right, so it would be wrong to ask for another one.
var notYet = map[string][2]string{
	"grace": {"grace notes", ""}, "acciaccatura": {"grace notes", ""}, "appoggiatura": {"grace notes", ""},
	"sfz": {"sfz", "Write accent after the note: C4 quarter accent"}, "sf": {"sf", "Write accent after the note: C4 quarter accent"},
	"rfz": {"rfz", "Write accent after the note: C4 quarter accent"}, "marcato": {"marcato", "Write accent after the note: C4 quarter accent"},
	"fp": {"fp", "For a loud note and then soft ones, write p C4 half with f  D4 half"}, "staccatissimo": {"staccatissimo", "Write staccato after the note: C4 quarter staccato"},
	"glissando": {"glissando", ""}, "gliss": {"glissando", ""}, "portamento": {"portamento", ""},
	"harmonic": {"harmonics", ""}, "harmonics": {"harmonics", ""}, "flageolet": {"harmonics", ""},
	"mordent": {"mordents", "Write the small notes: { C4 D4 C4 } eighth"}, "turn": {"turns", "Write the small notes: { D4 C4 B3 C4 } quarter"},
}

// Missing tells about a word that is right in music, but not in Musica: it has another word for
// it, or none yet. The message is "" for all other words.
func Missing(word string) (message, help string) {
	word = strings.ToLower(word)
	switch word {
	case "arpeggio", "arpeggiate", "arpeggiated", "rolled":
		return "In Musica, a chord that is played note after note is called strum.", "Write strum after the chord: chord C4 E4 G4 half strum"
	}
	x, ok := notYet[word]
	if !ok {
		return "", ""
	}
	if x[1] == "" {
		x[1] = "Leave it out for now."
	}
	return "Musica has no " + x[0] + " yet.", x[1]
}

// Closest returns the candidate that means the same as an unknown word or is most like it, or "".
func Closest(word string, candidates map[string]bool) string {
	if same := saidAs[strings.ToLower(word)]; candidates[same] {
		return same
	}
	best, cost := "", 1+len(word)/3
	for c := range candidates {
		d := distance(strings.ToLower(word), strings.ToLower(c))
		// Of two that are as close, the one with the same last letter is more likely: Violn is Violin, not Viola.
		same, was := ending(word, c), best != "" && ending(word, best)
		if d < cost || d == cost && best != "" && (same && !was || same == was && c < best) {
			best, cost = c, d
		}
	}
	return best
}

func ending(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(a[len(a)-1:], b[len(b)-1:])
}

// NoteFor returns the note that a word with a small letter means, such as D5 for d5, or "".
func NoteFor(word string) string {
	if word == "" || word[0] < 'a' || word[0] > 'z' {
		return ""
	}
	note := strings.ToUpper(word[:1]) + word[1:]
	if _, octave, ok := theory.ParsePitch(note); !ok || len(octave) > 1 {
		return ""
	}
	return note
}

// Split parts two words that were written without a space, such as D5quarter or D5F5.
func Split(word string) (string, string, bool) {
	for i := len(word) - 1; i > 0; i-- {
		_, octave, ok := theory.ParsePitch(word[:i])
		if _, _, note := theory.ParsePitch(word[i:]); ok && octave != "" && (note || IsLength(word[i:])) {
			return word[:i], word[i:], true
		}
	}
	return "", "", false
}

// SmallWord returns a word of a line that was written with a capital letter, such as Quarter, or "".
func SmallWord(word string) string {
	small := strings.ToLower(word)
	if small != word && (lengthWords[small] || markWords[small] || lineWords[small] || laterWords[small]) {
		return small
	}
	return ""
}

// IsLength reports whether a word is a length, such as quarter. or q.
func IsLength(word string) bool { return lengthForm.MatchString(word) }

// IsSetup reports whether a word belongs in the block of a player, such as volume.
func IsSetup(word string) bool { return setupWords[word] }

// LengthWords are the full words for lengths.
func LengthWords() map[string]bool { return lengthWords }

// distance counts the letters to change, add, remove or swap.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	if d := len(x) - len(y); d > 4 || d < -4 {
		return 99
	}
	rows := make([][]int, len(x)+1)
	for i := range rows {
		rows[i] = make([]int, len(y)+1)
		rows[i][0] = i
	}
	for j := range y {
		rows[0][j+1] = j + 1
	}
	for i := range x {
		for j := range y {
			change := 1
			if x[i] == y[j] {
				change = 0
			}
			rows[i+1][j+1] = min(rows[i][j]+change, rows[i][j+1]+1, rows[i+1][j]+1)
			if i > 0 && j > 0 && x[i] == y[j-1] && x[i-1] == y[j] {
				rows[i+1][j+1] = min(rows[i+1][j+1], rows[i-1][j-1]+1)
			}
		}
	}
	return rows[len(x)][len(y)]
}
