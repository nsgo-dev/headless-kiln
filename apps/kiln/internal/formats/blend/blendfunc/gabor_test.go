package blendfunc

import "testing"

func TestGaborTextureMatchesBlender(t *testing.T) {
	g := loadGolden(t, "gabor")
	pos := g.in("position")
	for _, tc := range g.Cases {
		p := tc.Params
		o, _ := p["orientation3d"].([]any)
		gp := GaborParams{
			Type: GaborType(p.i("type")), Scale: p.f("scale"), Frequency: p.f("frequency"), Anisotropy: p.f("anisotropy"),
			Orientation2D: p.f("orientation2d"),
			Orientation3D: Vec3{float32(o[0].(float64)), float32(o[1].(float64)), float32(o[2].(float64))},
		}
		c := newChecker(t, tc.Name)
		for i := 0; i < g.N; i++ {
			r := GaborTexture(gp, pos.vec3(i))
			c.near("value", i, r.Value, tc.Out["value"][i])
			c.near("phase", i, r.Phase, tc.Out["phase"][i])
			c.near("intensity", i, r.Intensity, tc.Out["intensity"][i])
		}
		c.done()
	}
}
