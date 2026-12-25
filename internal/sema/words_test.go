package sema

import (
	"strings"
	"testing"
)

// What musicians write by habit gives one message, and help that fits. If Musica offers a
// correction, the mistake is gone after it.
func TestHabits(t *testing.T) {
	line := func(notes string) string {
		return "use Violin as vi\nuse Piano as pf\nuse Guitar as gt\nuse DrumKit as dr\npattern Arp(root) { root whole }\ncomposition T {\n    meter 4/4\n    measure 1 { " + notes + " }\n}\n"
	}
	top := func(text string) string {
		return "composition T {\n    instrument Piano\n" + text + "\n    measure 1 { C4 whole }\n    measure 2 { C4 whole }\n}\n"
	}
	for _, c := range []struct{ text, code, help string }{
		{line("vi. d5 whole"), "E105", "Did you mean D5?"},
		{line("vi. bb4 whole"), "E105", "Did you mean Bb4?"},
		{line("vi. D5 crotchet  D5 half."), "E107", "Did you mean quarter?"},
		{line("vi. D5 1/4  D5 half."), "E107", "Did you mean quarter?"},
		{line("vi. D5 F5 each 1/2"), "E107", "Did you mean half?"},
		{line("vi. D5 F5 A5 F5 x5 each 8th"), "E107", "Did you mean eighth?"},
		{line("vi. D5 Half  D5 half"), "E206", "Did you mean half?"},
		{line("vi. D5 crescendo F5"), "E105", "Did you mean cresc?"},
		{line("vi. D5 whole slur"), "E105", "Did you mean legato?"},
		{line("vi. D5 whole ffff"), "E105", "Did you mean fff?"},
		{line("vi. D5half F5 half"), "E206", "Leave a space: D5 half"},
		{line("vi. D5F5"), "E206", "Leave a space: D5 F5"},
		{line("vi. D5-F5"), "E255", "Leave a space between two notes: D5 F5"},
		{line("vi. D5, F5"), "E110", "Leave it out. A space between the notes is enough."},
		{line("vi. (D5 F5) whole"), "E110", "For several notes in one length, write { D5 E5 F5 } quarter."},
		{line("vi . D5"), "E104", "Write it right after the word: vi."},
		{line("vi. B♭4 whole"), "E104", "Write b for flat: Bb4"},
		{line("vi. D5 “la” whole"), "E104", `Use plain quotes: "text"`},
		{line(`vi. D5 "la whole`), "E103", `Write "la".`},
		{line("vi. arp(C4)"), "E206", "Did you mean Arp?"},
		{line("vi. Arp(root = C4)"), "E110", "Write only what it should be, such as Arp(C4)."},
		{line("vi. D4 x0"), "E701", "Write x2 to play it twice."},
		{line("gt. Am whole"), "E206", "Write pluck Am to play this chord."},
		{line("pf. Am whole"), "E206", "Write the notes of this chord: chord A3 C4 E4"},
		{line("pf. chord F#m whole"), "E109", "Write chord F#3 A3 C#4"},
		{line("pf. kick whole"), "E228", "Write use DrumKit as dr at the top, and dr. kick here."},
		{line("dr. C4 whole"), "E226", "The drums are: kick, snare, rim, tom1, tom2, tom3, hihat, openhat, ride, crash."},
		{line("dr. chord C4 E4 whole"), "E226", "The drums are: kick, snare, rim, tom1, tom2, tom3, hihat, openhat, ride, crash."},
		{line("hello"), "E105", "Start the line with who plays, then the notes, such as vi. D5 quarter"},
		{line("kick snare"), "E404", "Add instrument Piano to the composition, or start the line with a short name."},
		{line("vi. same as measure 1"), "E407", "Write its notes, or the number of an earlier measure."},
		{line("vi. same as measure 2 }\n    measure 2 { vi. D4 whole"), "E407", "Write the notes here, and same as measure 1 there."},
		{line("vi. D4 whole }\n    measure 1 { pf. D4 whole"), "E305", "Put all its players in one block, or change the number."},
		{top("    tempo 90\n    tempo 80"), "E214", "Keep one of them."},
		{top("    key D minor\n    meter 4/4\n    key D major"), "E214", "Keep one of them."},
		{top("    instrument Violin"), "E214", "Keep one of them."},
		{top("    tempo 90 bpm"), "E110", "Leave it out. The number already counts quarter notes in a minute."},
		{top("    measure 1: { C4 whole }\n    measure 2 { C4 whole }\n}\ncomposition U {\n    instrument Piano"), "E104", "Leave it out. A space is enough."},
		{line("vi. D4 half  rest half tie"), "E310", "Leave out tie. A longer rest needs only a longer length."},
		{"use Violin as vi\npattern Arp(root, root) { root whole }\ncomposition T {\n    measure 1 { vi. Arp(C4, D4) }\n}\n", "E202", "Choose another name."},
		{"use Violn as vi\ncomposition T {\n    measure 1 { vi. D4 whole }\n}\n", "E204", "Did you mean Violin?"},
		{"use Violin as vi\ncomposition T {\n    part vi { D5 whole }\n    part vi { F5 whole }\n}\n", "E409", "Write each measure of a player only once."},
		{"use Violin as vi\ncomposition T {\n    part vi { measure 1 { D5 } }\n    part vi { F5 whole }\n}\n", "E409", "Write each measure of a player only once."},
		{"use Violin as q\ncomposition T {\n    measure 1 { q. D4 whole }\n}\n", "E203", "Choose another, such as vi."},
	} {
		_, l := compile("test.muse", c.text)
		ds := l.Sorted()
		if len(ds) != 1 || ds[0].Code != c.code || ds[0].Help != c.help {
			t.Errorf("%s\nwant one %s: %s\ngot:\n%s", c.text, c.code, c.help, show(l))
			continue
		}
		if x := ds[0].Fix; x != nil {
			right := c.text[:x.Span.Start] + x.Text + c.text[x.Span.End:]
			if _, l := compile("test.muse", right); strings.Contains(show(l), ds[0].Message) {
				t.Errorf("still wrong after %q:\n%s\n%s", x.Title, right, show(l))
			}
		}
	}
}

// Loud and then soft on one note is real music: Beethoven writes it. After a chord without a
// length, a loudness word is not a note of the chord.
func TestLoudnessInALine(t *testing.T) {
	for _, notes := range []string{"f p C4 whole", "chord C4 E4 mp chord C4 E4", "chord C4 E4 cresc chord C4 E4 ff chord C4 E4 half"} {
		if _, l := compile("test.muse", "composition T {\n    instrument Piano\n    measure 1 { "+notes+" }\n}\n"); len(l.Sorted()) > 0 {
			t.Error(show(l))
		}
	}
}

// A setting may come again after music, and a section may have its own.
func TestSettingsAgain(t *testing.T) {
	for _, text := range []string{
		"composition T {\n    instrument Piano\n    tempo 90\n    measure 1 { C4 whole }\n    tempo 80\n    measure 2 { C4 whole }\n}\n",
		"composition T {\n    instrument Piano\n    tempo 90\n    section A {\n        tempo 80\n        measure 1 { C4 whole }\n    }\n    tempo 70\n    section B { measure { C4 whole } }\n}\n",
	} {
		if _, l := compile("test.muse", text); len(l.Sorted()) > 0 {
			t.Error(show(l))
		}
	}
}
