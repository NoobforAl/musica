package recording

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"musicalang/internal/importer"
	"musicalang/internal/theory"
	"musicalang/internal/timing"
)

// The test program can play the part of musica-listen or of Essentia.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_LISTEN") {
	case "":
		os.Exit(m.Run())
	case "both": // musica-listen first, then Essentia, which must only see the copy
		if len(os.Args) == 5 {
			_ = os.WriteFile(os.Args[4], []byte("copy"), 0o600)
			fmt.Println(`{"notes":[[0.5,0.9,60,0.8,0.9],[1,1.4,62,0.8,0.9],[1.5,1.9,64,0.8,0.9]]}`)
		} else if b, err := os.ReadFile(os.Args[1]); err != nil || string(b) != "copy" {
			fmt.Fprintln(os.Stderr, "this is the file of a stranger")
			os.Exit(1)
		} else {
			_ = os.WriteFile(os.Args[2], []byte(answer), 0o600)
		}
	case "notes":
		fmt.Println(`{"seconds":4,"notes":[[0.5,0.9,60,0.8,0.9],[1,1.4,62,0.8,0.9],[1.5,1.9,64,0.8,0.9],[2,2.4,65,0.8,0.9],[2.5,2.9,67,0.8,0.9]]}`)
	case "damaged":
		fmt.Fprintln(os.Stderr, "cannot open", os.Args[2]+": no")
		os.Exit(1)
	case "strange":
		fmt.Println(`{"notes":[[2,1,60,0.8,0.9]]}`)
	case "crash":
		os.Exit(3)
	case "slow":
		time.Sleep(time.Minute)
	case "loud":
		for range 100 {
			fmt.Print(strings.Repeat("a", 1<<20))
		}
	case "essentia": // it writes a file and takes the sound first
		if err := os.WriteFile(os.Args[2], []byte(answer), 0o600); err != nil {
			os.Exit(1)
		}
	}
}

const answer = `{"rhythm":{"bpm":133.2,"beats_position":[0.4,0.8]},"tonal":{
	"key_edma":{"key":"C","scale":"major","strength":0.7},"key_krumhansl":{"key":"D#","scale":"major","strength":0.8}}}`

// fake lets this test program answer in place of musica-listen. It returns a file to import.
func fake(t *testing.T, kind string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSICA_LISTEN", self)
	t.Setenv("FAKE_LISTEN", kind)
	t.Setenv("PATH", "")
	t.Setenv("MUSICA_ESSENTIA", "")
	file := filepath.Join(t.TempDir(), "آهنگ.wav")
	if err := os.WriteFile(file, []byte("sound"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestImport(t *testing.T) {
	r, err := Import(context.Background(), fake(t, "notes"), Options{Meter: timing.Meter{Beats: 3, Unit: 4}, Instrument: "Guitar"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"use Guitar", "آهنگ", "meter 3/4", "tempo 120", "C4 D4 E4 each quarter"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("no %q in\n%s", want, r.Text)
		}
	}
	notes := strings.Join(r.Notes, "\n")
	if !strings.Contains(notes, "guess") || strings.Contains(notes, "MIDI") || strings.Contains(notes, "needs your help") {
		t.Error(notes)
	}
}

func TestBadPrograms(t *testing.T) {
	for kind, want := range map[string]string{
		"damaged": "cannot open it: no", "strange": "strange answer", "crash": "stopped unexpectedly", "loud": "said too much",
	} {
		if r, err := Import(context.Background(), fake(t, kind), Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v %v", kind, r, err)
		}
	}
	file := fake(t, "slow")
	ctx, stop := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer stop()
	begin := time.Now()
	if _, err := Import(ctx, file, Options{}); err == nil || time.Since(begin) > 20*time.Second {
		t.Error("it cannot be stopped:", err)
	}
	if _, err := Import(context.Background(), t.TempDir(), Options{}); err == nil {
		t.Error("a folder is no recording")
	}
	if _, err := Import(context.Background(), "missing.wav", Options{}); !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
}

func TestEssentia(t *testing.T) {
	o, err := ask(context.Background(), os.Getenv("MUSICA_LISTEN"), fake(t, "essentia"))
	if err == nil {
		t.Fatal("an empty name started", o)
	}
	o, err = ask(context.Background(), os.Getenv("MUSICA_LISTEN"), filepath.Join(t.TempDir(), "song.wav"))
	if err != nil || o.tempo != 133.2 || o.key.String() != "Eb major" {
		t.Fatal(o, err)
	}
	c := &theory.Key{Tonic: "C"}
	if text := o.differs(100, c); !strings.Contains(text, "133 quarter notes a minute and Eb major") {
		t.Error(text)
	}
	if text := o.differs(66.5, o.key); text != "" {
		t.Error("half the tempo is the same:", text)
	}
	// Version 2.1 beta 2 has one key.
	if o, err := understand([]byte(`{"rhythm":{"bpm":90},"tonal":{"key_key":"G#","key_scale":"minor"}}`)); err != nil || o.key.String() != "G# minor" {
		t.Error(o, err)
	}
	for _, bad := range []string{"", "[]", "{}", `{"rhythm":{"bpm":-5},"tonal":{"key_key":"H","key_scale":"minor"}}`} {
		if o, err := understand([]byte(bad)); err == nil {
			t.Error(bad, o)
		}
	}
	stranger := fake(t, "both")
	t.Setenv("MUSICA_ESSENTIA", os.Getenv("MUSICA_LISTEN"))
	heard, err := Import(context.Background(), stranger, Options{})
	if err != nil || !strings.Contains(strings.Join(heard.Notes, "\n"), "Essentia hears something else: 133") {
		t.Error(heard, err)
	}
	// If it fails, the import goes on.
	file := fake(t, "notes")
	t.Setenv("MUSICA_ESSENTIA", filepath.Join(t.TempDir(), "nothing"))
	r, err := Import(context.Background(), file, Options{})
	if err != nil || !strings.Contains(strings.Join(r.Notes, "\n"), "Essentia did not help") {
		t.Error(r, err)
	}
}

// tune makes notes from keys and lengths in quarter notes.
func tune(tempo float64, music string) (notes []note) {
	at := 0.3
	for word := range strings.FieldsSeq(music) {
		var k int
		var l float64
		if _, err := fmt.Sscanf(word, "%d:%f", &k, &l); err != nil {
			panic(err)
		}
		l *= 60 / tempo
		if k > 0 {
			notes = append(notes, note{at, at + l*0.9, k, 0.7, 0.9})
		}
		at += l
	}
	return notes
}

const (
	twinkle = " 60:1 60:1 67:1 67:1 69:1 69:1 67:2 65:1 65:1 64:1 64:1 62:1 62:1 60:2"
	dotted  = " 57:1.5 59:.5 60:1 64:1 62:.5 60:.5 59:1 57:2 64:1 65:.5 64:.5 62:1 60:1 59:1 56:1 57:2"
	quick   = " 62:.25 64:.25 66:.25 67:.25 69:.5 74:.5 73:.25 71:.25 69:.25 67:.25 66:.5 62:.5"
)

func TestTempo(t *testing.T) {
	for _, c := range []struct {
		music string
		tempo float64
	}{{twinkle, 80}, {twinkle, 120}, {dotted, 92}, {dotted, 132}, {quick, 96}, {quick, 110}} {
		notes := tune(c.tempo, strings.Repeat(c.music, 4))
		for i := range notes { // people are not exact
			notes[i].from += 0.012 * math.Sin(float64(i*i))
		}
		if got := find(notes, 0).tempo(); math.Abs(got/c.tempo-1) > 0.02 {
			t.Errorf("%s at %v: %v", c.music[:12], c.tempo, got)
		}
		p := find(notes, c.tempo)
		if at := p.at(notes[0].from); math.Abs(at) > 0.1 {
			t.Errorf("%s begins at %v", c.music[:12], at)
		}
	}
	// Players who slow down, a little or a lot, and one who sways.
	for name, bend := range map[string]func(x float64) float64{
		"much":     func(x float64) float64 { return x * x / 300 },
		"a little": func(x float64) float64 { return x * x / 1000 },
		"slightly": func(x float64) float64 { return x * x / 4000 },
		"sways":    func(x float64) float64 { return 0.3 * math.Sin(x/3) },
	} {
		notes := tune(100, strings.Repeat(twinkle, 4))
		for i := range notes {
			notes[i].from += bend(notes[i].from)
			notes[i].to += bend(notes[i].to)
		}
		p := find(notes, 0)
		away := 0
		for _, n := range notes {
			if at := p.at(n.from); math.Abs(at-math.Round(at)) > 0.2 {
				away++
			}
		}
		if away > 1 {
			t.Errorf("%s: %d of %d notes are not on a beat", name, away, len(notes))
		}
	}
	notes := tune(100, twinkle)
	for _, few := range [][]note{notes[:1], notes[:2], tune(60, "60:9 0:30 62:9")} {
		if got := find(few, 0).tempo(); !(got >= 20 && got <= 300) {
			t.Error(len(few), "notes:", got)
		}
	}
}

func TestKey(t *testing.T) {
	for music, want := range map[string]string{twinkle: "C major", dotted: "A minor", quick: "D major"} {
		for up := range 12 {
			notes := tune(100, music)
			for i := range notes {
				notes[i].key += up
			}
			k := findKey(notes)
			if k == nil {
				t.Fatal(want, up)
			}
			first := named(want[:1], want[2:])
			if k.Minor != first.Minor || k.Lowest() != (first.Lowest()+up)%12 {
				t.Errorf("%s and %d keys up is not %s", want, up, k)
			}
		}
	}
	if k := findKey(tune(100, "60:1 67:1")); k != nil {
		t.Error("two notes have no key:", k)
	}
}

func TestClean(t *testing.T) {
	notes := clean([]note{
		{1, 2, 60, 0.8, 0.9},
		{1.01, 1.4, 72, 0.3, 0.9}, // only an echo
		{1.02, 2, 64, 0.8, 0.9},
		{2.01, 2.5, 60, 0.7, 0.55}, // it still sounds
		{3, 3.5, 60, 0.7, 0.95},    // struck again
		{3, 3.5, 72, 0.7, 0.95},    // a real octave
		{3.2, 3.4, 80, 0.3, 0.2},   // noise
	})
	var got []string
	for _, n := range notes {
		got = append(got, fmt.Sprintf("%d:%g-%g", n.key, n.from, n.to))
	}
	if want := []string{"60:1-2.5", "64:1-2", "60:3-3.5", "72:3-3.5"}; !slices.Equal(got, want) {
		t.Errorf("%v, not %v", got, want)
	}
	// Chords that are strummed again and again are all there.
	var chords []note
	for i := range 4 {
		for _, k := range []int{45, 52, 57, 61, 64} {
			at := 0.4 * float64(i)
			chords = append(chords, note{at, at + 0.4, k, 0.6, 0.6})
		}
	}
	if got := clean(chords); len(got) != 20 {
		t.Error("strummed notes left:", len(got))
	}
	if clean(nil) != nil {
		t.Error("nothing became something")
	}
}

func TestMeter(t *testing.T) {
	if m, ok := Meter("6/8"); !ok || m != (timing.Meter{Beats: 6, Unit: 8}) {
		t.Error(m, ok)
	}
	for _, bad := range []string{"", "3", "3/", "/4", "3/5", "0/4", "99/4", "-3/4", "3/4/4"} {
		if _, ok := Meter(bad); ok {
			t.Error(bad)
		}
	}
}

func needListen(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", "") // no Essentia
	t.Setenv("MUSICA_ESSENTIA", "")
	path := os.Getenv("MUSICA_LISTEN")
	for _, end := range []string{"", ".exe"} {
		built, _ := filepath.Abs("../../engine/build/release/musica-listen" + end)
		if _, err := os.Stat(built); err == nil && path == "" {
			path = built
		}
	}
	if path == "" {
		t.Skip("musica-listen is not built")
	}
	t.Setenv("MUSICA_LISTEN", path)
}

// wav makes a file with 16-bit sound in one channel.
func wav(rate int, sound []float64) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00")
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*2))
	b = append(b, 2, 0, 16, 0, 'd', 'a', 't', 'a')
	b = binary.LittleEndian.AppendUint32(b, uint32(len(sound)*2))
	for _, x := range sound {
		b = binary.LittleEndian.AppendUint16(b, uint16(int16(x*32000)))
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

// plucked makes a sound like plucked strings.
func plucked(rate int, notes []note) []float64 {
	out := make([]float64, int((notes[len(notes)-1].to+0.5)*float64(rate)))
	for _, n := range notes {
		hertz := 440 * math.Pow(2, float64(n.key-69)/12)
		for i := int(n.from * float64(rate)); i < int(n.to*float64(rate)); i++ {
			at := float64(i)/float64(rate) - n.from
			for h := 1.0; h <= 5; h++ {
				out[i] += 0.2 / h * math.Exp(-3*at*h) * math.Min(1, at*300) * math.Sin(2*math.Pi*hertz*h*at)
			}
		}
	}
	return out
}

func TestRealListening(t *testing.T) {
	needListen(t)
	folder := t.TempDir()
	sound := wav(44100, plucked(44100, tune(96, twinkle)))
	write := func(name string, data []byte) string {
		file := filepath.Join(folder, name)
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	r, err := Import(context.Background(), write("ستاره.wav", sound), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"key C major", "tempo 96", "C4 C4 G4 G4 each quarter", "A4 A4 each quarter  G4 half"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("no %q in\n%s", want, r.Text)
		}
	}

	noise := make([]byte, 100_000)
	for i := range noise {
		noise[i] = byte(i * i >> 3)
	}
	for name, data := range map[string][]byte{
		"empty.wav": nil, "noise.mp3": noise, "words.flac": []byte("These are only words."), "header.wav": sound[:44],
		"silence.wav": wav(22050, make([]float64, 44100)), "list.m4a": []byte("#EXTM3U\nhttp://127.0.0.1/a.mp3\n"),
		"no-rate.wav": wav(0, make([]float64, 100)), "one.wav": wav(44100, []float64{0.5}),
	} {
		r, err := Import(context.Background(), write(name, data), Options{})
		if err == nil || strings.Contains(err.Error(), "unexpectedly") || strings.Contains(err.Error(), folder) {
			t.Errorf("%s: %v %v", name, r, err)
		}
	}
	// A file that was cut, and one with damaged places: some music or a reason, but no crash.
	broken := slices.Clone(sound)
	for i := 60; i < len(broken); i += 997 {
		broken[i] ^= 0x7f
	}
	for name, data := range map[string][]byte{"cut.wav": sound[:len(sound)/3], "broken.wav": broken} {
		if _, err := Import(context.Background(), write(name, data), Options{}); err != nil && strings.Contains(err.Error(), "unexpectedly") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Import(context.Background(), write("long.wav", wav(1000, make([]float64, 31*60*1000))), Options{}); err == nil || !strings.Contains(err.Error(), "too much sound") {
		t.Error("more than half an hour:", err)
	}
}

func FuzzMIDI(f *testing.F) {
	f.Add(1.0, 1.5, 60, 1.2, 1.3, 60, 100.0)
	f.Fuzz(func(t *testing.T, a, b float64, k int, c, d float64, l int, tempo float64) {
		var notes []note
		for _, n := range []note{{a, b, k, 0.8, 0.9}, {c, d, l, 0.8, 0.9}} {
			if n.from >= 0 && n.to > n.from && n.to < 1800 && n.key >= 0 && n.key < 128 {
				notes = append(notes, n)
			}
		}
		if notes = clean(notes); len(notes) == 0 || !(tempo == 0 || tempo >= 20 && tempo <= 400) {
			return
		}
		o := Options{Meter: timing.Meter{Beats: 4, Unit: 4}}
		if _, err := importer.MIDI(write(notes, find(notes, tempo), findKey(notes), "x", o), ""); err != nil {
			t.Error(notes, err)
		}
	})
}
