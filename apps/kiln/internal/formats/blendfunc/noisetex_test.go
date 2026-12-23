package blendfunc

import "testing"

func TestNoiseTextureMatchesBlender(t *testing.T) {
	g := loadGolden(t, "noise")
	pos, w := g.in("position"), g.in("w")
	for _, tc := range g.Cases {
		p := tc.Params
		np := NoiseTextureParams{
			Dimensions: p.i("dimensions"),
			FractalParams: FractalParams{
				Type: NoiseType(p.i("type")), Normalize: p.b("normalize"), Detail: p.f("detail"),
				Roughness: p.f("roughness"), Lacunarity: p.f("lacunarity"), Offset: p.f("offset"), Gain: p.f("gain"),
			},
			Scale: p.f("scale"), Distortion: p.f("distortion"),
		}
		c := newChecker(t, tc.Name)
		fac, color := tc.Out["fac"], tc.Out["color"]
		for i := 0; i < g.N; i++ {
			v, col := NoiseTexture(np, pos.vec3(i), w[i])
			c.near("fac", i, v, fac[i])
			if color != nil {
				c.near3("color", i, col, color.vec3(i))
			}
		}
		c.done()
	}
}
