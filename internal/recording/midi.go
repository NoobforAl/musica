package recording

import (
	"cmp"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// ticks is how finely MIDI counts a quarter note.
const ticks = 480

// write makes a MIDI file, in which the beats are exact.
func write(notes []note, p *pulse, k *theory.Key, title string, o Options) []byte {
	about := track{}
	about.meta(0x03, []byte(title))
	per := uint32(math.Round(6e7 / min(max(p.tempo(), 5), 900)))
	about.meta(0x51, []byte{byte(per >> 16), byte(per >> 8), byte(per)})
	about.meta(0x58, []byte{byte(o.Meter.Beats), byte(bits.TrailingZeros64(uint64(o.Meter.Unit))), 24, 8})
	if k != nil {
		mode := byte(0)
		if k.Minor {
			mode = 1
		}
		about.meta(0x59, []byte{byte(int8(k.Fifths)), mode})
	}

	type moment struct {
		at     int
		key    int
		strong byte // 0 ends a note
	}
	var list []moment
	for _, n := range simple(notes, p) {
		from := max(0, int(math.Round(n.from*ticks)))
		to := max(from+1, int(math.Round(n.to*ticks)))
		list = append(list, moment{from, n.key, byte(min(max(n.strength*127, 1), 127))}, moment{to, n.key, 0})
	}
	slices.SortStableFunc(list, func(a, b moment) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(min(a.strong, 1), min(b.strong, 1)), cmp.Compare(a.key, b.key))
	})
	music := track{}
	if o.Instrument != "" {
		music.meta(0x03, []byte(o.Instrument))
	}
	for _, m := range list {
		music.wait(m.at)
		music.data = append(music.data, 0x90, byte(m.key), m.strong)
	}

	file := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 1, 0, 2, ticks >> 8, ticks & 0xff}
	for _, t := range []*track{&about, &music} {
		t.meta(0x2f, nil)
		n := len(t.data)
		file = append(file, 'M', 'T', 'r', 'k', byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
		file = append(file, t.data...)
	}
	return file
}

// simple gives the notes in beats, with ends that are easy to read. A string or a piano rings
// until some moment while other notes begin. On paper such a note ends where another one
// begins, or on a beat.
func simple(notes []note, p *pulse) []note {
	out := slices.Clone(notes)
	for i := range out {
		out[i].from, out[i].to = p.at(out[i].from), p.at(out[i].to)
	}
	for i := range out {
		n := &out[i]
		end, near := n.to, math.Inf(1)
		try := func(at float64) {
			if d := math.Abs(at - n.to); at > n.from+0.1 && d <= near {
				end, near = at, d
			}
		}
		rings, again := false, math.Inf(1)
		for _, next := range out[i+1:] {
			if next.from > n.to+1 {
				break
			}
			if next.key == n.key { // a key goes up before it goes down again
				again = next.from
				break
			}
			try(next.from)
			rings = rings || next.from > n.from+0.1 && next.from < n.to-0.1
		}
		if rings {
			try(math.Floor(n.to))
			try(math.Ceil(n.to))
			n.to = end
		}
		n.to = min(n.to, again)
	}
	return out
}

// track is a part of a MIDI file.
type track struct {
	data []byte
	now  int // ticks
}

// number writes seven bits in each byte.
func (t *track) number(n int) {
	for shift := 21; shift > 0; shift -= 7 {
		if n>>shift > 0 {
			t.data = append(t.data, byte(n>>shift)&0x7f|0x80)
		}
	}
	t.data = append(t.data, byte(n&0x7f))
}

func (t *track) wait(until int) {
	t.number(until - t.now)
	t.now = until
}

func (t *track) meta(kind byte, data []byte) {
	t.data = append(t.data, 0, 0xff, kind)
	t.number(len(data))
	t.data = append(t.data, data...)
}

// Meter reads a meter such as 3/4.
func Meter(text string) (timing.Meter, bool) {
	beats, unit, _ := strings.Cut(text, "/")
	b, err := strconv.Atoi(beats)
	u, wrong := strconv.Atoi(unit)
	ok := err == nil && wrong == nil && b > 0 && b <= 32 && u > 0 && u <= 32 && bits.OnesCount(uint(u)) == 1
	return timing.Meter{Beats: int64(b), Unit: int64(u)}, ok
}
