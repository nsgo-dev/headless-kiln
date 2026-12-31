package paper

import (
	"math"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TestBuildsAreClosed builds each style of book and bookcase with its default values and checks that the model stands on the ground, within the size asked for, and that every edge has a face on both sides.
func TestBuildsAreClosed(t *testing.T) {
	for _, c := range []struct {
		name   string
		styles []string
		build  func(*Options) (*Model, error)
		wide   float64
	}{{"openbook", Styles, OpenBook, 0.5}, {"bookshelf", ShelfStyles, Bookshelf, 1.2}} {
		for _, style := range c.styles {
			for seed := range int64(2) {
				m, err := c.build(&Options{Style: style, Seed: seed, Rand: NewRand(seed)})
				if err != nil {
					t.Fatalf("%s %s: %v", c.name, style, err)
				}
				b, err := m.Built(c.name)
				if err != nil {
					t.Fatalf("%s %s: %v", c.name, style, err)
				}
				low, wide := math.Inf(1), 0.0
				edges := map[[2][3]float32]int{}
				for _, p := range b.Drawables[0].Parts {
					at := func(i uint32) [3]float32 {
						q := p.Mesh.Positions[i]
						return [3]float32{q.X, q.Y, q.Z}
					}
					for _, q := range p.Mesh.Positions {
						low, wide = min(low, float64(q.Y)), max(wide, 2*math.Abs(float64(q.X)))
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						for k := range 3 {
							a, b := at(p.Mesh.Indices[i+k]), at(p.Mesh.Indices[i+(k+1)%3])
							edges[[2][3]float32{a, b}]++
						}
					}
				}
				open := 0
				for e, n := range edges {
					if edges[[2][3]float32{e[1], e[0]}] != n {
						open++
					}
				}
				if low < -1e-4 || low > 1e-3 || wide > c.wide || open > 0 {
					t.Errorf("%s %s seed %d: lowest point %g, %g wide, %d open edges", c.name, style, seed, low, wide, open)
				}
			}
		}
	}
}
