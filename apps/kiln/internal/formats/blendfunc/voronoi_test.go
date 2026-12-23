package blendfunc

import (
	"fmt"
	"testing"
)

func TestVoronoiTextureMatchesBlender(t *testing.T) {
	for dims := 1; dims <= 4; dims++ {
		g := loadGolden(t, fmt.Sprintf("voronoi%dd", dims))
		pos, w := g.in("position"), g.in("w")
		for _, tc := range g.Cases {
			p := tc.Params
			vp := VoronoiParams{
				Dimensions: p.i("dimensions"), Feature: VoronoiFeature(p.i("feature")), Metric: VoronoiMetric(p.i("metric")),
				Normalize: p.b("normalize"), Scale: p.f("scale"), Detail: p.f("detail"), Roughness: p.f("roughness"),
				Lacunarity: p.f("lacunarity"), Smoothness: p.f("smoothness"), Exponent: p.f("exponent"), Randomness: p.f("randomness"),
			}
			c := newChecker(t, tc.Name)
			for i := 0; i < g.N; i++ {
				r := VoronoiTexture(vp, pos.vec3(i), w[i])
				if want := tc.Out["distance"]; want != nil {
					c.near("distance", i, r.Distance, want[i])
				}
				if want := tc.Out["radius"]; want != nil {
					c.near("radius", i, r.Radius, want[i])
				}
				if want := tc.Out["color"]; want != nil {
					c.near3("color", i, r.Color, want.vec3(i))
				}
				if want := tc.Out["position"]; want != nil {
					c.near3("position", i, r.Position, want.vec3(i))
				}
				if want := tc.Out["wout"]; want != nil {
					c.near("w", i, r.W, want[i])
				}
			}
			c.done()
		}
	}
}
