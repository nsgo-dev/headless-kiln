package renderlookdev

import (
	"math"
	"testing"
)

// TestSmoothGrain checks that the grain of a shadow goes and that its edge stays where and as steep as it was.
func TestSmoothGrain(t *testing.T) {
	const n = 64
	v := make([]float32, n*n)
	for j := range n {
		for i := range n {
			if i >= n/2 {
				v[j*n+i] = 0.7
			}
			// Grain of up to 0.03 with no pattern.
			v[j*n+i] += 0.03 * float32(math.Sin(float64(i*i*7+j*j*13+i*j*5)))
		}
	}
	for i := range grainPasses {
		smoothGrain(v, n, 1<<i)
	}
	for j := range n {
		for i := range n {
			want := float32(0)
			if i >= n/2 {
				want = 0.7
			}
			if d := v[j*n+i] - want; d > 0.012 || d < -0.012 {
				t.Fatalf("the shadow at %d, %d is %.3f, want %.3f without grain", i, j, v[j*n+i], want)
			}
		}
	}
}
