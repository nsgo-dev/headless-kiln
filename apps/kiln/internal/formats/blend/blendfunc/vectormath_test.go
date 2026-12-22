package blendfunc

import "testing"

func TestVectorMathMatchesBlender(t *testing.T) {
	g := loadGolden(t, "vectormath")
	a, b, cc, s := g.in("va"), g.in("vb"), g.in("vc"), g.in("s")
	for _, tc := range g.Cases {
		c := newChecker(t, tc.Name)
		out := tc.Out["out"]
		op := VectorMathOp(tc.Params.i("op"))
		if op.HasValueOutput() != tc.Params.b("value") {
			t.Errorf("%s: HasValueOutput = %v", tc.Name, op.HasValueOutput())
		}
		for i := 0; i < g.N; i++ {
			v, f := VectorMath(op, a.vec3(i), b.vec3(i), cc.vec3(i), s[i])
			if tc.Params.b("value") {
				c.nearF("out", i, f, out[i])
			} else {
				c.nearF3("out", i, v, out.vec3(i))
			}
		}
		c.done()
	}
}
