package blendfunc

import "testing"

func goldenRamp(p params) ColorRamp {
	interp := map[string]RampInterpolation{"LINEAR": RampLinear, "EASE": RampEase, "B_SPLINE": RampBSpline, "CARDINAL": RampCardinal, "CONSTANT": RampConstant}
	mode := map[string]RampColorMode{"RGB": RampRGB, "HSV": RampHSV, "HSL": RampHSL}
	hue := map[string]RampHueInterpolation{"NEAR": RampHueNear, "FAR": RampHueFar, "CW": RampHueCW, "CCW": RampHueCCW}
	r := ColorRamp{Interpolation: interp[p.s("interp")], ColorMode: mode[p.s("mode")], HueInterpolation: hue[p.s("hue")]}
	for _, s := range p["ramp"].([]any) {
		v := s.([]any)
		f := func(i int) float32 { return float32(v[i].(float64)) }
		r.Stops = append(r.Stops, RampStop{Pos: f(0), Color: Color{f(1), f(2), f(3), f(4)}})
	}
	r.SortStops()
	return r
}

func TestColorRampMatchesBlender(t *testing.T) {
	for _, suite := range []string{"colorramp", "colorramp_hsv"} {
		g := loadGolden(t, suite)
		fac := g.in("fac")
		for _, tc := range g.Cases {
			r := goldenRamp(tc.Params)
			c := newChecker(t, suite+"/"+tc.Name)
			for i := 0; i < g.N; i++ {
				got := r.Evaluate(fac[i])
				c.nearF3("color", i, got.RGB(), tc.Out["color"].vec3(i))
				c.nearF("alpha", i, got.A, tc.Out["alpha"][i])
			}
			c.done()
		}
	}
}
