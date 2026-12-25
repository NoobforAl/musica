package listening

import (
	"math"
	"math/bits"
	"math/cmplx"
)

// fourier turns a block of sound into its frequencies. The size is a power of two.
type fourier struct {
	size   int
	turns  []complex128
	window []float64
}

func newFourier(size int) *fourier {
	f := &fourier{size: size, turns: make([]complex128, size/2), window: make([]float64, size)}
	for i := range f.turns {
		f.turns[i] = cmplx.Exp(complex(0, -2*math.Pi*float64(i)/float64(size)))
	}
	for i := range f.window {
		f.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(size))
	}
	return f
}

// run works in x itself (Cooley and Tukey, 1965).
func (f *fourier) run(x []complex128) {
	shift := 64 - bits.Len(uint(f.size-1))
	for i := range x {
		if k := int(bits.Reverse64(uint64(i)) >> shift); i < k {
			x[i], x[k] = x[k], x[i]
		}
	}
	for half := 1; half < f.size; half *= 2 {
		step := f.size / (2 * half)
		for from := 0; from < f.size; from += 2 * half {
			for k := range half {
				a, b := x[from+k], x[from+k+half]*f.turns[k*step]
				x[from+k], x[from+k+half] = a+b, a-b
			}
		}
	}
}
