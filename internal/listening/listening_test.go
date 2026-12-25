package listening

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"math/cmplx"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"musicalang/internal/plan"
	"musicalang/internal/source"
	"musicalang/internal/timing"
)

const rate = 32_000

// wave is a made-up player: a sound for each side, at a time in seconds.
type wave func(t float64) (left, right float64)

func tone(level float64, hz ...float64) wave {
	return func(t float64) (float64, float64) {
		x := 0.0
		for i, f := range hz {
			x += level * math.Sin(2*math.Pi*f*t+float64(i))
		}
		return x, x
	}
}

func file(w wave, seconds float64) []byte {
	n := int(seconds * rate)
	var b bytes.Buffer
	b.WriteString("RIFF----WAVEfmt ")
	put := func(x any) { _ = binary.Write(&b, binary.LittleEndian, x) }
	put(uint32(16))
	put([]uint16{3, 2})
	put([]uint32{rate, rate * 8})
	put([]uint16{8, 32})
	b.WriteString("data")
	put(uint32(n * 8))
	for i := range n {
		l, r := w(float64(i) / rate)
		put([]float32{float32(l), float32(r)})
	}
	return b.Bytes()
}

// listen checks players who all play for 8 measures of one second each. Every player has a note
// in every measure. The keys are different, unless two players have the same name for a tone.
func listen(t *testing.T, change func(*Input), players ...any) *Report {
	t.Helper()
	const seconds = 8
	p := &plan.Plan{Title: "Song", Length: seconds * timing.PerSecond}
	level := -20.0
	in := Input{Plan: p, Loudness: &level}
	for i := range seconds {
		p.Measures = append(p.Measures, plan.Measure{Number: i + 1, Start: timing.Flicks(i) * timing.PerSecond})
	}
	for i := 0; i < len(players); i += 2 {
		name := players[i].(string)
		p.Tracks = append(p.Tracks, plan.Track{Name: name})
		in.Players = append(in.Players, Player{name, bytes.NewReader(file(players[i+1].(wave), seconds))})
	}
	for m := range seconds {
		for i := range p.Tracks {
			p.Notes = append(p.Notes, plan.Note{Start: timing.Flicks(m) * timing.PerSecond, Length: timing.PerSecond, Track: i, Key: 60 + i, File: "song.muse", Line: 10*m + i, Span: source.Span{Start: 1, End: 2}})
		}
	}
	if change != nil {
		change(&in)
	}
	r, err := Check(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func codes(r *Report) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Code)
	}
	return strings.Join(out, " ")
}

func between(from, to float64, w wave) wave {
	return func(t float64) (float64, float64) {
		if t < from || t >= to {
			return 0, 0
		}
		return w(t)
	}
}

func TestSounds(t *testing.T) {
	flute, trumpets := tone(0.004, 800, 1600), tone(0.2, 780, 850, 1500, 1650)
	left := func(w wave) wave {
		return func(t float64) (float64, float64) { l, r := w(t); return l, 0.3 * r }
	}
	opposed := func(w wave) wave {
		return func(t float64) (float64, float64) { l, r := w(t); return l, -r }
	}
	for name, c := range map[string]struct {
		players []any
		want    string
		message string
	}{
		"far apart":          {[]any{"low", tone(0.1, 440), "high", tone(0.1, 3000)}, "", ""},
		"soft, but apart":    {[]any{"low", tone(0.2, 440), "high", tone(0.01, 5000)}, "", ""},
		"covered":            {[]any{"flute", flute, "trumpets", trumpets}, "S102", "flute can hardly be heard. Most of all, trumpets covers it."},
		"covered by the one": {[]any{"flute", flute, "bells", tone(0.05, 6000), "trumpets", trumpets}, "S102", "trumpets covers it"},
		"muddy":              {[]any{"cello", tone(0.1, 130, 260), "bass", tone(0.1, 165, 220), "piano", tone(0.1, 196, 247)}, "S103", "cello, bass and piano"},
		"one low player":     {[]any{"cello", tone(0.1, 130, 260), "flute", tone(0.02, 900)}, "", ""},
		"left":               {[]any{"a", left(tone(0.1, 440)), "b", left(tone(0.1, 3000))}, "S104", "The left side is louder"},
		"alone on the left":  {[]any{"a", left(tone(0.1, 440))}, "", ""},
		"opposite":           {[]any{"pad", opposed(tone(0.1, 440)), "b", tone(0.1, 3000)}, "S105", "pad gets much softer"},
	} {
		r := listen(t, nil, c.players...)
		if codes(r) != c.want {
			t.Errorf("%s: %q, not %q", name, codes(r), c.want)
		} else if c.want != "" && !strings.Contains(r.Findings[0].Message, c.message) {
			t.Errorf("%s: %s", name, r.Findings[0].Message)
		}
	}
}

func TestPlaces(t *testing.T) {
	quietThen := func(t float64) (float64, float64) {
		if t >= 3 && t < 6 {
			return tone(0.3, 780, 850, 1500, 1650)(t)
		}
		return tone(0.3, 6000)(t)
	}
	flute := tone(0.004, 800, 1600)
	r := listen(t, nil, "flute", flute, "trumpets", wave(quietThen))
	if codes(r) != "S102" {
		t.Fatal(codes(r))
	}
	if p := r.Findings[0].Place; p.Measure != 4 || p.To != 6 || p.Player != "flute" || p.Origin.Line != 30 {
		t.Errorf("%+v", p)
	}
	if r.Players[0].Clear < 0.5 || r.Players[0].Clear > 0.75 {
		t.Error("clear for 5 of 8 seconds:", r.Players[0])
	}
	// One second is too short to mention.
	short := func(t float64) (float64, float64) {
		if t >= 3 && t < 4 {
			return tone(0.3, 780, 850, 1500, 1650)(t)
		}
		return tone(0.3, 6000)(t)
	}
	if r := listen(t, nil, "flute", flute, "trumpets", wave(short)); codes(r) != "" {
		t.Error(codes(r))
	}
	accepted := func(in *Input) {
		in.Accepted = func(code string, at timing.Flicks) bool { return code == "S102" && at == 3*timing.PerSecond }
	}
	if r := listen(t, accepted, "flute", flute, "trumpets", wave(quietThen)); codes(r) != "" {
		t.Error("accepted, but", codes(r))
	}
	// Someone who plays the same notes at the same time doubles the other.
	same := func(in *Input) {
		for i := range in.Plan.Notes {
			in.Plan.Notes[i].Key = 60 + 12*(i%2)
		}
	}
	if r := listen(t, same, "flute", flute, "trumpets", wave(quietThen)); codes(r) != "" {
		t.Error("doubled, but", codes(r))
	}
	// Without notes there is nothing to cover.
	rests := func(in *Input) {
		in.Plan.Notes = slices.DeleteFunc(in.Plan.Notes, func(n plan.Note) bool { return n.Track == 0 })
	}
	if r := listen(t, rests, "flute", flute, "trumpets", wave(quietThen)); codes(r) != "" {
		t.Error("silent, but", codes(r))
	}
	// One side for some time, while the whole is even.
	side := func(l, r float64) wave {
		return func(t float64) (float64, float64) { x, _ := tone(0.1, 440)(t); return l * x, r * x }
	}
	a, b := between(0, 4, side(1, 0.1)), between(4, 8, side(0.1, 1))
	if r := listen(t, nil, "a", wave(func(t float64) (float64, float64) {
		l, r := a(t)
		p, q := b(t)
		return l + p, r + q
	}), "b", tone(0.001, 3000)); codes(r) != "" || math.Abs(r.Side) > 0.1 {
		t.Error("four seconds on each side are fine:", codes(r), r.Side)
	}
}

func TestLevel(t *testing.T) {
	level := func(loudness, held float64) func(*Input) {
		return func(in *Input) { in.Loudness, in.Held, in.Loudest = &loudness, held, 2*timing.PerSecond }
	}
	for _, c := range []struct {
		loudness, held float64
		want           string
	}{{-20, 0, ""}, {-14, 2.9, ""}, {-12, 5, "turned down by 5 dB"}, {-8, 0, "very loud"}, {-33, 0, "very quiet"}} {
		r := listen(t, level(c.loudness, c.held), "a", tone(0.1, 440))
		if c.want == "" && codes(r) != "" || c.want != "" && (codes(r) != "S101" || !strings.Contains(r.Findings[0].Message, c.want)) {
			t.Error(c, codes(r))
		}
		if c.held > 3 && r.Findings[0].Place.Measure != 3 {
			t.Error(r.Findings[0].Place)
		}
	}
	silent := listen(t, func(in *Input) { in.Loudness = nil }, "a", tone(0, 440))
	if len(silent.Findings) != 0 || silent.Loudness != nil {
		t.Error(silent)
	}
}

func TestStrangeFiles(t *testing.T) {
	good := file(tone(0.1, 440), 1)
	p := &plan.Plan{Length: timing.PerSecond, Tracks: []plan.Track{{Name: "a"}}, Measures: []plan.Measure{{Number: 1}}}
	level := -20.0
	check := func(b []byte) error {
		_, err := Check(context.Background(), Input{Plan: p, Loudness: &level, Players: []Player{{"a", bytes.NewReader(b)}}})
		return err
	}
	changed := func(at int, b byte) []byte { x := slices.Clone(good); x[at] = b; return x }
	for name, b := range map[string][]byte{"empty": nil, "cut": good[:30], "one channel": changed(22, 1), "integers": changed(20, 1), "16 bits": changed(34, 16), "no rate": changed(25, 0), "a long head": changed(17, 200)} {
		if err := check(b); !errors.Is(err, ErrSound) {
			t.Error(name, err)
		}
	}
	if err := check(good[:len(good)/2+3]); err != nil {
		t.Error("the end is missing:", err)
	}
	broken := slices.Clone(good)
	binary.LittleEndian.PutUint32(broken[400:], math.Float32bits(float32(math.NaN())))
	if err := check(broken); err != nil {
		t.Error(err)
	}
	stop, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Check(stop, Input{Plan: p, Loudness: &level, Players: []Player{{"a", bytes.NewReader(good)}}}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

// The fast way gives the same as the definition.
func TestFourier(t *testing.T) {
	const n = 64
	r := rand.New(rand.NewPCG(1, 2))
	x, want := make([]complex128, n), make([]complex128, n)
	for i := range x {
		x[i] = complex(r.Float64()-0.5, r.Float64()-0.5)
	}
	for k := range want {
		for i, v := range x {
			want[k] += v * cmplx.Exp(complex(0, -2*math.Pi*float64(i*k)/n))
		}
	}
	newFourier(n).run(x)
	for k := range want {
		if cmplx.Abs(x[k]-want[k]) > 1e-9 {
			t.Fatal(k, x[k], want[k])
		}
	}
}

func BenchmarkCheck(b *testing.B) {
	r := rand.New(rand.NewPCG(1, 2))
	sound := file(func(float64) (float64, float64) { return r.Float64() - 0.5, r.Float64() - 0.5 }, 60)
	p := &plan.Plan{Length: 60 * timing.PerSecond, Measures: []plan.Measure{{Number: 1}}}
	level := -20.0
	for b.Loop() {
		in := Input{Plan: p, Loudness: &level}
		for i := range 10 {
			in.Players = append(in.Players, Player{string(rune('a' + i)), bytes.NewReader(sound)})
		}
		if _, err := Check(context.Background(), in); err != nil {
			b.Fatal(err)
		}
	}
}
