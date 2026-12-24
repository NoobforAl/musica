package sounds

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func wav(rate, length uint32, body int) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00")
	b = binary.LittleEndian.AppendUint32(b, rate/2)
	b = binary.LittleEndian.AppendUint32(b, rate)
	b = append(b, 2, 0, 16, 0)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, length)
	return append(b, make([]byte, body)...)
}

func TestLength(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		want int64
	}{
		{"a.wav", wav(1000, 1500, 1500), 1500},
		{"a.WAV", wav(3000, 1, 1), 1},                // rounded up
		{"a.wav", wav(1000, 0xffffffff, 2000), 2000}, // a program that did not write the length
		{"a.wav", wav(0, 1500, 1500), 0},
		{"a.wav", nil, 0},
		{"a.mp3", bytes.Repeat([]byte{0}, 1<<17), 0},
		{"a.mp3", []byte("ID3\x04\x00\x00\x7f\x7f\x7f\x7f"), 0},
		{"a.m4a", []byte("\x00\x00\x00\x01moov\xff\xff\xff\xff\xff\xff\xff\xff"), 0},
		{"a.m4a", []byte("\x00\x00\x00\x04moov"), 0},
		{"a.ogg", []byte("OggS"), 0},
		{"a.txt", []byte("hello"), 0},
	} {
		got, err := Length(c.name, bytes.NewReader(c.data), int64(len(c.data)))
		if got != c.want || (err == nil) != (c.want > 0) {
			t.Errorf("%s with %d bytes: %d, %v, not %d", c.name, len(c.data), got, err, c.want)
		}
	}
}

func FuzzLength(f *testing.F) {
	names := []string{"a.wav", "a.flac", "a.mp3", "a.ogg", "a.opus", "a.m4a"}
	f.Add(uint8(0), wav(1000, 1500, 100))
	f.Add(uint8(1), []byte("fLaC\x00\x00\x00\x22\x10\x00\x10\x00\x00\x00\x00\x00\x00\x00\x0a\xc4\x42\xf0\x00\x00\x00\x01"))
	f.Add(uint8(2), []byte("\xff\xfb\x90\x00"))
	f.Add(uint8(3), []byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x01vorbis\x00\x00\x00\x00\x02\x44\xac\x00\x00"))
	f.Add(uint8(5), []byte("\x00\x00\x00\x30moov\x00\x00\x00\x28mvhd\x00\x00\x00\x00"))
	f.Fuzz(func(t *testing.T, which uint8, data []byte) {
		if ms, err := Length(names[int(which)%len(names)], bytes.NewReader(data), int64(len(data))); err == nil && ms <= 0 {
			t.Fatal(ms)
		}
	})
}
