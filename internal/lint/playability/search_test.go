package playability

import (
	"math/rand/v2"
	"testing"
)

var guitar = Neck{Open: []int{40, 45, 50, 55, 59, 64}, Frets: 19}

// passage makes up music. Most of it can be played, some cannot.
func passage(r *rand.Rand, low, high, most, length int) (out []Moment) {
	time := 0.0
	for range length {
		time += []float64{0.05, 0.1, 0.2, 0.4}[r.IntN(4)]
		m := Moment{Time: time}
		used := map[int]bool{}
		for range 1 + r.IntN(most) {
			k := low + r.IntN(high-low)
			if !used[k] {
				used[k] = true
				m.Notes = append(m.Notes, Note{Key: k, Line: -1})
			}
		}
		out = append(out, m)
	}
	return out
}

// slow tries every row of positions of the left hand, one after the other.
func slow(n Neck, moments []Moment, l Limits) bool {
	var try func(i, hand int, since float64) bool
	try = func(i, hand int, since float64) bool {
		if i == len(moments) {
			return true
		}
		m := moments[i]
		if !n.pressed(m) {
			return try(i+1, hand, since)
		}
		for p := 1; p <= n.last(); p++ {
			d := max(p-hand, hand-p)
			if hand > 0 && d > 0 && m.Time-since < (jump+perFret*float64(d))*l.Slow {
				continue
			}
			if n.shape(m, p, n.reach(p, l), 4) && try(i+1, p, m.Time) {
				return true
			}
		}
		return false
	}
	return try(0, 0, 0)
}

func TestStringsAgainstEveryFingering(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	l := Profiles[Usual]
	good, bad := 0, 0
	for range 1500 {
		m := passage(r, 40, 80, 3, 4)
		possible := true
		for i := range m { // two notes on one string are for another rule
			if !guitar.shape(m[i], 1, 99, 9) {
				possible = false
			}
		}
		if !possible {
			continue
		}
		want := slow(guitar, m, l)
		if got := len(Strings(guitar, m, l)) == 0; got != want {
			t.Fatalf("%v: found %v, want %v", m, got, want)
		}
		if want {
			good++
		} else {
			bad++
		}
	}
	if good < 100 || bad < 100 {
		t.Errorf("only %d playable and %d impossible passages", good, bad)
	}
}

// hands tries every way to share the notes between two hands.
func hands(moments []Moment, l Limits) bool {
	var try func(i int, w [2]hand) bool
	try = func(i int, w [2]hand) bool {
		if i == len(moments) {
			return true
		}
		m := moments[i]
		for share := range 1 << len(m.Notes) {
			var sides [2][]int
			for k, n := range m.Notes {
				sides[share>>k&1] = append(sides[share>>k&1], n.Key)
			}
			if len(sides[0]) > 0 && len(sides[1]) > 0 && maxOf(sides[0]) > minOf(sides[1]) {
				continue // crossed within a chord
			}
			next, ok := w, true
			for k, side := range sides {
				if len(side) == 0 {
					continue
				}
				if maxOf(side)-minOf(side) > l.Span {
					ok = false
					break
				}
				if next[k], ok, _ = w[k].reaches(minOf(side), maxOf(side), m.Time, l); !ok {
					break
				}
			}
			if ok && try(i+1, next) {
				return true
			}
		}
		return false
	}
	return try(0, [2]hand{})
}

func minOf(k []int) int {
	m := k[0]
	for _, x := range k {
		m = min(m, x)
	}
	return m
}

func maxOf(k []int) int {
	m := k[0]
	for _, x := range k {
		m = max(m, x)
	}
	return m
}

func TestHandsAgainstEveryShare(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	l := Profiles[Usual]
	good, bad := 0, 0
	for range 3000 {
		m := passage(r, 36, 90, 3, 5)
		want := hands(m, l)
		if got := len(Hands(m, l)) == 0; got != want {
			t.Fatalf("%v: found %v, want %v", m, got, want)
		}
		if want {
			good++
		} else {
			bad++
		}
	}
	if good < 100 || bad < 100 {
		t.Errorf("only %d playable and %d impossible passages", good, bad)
	}
}

// What a player can play, a better one can play too.
func TestBetterPlayersPlayMore(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	violin := Neck{Open: []int{55, 62, 69, 76}}
	can := map[string]int{}
	for range 4000 {
		neck, keys, bowed := passage(r, 40, 80, 2, 4), passage(r, 36, 90, 3, 4), passage(r, 55, 90, 2, 4)
		var before [3]bool
		for _, name := range []string{"beginner", "intermediate", "advanced", "professional"} {
			l := Profiles[name]
			now := [3]bool{len(Strings(guitar, neck, l)) == 0, len(Hands(keys, l)) == 0, len(Strings(violin, bowed, l)) == 0}
			for k := range now {
				if before[k] && !now[k] {
					t.Fatalf("search %d: too hard only for %s", k, name)
				}
				if now[k] {
					can[name]++
				}
			}
			before = now
		}
	}
	if can["beginner"] == 0 || can["beginner"] >= can["professional"] {
		t.Errorf("the profiles do not differ: %v", can)
	}
}

func BenchmarkStrings(b *testing.B) {
	m := passage(rand.New(rand.NewPCG(7, 8)), 40, 80, 3, 5000)
	for b.Loop() {
		Strings(guitar, m, Profiles[Usual])
	}
}

func BenchmarkHands(b *testing.B) {
	m := passage(rand.New(rand.NewPCG(7, 8)), 36, 90, 3, 5000)
	for b.Loop() {
		Hands(m, Profiles[Usual])
	}
}
