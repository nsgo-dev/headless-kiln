package blendfunc

import "testing"

func TestMapRangeMatchesBlender(t *testing.T) {
	g := loadGolden(t, "maprange")
	for _, tc := range g.Cases {
		c := newChecker(t, tc.Name)
		out := tc.Out["out"]
		interp, clamp := MapRangeInterpolation(tc.Params.i("interp")), tc.Params.b("clamp")
		if tc.Params.b("vector") {
			v, fmin, fmax, tmin, tmax, st := g.in("valuev"), g.in("fminv"), g.in("fmaxv"), g.in("tminv"), g.in("tmaxv"), g.in("stepsv")
			for i := 0; i < g.N; i++ {
				got := MapRangeVector(interp, v.vec3(i), fmin.vec3(i), fmax.vec3(i), tmin.vec3(i), tmax.vec3(i), st.vec3(i), clamp)
				c.nearF3("out", i, got, out.vec3(i))
			}
		} else {
			v, fmin, fmax, tmin, tmax, st := g.in("value"), g.in("fmin"), g.in("fmax"), g.in("tmin"), g.in("tmax"), g.in("steps")
			for i := 0; i < g.N; i++ {
				c.nearF("out", i, MapRange(interp, v[i], fmin[i], fmax[i], tmin[i], tmax[i], st[i], clamp), out[i])
			}
		}
		c.done()
	}
}
