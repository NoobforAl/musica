package perform

import (
	"fmt"
	"math"
	"testing"

	"musicalang/internal/diag"
	"musicalang/internal/ir"
	"musicalang/internal/plan"
	"musicalang/internal/sema"
	"musicalang/internal/source"
	"musicalang/internal/syntax"
	"musicalang/internal/timing"
)

const second = timing.PerSecond

// mixed compiles a text in which sound files last 10 seconds, and performs main or its piece.
func mixed(t *testing.T, text string) *plan.Plan {
	t.Helper()
	diags := &diag.List{}
	m := sema.Compile(syntax.Parse(source.New("song.muse", text), diags), func(string) (string, error) { return "10.000", nil }, diags)
	if diags.Errors() > 0 {
		t.Fatal(diags.Sorted()[0].Message)
	}
	var p *plan.Plan
	var err error
	if m.Main != nil {
		p, err = Main(m.Main, "")
	} else {
		p, err = Piece(m.Pieces[0])
	}
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// song has measures of 2 seconds.
func song(settings string) string {
	text := "use Violin as vi { volume 80%  pan right 20%  bass down 50%  even 50%  room church 50% }\nuse Cello as vc\ncomposition Song {\ntempo 120\n" + settings + "\n"
	for i := 1; i <= 6; i++ {
		text += fmt.Sprintf("measure %d { vi. C5 whole\nvc. C3 whole }\n", i)
	}
	return text + "}\n"
}

// volumeAt is the volume of a track at a time in seconds, without its usual gain.
func volumeAt(t plan.Track, at float64) float64 {
	v := 1.0
	for _, f := range t.Fades {
		v *= plan.Value(f, timing.Flicks(at*second), 1)
	}
	return v
}

func TestChanges(t *testing.T) {
	for _, c := range []struct {
		settings string
		at       []float64 // seconds
		vi, vc   []float64
	}{
		{"", []float64{0, 11}, []float64{0.8, 0.8}, []float64{1, 1}},
		{"at measure 3 vi. volume 40%", []float64{3.9, 4.1, 11}, []float64{0.8, 0.4, 0.4}, []float64{1, 1, 1}},
		{"at measure 3 to 4 vi. volume 40%", []float64{3.9, 4.1, 7.9, 8.1}, []float64{0.8, 0.4, 0.4, 0.8}, []float64{1, 1, 1, 1}},
		{"at measure 2 to 5 vc. volume 100% to 20%", []float64{1, 2, 6, 10, 11}, []float64{0.8, 0.8, 0.8, 0.8, 0.8}, []float64{1, 1, 0.6, 0.2, 0.2}},
		{"volume 50%\nat measure 2 vi. volume 100%", []float64{0, 3}, []float64{0.4, 0.5}, []float64{0.5, 0.5}},
		{"at measure 2 volume 100% to 0%", []float64{1, 3, 5}, []float64{0.8, 0.4, 0}, []float64{1, 0.5, 0}},
		{"fade in 2 seconds\nfade out 4 seconds", []float64{0, 1, 5, 10, 12}, []float64{0, 0.4, 0.8, 0.4, 0}, []float64{0, 0.5, 1, 0.5, 0}},
	} {
		p := mixed(t, song(c.settings))
		for i, at := range c.at {
			a, b := p.Tracks[0], p.Tracks[1]
			if a.Name != "vi" { // the first one that is written comes first
				a, b = b, a
			}
			vi, vc := a.Gain*volumeAt(a, at), b.Gain*volumeAt(b, at)
			if math.Abs(vi-c.vi[i]) > 1e-3 || math.Abs(vc-c.vc[i]) > 1e-3 {
				t.Errorf("%s: at %v seconds %.3f and %.3f, not %v and %v", c.settings, at, vi, vc, c.vi[i], c.vc[i])
			}
		}
	}
}

func TestMovingSide(t *testing.T) {
	x := mixed(t, song("at measure 2 to 3 vi. pan left 100% to right 100%")).Tracks[0]
	for at, want := range map[float64]float64{1: 0.2, 2.1: -0.95, 4: 0, 6: 1, 11: 1} {
		if got := x.Pan + plan.Value(x.Pans, timing.Flicks(at*second), 0); math.Abs(got-want) > 0.01 {
			t.Errorf("at %v: %v, not %v", at, got, want)
		}
	}
}

// A repeat plays the changes of its measures again.
func TestChangesInRepeats(t *testing.T) {
	p := mixed(t, "use Violin as vi\ncomposition Song {\ntempo 120\nrepeat 2 {\nmeasure 1 { vi. C5 whole }\nvi. volume 50%\nmeasure 2 { vi. C5 whole }\n}\n}\n")
	for at, want := range map[float64]float64{1: 1, 3: 0.5, 5: 1, 7: 0.5} {
		if got := volumeAt(p.Tracks[0], at); got != want {
			t.Errorf("at %v: %v, not %v", at, got, want)
		}
	}
}

func TestSoundOfPlayers(t *testing.T) {
	x := mixed(t, song("")).Tracks
	if v := x[0]; v.Bass != -6 || v.Even != 0.5 || v.Echo != 0.5 || v.RoomName != "church" {
		t.Errorf("%+v", v)
	}
	if v := x[1]; v.Bass != 0 || v.Even != 0 || v.Echo != 1 || v.RoomName != "" {
		t.Errorf("%+v", v)
	}
	// play adds to each player, and a player's own room stays.
	x = mixed(t, song("room small")+"main { play Song { bass up 25%  even 50%  room hall 50% } }").Tracks
	if v := x[0]; v.Bass != -3 || v.Even != 0.75 || v.Echo != 0.25 || v.RoomName != "church" {
		t.Errorf("%+v", v)
	}
	if v := x[1]; v.Bass != 3 || v.Even != 0.5 || v.Echo != 0.5 || v.RoomName != "hall" {
		t.Errorf("%+v", v)
	}
	if p := mixed(t, song("room small")+"main { play Song }"); p.Tracks[1].RoomName != "small" || p.RoomName != "" {
		t.Error("a piece lost its room")
	}
	if p := mixed(t, song("room small")+"main { room church\nplay Song }"); p.Tracks[1].RoomName != "" || p.RoomName != "church" {
		t.Error("main has no room")
	}
}

func TestClips(t *testing.T) {
	// The file is first, but the tempo comes from the piece.
	p := mixed(t, song("")+`main {
    play "sounds/rain.wav" { volume 50%  for 25 seconds cut  fade out 5 seconds }
    play Song { after "sounds/rain.wav" }
    play "end.mp3" { start 30 seconds  room 100% }
    fade out 2 seconds
}`)
	want := []plan.Clip{{Start: 0, Length: 10 * second}, {Start: 10 * second, Length: 10 * second}, {Start: 20 * second, Length: 5 * second}, {Start: 30 * second, Length: 10 * second, Track: 3}}
	if fmt.Sprint(p.Clips) != fmt.Sprint(want) {
		t.Error(p.Clips)
	}
	rain, last := p.Tracks[0], p.Tracks[3]
	if rain.File != "sounds/rain.wav" || rain.Name != "rain" || math.Abs(rain.Gain*p.Gain-0.5) > 1e-9 || rain.Echo != 0 || last.Echo != 1 {
		t.Errorf("%+v\n%+v", rain, last)
	}
	if volumeAt(rain, 22.5) != 0.5 || volumeAt(last, 39) != 0.5 || p.Length != 40*second {
		t.Error(volumeAt(rain, 22.5), volumeAt(last, 39), p.Length)
	}
	if p.Notes[0].Start != 25*second || p.Notes[2].Start != 27*second || len(p.Free) > 0 {
		t.Error(p.Notes[0].Start, p.Notes[2].Start, p.Free)
	}
	if fmt.Sprint(ir.Rooms) != "[none small hall church]" || len(plan.Rooms) != len(ir.Rooms) {
		t.Error("the language and the engine know different rooms")
	}
}
