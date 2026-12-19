package scenesculpt

import (
	"math"
	"math/rand/v2"
	"testing"
)

// TestSculptTubeEllipseDist checks the ellipse section's core distance against the distance to 40,000 points on the ellipse, for round to very flat ellipses, inside and out.
func TestSculptTubeEllipseDist(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 9))
	for range 60 {
		b := 0.001 + 0.05*rng.Float64()
		a := b * (1 + 20*rng.Float64()*rng.Float64())
		for range 20 {
			u, v := 3*a*rng.Float64(), 3*b*rng.Float64()+0.5*a*rng.Float64()*rng.Float64()
			best := math.Inf(1)
			const n = 40000
			for k := 0; k <= n; k++ {
				th := math.Pi / 2 * float64(k) / n
				best = math.Min(best, math.Hypot(u-a*math.Cos(th), v-b*math.Sin(th)))
			}
			if Sq(u/a)+Sq(v/b) < 1 {
				best = -best
			}
			if got := sectionCore(tubeEllipse, u, v, a, b); math.Abs(got-best) > 2e-7*a+1e-8 {
				t.Fatalf("ellipse %v × %v at (%v, %v): %v, brute force %v", a, b, u, v, got, best)
			}
		}
	}
}
