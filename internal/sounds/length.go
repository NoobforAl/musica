package sounds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// Limits for finding out how long a sound file is.
const (
	maxParts = 10_000  // of a file, before the one that says how long it is
	oggTail  = 1 << 17 // bytes; an Ogg page is at most 64 KB
)

var errDamaged = errors.New("this is not a sound file that Musica can read")

// Length is how many milliseconds of sound a file has, rounded up. It reads what the file says
// about itself and never the sound, except for MP3, which does not say it. The engine later
// stops where the sound really ends, so a file that lies does no harm.
func Length(name string, f io.ReaderAt, size int64) (int64, error) {
	var units, rate int64
	var err error
	switch strings.ToLower(path.Ext(name)) {
	case ".wav":
		units, rate, err = wavLength(f, size)
	case ".flac":
		units, rate, err = flacLength(f)
	case ".mp3":
		return mp3Length(f, size)
	case ".ogg", ".opus":
		units, rate, err = oggLength(f, size)
	case ".m4a":
		units, rate, err = mp4Length(f, size)
	default:
		return 0, fmt.Errorf("%s is not a sound file", path.Ext(name))
	}
	switch {
	case err != nil:
		return 0, err
	case units <= 0 || rate <= 0 || units/rate > 1<<32:
		return 0, errDamaged
	}
	return (units/rate)*1000 + (units%rate*1000+rate-1)/rate, nil
}

// piece reads n bytes at a place.
func piece(f io.ReaderAt, at int64, n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := f.ReadAt(b, at); err != nil {
		return nil, errDamaged
	}
	return b, nil
}

func wavLength(f io.ReaderAt, size int64) (units, rate int64, err error) {
	head, err := piece(f, 0, 12)
	if err != nil || string(head[:4]) != "RIFF" || string(head[8:]) != "WAVE" {
		return 0, 0, errDamaged
	}
	for at, n := int64(12), 0; n < maxParts; n++ {
		part, err := piece(f, at, 8)
		if err != nil {
			return 0, 0, err
		}
		length := int64(binary.LittleEndian.Uint32(part[4:]))
		switch string(part[:4]) {
		case "fmt ":
			format, err := piece(f, at+8, 16)
			if err != nil {
				return 0, 0, err
			}
			rate = int64(binary.LittleEndian.Uint32(format[8:])) // bytes in a second
		case "data":
			return min(length, size-at-8), rate, nil // some programs write no length: 0xFFFFFFFF
		}
		at += 8 + length + length%2
	}
	return 0, 0, errDamaged
}

func flacLength(f io.ReaderAt) (units, rate int64, err error) {
	at, err := afterTags(f)
	if err != nil {
		return 0, 0, err
	}
	b, err := piece(f, at, 26)
	if err != nil || string(b[:4]) != "fLaC" || b[4]&0x7f != 0 {
		return 0, 0, errDamaged
	}
	// 20 bits for the rate, 8 for other things and 36 for the samples.
	x := binary.BigEndian.Uint64(b[18:])
	return int64(x & (1<<36 - 1)), int64(x >> 44), nil
}

// afterTags is where a file begins after the ID3 tags, which hold its title and pictures.
func afterTags(f io.ReaderAt) (at int64, err error) {
	for range 10 {
		b, err := piece(f, at, 10)
		if err != nil {
			return 0, err
		}
		if string(b[:3]) != "ID3" {
			return at, nil
		}
		at += 10 + int64(b[6]&0x7f)<<21 + int64(b[7]&0x7f)<<14 + int64(b[8]&0x7f)<<7 + int64(b[9]&0x7f)
		if b[5]&0x10 != 0 {
			at += 10
		}
	}
	return 0, errDamaged
}

var (
	mp3Rates = [3]int64{44100, 48000, 32000}
	mp3Bits  = [2][16]int64{ // for layer 3: MPEG 1, then MPEG 2 and 2.5
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	}
)

// mp3Length counts the frames, because their number is written nowhere reliable.
func mp3Length(f io.ReaderAt, size int64) (int64, error) {
	at, err := afterTags(f)
	if err != nil {
		return 0, err
	}
	const window = 1 << 16
	buffer, from, have := make([]byte, window), int64(0), int64(0)
	var seconds float64
	frames, lost := 0, 0
	for at+4 <= size {
		if at < from || at+4 > from+have {
			n, err := f.ReadAt(buffer, at)
			if n < 4 {
				if err != nil && !errors.Is(err, io.EOF) {
					return 0, err
				}
				break
			}
			from, have = at, int64(n)
		}
		b := buffer[at-from:]
		version, layer := b[1]>>3&3, b[1]>>1&3
		bits, rate, padding := b[2]>>4, b[2]>>2&3, int64(b[2]>>1&1)
		if b[0] != 0xff || b[1]&0xe0 != 0xe0 || version == 1 || layer != 1 || bits == 0 || bits == 15 || rate == 3 {
			if lost++; lost > window && frames == 0 {
				return 0, errDamaged
			}
			at++
			continue
		}
		old, samples, hertz := 0, int64(1152), mp3Rates[rate]
		if version != 3 {
			old, samples, hertz = 1, 576, hertz/2
			if version == 0 {
				hertz /= 2
			}
		}
		seconds += float64(samples) / float64(hertz)
		frames++
		at += samples/8*mp3Bits[old][bits]*1000/hertz + padding
	}
	if frames == 0 {
		return 0, errDamaged
	}
	return int64(seconds*1000) + 1, nil
}

// oggLength takes the position that the last page has.
func oggLength(f io.ReaderAt, size int64) (units, rate int64, err error) {
	head, err := piece(f, 0, int(min(size, 200)))
	if err != nil || !bytes.HasPrefix(head, []byte("OggS")) {
		return 0, 0, errDamaged
	}
	skip := int64(0)
	if i := bytes.Index(head, []byte("\x01vorbis")); i >= 0 && i+16 <= len(head) {
		rate = int64(binary.LittleEndian.Uint32(head[i+12:]))
	} else if i := bytes.Index(head, []byte("OpusHead")); i >= 0 && i+12 <= len(head) {
		rate, skip = 48000, int64(binary.LittleEndian.Uint16(head[i+10:]))
	} else {
		return 0, 0, errDamaged
	}
	from := max(0, size-oggTail)
	end, err := piece(f, from, int(size-from))
	if err != nil {
		return 0, 0, err
	}
	for i := bytes.LastIndex(end, []byte("OggS")); i >= 0; i = bytes.LastIndex(end[:i], []byte("OggS")) {
		if i+14 > len(end) {
			continue
		}
		if at := int64(binary.LittleEndian.Uint64(end[i+6:])); at > 0 {
			return at - skip, rate, nil
		}
	}
	return 0, 0, errDamaged
}

// mp4Length finds the box moov, and mvhd in it.
func mp4Length(f io.ReaderAt, size int64) (units, rate int64, err error) {
	at, end := int64(0), size
	for n := 0; n < maxParts && at+8 <= end; n++ {
		b, err := piece(f, at, 8)
		if err != nil {
			return 0, 0, err
		}
		length, head := int64(binary.BigEndian.Uint32(b)), int64(8)
		switch length {
		case 0:
			length = end - at
		case 1:
			long, err := piece(f, at+8, 8)
			if err != nil {
				return 0, 0, err
			}
			length, head = int64(binary.BigEndian.Uint64(long)), 16
		}
		if length < head || length > end-at {
			return 0, 0, errDamaged
		}
		switch string(b[4:]) {
		case "moov":
			at, end = at+head, at+length
			continue
		case "mvhd":
			x, err := piece(f, at+head, 32)
			if err != nil {
				return 0, 0, err
			}
			if x[0] == 1 {
				return int64(binary.BigEndian.Uint64(x[24:])), int64(binary.BigEndian.Uint32(x[20:])), nil
			}
			return int64(binary.BigEndian.Uint32(x[16:])), int64(binary.BigEndian.Uint32(x[12:])), nil
		}
		at += length
	}
	return 0, 0, errDamaged
}
