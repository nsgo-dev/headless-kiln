package scenevertex

import (
	"fmt"
	"math"
	"math/bits"
)

// oceanFFT is an in-place iterative radix-2 complex FFT for one power-of-two size, with its twiddles and bit-reversal table computed once.
type oceanFFT struct {
	n       int
	rev     []int
	twiddle []complex128 // exp(-2*pi*i*k/n) for k < n/2
	col     []complex128 // scratch column for 2D transforms
}

func newOceanFFT(n int) (*oceanFFT, error) {
	if n < 2 || n&(n-1) != 0 {
		return nil, fmt.Errorf("fft size %d is not a power of two >= 2", n)
	}
	shift := bits.UintSize - bits.TrailingZeros(uint(n))
	f := &oceanFFT{n: n, rev: make([]int, n), twiddle: make([]complex128, n/2), col: make([]complex128, n)}
	for i := range n {
		f.rev[i] = int(bits.Reverse(uint(i)) >> shift)
	}
	for k := range n / 2 {
		s, c := math.Sincos(-2 * math.Pi * float64(k) / float64(n))
		f.twiddle[k] = complex(c, s)
	}
	return f, nil
}

// transform runs an unnormalized DFT of a: the forward sign exp(-i...) or, with inverse, exp(+i...). A forward then inverse transform scales by n.
func (f *oceanFFT) transform(a []complex128, inverse bool) {
	n := f.n
	for i, j := range f.rev {
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		half := size / 2
		step := n / size
		for start := 0; start < n; start += size {
			for k := range half {
				w := f.twiddle[k*step]
				if inverse {
					w = complex(real(w), -imag(w))
				}
				u := a[start+k]
				v := a[start+k+half] * w
				a[start+k] = u + v
				a[start+k+half] = u - v
			}
		}
	}
}

// transform2D runs the unnormalized 2D DFT of the row-major n x n grid a in place.
func (f *oceanFFT) transform2D(a []complex128, inverse bool) {
	n := f.n
	for r := range n {
		f.transform(a[r*n:(r+1)*n], inverse)
	}
	for c := range n {
		for r := range n {
			f.col[r] = a[r*n+c]
		}
		f.transform(f.col, inverse)
		for r := range n {
			a[r*n+c] = f.col[r]
		}
	}
}

// FFT is the ocean's radix-2 complex FFT for callers outside the package, such as kiln audiobake's spectrogram.
type FFT struct{ f *oceanFFT }

// NewFFT returns an FFT of size n, a power of two >= 2.
func NewFFT(n int) (*FFT, error) {
	f, err := newOceanFFT(n)
	if err != nil {
		return nil, err
	}
	return &FFT{f: f}, nil
}

// Transform runs the unnormalized forward DFT of a, whose length is the FFT's size, in place.
func (f *FFT) Transform(a []complex128) { f.f.transform(a, false) }
