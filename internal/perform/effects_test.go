package perform

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

func musicOf(t *testing.T, text string) *ir.Music {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New("song.muse", text), diags), nil, diags)
	if diags.Errors() > 0 {
		t.Fatalf("%s\n%+v", text, diags.Sorted()[0])
	}
	return m
}

const withEffects = `use Violin as vi {
    volume 50%  pan left 30%  room church 50%  bass up 50%
    effects { highpass 80 Hz  delay eighth. 35% feedback 40% }
}
use Piano as pf { volume 80%  pan right 20% }
composition Song {
    tempo 120
    at measure 2 tempo 60
    measure 1 { vi. A4 whole  pf. C4 whole }
    measure 2 { vi. A4 whole  pf. C4 whole }
}
`

func TestPlayerEffects(t *testing.T) {
	text := strings.ReplaceAll(withEffects, "{ vi. A4 whole  pf. C4 whole }", "{\n vi. A4 whole\n pf. C4 whole\n}")
	m := musicOf(t, text)
	p, err := Piece(m.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Buses) != 1 || len(p.Tracks) != 2 || p.Tracks[0].Bus != 1 || p.Tracks[1].Bus != 0 {
		t.Fatalf("%+v", p)
	}
	b, v := p.Buses[0], p.Tracks[0]
	if v.Gain != 1 || v.Pan != 0 || v.Echo != 0 || v.Bass != 0 || b.Gain != 0.5 || b.Pan != -0.3 || b.Echo != 0.5 || b.RoomName != "church" || b.Bass != 6 {
		t.Errorf("track %+v\nbus %+v", v, b)
	}
	got, _ := json.Marshal(b.Effects[0])
	if string(got) != `{"kind":"highpass","values":{"hertz":80,"sharp":0}}` {
		t.Errorf("%s", got)
	}
	// Three sixteenths are 0.375 seconds at 120, and 0.75 seconds at 60. The time changes at once.
	at := b.Effects[1].Changes["seconds"]
	if len(at) != 3 || at[0].Value != 0.375 || at[1] != (plan.Point{At: 2*timing.PerSecond - 1, Value: 0.375}) || at[2] != (plan.Point{At: 2 * timing.PerSecond, Value: 0.75}) {
		t.Errorf("%+v", at)
	}
	// For MIDI, which knows no buses, it is still the same player.
	if w := p.Whole(v); w.Gain != 0.5 || w.Pan != -0.3 {
		t.Errorf("%+v", w)
	}
}

func TestEffectsInMain(t *testing.T) {
	text := strings.ReplaceAll(withEffects, "{ vi. A4 whole  pf. C4 whole }", "{\n vi. A4 whole\n pf. C4 whole\n}")
	m := musicOf(t, text+`main {
    effects { lowpass 9 kHz  delay quarter 20% }
    play Song { volume 60%  pan right 10%  fade in 1 seconds  effects { chorus 30% } }
    play Song { after Song }
}
`)
	p, err := Main(m.Main, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Buses) != 3 || len(p.Effects) != 2 || len(p.Tracks) != 4 {
		t.Fatalf("%+v", p.Buses)
	}
	vi, song, again := p.Buses[0], p.Buses[1], p.Buses[2]
	if vi.Bus != 2 || p.Tracks[1].Bus != 2 || song.Bus != 0 || again.Bus != 0 || p.Tracks[2].Bus != 3 || p.Tracks[3].Bus != 0 {
		t.Errorf("%+v", p.Buses)
	}
	// The volume and the fade of the piece come after its effects.
	if song.Gain != 0.6 || len(song.Fades) != 1 || song.Echo != 0 || vi.Gain != 0.5 || len(vi.Fades) != 0 || math.Abs(vi.Pan+0.2) > 1e-9 || song.Name != "Song" {
		t.Errorf("%+v\n%+v", vi, song)
	}
	if again.Gain != 0.5 || again.Name != "Song, vi" || p.Heard(p.Tracks[0]) != "Song" || p.Heard(p.Tracks[2]) != "Song, vi" {
		t.Errorf("%+v", again)
	}
}

func TestDelayThatIsTooLong(t *testing.T) {
	m := musicOf(t, "use Flute as fl { effects { delay whole } }\ncomposition Song {\n    tempo 40\n    measure 1 { fl. C5 whole }\n}\n")
	if _, err := Piece(m.Pieces[0]); err == nil || !strings.Contains(err.Error(), "longer than 4 seconds") {
		t.Error(err)
	}
}

func TestChangesOfSound(t *testing.T) {
	const text = `use Violin as vi {
    bass up 50%
    effects { lowpass 250 Hz sharp 20% as sweep  lowpass 8000 Hz  delay eighth 40%  boost 1000 Hz 3 dB }
}
composition Song {
    tempo 120
    at measure 2 to 3 vi. sweep 250 Hz to 4000 Hz
    at measure 2 vi. delay feedback 30%
    at measure 3 to 3 vi. boost -6 dB
    at measure 1 to 2 vi. bass up 50% to down 50%
    at measure 3 vi. room 200%
    measure 1 { vi. A4 whole }
    measure 2 { vi. A4 whole }
    measure 3 { vi. A4 whole }
    measure 4 { vi. A4 whole }
}
main { play Song { bass up 25%  room 50% } }
`
	m := musicOf(t, text)
	alone, err := Piece(m.Pieces[0])
	if err != nil {
		t.Fatal(err)
	}
	const s = timing.PerSecond
	show := func(points []plan.Point) string {
		out := ""
		for _, p := range points {
			out += fmt.Sprintf(" %.2f:%.4g", float64(p.At)/float64(s), p.Value)
		}
		return strings.TrimSpace(out)
	}
	b := alone.Buses[0]
	for _, c := range []struct{ got, want string }{
		{show(b.Effects[0].Changes["hertz"]), "0.00:250 2.00:250 4.00:1000 4.00:1000 6.00:4000 8.00:4000"}, // two octaves in each measure
		{show(b.Effects[2].Changes["feedback"]), "0.00:0 2.00:0 2.02:0.3 8.00:0.3"},
		{show(b.Effects[3].Changes["decibels"]), "0.00:3 4.00:3 4.02:-6 6.00:-6 6.02:3 8.00:3"},
		{show(b.Changes["bass"]), "0.00:6 2.00:0 2.00:0 4.00:-6 8.00:-6"},
		{show(b.Changes["echo"]), "0.00:1 4.00:1 4.02:2 8.00:2"},
		{fmt.Sprint(len(b.Effects[1].Changes)), "0"},
	} {
		if c.got != c.want {
			t.Errorf("got  %s\nwant %s", c.got, c.want)
		}
	}
	all, err := Main(m.Main, "x")
	if err != nil {
		t.Fatal(err)
	}
	if got := show(all.Buses[0].Changes["bass"]); got != "0.00:9 2.00:3 2.00:3 4.00:-3 8.00:-3" {
		t.Error(got)
	}
	if got := show(all.Buses[0].Changes["echo"]); got != "0.00:0.5 4.00:0.5 4.02:1 8.00:1" {
		t.Error(got)
	}
}
