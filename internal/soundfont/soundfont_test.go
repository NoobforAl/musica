package soundfont

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func chunk(id string, parts ...[]byte) []byte {
	data := bytes.Join(parts, nil)
	out := binary.LittleEndian.AppendUint32([]byte(id), uint32(len(data)))
	out = append(out, data...)
	if len(data)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func words(values ...int) (out []byte) {
	for _, v := range values {
		out = binary.LittleEndian.AppendUint16(out, uint16(v))
	}
	return out
}

func long(values ...int) (out []byte) {
	for _, v := range values {
		out = binary.LittleEndian.AppendUint32(out, uint32(v))
	}
	return out
}

func named(s string) []byte { return append([]byte(s), make([]byte, 20-len(s))...) }

// made is a font with a flute (program 73) in two parts and a drum kit.
func made() []byte {
	phdr := func(name string, program, bank, bag int) []byte {
		return append(append(named(name), words(program, bank, bag)...), make([]byte, 12)...)
	}
	shdr := func(start, end, loop, loopEnd, key, kind int) []byte {
		b := append(named("s"), long(start, end, loop, loopEnd, 22050)...)
		return append(append(b, byte(key), 5), words(0, kind)...)
	}
	return chunk("RIFF", []byte("sfbk"),
		chunk("LIST", []byte("sdta"), chunk("smpl", make([]byte, 2000))),
		chunk("LIST", []byte("pdta"),
			chunk("phdr", phdr("Flute", 73, 0, 0), phdr("Kit", 0, 128, 1), phdr("EOP", 0, 0, 2)),
			chunk("pbag", words(0, 0, 2, 0, 3, 0)),
			chunk("pgen", words(quieter, 100, instrument, 0, instrument, 1, 0, 0)),
			chunk("inst", named("f"), words(0), named("k"), words(3), named("EOI"), words(4)),
			chunk("ibag", words(0, 0, 1, 0, 5, 0, 7, 0, 8, 0)),
			chunk("igen", words(envRelease, 0,
				keys, 0x3c00, loops, 1, envSustain, 200, sampleID, 0,
				keys, 0x7f3d, sampleID, 1, sampleID, 0, 0, 0)),
			chunk("shdr", shdr(0, 400, 100, 300, 60, 1), shdr(500, 900, 0, 0, 72, 1), shdr(0, 0, 0, 0, 0, 0)),
		))
}

func TestFont(t *testing.T) {
	data := made()
	f, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if which, ok := f.Choose(73, false); !ok || which != 0 {
		t.Error("the flute was not found")
	}
	if which, ok := f.Choose(5, true); !ok || which != 1 {
		t.Error("the drum kit was not found")
	}
	if _, ok := f.Choose(5, false); ok {
		t.Error("found an instrument that is not there")
	}
	folder := t.TempDir()
	got, err := f.Write(0, folder)
	if err != nil {
		t.Fatal(err)
	}
	want := `<region> sample=0.wav lokey=0 hikey=60 lovel=1 hivel=127 pitch_keycenter=60 tune=5 volume=-4.00 pan=0.0 loop_mode=loop_continuous loop_start=100 loop_end=299 ` +
		"ampeg_delay=0.0010 ampeg_attack=0.0010 ampeg_hold=0.0010 ampeg_decay=0.0002 ampeg_sustain=10.0000 ampeg_release=1.0000\n" +
		`<region> sample=1.wav lokey=61 hikey=127 lovel=1 hivel=127 pitch_keycenter=72 tune=5 volume=-4.00 pan=0.0 loop_mode=no_loop ` +
		"ampeg_delay=0.0010 ampeg_attack=0.0010 ampeg_hold=0.0010 ampeg_decay=0.0000 ampeg_sustain=100.0000 ampeg_release=1.0000\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if b, err := os.ReadFile(filepath.Join(folder, "0.wav")); err != nil || len(b) != 844 || string(b[:4]) != "RIFF" {
		t.Error("wrong recording", len(b), err)
	}
}

// A small file must not fill the disk or keep Musica busy for hours.
func TestHostile(t *testing.T) {
	head := func(bag int) []byte { return append(append(named("x"), words(0, 0, bag)...), make([]byte, 12)...) }
	shdr := append(append(named("s"), long(0, 1000, 0, 0, 22050)...), 60, 0, 0, 0, 1, 0)
	font := func(insts, bags, samples int) []byte {
		inst, ibag, igen := []byte{}, []byte{}, []byte{}
		for i := range insts {
			inst = append(append(inst, named("i")...), words(i%2*bags)...)
		}
		for i := range bags + 1 {
			ibag = append(ibag, words(i*2, 0)...)
			igen = append(igen, words(keys, 0x0001, sampleID, 0)...) // from key 1 to key 0: never heard
		}
		pbag, pgen := []byte{}, []byte{}
		for i := range 1001 {
			pbag, pgen = append(pbag, words(i, 0)...), append(pgen, words(instrument, 0)...)
		}
		return chunk("RIFF", []byte("sfbk"),
			chunk("LIST", []byte("sdta"), chunk("smpl", make([]byte, 2000))),
			chunk("LIST", []byte("pdta"),
				chunk("phdr", head(0), head(1000)), chunk("pbag", pbag), chunk("pgen", pgen),
				chunk("inst", inst), chunk("ibag", ibag), chunk("igen", igen),
				chunk("shdr", bytes.Repeat(shdr, samples))))
	}
	data := font(2, 1, 100)
	if _, err := Read(bytes.NewReader(data), int64(len(data))); !errors.Is(err, errBroken) {
		t.Error("100 recordings of the same place were accepted:", err)
	}
	data = font(2, 20000, 2)
	f, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(0, t.TempDir()); !errors.Is(err, errLarge) {
		t.Error("20 million parts were read:", err)
	}
}

// No file, however damaged, may crash Musica or write a text that leads somewhere else.
func FuzzFont(f *testing.F) {
	f.Add(made(), 0)
	folder := f.TempDir()
	f.Fuzz(func(t *testing.T, data []byte, which int) {
		font, err := Read(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		font.Choose(which, false)
		text, err := font.Write(which, folder)
		if err != nil {
			return
		}
		for line := range strings.Lines(text) {
			if !strings.HasPrefix(line, "<region> sample=") || strings.ContainsAny(line, `/\$#`) || strings.Contains(line, "NaN") || strings.Contains(line, "Inf") {
				t.Errorf("wrong line %q", line)
			}
		}
	})
}
