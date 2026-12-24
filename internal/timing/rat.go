package timing

import (
	"fmt"
	"math"
	"math/bits"
	"strconv"
)

// Rat is an exact fraction, used for all musical time. The unit is a whole note.
// Its zero value is 0. A result too large for 64 bits panics with Overflow; it is
// never wrong without notice. The compiler turns that into message E801.
type Rat struct{ n, d int64 }

// Overflow is the panic value of a calculation that does not fit.
type Overflow struct{}

func (Overflow) Error() string { return "musical time is too complicated for 64-bit fractions" }

// R returns n/d. d must not be zero.
func R(n, d int64) Rat {
	if d == 0 {
		panic("timing: fraction with zero below the line")
	}
	if n == math.MinInt64 || d == math.MinInt64 {
		panic(Overflow{})
	}
	if d < 0 {
		n, d = -n, -d
	}
	g := gcd(n, d)
	return Rat{n / g, d / g}
}

func gcd(a, b int64) int64 {
	if a < 0 {
		a = -a
	}
	for b != 0 {
		a, b = b, a%b
	}
	return max(a, 1)
}

func mul(a, b int64) int64 {
	negative := (a < 0) != (b < 0)
	hi, lo := bits.Mul64(magnitude(a), magnitude(b))
	if hi != 0 || lo > math.MaxInt64 {
		panic(Overflow{})
	}
	if negative {
		return -int64(lo)
	}
	return int64(lo)
}

func magnitude(a int64) uint64 {
	if a < 0 {
		return uint64(-a)
	}
	return uint64(a)
}

// Num and Den are the numbers above and below the line, in lowest terms.
func (a Rat) Num() int64 { return a.n }
func (a Rat) Den() int64 { return max(a.d, 1) }

func (a Rat) Neg() Rat { return Rat{-a.n, a.Den()} }

func (a Rat) Add(b Rat) Rat {
	g := gcd(a.Den(), b.Den())
	x, y := mul(a.n, b.Den()/g), mul(b.n, a.Den()/g)
	s := x + y
	if (x > 0 && y > 0 && s < 0) || (x < 0 && y < 0 && s >= 0) {
		panic(Overflow{})
	}
	return R(s, mul(a.Den()/g, b.Den()))
}

func (a Rat) Sub(b Rat) Rat { return a.Add(b.Neg()) }

func (a Rat) Mul(b Rat) Rat {
	g, h := gcd(a.n, b.Den()), gcd(b.n, a.Den())
	return R(mul(a.n/g, b.n/h), mul(a.Den()/h, b.Den()/g))
}

// Div divides by b, which must not be zero.
func (a Rat) Div(b Rat) Rat { return a.Mul(R(b.Den(), b.n)) }

func (a Rat) Times(n int64) Rat { return a.Mul(R(n, 1)) }

func (a Rat) Cmp(b Rat) int {
	// Compare as 128-bit numbers, so comparing never overflows.
	if (a.n < 0) != (b.n < 0) {
		if a.n < 0 {
			return -1
		}
		return 1
	}
	ah, al := bits.Mul64(magnitude(a.n), uint64(b.Den()))
	bh, bl := bits.Mul64(magnitude(b.n), uint64(a.Den()))
	c := 0
	if ah > bh || (ah == bh && al > bl) {
		c = 1
	} else if ah != bh || al != bl {
		c = -1
	}
	if a.n < 0 {
		c = -c
	}
	return c
}

func (a Rat) Less(b Rat) bool { return a.Cmp(b) < 0 }
func (a Rat) IsZero() bool    { return a.n == 0 }
func (a Rat) Sign() int       { return a.Cmp(Rat{}) }

// Floor is the largest whole number that is not above a.
func (a Rat) Floor() int64 {
	q := a.n / a.Den()
	if a.n%a.Den() < 0 {
		q--
	}
	return q
}

// String writes 3/8, or 2 for whole numbers.
func (a Rat) String() string {
	if a.Den() == 1 {
		return strconv.FormatInt(a.n, 10)
	}
	return fmt.Sprintf("%d/%d", a.n, a.Den())
}

// Decimal writes 2.5, for showing to people.
func (a Rat) Decimal() string {
	return strconv.FormatFloat(float64(a.n)/float64(a.Den()), 'f', -1, 64)
}

// MarshalText writes the fraction in JSON as "3/8".
func (a Rat) MarshalText() ([]byte, error) { return []byte(a.String()), nil }

// ParseDecimal reads a number such as 2 or 0.25 exactly.
func ParseDecimal(s string) (Rat, bool) {
	var n, d int64 = 0, 1
	seen := false
	for _, c := range s {
		if c == '.' && !seen {
			seen = true
			continue
		}
		if c < '0' || c > '9' || n > math.MaxInt64/100 || d > math.MaxInt64/100 {
			return Rat{}, false
		}
		n = n*10 + int64(c-'0')
		if seen {
			d *= 10
		}
	}
	return R(n, d), s != ""
}
