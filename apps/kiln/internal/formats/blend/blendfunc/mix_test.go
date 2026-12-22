package blendfunc

import "testing"

func TestMixMatchesBlender(t *testing.T) {
	g := loadGolden(t, "mix")
	fac, vfac, a, b, va, vb := g.in("fac"), g.in("vfac"), g.in("a"), g.in("b"), g.in("va"), g.in("vb")
	for _, tc := range g.Cases {
		c := newChecker(t, tc.Name)
		out, clamp := tc.Out["out"], tc.Params.b("clamp")
		for i := 0; i < g.N; i++ {
			switch tc.Params.s("kind") {
			case "float":
				c.nearF("out", i, MixFloat(fac[i], a[i], b[i], clamp), out[i])
			case "vector":
				c.nearF3("out", i, MixVector(fac[i], va.vec3(i), vb.vec3(i), clamp), out.vec3(i))
			default:
				c.nearF3("out", i, MixVectorNonUniform(vfac.vec3(i), va.vec3(i), vb.vec3(i), clamp), out.vec3(i))
			}
		}
		c.done()
	}
}

func TestMixColorMatchesBlender(t *testing.T) {
	g := loadGolden(t, "mixcolor")
	fac, ca, cb := g.in("fac"), g.in("ca"), g.in("cb")
	for _, tc := range g.Cases {
		c := newChecker(t, tc.Name)
		out := tc.Out["out"]
		for i := 0; i < g.N; i++ {
			got := MixColor(BlendMode(tc.Params.i("mode")), fac[i], ca.color(i), cb.color(i), tc.Params.b("clamp_factor"), tc.Params.b("clamp_result"))
			c.nearFColor("out", i, got, out.color(i))
		}
		c.done()
	}
}
