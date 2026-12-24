package importer

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"muselang/internal/source"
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
		"many tracks":      {func() (*Result, error) { return MIDI(midi(5000, []byte{96}), "") }, false},
		"many long tracks": {func() (*Result, error) { return MIDI(midi(150, []byte{0xFF, 0xFF, 0xFF, 0x7F}), "") }, false},
		"few tracks":       {func() (*Result, error) { return MIDI(midi(3, []byte{96}), "") }, true},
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
