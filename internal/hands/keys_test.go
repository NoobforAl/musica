package hands

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// onKeys plays steps on a piano and writes the fingers of each hand.
func onKeys(t *testing.T, length float64, all ...string) (left, right string) {
	t.Helper()
	p := steps(length, all...)
	p.keys("Piano")
	reachable(t, p)
	for _, s := range p.Steps {
		for _, x := range s.Touches {
			if x.Hand == "left" {
				left += strconv.Itoa(x.Finger)
			} else {
				right += strconv.Itoa(x.Finger)
			}
		}
	}
	return left, right
}

// reachable checks what must be true of any part.
func reachable(t *testing.T, p *Part) {
	t.Helper()
	lines := slices.ContainsFunc(p.Steps, func(s Step) bool {
		return slices.ContainsFunc(s.Touches, func(x Touch) bool { return x.Voice > 0 })
	})
	for i, s := range p.Steps {
		hands := map[string]map[int]int{"left": {}, "right": {}} // the key of each finger
		for _, x := range s.Touches {
			if hands[x.Hand] == nil || x.Known != (x.Finger > 0) || x.Finger > 5 {
				t.Fatalf("step %d: %+v", i, x)
			}
			if !x.Known {
				continue
			}
			if key, ok := hands[x.Hand][x.Finger]; ok && key != x.Key {
				t.Fatalf("step %d: finger %d has two keys", i, x.Finger)
			}
			hands[x.Hand][x.Finger] = x.Key
			for f, key := range hands[x.Hand] {
				if d := x.Key - key; max(d, -d) > widest || f != x.Finger && (d > 0) != ((x.Finger > f) == (x.Hand == "right")) {
					t.Fatalf("step %d: the %s hand cannot hold %v", i, x.Hand, hands[x.Hand])
				}
			}
		}
		for _, l := range hands["left"] {
			for _, r := range hands["right"] {
				if l == r || l > r && !lines { // only the composer's lines may cross
					t.Fatalf("step %d: the hands cross", i)
				}
			}
		}
		if len(hands["left"])+len(hands["right"]) == 0 {
			t.Fatalf("step %d: nothing can be played", i)
		}
	}
}

func TestScales(t *testing.T) {
	up := strings.Fields("C4 D4 E4 F4 G4 A4 B4 C5")
	if left, right := onKeys(t, 0.125, up...); left != "" || right != "12312345" {
		t.Errorf("left %q, right %q", left, right)
	}
	down := slices.Clone(up)
	slices.Reverse(down)
	if _, right := onKeys(t, 0.125, down...); right != "54321321" {
		t.Errorf("right %q", right)
	}
	two := strings.Fields("C4 D4 E4 F4 G4 A4 B4 C5 D5 E5 F5 G5 A5 B5 C6")
	if _, right := onKeys(t, 0.125, two...); right != "123123412312345" {
		t.Errorf("right %q", right)
	}
	low := strings.Fields("C2 D2 E2 F2 G2 A2 B2 C3")
	if left, right := onKeys(t, 0.125, low...); left != "54321321" || right != "" {
		t.Errorf("left %q, right %q", left, right)
	}
}

func TestTwoHands(t *testing.T) {
	// A bass with a melody above it, and the usual fingers of a triad.
	if left, right := onKeys(t, 0.5, "C3 E4 G4 C5", "F2 F3 A4 C5 F5"); len(left) != 3 || len(right) != 6 {
		t.Errorf("left %q, right %q", left, right)
	}
	if left, right := onKeys(t, 0.5, "C4 E4 G4"); left != "" || right != "135" {
		t.Errorf("left %q, right %q", left, right)
	}
	if left, right := onKeys(t, 0.5, "C3 E3 G3"); left != "531" || right != "" {
		t.Errorf("left %q, right %q", left, right)
	}
	// Three octaves are played by nobody.
	p := steps(1, "C2 C3 C4 C5 C6")
	p.keys("Piano")
	reachable(t, p)
	if s := p.Steps[0].Touches; !s[0].Known || s[2].Known || !s[4].Known {
		t.Errorf("%+v", s)
	}
}

// The low line of a piece goes above middle C, as in the Revolutionary Etude, and stays in the
// left hand, as it is printed.
func TestLinesStayInOneHand(t *testing.T) {
	p := part(t, `use Piano as pn
composition T {
    tempo 60
    measure 1 {
        pn. chord G4 B4 D5 G5 half  rest half
        also pn. rest quarter  C5 sixteenth B4 G4 F4  D4 B3 G3 F3  D3 B2 G2 F2
    }
    measure 2 {
        pn. G5 quarter  E5 quarter  D4 quarter  C5 quarter
        also pn. C3 eighth G3 C4 E4  F4 D4 E4 C4
    }
}`, "pn")
	reachable(t, p)
	for _, s := range p.Steps {
		for _, x := range s.Touches {
			if want := []string{"right", "left"}[x.Voice]; x.Hand != want || !x.Known {
				t.Errorf("measure %d, %s: %s, not %s", s.Measure, x.Name, x.Hand, want)
			}
		}
	}

	// A hand that cannot reach its whole line gets help from the other one.
	p = steps(1, "F1 F2 C3 F3 A3 C4")
	for i := range p.Steps[0].Touches {
		p.Steps[0].Touches[i].Voice = max(0, 1-i/2)
	}
	p.keys("Piano")
	reachable(t, p)
	for _, x := range p.Steps[0].Touches {
		if !x.Known {
			t.Errorf("%+v", x)
		}
	}

	// Two lines that meet on one key use one finger.
	p = steps(1, "C3 E4 E4 C5")
	p.Steps[0].Touches[0].Voice, p.Steps[0].Touches[1].Voice = 1, 1
	p.keys("Piano")
	if x := p.Steps[0].Touches; x[1].Hand != x[2].Hand || x[1].Finger != x[2].Finger || !x[1].Known {
		t.Errorf("%+v", x)
	}
}

func TestStaffs(t *testing.T) {
	for _, c := range []struct {
		middle []float64
		want   []int
	}{
		{[]float64{72, 48}, []int{1, 2}},
		{[]float64{72, 65}, []int{1, 2}}, // the lower one is the left hand
		{[]float64{80, 75}, []int{1, 1}}, // unless it is really high
		{[]float64{50, 40}, []int{2, 2}},
		{[]float64{0, 65}, []int{1, 1}},
		{[]float64{72, 0}, []int{1, 2}},
		{nil, []int{}},
	} {
		if got := Staffs(c.middle); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, not %v", c.middle, got, c.want)
		}
	}
}

// A hand that holds a note does not go far away. The other one plays.
func TestHeldKeys(t *testing.T) {
	p := steps(0.25, "C3", "E4", "G4")
	p.Steps[0].Touches[0].Length = 1
	p.keys("Piano")
	if a, b := p.Steps[0].Touches[0].Hand, p.Steps[2].Touches[0].Hand; a != "left" || b != "right" {
		t.Error(a, b)
	}
}

func TestRandomKeys(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for round := range 200 {
		p := random(r, 100, 1+round%14, 21, 108)
		if round%2 == 1 {
			for i := range p.Steps {
				p.Steps[i].Measure = i / 8
				for k := range p.Steps[i].Touches {
					p.Steps[i].Touches[k].Voice = r.IntN(1 + round%5)
				}
			}
		}
		p.keys("Piano")
		reachable(t, p)
	}
}

func TestKeysAreQuick(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for _, most := range []int{1, 4, 60} {
		p := random(r, 10_000, most, 21, 108)
		from := time.Now()
		p.keys("Piano")
		took := time.Since(from)
		t.Logf("up to %d notes: %v", most, took)
		if took > 5*time.Second {
			t.Errorf("up to %d notes: %v", most, took)
		}
		reachable(t, p)
	}
}
