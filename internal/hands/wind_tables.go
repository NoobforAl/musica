package hands

// The tables have the written notes, with sharps. 1 to 3 are the first three fingers of the
// left hand and 4 to 6 those of the right; the recorder also has 7. Where a note has more
// than one fingering, this is the first one that players learn.

// Flute.
//
//	https://www.wfg.woodwind.org/flute/fl_bas_1.html (and _2, _3)
//	https://www.yamaha.com/en/musical_instrument_guide/common/images/flute/fingering.pdf
var fluteParts = []string{
	"thumb", "1", "2", "3", "G# key", "4", "D trill key", "5", "D# trill key", "6",
	"Eb key", "C# key", "C key",
}

var flute = map[string]string{
	"C4":  "thumb, 123456, C key",
	"C#4": "thumb, 123456, C# key",
	"D4":  "thumb, 123456",
	"D#4": "thumb, 123456, Eb key",
	"E4":  "thumb, 12345, Eb key",
	"F4":  "thumb, 1234, Eb key",
	"F#4": "thumb, 1236, Eb key",
	"G4":  "thumb, 123, Eb key",
	"G#4": "thumb, 123, G# key, Eb key",
	"A4":  "thumb, 12, Eb key",
	"A#4": "thumb, 14, Eb key",
	"B4":  "thumb, 1, Eb key",
	"C5":  "1, Eb key",
	"C#5": "Eb key",
	"D5":  "thumb, 23456",
	"D#5": "thumb, 23456, Eb key",
	"E5":  "thumb, 12345, Eb key",
	"F5":  "thumb, 1234, Eb key",
	"F#5": "thumb, 1236, Eb key",
	"G5":  "thumb, 123, Eb key",
	"G#5": "thumb, 123, G# key, Eb key",
	"A5":  "thumb, 12, Eb key",
	"A#5": "thumb, 14, Eb key",
	"B5":  "thumb, 1, Eb key",
	"C6":  "1, Eb key",
	"C#6": "Eb key",
	"D6":  "thumb, 23, Eb key",
	"D#6": "thumb, 123, G# key, 456, Eb key",
	"E6":  "thumb, 1245, Eb key",
	"F6":  "thumb, 134, Eb key",
	"F#6": "thumb, 136, Eb key",
	"G6":  "123, Eb key",
	"G#6": "23, G# key, Eb key",
	"A6":  "thumb, 24, Eb key",
	"A#6": "thumb, 4, D trill key",
	"B6":  "thumb, 13, D# trill key",
	"C7":  "123, G# key, 4",
}

// Oboe and English horn. F#6 and G6 are not here: the charts do not agree on them.
//
//	https://www.wfg.woodwind.org/oboe/ob_bas_1.html (and _2, _3), ob_alt_3.html
//	https://www.yamaha.com/en/musical_instrument_guide/oboe/play/play004.html
var oboeParts = []string{
	"thumb octave key", "side octave key", "1", "2", "3", "G# key", "low B key", "low Bb key",
	"4", "5", "F key", "6", "low C key", "low C# key", "Eb key",
}

var oboe = map[string]string{
	"A#3": "123, low Bb key, 456, low C key",
	"B3":  "123, low B key, 456, low C key",
	"C4":  "123456, low C key",
	"C#4": "123456, low C# key",
	"D4":  "123456",
	"D#4": "123456, Eb key",
	"E4":  "12345",
	"F4":  "12345, F key",
	"F#4": "1234",
	"G4":  "123",
	"G#4": "123, G# key",
	"A4":  "12",
	"A#4": "124",
	"B4":  "1",
	"C5":  "14",
	"C#5": "half 1, 23456, low C# key",
	"D5":  "half 1, 23456",
	"D#5": "half 1, 23456, Eb key",
	"E5":  "thumb octave key, 12345",
	"F5":  "thumb octave key, 12345, F key",
	"F#5": "thumb octave key, 1234",
	"G5":  "thumb octave key, 123",
	"G#5": "thumb octave key, 123, G# key",
	"A5":  "side octave key, 12",
	"A#5": "side octave key, 124",
	"B5":  "side octave key, 1",
	"C6":  "side octave key, 14",
	"C#6": "234, low C key",
	"D6":  "23, low C key",
	"D#6": "half 1, 23, low B key, 56",
	"E6":  "thumb octave key, half 1, 23, G# key, 56, Eb key",
	"F6":  "thumb octave key, half 1, 2, G# key, 56, Eb key",
}

// Clarinet, Boehm system. A#6, B6 and C7 are not here: each player has another way.
//
//	https://www.wfg.woodwind.org/clarinet/cl_bas_1.html (and _2, _3), cl_alt_4.html
//	https://www.yamaha.com/en/musical_instrument_guide/common/images/clarinet/fingering.pdf
var clarinetParts = []string{
	"register key", "thumb", "throat G# key", "A key", "1", "2", "3", "C# key",
	"left E key", "left F# key", "side Eb key", "4", "5", "sliver key", "6",
	"G# key", "F key",
}

var clarinet = map[string]string{
	"E3":  "thumb, 123, left E key, 456",
	"F3":  "thumb, 123456, F key",
	"F#3": "thumb, 123, left F# key, 456",
	"G3":  "thumb, 123456",
	"G#3": "thumb, 123456, G# key",
	"A3":  "thumb, 12345",
	"A#3": "thumb, 1234",
	"B3":  "thumb, 1235",
	"C4":  "thumb, 123",
	"C#4": "thumb, 123, C# key",
	"D4":  "thumb, 12",
	"D#4": "thumb, 12, side Eb key",
	"E4":  "thumb, 1",
	"F4":  "thumb",
	"F#4": "1",
	"G4":  "",
	"G#4": "throat G# key",
	"A4":  "A key",
	"A#4": "register key, A key",
	"B4":  "register key, thumb, 123, left E key, 456",
	"C5":  "register key, thumb, 123456, F key",
	"C#5": "register key, thumb, 123, left F# key, 456",
	"D5":  "register key, thumb, 123456",
	"D#5": "register key, thumb, 123456, G# key",
	"E5":  "register key, thumb, 12345",
	"F5":  "register key, thumb, 1234",
	"F#5": "register key, thumb, 1235",
	"G5":  "register key, thumb, 123",
	"G#5": "register key, thumb, 123, C# key",
	"A5":  "register key, thumb, 12",
	"A#5": "register key, thumb, 12, side Eb key",
	"B5":  "register key, thumb, 1",
	"C6":  "register key, thumb",
	"C#6": "register key, thumb, 2345",
	"D6":  "register key, thumb, 234, G# key",
	"D#6": "register key, thumb, 234, sliver key, G# key",
	"E6":  "register key, thumb, 23, G# key",
	"F6":  "register key, thumb, 23, C# key, G# key",
	"F#6": "register key, thumb, 2, G# key",
	"G6":  "register key, thumb, 245, G# key",
	"G#6": "register key, thumb, 234, sliver key, G# key",
	"A6":  "register key, thumb, 23, left F# key, G# key",
}

// The bass clarinet has one more key at the bottom. Its first finger has a plate with a small
// hole, which opens for the high notes. F#6 is different again, in only one chart.
//
//	https://www.wfg.woodwind.org/clarinet/basscl_alt_1.html (and _2), cl_fing.html
var bassClarinet = map[string]string{
	"D#3": "thumb, 123456, low Eb key",
	"C#6": "register key, thumb, half 1, 2345",
	"D6":  "register key, thumb, half 1, 234, G# key",
	"D#6": "register key, thumb, half 1, 234, sliver key, G# key",
	"E6":  "register key, thumb, half 1, 23, G# key",
	"F6":  "register key, thumb, half 1, 23, C# key, G# key",
	"F#6": "?",
	"G6":  "register key, thumb, half 1, 245, G# key",
	"G#6": "?",
	"A6":  "?",
}

// Bassoon, Heckel system. The keys of the thumbs come where the hand has them.
//
//	https://www.wfg.woodwind.org/bassoon/basn_bas_1.html (and _2, _3), basn_alt_3.html
//	https://www.yamaha.com/en/musical_instrument_guide/common/images/bassoon/fingering.pdf
var bassoonParts = []string{
	"high D key", "high C key", "high A key", "C# thumb key", "whisper key",
	"low Bb key", "low B key", "low C key", "low D key",
	"1", "Eb trill key", "2", "3", "Eb key", "low C# key",
	"Bb thumb key", "low E key", "F# thumb key",
	"4", "5", "6", "F key", "G# key",
}

var bassoon = map[string]string{
	"A#1": "low Bb key, low B key, low C key, low D key, 123, low E key, 456, F key",
	"B1":  "low B key, low C key, low D key, 123, low E key, 456, F key",
	"C2":  "low C key, low D key, 123, low E key, 456, F key",
	"C#2": "low C key, low D key, 123, low C# key, low E key, 456, F key",
	"D2":  "low D key, 123, low E key, 456, F key",
	"D#2": "low D key, 123, Eb key, low E key, 456, F key",
	"E2":  "whisper key, 123, low E key, 456, F key",
	"F2":  "whisper key, 123456, F key",
	"F#2": "whisper key, 123, F# thumb key, 456, F key",
	"G2":  "whisper key, 123456",
	"G#2": "whisper key, 123456, G# key",
	"A2":  "whisper key, 12345",
	"A#2": "whisper key, 123, Bb thumb key, 45",
	"B2":  "whisper key, 1234",
	"C3":  "whisper key, 123",
	"C#3": "C# thumb key, whisper key, low D key, 123",
	"D3":  "whisper key, 12",
	"D#3": "whisper key, 13, Bb thumb key, 5",
	"E3":  "whisper key, 1",
	"F3":  "whisper key",
	"F#3": "whisper key, half 1, 23, F# thumb key, 456, F key",
	"G3":  "whisper key, half 1, 23, Eb key, 456",
	"G#3": "whisper key, half 1, 23456, G# key",
	"A3":  "12345",
	"A#3": "123, Bb thumb key, 45",
	"B3":  "1234",
	"C4":  "123",
	"C#4": "C# thumb key, low D key, 123",
	"D4":  "12",
	"D#4": "12456",
	"E4":  "13, Eb key, 456",
	"F4":  "13, Eb key, 45",
	"F#4": "23, Eb key, 45, F key",
	"G4":  "whisper key, half 1, 23, Eb key, 4, F key",
	"G#4": "whisper key, half 1, 23, Eb key, 6",
	"A4":  "high A key, C# thumb key, 123, Eb key, 6",
	"A#4": "high A key, C# thumb key, 123, Eb key, 45, F key",
	"B4":  "high C key, 12, Eb key, Bb thumb key, 45, F key",
	"C5":  "high C key, 1, Eb key, Bb thumb key, 45, F key",
	"C#5": "high D key, high C key, 13, Eb key, 46",
	"D5":  "high D key, half 2, 3, Eb key, Bb thumb key, 6, G# key",
	"D#5": "high D key, Eb trill key, 3, Eb key, Bb thumb key, 6, G# key",
}

// Contrabassoon, as written: an octave above the sound. The low notes are as on the bassoon,
// without its whisper key. The notes that are not here have a different fingering in each chart.
//
//	https://www.wfg.woodwind.org/bassoon/cbasn_alt_1.html (and _2, _3)
//	https://me.subcontrabassoon.com/Bobo_Contranomicon_2.pdf (R. Bobo)
var contraParts = []string{
	"upper octave key", "lower octave key", "C# thumb key",
	"low Bb key", "low B key", "low C key", "low D key",
	"1", "2", "3", "Eb key", "low C# key",
	"Bb thumb key", "low E key", "F# thumb key",
	"4", "5", "6", "F key", "G# key",
}

var contrabassoon = map[string]string{
	"A#1": "low Bb key, low B key, low C key, low D key, 123, low E key, 456, F key",
	"B1":  "low B key, low C key, low D key, 123, low E key, 456, F key",
	"C2":  "low C key, low D key, 123, low E key, 456, F key",
	"C#2": "low C key, low D key, 123, low C# key, low E key, 456, F key",
	"D2":  "low D key, 123, low E key, 456, F key",
	"D#2": "low D key, 123, Eb key, low E key, 456, F key",
	"E2":  "123, low E key, 456, F key",
	"F2":  "123456, F key",
	"F#2": "123, F# thumb key, 456, F key",
	"G2":  "123456",
	"G#2": "123456, G# key",
	"A2":  "12345",
	"A#2": "123, Bb thumb key, 45",
	"B2":  "1234",
	"C3":  "123",
	"C#3": "C# thumb key, 123",
	"D3":  "12",
	"E3":  "1",
	"F3":  "",
	"F#3": "23, F# thumb key, 456, F key",
	"G3":  "23456",
	"G#3": "23456, G# key",
	"A3":  "lower octave key, 12345",
	"A#3": "lower octave key, 123, Bb thumb key, 45",
	"B3":  "lower octave key, 1234",
	"C4":  "lower octave key, 123",
	"D4":  "upper octave key, 12",
	"E4":  "upper octave key, 1",
	"F4":  "upper octave key",
	"F#4": "upper octave key, 234",
}

// Recorder in C, baroque fingering, from C4 as if it were a tenor. "bell" is the open end,
// which the player closes with the knee.
//
//	https://www.wfg.woodwind.org/recorder/rec_bas_1.html (and _2, _3)
//	https://www.dolmetsch.com/textfingeringchart.htm
//	https://www.yamaha.com/en/musical_instrument_guide/common/images/recorder/fingering_baroque.pdf
var recorderParts = []string{"thumb", "1", "2", "3", "4", "5", "6", "7", "bell"}

var recorder = map[string]string{
	"C4":  "thumb, 1234567",
	"C#4": "thumb, 123456, half 7",
	"D4":  "thumb, 123456",
	"D#4": "thumb, 12345, half 6",
	"E4":  "thumb, 12345",
	"F4":  "thumb, 123467",
	"F#4": "thumb, 12356",
	"G4":  "thumb, 123",
	"G#4": "thumb, 1245, half 6",
	"A4":  "thumb, 12",
	"A#4": "thumb, 134",
	"B4":  "thumb, 1",
	"C5":  "thumb, 2",
	"C#5": "12",
	"D5":  "2",
	"D#5": "23456",
	"E5":  "half thumb, 12345",
	"F5":  "half thumb, 12346",
	"F#5": "half thumb, 1235",
	"G5":  "half thumb, 123",
	"G#5": "half thumb, 124",
	"A5":  "half thumb, 12",
	"A#5": "half thumb, 12456",
	"B5":  "half thumb, 1245",
	"C6":  "half thumb, 145",
	"C#6": "half thumb, 1346, bell",
	"D6":  "half thumb, 1346",
}

// Saxophone.
//
//	https://www.wfg.woodwind.org/sax/sax_bas_1.html (and _2)
//	https://www.yamaha.com/en/musical_instrument_guide/saxophone/play/play002.html
var saxParts = []string{
	"octave key", "palm F key", "palm D key", "palm Eb key", "1", "2", "3",
	"G# key", "low C# key", "low B key", "low Bb key", "side E key", "side Bb key",
	"4", "5", "6", "Eb key", "low C key",
}

var sax = map[string]string{
	"A#3": "123, low Bb key, 456, low C key",
	"B3":  "123, low B key, 456, low C key",
	"C4":  "123456, low C key",
	"C#4": "123, low C# key, 456, low C key",
	"D4":  "123456",
	"D#4": "123456, Eb key",
	"E4":  "12345",
	"F4":  "1234",
	"F#4": "1235",
	"G4":  "123",
	"G#4": "123, G# key",
	"A4":  "12",
	"A#4": "12, side Bb key",
	"B4":  "1",
	"C5":  "2",
	"C#5": "",
	"D5":  "octave key, 123456",
	"D#5": "octave key, 123456, Eb key",
	"E5":  "octave key, 12345",
	"F5":  "octave key, 1234",
	"F#5": "octave key, 1235",
	"G5":  "octave key, 123",
	"G#5": "octave key, 123, G# key",
	"A5":  "octave key, 12",
	"A#5": "octave key, 12, side Bb key",
	"B5":  "octave key, 1",
	"C6":  "octave key, 2",
	"C#6": "octave key",
	"D6":  "octave key, palm D key",
	"D#6": "octave key, palm D key, palm Eb key",
	"E6":  "octave key, palm D key, palm Eb key, side E key",
	"F6":  "octave key, palm F key, palm D key, palm Eb key, side E key",
}
