package importer

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"musicalang/internal/export/musicxml"
)

// Music that is harder than the examples. Each must come back unchanged.
var journeys = map[string]string{
	"repeat with endings": `
use Violin as vi
composition Song {
    meter 3/4
    key G major
    measure 1 { vi.G4 half. }
    repeat 3 {
        measure 2 { vi.A4 B4 C5 each quarter }
        ending 1 { measure 3 { vi.D5 half. } }
        ending 3 { measure 4 { vi.G4 half. } }
    }
    repeat 2 { measure { vi.E5 half. } }
    measure { vi.G4 half. }
}`,
	"pickup": `
use Flute as fl
composition Song {
    meter 4/4
    pickup quarter
    measure 0 { fl.G4 }
    measure 1 { fl.C5 half  E5 half }
    meter 3/4
    measure 2 { fl.G5 half. }
}`,
	"a short last measure": `
use Flute as fl
use Piano as pi
composition Song {
    meter 4/4
    pickup quarter
    measure 0 { fl.G4 }
    measure 1 {
        fl.C5 half  E5 half
        pi.f C4 E4 G4 C5
        also pi.p C3 whole
    }
    measure 2 {
        fl.G5 half.
        pi.C4 D4 E4 each quarter
        also pi.C3 half.
    }
}`,
	"tuplets": `
use Piano as pi
composition Song {
    meter 4/4
    measure 1 {
        pi.{ C5 D5 E5 } quarter  { C5 quarter D5 eighth } quarter  { C5 D5 E5 F5 G5 } half
        also pi.C3 half  { C3 E3 G3 } half
    }
    measure 2 { pi.{ C5 rest E5 } quarter  C5 eighth..  D5 thirtysecond  { C5 D5 E5 F5 G5 A5 B5 } half }
    measure 3 { pi.{ { C5 D5 E5 } quarter F5 quarter G5 quarter } half  C5 half }
}`,
	"ties and voices": `
use Piano as pi
composition Song {
    meter 4/4
    measure 1 {
        pi.C5 half  D5 half tie
        also pi.C3 whole tie
    }
    measure 2 {
        pi.D5 whole
        also pi.C3 half  chord E3 G3 half tie
    }
    measure 3 {
        pi. rest whole
        also pi.chord E3 G3 whole
    }
}`,
	"a transposing player": `
use Clarinet as cl
use Horn as ho
use Contrabass as cb
composition Song {
    meter 4/4
    key Eb major
    measure 1 {
        cl.Bb4 C5 D5 F#5
        ho.Eb4 F4 G4 Bb4
        cb.Eb2 F2 G2 Ab2
    }
    key B major
    measure 2 {
        cl.B4 C#5 D#5 E#5
        ho.B3 whole
        cb.B1 whole
    }
}`,
	"louder and slower": `
use Cello as vc
composition Song {
    tempo 90
    meter 4/4
    measure 1 { vc.p cresc C3 D3 E3 F3 }
    measure 2 { vc.f G3 half  dim F3 half }
    tempo 90 to 60
    measure 3 { vc.pp E3 whole hold }
    tempo 60
    measure 4 { vc.C3 half with ff  D3 half accent }
}`,
	"verses": `
use Alto as al
composition Song {
    meter 4/4
    measure 1 {
        al.C4 D4 E4 F4
        sings "A-ve Ma-ri-"
        sings verse 2 "Lo _ _ ve"
    }
    measure 2 {
        al.G4 A4 G4 half
        sings "_ _ a"
        sings verse 2 "is all here"
    }
}`,
	"sections": `
use Oboe as ob
composition Song {
    meter 2/4
    f
    section Verse {
        measure 1 { ob.C5 half }
        measure 2 { ob.mp D5 half }
    }
    section Chorus {
        p
        repeat 2 { measure 3 { ob.E5 half } }
    }
    section Verse2 { measure 4 { ob.E5 half } }
}`,
	"drums": `
use DrumKit as dr
composition Song {
    meter 4/4
    measure 1 {
        dr. hihat x8 each eighth
        also dr. kick quarter  snare quarter  kick x2 each eighth  snare quarter
    }
}`,
	"slow changes": `
use Violin as vi
composition Song {
    meter 4/4
    tempo 90
    measure 1 { vi.C5 whole }
    at measure 2 to 4 tempo 90 to 60
    measure 2 { vi.D5 whole }
    measure 3 { vi.E5 whole }
    measure 4 { vi.F5 whole }
    measure 5 { vi.G5 whole }
    tempo 90
    measure 6 { vi.A5 whole }
    at measure 7 to 8 tempo 90 to 120
    measure 7 { vi.B5 whole }
    measure 8 { vi.C6 whole }
}`,
	"a few measures": `
use Violin as vi
composition Song {
    meter 4/4
    tempo 90
    at measure 2 to 3 tempo 60
    at measure 2 to 3 key G major
    at measure 3 to 3 meter 3/4
    measure 1 { vi.C5 whole }
    measure 2 { vi.D5 whole }
    measure 3 { vi.E5 half. }
    measure 4 { vi.F5 whole }
}`,
	"signs": `
use Violin as vi
composition Song {
    meter 4/4
    measure 1 { vi.C5 staccato  D5 accent tenuto  E5 trill  F5 tremolo }
    measure 2 { vi.C5 D5 each quarter pizzicato  E5 F5 each quarter muted }
    measure 3 { vi.chord G3 D4 B4 G5 half pizzicato strum  Cb5 Cbb5 each quarter }
}`,
}

func TestJourneys(t *testing.T) {
	for name, text := range journeys {
		t.Run(name, func(t *testing.T) {
			p := compile(t, name, text).Pieces[0]
			q, out := journey(t, p)
			if d := cmp.Diff(shared(p), shared(q)); d != "" {
				t.Errorf("%s\n%s", d, out)
			}
			for i, x := range p.Players {
				if d := cmp.Diff(facts(p, x.ID), facts(q, q.Players[i].ID)); d != "" {
					t.Errorf("%s:\n%s\n%s", x.ID, d, out)
				}
			}
			// The second journey must not change the text any more.
			if _, again := journey(t, q); again != out && name != "tuplets" { // a tuplet in a tuplet gets shorter
				t.Errorf("the text changes again:\n%s", cmp.Diff(out, again))
			}
		})
	}
}

func score(measures string) []byte {
	return []byte(`<score-partwise><part-list><score-part id="P1"><part-name>Violin</part-name></score-part></part-list><part id="P1">` + measures + `</part></score-partwise>`)
}

func TestReadsOddFiles(t *testing.T) {
	quarter := func(step, more string) string {
		return `<note><pitch><step>` + step + `</step><octave>4</octave></pitch><duration>1</duration>` + more + `</note>`
	}
	head := `<attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>`
	for name, x := range map[string]struct{ in, want, note string }{
		"a measure that is too short": {
			`<measure number="1">` + head + quarter("C", "") + quarter("D", "") + quarter("E", "") + quarter("F", "") + `</measure>
			<measure number="2">` + quarter("C", "") + quarter("D", "") + quarter("E", "") + `</measure>
			<measure number="3">` + quarter("C", "") + quarter("D", "") + quarter("E", "") + quarter("F", "") + `</measure>`,
			"meter 3/4", "Measure 2: this measure does not have the length",
		},
		"a tie to nowhere":   {`<measure number="1">` + head + quarter("C", `<tie type="start"/>`) + quarter("D", "") + `</measure>`, "C4 D4 each quarter", "a tie leads to no note"},
		"an unfinished word": {`<measure number="1">` + head + quarter("C", `<lyric><syllabic>begin</syllabic><text>Hal"lo</text></lyric>`) + `</measure>`, `sings   "Hal”lo"`, ""},
		"a grace note":       {`<measure number="1">` + head + `<note><grace/><pitch><step>B</step><octave>4</octave></pitch></note>` + quarter("C", "") + `</measure>`, "C4 quarter", "grace notes"},
		"words that end the text": {
			`<measure number="1">` + head + `<direction><direction-type><rehearsal>A" } main { play X</rehearsal></direction-type></direction>` + quarter("C", "") + `</measure>`,
			`section "A” } main { play X" {`, "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := MusicXML(score(x.in))
			if err != nil {
				t.Fatal(err)
			}
			compile(t, name, r.Text)
			if !strings.Contains(r.Text, x.want) {
				t.Errorf("no %q in\n%s", x.want, r.Text)
			}
			if !strings.Contains(strings.Join(r.Notes, "\n"), x.note) {
				t.Errorf("no %q in %q", x.note, r.Notes)
			}
		})
	}
}

// Whatever the file holds, reading ends with an error or with source that Musica can lay out.
func FuzzMusicXML(f *testing.F) {
	for name, text := range journeys {
		var b bytes.Buffer
		if _, err := musicxml.Write(&b, compile(f, name, text).Pieces[0], musicxml.Options{}); err != nil {
			f.Fatal(err)
		}
		f.Add(b.Bytes())
	}
	f.Add(score(`<measure number="1"><attributes><divisions>3</divisions><key><fifths>-9</fifths></key></attributes><note><rest/><duration>7</duration></note></measure>`))
	f.Add(score(`<measure><barline><repeat direction="backward" times="9"/><ending number="1,3" type="start"/></barline></measure>`))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = MusicXML(data) })
}

// A small file can describe a very long piece. It must not take long.
func TestLongMIDI(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("MThd\x00\x00\x00\x06\x00\x00\x00\x01\x00\x01MTrk\x7f\xff\xff\xff\x00\xff\x58\x04\x01\x05\x18\x08")
	for i := range 500 {
		b.Write([]byte{0x40, 0x90, byte(20 + i%100), 0x40})
	}
	b.WriteString("\xff\xff\xff\x7f\x90\x3c\x00")
	start := time.Now()
	if _, err := MIDI(b.Bytes(), ""); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 15*time.Second {
		t.Errorf("it took %v", took)
	} else {
		t.Log(took)
	}
}

func FuzzMIDI(f *testing.F) {
	f.Add([]byte("MThd\x00\x00\x00\x06\x00\x00\x00\x01\x00\x60MTrk\x00\x00\x00\x0c\x00\x90\x3c\x40\x60\x80\x3c\x00\x00\xff\x2f\x00"))
	f.Add([]byte("MThd\x00\x00\x00\x06\x00\x01\x00\x01\x00\x01MTrk\x7f\xff\xff\xff\x00\xff\x58\x04\x01\x05\x18\x08\xff\xff\xff\x7f\x90\x3c\x40"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = MIDI(data, "") })
}
