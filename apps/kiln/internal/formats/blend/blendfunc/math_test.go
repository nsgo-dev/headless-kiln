package blendfunc

import "testing"

func TestMathMatchesBlender(t *testing.T) {
	g := loadGolden(t, "math")
	a, b, cc := g.in("a"), g.in("b"), g.in("c")
	for _, tc := range g.Cases {
		c := newChecker(t, tc.Name)
		out := tc.Out["out"]
		for i := 0; i < g.N; i++ {
			var got float32
			if _, ok := tc.Params["type"]; ok {
				got = Clamp(ClampType(tc.Params.i("type")), a[i], b[i], cc[i])
			} else if tc.Params.b("clamp") {
				got = MathClamped(MathOp(tc.Params.i("op")), a[i], b[i], cc[i])
			} else {
				got = Math(MathOp(tc.Params.i("op")), a[i], b[i], cc[i])
			}
			c.nearF("out", i, got, out[i])
		}
		c.done()
	}
}
