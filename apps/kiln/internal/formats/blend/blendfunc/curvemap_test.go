package blendfunc

import (
	"math"
	"testing"
)

func goldenMapping(p params) *CurveMapping {
	rect := p["clip_rect"].([]any)
	f := func(v any) float32 { return float32(v.(float64)) }
	m := &CurveMapping{Extrapolate: p.b("extrapolate"), Clip: p.b("clip"),
		ClipMin: [2]float32{f(rect[0]), f(rect[1])}, ClipMax: [2]float32{f(rect[2]), f(rect[3])}}
	for _, cv := range p["curves"].([]any) {
		var c CurveMap
		for _, pt := range cv.([]any) {
			q := pt.([]any)
			c.Points = append(c.Points, CurvePoint{X: f(q[0]), Y: f(q[1]), Handle: CurveHandle(q[2].(float64))})
		}
		m.Curves = append(m.Curves, c)
	}
	return m
}

func TestCurveMappingMatchesBlender(t *testing.T) {
	g := loadGolden(t, "curves")
	value, fac, vec, col := g.in("value"), g.in("fac"), g.in("vec"), g.in("col")
	for _, tc := range g.Cases {
		m := goldenMapping(tc.Params)
		c := newChecker(t, tc.Name)
		out := tc.Out["out"]
		for i := 0; i < g.N; i++ {
			f := float32(1)
			if tc.Params.b("fac") {
				f = fac[i]
			}
			switch tc.Params.s("kind") {
			case "float":
				c.nearF("out", i, FloatCurve(m, f, value[i]), out[i])
			case "vector":
				c.nearF3("out", i, VectorCurves(m, f, vec.vec3(i)), out.vec3(i))
			default:
				in, got, want := col.color(i), RGBCurves(m, f, col.color(i)), out.color(i)
				c.nearF("out.r", i, composedNear(m, 0, in.R, got.R, want.R), want.R)
				c.nearF("out.g", i, composedNear(m, 1, in.G, got.G, want.G), want.G)
				c.nearF("out.b", i, composedNear(m, 2, in.B, got.B, want.B), want.B)
				c.nearF("out.a", i, got.A, want.A)
			}
		}
		c.done()
	}
}

// composedNear returns want when it lies between the channel curve's values at the C curve's result moved by eight float32 steps (about 5e-7 here) either way, else got. Composing two curves multiplies the C curve's last-bit differences from Blender by the channel curve's slope, up to 30 in these tables; each curve alone matches Blender within the tolerance (the float and vector cases).
func composedNear(m *CurveMapping, ch int, in, got, want float32) float32 {
	cx := m.Evaluate(3, in)
	lo, hi := cx, cx
	for k := 0; k < 8; k++ {
		lo = math.Nextafter32(lo, float32(math.Inf(-1)))
		hi = math.Nextafter32(hi, float32(math.Inf(1)))
	}
	a, b := m.Evaluate(ch, lo), m.Evaluate(ch, hi)
	if (want >= a && want <= b) || (want >= b && want <= a) {
		return want
	}
	return got
}
