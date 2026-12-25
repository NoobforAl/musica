// Package soundfont reads SF2 and SF3 files: collections of recorded instruments. It writes one
// instrument as an SFZ text and plain sound files, which the sampler already plays. Files come
// from other people, so every number in them is checked before it is used.
package soundfont

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxTable   = 4 << 20 // bytes of one table; places in tables are 16-bit numbers, so more is never used
	maxSample  = 1 << 30 // bytes of one recording
	maxRegions = 20000
	maxSteps   = 2_000_000 // settings read for one instrument; damaged tables can name the same ones again and again
	maxOverlap = 4         // all recordings together, compared with the file: honest ones hardly share sound
	drumBank   = 128
)

var (
	errBroken = errors.New("the SoundFont file is damaged")
	errLarge  = errors.New("the instrument has too many parts")
)

// Font is an open SF2 or SF3 file.
type Font struct {
	file       io.ReaderAt
	smpl, size int64 // the recordings
	presets    []preset
	pbag, ibag []uint16
	pgen, igen []gen
	insts      []uint16 // the first bag of each instrument
	samples    []sample
}

// Preset is one instrument of the file.
type Preset struct {
	Name          string
	Bank, Program int
}

type preset struct {
	Preset
	bag int
}

type gen struct{ op, amount uint16 }

func (g gen) signed() int { return int(int16(g.amount)) }

type sample struct {
	start, end, loop, loopEnd int64
	rate                      int
	key                       int
	cents                     int
	kind                      uint16
}

// Read reads the tables of a file. The recordings stay on the disk.
func Read(file io.ReaderAt, size int64) (*Font, error) {
	f := &Font{file: file}
	head := make([]byte, 12)
	if _, err := file.ReadAt(head, 0); err != nil || string(head[:4]) != "RIFF" || string(head[8:]) != "sfbk" {
		return nil, errors.New("this is not an SF2 or SF3 file")
	}
	tables := map[string][]byte{}
	err := chunks(file, 12, size, func(id string, at, length int64) error {
		if id != "LIST" || length < 4 {
			return nil
		}
		kind := make([]byte, 4)
		if _, err := file.ReadAt(kind, at); err != nil {
			return errBroken
		}
		return chunks(file, at+4, at+length, func(id string, at, length int64) error {
			switch {
			case string(kind) == "sdta" && id == "smpl":
				f.smpl, f.size = at, length
			case string(kind) == "pdta":
				if length > maxTable {
					return errBroken
				}
				data := make([]byte, length)
				if _, err := file.ReadAt(data, at); err != nil {
					return errBroken
				}
				tables[id] = data
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows(tables["phdr"], 38) {
		f.presets = append(f.presets, preset{Preset{name(r[:20]), int(word(r, 22)), int(word(r, 20))}, int(word(r, 24))})
	}
	for _, r := range rows(tables["inst"], 22) {
		f.insts = append(f.insts, word(r, 20))
	}
	for _, r := range rows(tables["pbag"], 4) {
		f.pbag = append(f.pbag, word(r, 0))
	}
	for _, r := range rows(tables["ibag"], 4) {
		f.ibag = append(f.ibag, word(r, 0))
	}
	for _, r := range rows(tables["pgen"], 4) {
		f.pgen = append(f.pgen, gen{word(r, 0), word(r, 2)})
	}
	for _, r := range rows(tables["igen"], 4) {
		f.igen = append(f.igen, gen{word(r, 0), word(r, 2)})
	}
	for _, r := range rows(tables["shdr"], 46) {
		long := func(i int) int64 { return int64(binary.LittleEndian.Uint32(r[i:])) }
		f.samples = append(f.samples, sample{
			start: long(20), end: long(24), loop: long(28), loopEnd: long(32), rate: int(long(36)),
			key: int(r[40]), cents: int(int8(r[41])), kind: word(r, 44),
		})
	}
	if len(f.presets) < 2 || len(f.insts) < 2 || len(f.samples) < 2 {
		return nil, errBroken
	}
	var total int64
	for i := range f.samples {
		if _, length, ok := f.extent(i); ok {
			total += length
		}
	}
	if total > maxOverlap*f.size {
		return nil, errBroken // unpacked, it could fill the disk
	}
	return f, nil
}

func chunks(file io.ReaderAt, at, end int64, each func(id string, at, length int64) error) error {
	for at+8 <= end {
		head := make([]byte, 8)
		if _, err := file.ReadAt(head, at); err != nil {
			return errBroken
		}
		length := int64(binary.LittleEndian.Uint32(head[4:]))
		if at+8+length > end {
			return errBroken
		}
		if err := each(string(head[:4]), at+8, length); err != nil {
			return err
		}
		at += 8 + length + length%2
	}
	return nil
}

func rows(table []byte, size int) (out [][]byte) {
	for ; len(table) >= size; table = table[size:] {
		out = append(out, table[:size])
	}
	return out
}

func word(b []byte, i int) uint16 { return binary.LittleEndian.Uint16(b[i:]) }

func name(b []byte) string {
	s, _, _ := strings.Cut(string(b), "\x00")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, s))
}

// Presets lists the instruments of the file.
func (f *Font) Presets() (out []Preset) {
	for _, p := range f.presets[:len(f.presets)-1] { // the last one marks the end
		out = append(out, p.Preset)
	}
	return out
}

// Choose finds the instrument for a General MIDI program, counted from 0. A file with one
// instrument needs no choice.
func (f *Font) Choose(program int, drums bool) (int, bool) {
	list := f.Presets()
	if len(list) == 1 {
		return 0, true
	}
	best := -1
	for i, p := range list {
		switch {
		case drums != (p.Bank == drumBank):
		case p.Program == program && (best < 0 || p.Bank < list[best].Bank || list[best].Program != program):
			best = i
		case drums && best < 0: // any drum kit is better than none
			best = i
		}
	}
	return best, best >= 0
}

// The settings ("generators") that Musica uses.
const (
	startOffset, endOffset, loopOffset, loopEndOffset              = 0, 1, 2, 3
	startCoarse, endCoarse, loopCoarse, loopEndCoarse              = 4, 12, 45, 50
	cutoff, resonance, pan                                         = 8, 9, 17
	envDelay, envAttack, envHold, envDecay, envSustain, envRelease = 33, 34, 35, 36, 37, 38
	instrument, keys, strengths, quieter                           = 41, 43, 44, 48
	semitones, cents, sampleID, loops, tuning, class, root         = 51, 52, 53, 54, 56, 57, 58
	settings                                                       = 61
)

type zone struct {
	set    [settings]bool
	value  [settings]int
	lowKey int
	topKey int
	soft   int
	loud   int
}

// zones reads the parts of an instrument or a preset. link is the setting that names what a
// part plays; a first part without it holds settings for all others. steps is how much may
// still be read.
func zones(bags []uint16, gens []gen, from, to, link int, steps *int) (out []zone, err error) {
	if from < 0 || to < from || to >= len(bags) {
		return nil, errBroken
	}
	shared := zone{topKey: 127, loud: 127}
	for b := from; b < to; b++ {
		z := shared
		first, last := int(bags[b]), int(bags[b+1])
		if last < first || last > len(gens) {
			return nil, errBroken
		}
		if *steps -= 1 + last - first; *steps < 0 {
			return nil, errLarge
		}
		for _, g := range gens[first:last] {
			switch {
			case g.op == keys:
				z.lowKey, z.topKey = int(g.amount&0xff), int(g.amount>>8)
			case g.op == strengths:
				z.soft, z.loud = int(g.amount&0xff), int(g.amount>>8)
			case int(g.op) == link:
				z.set[link], z.value[link] = true, int(g.amount)
			case int(g.op) < settings:
				z.set[g.op], z.value[g.op] = true, g.signed()
			}
		}
		if z.set[link] {
			out = append(out, z)
		} else if b == from {
			shared = z
		}
	}
	return out, nil
}

// Write puts the recordings of one instrument into a folder, and returns the SFZ text that
// plays them. Recordings that are there already stay as they are.
func (f *Font) Write(which int, folder string) (string, error) {
	if which < 0 || which+1 >= len(f.presets) {
		return "", errBroken
	}
	steps := maxSteps
	parts, err := zones(f.pbag, f.pgen, f.presets[which].bag, f.presets[which+1].bag, instrument, &steps)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	count := 0
	written := map[int]string{}
	for _, p := range parts {
		i := p.value[instrument]
		if i+1 >= len(f.insts) {
			return "", errBroken
		}
		inner, err := zones(f.ibag, f.igen, int(f.insts[i]), int(f.insts[i+1]), sampleID, &steps)
		if err != nil {
			return "", err
		}
		for _, z := range inner {
			z.lowKey, z.topKey = max(z.lowKey, p.lowKey), min(z.topKey, p.topKey)
			z.soft, z.loud = max(z.soft, p.soft, 1), min(z.loud, p.loud)
			if z.lowKey > z.topKey || z.soft > z.loud {
				continue
			}
			id := z.value[sampleID]
			if id+1 >= len(f.samples) {
				return "", errBroken
			}
			if f.samples[id].kind&0x8000 != 0 { // the sound was in the memory of an old sound card
				continue
			}
			file, ok := written[id]
			if !ok {
				if file, err = f.save(id, folder); err != nil {
					return "", err
				}
				written[id] = file
			}
			if count++; count > maxRegions {
				return "", errLarge
			}
			f.region(&out, file, f.samples[id], z, p)
		}
	}
	if count == 0 {
		return "", fmt.Errorf("the instrument %s has no recordings", f.presets[which].Name)
	}
	return out.String(), nil
}

// region writes one part. Values of the preset are added to those of the instrument.
func (f *Font) region(out *strings.Builder, file string, s sample, z, p zone) {
	get := func(op, normal int) float64 {
		v := normal
		if z.set[op] {
			v = z.value[op]
		}
		return float64(v + p.value[op])
	}
	seconds := func(op int) float64 { return min(math.Pow(2, get(op, -12000)/1200), 100) }
	key := s.key
	if z.set[root] && z.value[root] >= 0 && z.value[root] < 128 {
		key = z.value[root]
	} else if key > 127 {
		key = 60
	}
	length := s.end - s.start
	if s.compressed() {
		length = math.MaxInt32 // known only after unpacking
	}
	fmt.Fprintf(out, "<region> sample=%s lokey=%d hikey=%d lovel=%d hivel=%d pitch_keycenter=%d", file, z.lowKey, z.topKey, z.soft, z.loud, key)
	fmt.Fprintf(out, " tune=%.0f volume=%.2f pan=%.1f", get(semitones, 0)*100+get(cents, 0)+float64(s.cents),
		// Sound cards made this setting weaker than the standard says, and files are made for that.
		-min(max(get(quieter, 0), 0), 1440)*0.04, min(max(get(pan, 0)/5, -100), 100))
	if v := get(tuning, 100); v != 100 {
		fmt.Fprintf(out, " pitch_keytrack=%.0f", min(max(v, 0), 1200))
	}
	if from := int64(get(startOffset, 0)) + 32768*int64(get(startCoarse, 0)); from > 0 && from < length {
		fmt.Fprintf(out, " offset=%d", from)
	}
	if last := length + int64(get(endOffset, 0)) + 32768*int64(get(endCoarse, 0)); last > 0 && last < length {
		fmt.Fprintf(out, " end=%d", last-1)
	}
	mode := z.value[loops] & 3
	from, to := s.loop, s.loopEnd
	if !s.compressed() {
		from, to = from-s.start, to-s.start
	}
	from += int64(get(loopOffset, 0)) + 32768*int64(get(loopCoarse, 0))
	to += int64(get(loopEndOffset, 0)) + 32768*int64(get(loopEndCoarse, 0))
	if (mode == 1 || mode == 3) && from >= 0 && to > from+1 && to <= length {
		word := "loop_continuous"
		if mode == 3 {
			word = "loop_sustain"
		}
		fmt.Fprintf(out, " loop_mode=%s loop_start=%d loop_end=%d", word, from, to-1)
	} else {
		out.WriteString(" loop_mode=no_loop")
	}
	// How far the sound falls while a key is held: 0 dB to silence at 100 dB.
	fall := min(max(get(envSustain, 0), 0), 1000)
	fmt.Fprintf(out, " ampeg_delay=%.4f ampeg_attack=%.4f ampeg_hold=%.4f ampeg_decay=%.4f ampeg_sustain=%.4f ampeg_release=%.4f",
		seconds(envDelay), seconds(envAttack), seconds(envHold), seconds(envDecay)*fall/1000, 100*math.Pow(10, -fall/200), seconds(envRelease))
	if v := get(cutoff, 13500); v < 13500 {
		fmt.Fprintf(out, " cutoff=%.0f resonance=%.1f", 8.176*math.Pow(2, max(v, 1500)/1200), min(max(get(resonance, 0)/10, 0), 40))
	}
	if v := z.value[class]; v > 0 {
		fmt.Fprintf(out, " group=%d off_by=%d", v, v)
	}
	out.WriteByte('\n')
}

func (s sample) compressed() bool { return s.kind&0x10 != 0 }

// extent is the place of a recording in the file, in bytes, if it can be used.
func (f *Font) extent(id int) (from, length int64, ok bool) {
	s := f.samples[id]
	from, length = s.start*2, (s.end-s.start)*2
	if s.compressed() {
		from, length = s.start, s.end-s.start
	}
	return from, length, length > 0 && from+length <= f.size && length <= maxSample && s.rate >= 400 && s.rate <= 192000
}

// save writes one recording: a WAV file, or for SF3 the Ogg file that is inside.
func (f *Font) save(id int, folder string) (string, error) {
	s := f.samples[id]
	from, length, ok := f.extent(id)
	if !ok {
		return "", errBroken
	}
	file := fmt.Sprintf("%d.wav", id)
	if s.compressed() {
		file = fmt.Sprintf("%d.ogg", id)
	}
	place := filepath.Join(folder, file)
	if _, err := os.Stat(place); err == nil {
		return file, nil
	}
	// Under another name until it is complete, so that a stop in the middle does no harm.
	part, err := os.CreateTemp(folder, "part-*")
	if err != nil {
		return "", err
	}
	w := bufio.NewWriter(part)
	if !s.compressed() {
		_, _ = w.Write(wavHeader(length, s.rate))
	}
	_, err = io.Copy(w, io.NewSectionReader(f.file, f.smpl+from, length))
	if err = errors.Join(err, w.Flush(), part.Close()); err == nil {
		err = os.Rename(part.Name(), place)
	}
	if err != nil {
		_ = os.Remove(part.Name())
		return "", err
	}
	return file, nil
}

func wavHeader(length int64, rate int) []byte {
	le := binary.LittleEndian
	b := []byte("RIFF")
	b = le.AppendUint32(b, uint32(36+length))
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1) // plain numbers
	b = le.AppendUint16(b, 1) // one side
	b = le.AppendUint32(b, uint32(rate))
	b = le.AppendUint32(b, uint32(rate*2))
	b = le.AppendUint16(b, 2)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	return le.AppendUint32(b, uint32(length))
}
