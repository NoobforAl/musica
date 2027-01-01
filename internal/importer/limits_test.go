package importer

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"

	"musicalang/internal/source"
)

// A small file must not ask for much time or memory, or control the terminal.
func TestSmallFilesStaySmall(t *testing.T) {
	note := func(extra string) string {
		return `<note><pitch><step>C</step><octave>4</octave></pitch><duration>1</duration>` + extra + `</note>`
	}
	midi := func(tracks int, wait []byte) []byte {
		b := []byte("MThd\x00\x00\x00\x06\x00\x01")
		b = append(binary.BigEndian.AppendUint16(b, uint16(tracks)), 0, 96)
		one := append(append([]byte{0, 0x90, 60, 64}, wait...), 0x80, 60, 0, 0, 0xFF, 0x2F, 0)
		for range tracks {
			b = append(binary.BigEndian.AppendUint32(append(b, "MTrk"...), uint32(len(one))), one...)
		}
		return b
	}
	start := time.Now()
	for name, x := range map[string]struct {
		read func() (*Result, error)
		ok   bool
	}{
		"long note": {func() (*Result, error) {
			return MusicXML(score(`<measure><note><rest/><duration>99999999999</duration></note></measure>`))
		}, false},
		"far voice": {func() (*Result, error) {
			return MusicXML(score(`<measure><forward><duration>99999999999</duration></forward>` + note("") + `</measure>`))
		}, false},
		"long meter": {func() (*Result, error) {
			return MusicXML(score(`<measure><attributes><time><beats>99999999</beats><beat-type>1</beat-type></time></attributes>` + note("") + `</measure>`))
		}, true}, // left out
		"many empty measures": {func() (*Result, error) {
			parts := strings.Repeat(`<part id="P2"><measure/></part>`, 190)
			text := strings.Replace(string(score(strings.Repeat("<measure/>", 90_000)+`<measure>`+note("")+`</measure>`)), "</score-partwise>", parts+"</score-partwise>", 1)
			return MusicXML([]byte(text))
		}, false},
		"far key": {func() (*Result, error) {
			return MusicXML(score(`<measure><attributes><key><fifths>9000000000000000000</fifths></key></attributes>` + note("") + `</measure>`))
		}, true},
		"loudness in many voices": {func() (*Result, error) {
			voices := ""
			for i := range 2_000 {
				voices += note(fmt.Sprintf("<voice>%d</voice>", i)) + `<backup><duration>1</duration></backup>`
			}
			return MusicXML(score(`<measure>` + voices + `</measure>` + strings.Repeat("<measure/>", 20_000) + `<measure><direction><direction-type><dynamics><f/></dynamics></direction-type></direction></measure>`))
		}, true},
		"much loudness at one note": {func() (*Result, error) {
			word := `<direction><direction-type><dynamics><f/><p/></dynamics></direction-type><staff>2</staff></direction>`
			return MusicXML(score(`<measure>` + strings.Repeat(word, 50_000) + note("") + `</measure>`))
		}, true},
		"many tracks":      {func() (*Result, error) { return MIDI(midi(5000, []byte{96}), "") }, false},
		"many long tracks": {func() (*Result, error) { return MIDI(midi(150, []byte{0xFF, 0xFF, 0xFF, 0x7F}), "") }, false},
		"long held note in long measures": {func() (*Result, error) {
			b := midi(1, []byte{0xFF, 0xFF, 0xFF, 0x7F})
			b[21] += 8 // the length of the track
			return MIDI(bytes.Replace(b, []byte{0, 0x90}, []byte{0, 0xFF, 0x58, 4, 255, 0, 24, 8, 0, 0x90}, 1), "")
		}, false},
		"held above silent voices": {func() (*Result, error) {
			var b strings.Builder
			b.WriteString("<measure>")
			for i := range 3000 {
				tie := ""
				if i == 2999 {
					tie = `<tie type="start"/>`
				}
				fmt.Fprintf(&b, `%s<backup><duration>1</duration></backup>`, note(fmt.Sprintf("%s<voice>%d</voice>", tie, i+1)))
			}
			b.WriteString("</measure>")
			for range 3000 {
				b.WriteString("<measure>" + note(`<tie type="stop"/><tie type="start"/><voice>3000</voice>`) + "</measure>")
			}
			return MusicXML(score(b.String()))
		}, false},
		"few tracks": {func() (*Result, error) { return MIDI(midi(3, []byte{96}), "") }, true},
	} {
		if _, err := x.read(); (err == nil) != x.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	}
	if q := quote("a\u009b31mb\x1b[2Jc"); strings.ContainsFunc(q, source.Hidden) {
		t.Errorf("%q can control the terminal", q)
	}
}
