package instrument

// Sound says how an instrument is played back.
type Sound struct {
	Program int    // General MIDI program, counted from 0
	Synth   string // the kind of tone the built-in synth makes
}

var sounds = map[string]Sound{
	"Violin":               {40, "bowed"},
	"Violins":              {48, "bowed"},
	"Viola":                {41, "bowed"},
	"Cello":                {42, "bowed"},
	"Contrabass":           {43, "bowed"},
	"Harp":                 {46, "plucked"},
	"Piccolo":              {72, "blown"},
	"Flute":                {73, "blown"},
	"Oboe":                 {68, "reed"},
	"EnglishHorn":          {69, "reed"},
	"Clarinet":             {71, "reed"},
	"BassClarinet":         {71, "reed"},
	"Bassoon":              {70, "reed"},
	"Contrabassoon":        {70, "reed"},
	"SopranoRecorder":      {74, "blown"},
	"AltoRecorder":         {74, "blown"},
	"Horn":                 {60, "brass"},
	"Trumpet":              {56, "brass"},
	"Trombone":             {57, "brass"},
	"BassTrombone":         {57, "brass"},
	"Euphonium":            {58, "brass"},
	"Tuba":                 {58, "brass"},
	"SopranoSax":           {64, "reed"},
	"AltoSax":              {65, "reed"},
	"TenorSax":             {66, "reed"},
	"BaritoneSax":          {67, "reed"},
	"Guitar":               {24, "plucked"},
	"ElectricGuitar":       {27, "plucked"},
	"BassGuitar":           {33, "plucked"},
	"Ukulele":              {24, "plucked"},
	"Mandolin":             {25, "plucked"},
	"Banjo":                {105, "plucked"},
	"Piano":                {0, "struck"},
	"UprightPiano":         {0, "struck"},
	"ElectricPiano":        {4, "struck"},
	"Harpsichord":          {6, "plucked"},
	"Organ":                {19, "organ"},
	"Celesta":              {8, "struck"},
	"Accordion":            {21, "reed"},
	"Timpani":              {47, "struck"},
	"Marimba":              {12, "struck"},
	"Vibraphone":           {11, "struck"},
	"Xylophone":            {13, "struck"},
	"Glockenspiel":         {9, "struck"},
	"TubularBells":         {14, "struck"},
	"SteelDrum":            {114, "struck"},
	"SynthLead":            {80, "reed"},
	"SynthBass":            {38, "plucked"},
	"SynthPad":             {88, "organ"},
	"SynthPluck":           {84, "plucked"},
	"DrumKit":              {0, "drums"},
	"OrchestralPercussion": {48, "drums"},
	"LatinPercussion":      {0, "drums"},
	"HandDrums":            {0, "drums"},
	"Soprano":              {52, "voice"},
	"MezzoSoprano":         {52, "voice"},
	"Alto":                 {52, "voice"},
	"Tenor":                {52, "voice"},
	"Baritone":             {52, "voice"},
	"Bass":                 {52, "voice"},
}

// Sound returns the sound of the instrument, or of the one it is like.
func (i *Instrument) Sound() Sound {
	for _, name := range []string{i.Name, i.Like} {
		if s, ok := sounds[name]; ok {
			return s
		}
	}
	return Sound{Program: 0, Synth: "struck"}
}

// drumKeys are the General MIDI keys of the drums.
var drumKeys = map[string]int{
	"kick": 36, "snare": 38, "rim": 37, "tom1": 48, "tom2": 45, "tom3": 41,
	"hihat": 42, "openhat": 46, "ride": 51, "crash": 49,
}

// DrumKey is the MIDI key of a drum. Other percussion has no agreed keys yet and sounds
// like a side stick.
func DrumKey(drum string) int {
	if k, ok := drumKeys[drum]; ok {
		return k
	}
	return 37
}
