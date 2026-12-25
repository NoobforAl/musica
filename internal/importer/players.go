package importer

import (
	"slices"
	"strings"

	"musicalang/internal/instrument"
)

// names finds an instrument from the words in a part's name, in English, German, French and
// Italian. The first match wins, so longer names come first.
var names = []struct{ words, is string }{
	{"bassclarinet bassklarinette clarinettebasse clarinettobasso", "BassClarinet"},
	{"contrabassoon kontrafagott contrebasson controfagotto", "Contrabassoon"},
	{"englishhorn coranglais englischhorn cornoinglese", "EnglishHorn"},
	{"mezzo", "MezzoSoprano"},
	{"sopranosax", "SopranoSax"}, {"altosax altsax", "AltoSax"}, {"tenorsax", "TenorSax"}, {"baritonesax barisax baritonsax", "BaritoneSax"},
	{"saxophone saxofon", "AltoSax"},
	{"sopranorecorder descantrecorder sopranblock", "SopranoRecorder"}, {"altorecorder treblerecorder altblock", "AltoRecorder"},
	{"recorder blockfl flûteàbec", "SopranoRecorder"},
	{"basstrombone bassposaune", "BassTrombone"}, {"trombone posaune", "Trombone"},
	{"bassguitar electricbass bassgitarre ebass bassefretted", "BassGuitar"},
	{"electricguitar egitarre overdriven distortion", "ElectricGuitar"},
	{"contrabass doublebass kontrabass contrebasse contrabbass stringbass uprightbass", "Contrabass"},
	{"piccolo", "Piccolo"},
	{"violins", "Violins"}, {"violoncello cello violoncelle", "Cello"},
	{"viola bratsche alto(viola)", "Viola"}, {"violin violon geige", "Violin"},
	{"flute flöte flûte flauto", "Flute"}, {"oboe hautbois", "Oboe"}, {"clarinet klarinette", "Clarinet"}, {"bassoon fagott basson", "Bassoon"},
	{"trumpet trompete trompette tromba cornet", "Trumpet"}, {"euphonium", "Euphonium"}, {"tuba", "Tuba"},
	{"harpsichord cembalo clavecin", "Harpsichord"},
	{"electricpiano epiano rhodes", "ElectricPiano"}, {"uprightpiano", "UprightPiano"}, {"piano klavier pianoforte", "Piano"},
	{"accordion akkordeon", "Accordion"}, {"organ orgel orgue", "Organ"}, {"celesta", "Celesta"},
	{"timpani pauken timbales kettledrum", "Timpani"}, {"marimba", "Marimba"}, {"vibraphone vibraphon", "Vibraphone"}, {"xylophon", "Xylophone"},
	{"glockenspiel", "Glockenspiel"}, {"tubularbells chimes röhrenglocken", "TubularBells"}, {"steeldrum steelpan", "SteelDrum"},
	{"ukulele", "Ukulele"}, {"mandolin", "Mandolin"}, {"banjo", "Banjo"}, {"harp harfe arpa", "Harp"},
	{"guitar gitarre guitare chitarra", "Guitar"},
	{"horn cor corno", "Horn"},
	{"soprano sopran", "Soprano"}, {"contralto alto alt", "Alto"}, {"tenor ténor", "Tenor"}, {"baritone bariton", "Baritone"}, {"bass basso basse", "Bass"},
}

// known finds the instrument for a name, or "".
func known(name string) string {
	low := strings.ToLower(name)
	clean := strings.NewReplacer(" ", "", "-", "", ".", "", "_", "").Replace(low)
	for _, i := range slices.Sorted(keys(instrument.Built)) {
		if strings.ToLower(i) == clean {
			return i
		}
	}
	whole := strings.FieldsFunc(low, func(r rune) bool { return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzäöüßéèàûôç", r) })
	for _, n := range names {
		for w := range strings.FieldsSeq(n.words) {
			if len(w) <= 5 && slices.Contains(whole, w) || len(w) > 5 && strings.Contains(clean, w) || len(w) > 3 && strings.HasPrefix(clean, w) {
				return n.is
			}
		}
	}
	return ""
}

func keys(m map[string]*instrument.Instrument) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// program finds the instrument for a General MIDI program, counted from 1. If there is no
// exact one, it takes the nearest in the same family of eight.
func program(n int) string {
	if n < 1 || n > 128 {
		return ""
	}
	best, far := "", 1000
	for _, name := range slices.Sorted(keys(instrument.Built)) {
		i := instrument.Built[name]
		if i.Midi == 0 || i.Unpitched() {
			continue
		}
		d := max(i.Midi-n, n-i.Midi) * 2
		if (i.Midi-1)/8 != (n-1)/8 {
			d += 100
		}
		if i.Voice {
			d++
		}
		if d < far {
			best, far = name, d
		}
	}
	if far >= 100 {
		return ""
	}
	return best
}

// kits are the sets of drums, the most usual first.
var kits = []string{"DrumKit", "OrchestralPercussion", "LatinPercussion", "HandDrums"}

// drums finds the set that has the most of some MIDI keys, and its drum for each key.
func drums(want map[int]bool) (kit string, names map[int]string) {
	most := -1
	for _, name := range kits {
		i := instrument.Built[name]
		if i == nil {
			continue
		}
		found := map[int]string{}
		exact := 0
		for k := range want {
			best, far := "", 1000
			for _, d := range i.Drums {
				if x := instrument.DrumKey(d); max(x-k, k-x) < far {
					best, far = d, max(x-k, k-x)
				}
			}
			if other := alike[k]; far > 0 && slices.Contains(i.Drums, other) {
				best, far = other, 0
			}
			if far == 0 {
				exact++
			}
			found[k] = best
		}
		if exact > most {
			most, kit, names = exact, name, found
		}
	}
	return kit, names
}

// alike are General MIDI drums that Musica has under another key.
var alike = map[int]string{
	35: "kick", 40: "snare", 39: "snare", 43: "tom3", 47: "tom2", 50: "tom1", 44: "hihat", 53: "ride", 59: "ride", 55: "crash", 57: "crash", 52: "crash", 49: "crash",
}
