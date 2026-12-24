package timing

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

// Every operation agrees with big fractions, or panics with Overflow when it cannot.
func TestRatMatchesBig(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	overflows := 0
	for range 200_000 {
		size := int64(1) << (1 + rng.IntN(61))
		num := func() int64 { return rng.Int64N(2*size) - size }
		a, b := R(num(), 1+rng.Int64N(size)), R(num(), 1+rng.Int64N(size))
		if a.Cmp(b) != toBig(a).Cmp(toBig(b)) {
			t.Fatalf("%v compared with %v", a, b)
		}
		ops := []struct {
			name string
			do   func() Rat
			want func(z, x, y *big.Rat) *big.Rat
		}{
			{"add", func() Rat { return a.Add(b) }, (*big.Rat).Add},
			{"sub", func() Rat { return a.Sub(b) }, (*big.Rat).Sub},
			{"mul", func() Rat { return a.Mul(b) }, (*big.Rat).Mul},
		}
		for _, op := range ops {
			func() {
				defer func() {
					if x := recover(); x != nil {
						if _, ok := x.(Overflow); !ok {
							panic(x)
						}
						overflows++
					}
				}()
				if got, want := toBig(op.do()), op.want(new(big.Rat), toBig(a), toBig(b)); got.Cmp(want) != 0 {
					t.Fatalf("%v %s %v = %v, want %v", a, op.name, b, got, want)
				}
			}()
		}
	}
	if overflows == 0 {
		t.Error("the numbers were never large enough to overflow")
	}
}

func TestSmallNumbersNeverOverflow(t *testing.T) {
	sum, want := Rat{}, new(big.Rat)
	for _, d := range []int64{3, 5, 7, 9, 11, 13} {
		sum = sum.Add(R(1, 4*d)).Add(R(10_000, 1))
		want.Add(want, big.NewRat(1, 4*d)).Add(want, big.NewRat(10_000, 1))
	}
	if toBig(sum).Cmp(want) != 0 {
		t.Error(sum)
	}
}

func TestFloor(t *testing.T) {
	for _, c := range []struct{ n, d, want int64 }{{7, 2, 3}, {-7, 2, -4}, {-4, 2, -2}, {0, 1, 0}} {
		if got := R(c.n, c.d).Floor(); got != c.want {
			t.Errorf("floor %d/%d = %d", c.n, c.d, got)
		}
	}
}

func TestConstantTempoIsExact(t *testing.T) {
	var m TempoMap
	m.Add(Rat{}, Rat{}, R(90, 1), R(90, 1))
	// 40,000 quarters at 90 per minute, cut into thirds of a quarter.
	for i := int64(0); i <= 120_000; i += 7 {
		want := new(big.Rat).Mul(big.NewRat(i, 3), big.NewRat(60*PerSecond, 90))
		diff := new(big.Rat).Sub(want, big.NewRat(int64(m.Time(R(i, 12))), 1))
		if diff.Abs(diff).Cmp(big.NewRat(1, 2)) > 0 {
			t.Fatalf("position %d is off by %v flicks", i, diff)
		}
	}
}

// A changing tempo is compared with adding up 100,000 thin slices.
func TestChangingTempo(t *testing.T) {
	var m TempoMap
	m.Add(Rat{}, R(1, 1), R(60, 1), R(120, 1))
	const n = 100_000
	sum := 0.0
	for i := range n {
		q := (float64(i) + 0.5) * 4 / n
		sum += 60 / (60 + 60*q/4) * 4 / n
	}
	if got := m.Time(R(1, 1)).Seconds(); math.Abs(got-sum) > 1e-7 {
		t.Errorf("got %v, want %v", got, sum)
	}
	if got := (m.Time(R(5, 4)) - m.Time(R(1, 1))).Seconds(); math.Abs(got-0.5) > 1e-8 {
		t.Errorf("a quarter after the change lasts %v s, want 0.5", got)
	}
}
