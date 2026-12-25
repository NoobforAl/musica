package hands

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"musicalang/internal/instrument"
	"musicalang/internal/theory"
)

// steps makes a part from steps such as "C4 E4 G4", all of the same length in whole notes.
func steps(length float64, all ...string) *Part {
	p := &Part{}
	for i, text := range all {
		s := Step{At: float64(i) * length, Seconds: float64(i) * length * 2, Length: length}
		for _, name := range strings.Fields(text) {
			x, _, _ := theory.ParsePitch(name)
			s.Touches = append(s.Touches, Touch{Name: name, Key: x.MIDI(), Length: length})
		}
		p.Steps = append(p.Steps, s)
	}
	return p
}

// onStrings plays steps on an instrument of the library and checks the rules.
func onStrings(t *testing.T, name string, length float64, all ...string) *Part {
	t.Helper()
	p := steps(length, all...)
	p.strings(instrument.Built[name])
	obeys(t, p, instrument.Built[name])
	return p
}

// tab writes string/fret for each note, and the finger if it is asked for.
func tab(p *Part, fingers bool) string {
	var out []string
	for _, s := range p.Steps {
		for _, x := range s.Touches {
			text := fmt.Sprintf("%d/%d", x.String, x.Fret)
			if fingers {
				text += fmt.Sprintf(".%d", x.Finger)
			}
			if !x.Known {
				text += "?"
			}
			out = append(out, text)
		}
	}
	return strings.Join(out, " ")
}

// obeys checks what must be true of any part.
func obeys(t *testing.T, p *Part, inst *instrument.Instrument) {
	t.Helper()
	n := newNeck(inst)
	for i, s := range p.Steps {
		on := map[int]int{}
		var known []Touch
		for _, x := range s.Touches {
			able := false
			for l := range n.open {
				able = able || n.has(x.Key, l)
			}
			if x.String == 0 {
				if x.Known || !able && x.Fret != 0 {
					t.Fatalf("%s step %d: %+v", inst.Name, i, x)
				}
				continue
			}
			if l := len(n.open) - x.String; !n.has(x.Key, l) || n.open[l]+x.Fret != x.Key {
				t.Fatalf("%s step %d: %+v is not on that string", inst.Name, i, x)
			}
			if key, ok := on[x.String]; ok && key != x.Key {
				t.Fatalf("%s step %d: two notes on string %d", inst.Name, i, x.String)
			}
			on[x.String] = x.Key
			if x.Known {
				if (x.Finger == 0) != (x.Fret == 0) {
					t.Fatalf("%s step %d: %+v", inst.Name, i, x)
				}
				known = append(known, x)
			}
		}
		if len(known) == 0 && len(on) > 0 {
			t.Fatalf("%s step %d: some note can always be played", inst.Name, i)
		}
		low, high, barre := 99, 0, 0
		for _, a := range known {
			if a.Fret == 0 {
				continue
			}
			low, high = min(low, a.Fret), max(high, a.Fret)
			for _, b := range known {
				if b.Fret == 0 {
					continue
				}
				if a.Finger == b.Finger && a.Fret != b.Fret {
					t.Fatalf("%s step %d: finger %d is at two frets: %+v", inst.Name, i, a.Finger, known)
				}
				if a.Finger == b.Finger && a.String != b.String && n.fretted {
					barre = a.Finger
				}
				if a.Finger != 5 && b.Finger != 5 && a.Finger < b.Finger && a.Fret > b.Fret {
					t.Fatalf("%s step %d: the fingers cross: %+v", inst.Name, i, known)
				}
			}
		}
		if barre > 1 {
			t.Fatalf("%s step %d: finger %d lies across the strings", inst.Name, i, barre)
		}
		if high-low > 9 || n.fretted && len(n.frames[0].digits) == 4 && n.frames[0].digits[3].lo == 4 && high-low > 5 {
			t.Fatalf("%s step %d: the hand reaches from %d to %d", inst.Name, i, low, high)
		}
		pizz := slices.ContainsFunc(s.Touches, func(x Touch) bool { return slices.Contains(x.Marks, "pizzicato") })
		if !n.fretted && !pizz {
			from, to, lines := 99, 0, map[int]bool{}
			for _, x := range known {
				from, to, lines[x.String] = min(from, x.String), max(to, x.String), true
			}
			if to-from+1 > len(lines) && len(known) > 0 {
				t.Fatalf("%s step %d: no bow reaches %+v", inst.Name, i, known)
			}
		}
	}
}

// Every known chord is held as guitarists hold it.
func TestGuitarChords(t *testing.T) {
	guitar := instrument.Built["Guitar"]
	open := openKeys(guitar.Open)
	for name, shape := range instrument.Shapes {
		s := Step{Length: 1}
		for l, c := range shape {
			if c != 'x' {
				s.Touches = append(s.Touches, Touch{Key: open[l] + int(c-'0')})
			}
		}
		slices.SortFunc(s.Touches, func(a, b Touch) int { return a.Key - b.Key })
		p := &Part{Steps: []Step{s}}
		p.strings(guitar)
		obeys(t, p, guitar)
		got := []byte("xxxxxx")
		for _, x := range p.Steps[0].Touches {
			got[6-x.String] = byte('0' + x.Fret)
		}
		if string(got) != shape {
			t.Errorf("%s: %s, not %s", name, got, shape)
		}
	}
	for chord, want := range map[string]string{
		"E2 B2 E3 G#3 B3 E4": "6/0.0 5/2.2 4/2.3 3/1.1 2/0.0 1/0.0",
		"C3 E3 G3 C4 E4":     "5/3.3 4/2.2 3/0.0 2/1.1 1/0.0",
		"D3 A3 D4 F#4":       "4/0.0 3/2.1 2/3.3 1/2.2",
		"F2 C3 F3 A3 C4 F4":  "6/1.1 5/3.3 4/3.4 3/2.2 2/1.1 1/1.1", // the first finger lies across
	} {
		if got := tab(onStrings(t, "Guitar", 0.5, chord), true); got != want {
			t.Errorf("%s: %s, not %s", chord, got, want)
		}
	}
}

func TestMelodies(t *testing.T) {
	for _, x := range []struct{ name, notes, want string }{
		{"Guitar", "C3 D3 E3 F3 G3 A3 B3 C4", "5/3.3 4/0.0 4/2.2 4/3.3 3/0.0 3/2.2 2/0.0 2/1.1"},
		{"Violin", "G3 A3 B3 C4 D4 E4 F4 G4", "4/0.0 4/2.1 4/4.2 4/5.3 3/0.0 3/2.1 3/3.2 3/5.3"},
		{"Cello", "C2 D2 E2 F2 G2", "4/0.0 4/2.1 4/4.3 4/5.4 3/0.0"},
		{"Contrabass", "E1 F#1 G1 A1 B1 C2", "4/0.0 4/2.1 4/3.2 3/0.0 3/2.1 3/3.2"},
		// The fourth string of a ukulele is higher than the third.
		{"Ukulele", "C4 D4 E4 F4 G4 A4 B4 C5", "3/0.0 3/2.2 2/0.0 2/1.1 4/0.0 1/0.0 1/2.2 1/3.3"},
	} {
		if got := tab(onStrings(t, x.name, 0.125, strings.Fields(x.notes)...), true); got != x.want {
			t.Errorf("%s: %s, not %s", x.name, got, x.want)
		}
	}
	if got := tab(onStrings(t, "Ukulele", 0.5, "C4 E4 G4 C5"), false); got != "3/0 2/0 4/0 1/3" {
		t.Errorf("C on a ukulele: %s", got)
	}
}

// What the composer wrote stays, and a plucked chord is held as one.
func TestWrittenStrings(t *testing.T) {
	text, err := os.ReadFile("../../examples/10-guitar-fingers.muse")
	if err != nil {
		t.Fatal(err)
	}
	p := part(t, string(text), "guitarClassic")
	if len(p.Steps) != 24 {
		t.Fatal(len(p.Steps))
	}
	for i, s := range p.Steps {
		want := []string{"5/0", "3/2", "2/2", "1/0", "2/2", "3/2"}[i%6]
		if i >= 12 {
			want = []string{"4/0", "3/2", "2/3", "1/2", "2/3", "3/2"}[i%6]
		}
		if x := s.Touches[0]; fmt.Sprintf("%d/%d", x.String, x.Fret) != want || !x.Known {
			t.Errorf("step %d: %+v, not %s", i, x, want)
		}
	}
	two, three := p.Steps[2].Touches[0], p.Steps[1].Touches[0]
	if two.Finger == three.Finger {
		t.Error("one finger cannot hold two strings of A without lying down")
	}
	for i := 12; i < 24; i++ { // the same three fingers hold D all the time
		if x := p.Steps[i].Touches[0]; x.Finger != []int{0, 1, 3, 2, 3, 1}[i%6] {
			t.Errorf("step %d: %+v", i, x)
		}
	}

	p = steps(0.25, "E4", "E4")
	p.Steps[0].Touches[0].String = 3 // possible at fret 9
	p.Steps[1].Touches[0].String = 9 // there is none
	p.strings(instrument.Built["Guitar"])
	if x := p.Steps[0].Touches[0]; x.String != 3 || x.Fret != 9 {
		t.Errorf("%+v", x)
	}
	if x := p.Steps[1].Touches[0]; x.String < 1 || x.String > 6 || !x.Known {
		t.Errorf("%+v", x)
	}
}

func TestImpossible(t *testing.T) {
	p := onStrings(t, "Guitar", 0.5, "C2 C3 E3", "E2 F2 F#2", "C8")
	first := p.Steps[0].Touches
	if first[0].String != 0 || first[0].Known || !first[1].Known || !first[2].Known {
		t.Errorf("%+v", first)
	}
	if x := p.Steps[2].Touches[0]; x.Known || x.String != 0 {
		t.Errorf("%+v", x)
	}
	// The bow cannot skip a string, but the fingers of the right hand can.
	p = steps(0.5, "G3 B5")
	p.strings(instrument.Built["Violin"])
	if a := p.Steps[0].Touches; a[0].Known && a[1].Known && a[0].String-a[1].String != 1 {
		t.Errorf("%+v", a)
	}
	p = steps(0.5, "G3 B5")
	for i := range p.Steps[0].Touches {
		p.Steps[0].Touches[i].Marks = []string{"pizzicato"}
	}
	p.strings(instrument.Built["Violin"])
	if got := tab(p, false); got != "4/0 1/7" {
		t.Error(got)
	}
}

// A bass note that still sounds keeps its string.
func TestRinging(t *testing.T) {
	p := steps(0.25, "G2", "D3", "G3", "B3")
	p.Steps[0].Touches[0].Length = 1
	p.strings(instrument.Built["Guitar"])
	if got := tab(p, false); got != "6/3 4/0 3/0 2/0" {
		t.Error(got)
	}
	p = steps(0.25, "A2", "B2")
	p.Steps[0].Touches[0].Length = 1
	p.strings(instrument.Built["Guitar"])
	if p.Steps[0].Touches[0].String == p.Steps[1].Touches[0].String {
		t.Error(tab(p, false))
	}
}

// The length counts for each note: a short bass does not stop the string for the next one.
func TestLengthOfEachNote(t *testing.T) {
	p := steps(0.25, "A2 E4", "B2")
	p.Steps[0].Length = 1
	p.Steps[0].Touches[1].Length = 1
	p.strings(instrument.Built["Guitar"])
	if got := tab(p, false); got != "5/0 1/0 5/2" {
		t.Error(got)
	}
}

func stringed() (out []*instrument.Instrument) {
	for _, i := range instrument.Built {
		if len(i.Open) > 0 {
			out = append(out, i)
		}
	}
	slices.SortFunc(out, func(a, b *instrument.Instrument) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func TestWholeRange(t *testing.T) {
	for _, inst := range stringed() {
		low, _, _ := theory.ParsePitch(inst.Low)
		high, _, _ := theory.ParsePitch(inst.High)
		for _, alone := range []bool{true, false} {
			p := &Part{}
			for key := low.MIDI(); key <= high.MIDI(); key++ {
				s := Step{At: float64(key), Seconds: float64(key), Length: 1, Touches: []Touch{{Key: key}}}
				p.Steps = append(p.Steps, s)
				if alone {
					one := &Part{Steps: []Step{s}}
					one.strings(inst)
					p.Steps[len(p.Steps)-1] = one.Steps[0]
				}
			}
			if !alone {
				p.strings(inst)
			}
			obeys(t, p, inst)
			for _, s := range p.Steps {
				if x := s.Touches[0]; !x.Known {
					t.Errorf("%s: %+v", inst.Name, x)
				}
			}
		}
	}
}

// random makes a part with up to most notes in a step.
func random(r *rand.Rand, count, most, low, high int) *Part {
	p := &Part{}
	at := 0.0
	for count > 0 {
		s := Step{At: at, Seconds: at * 2, Length: float64(1+r.IntN(8)) / 16}
		for range min(1+r.IntN(most), count) {
			x := Touch{Key: low + r.IntN(high-low+1)}
			x.Length = s.Length
			if r.IntN(6) == 0 {
				x.String = r.IntN(8)
			}
			s.Touches = append(s.Touches, x)
			count--
		}
		slices.SortFunc(s.Touches, func(a, b Touch) int { return a.Key - b.Key })
		p.Steps = append(p.Steps, s)
		at += float64(1+r.IntN(4)) / 16
	}
	return p
}

func TestRandomStrings(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, inst := range stringed() {
		open := openKeys(inst.Open)
		for round := range 30 {
			p := random(r, 100, 1+round%8, slices.Min(open)-3, slices.Max(open)+30)
			before := make([][]Touch, len(p.Steps))
			for i, s := range p.Steps {
				before[i] = slices.Clone(s.Touches)
			}
			p.strings(inst)
			obeys(t, p, inst)
			for i, s := range p.Steps {
				if x := before[i][0]; len(before[i]) == 1 && x.String > 0 && newNeck(inst).has(x.Key, len(open)-x.String) && s.Touches[0].String != x.String {
					t.Fatalf("%s: %+v became %+v", inst.Name, x, s.Touches[0])
				}
			}
		}
	}
}

func TestStringsAreQuick(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	many := &instrument.Instrument{Name: "Many", Kind: instrument.Fretted, Frets: 24}
	for i := range 20 {
		many.Open = append(many.Open, []string{"C3", "D3", "E3", "G3", "A3"}[i%5])
	}
	bowed := *many
	bowed.Kind, bowed.Frets = instrument.Bowed, 0
	for _, inst := range []*instrument.Instrument{instrument.Built["Guitar"], instrument.Built["Violin"], many, &bowed} {
		for _, most := range []int{1, 4, 20} {
			open := openKeys(inst.Open)
			p := random(r, 10_000, most, slices.Min(open), slices.Max(open)+15)
			from := time.Now()
			p.strings(inst)
			took := time.Since(from)
			t.Logf("%s with up to %d notes: %v", inst.Name, most, took)
			if took > 5*time.Second { // a slow computer may be busy with other tests
				t.Errorf("%s with up to %d notes: %v", inst.Name, most, took)
			}
			obeys(t, p, inst)
		}
	}
}
