package greenery

import (
	"math"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TestPlantsGrow builds every plant twice: it stands on the ground, is about as high as it should be, its leaves keep off the ground and both are the same.
func TestPlantsGrow(t *testing.T) {
	for _, style := range Styles {
		for seed := int64(1); seed < 4; seed++ {
			var count [2]int
			for i := range count {
				m, err := Plant(&Options{Style: style, Seed: seed, Rand: NewRand(seed)})
				if err != nil {
					t.Fatal(err)
				}
				b, err := m.Built("houseplant")
				if err != nil {
					t.Fatal(err)
				}
				low, high, leaf := math.Inf(1), 0.0, math.Inf(1)
				for _, p := range b.Drawables[0].Parts {
					count[i] += len(p.Mesh.Indices)
					for _, q := range p.Mesh.Positions {
						low, high = min(low, float64(q.Y)), max(high, float64(q.Y))
						if p.Material.Name == "plant_leaf" {
							leaf = min(leaf, float64(q.Y))
						}
					}
				}
				want := map[string]float64{"monstera": 1.1, "rubber": 1.3, "snake": 0.75, "spider": 0.4}[style]
				if math.Abs(low) > 1e-4 || high < want*0.7 || high > want*1.3 || leaf < 0.005 {
					t.Errorf("%s seed %d: from %g to %g, leaves from %g", style, seed, low, high, leaf)
				}
			}
			if count[0] != count[1] {
				t.Errorf("%s seed %d: %d and %d indices", style, seed, count[0], count[1])
			}
		}
	}
}
