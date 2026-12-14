package scene

import (
	"math"
	"strings"
	"testing"
)

func TestTexNodesVoronoi(t *testing.T) {
	// Euclidean periodicVoronoiEx must match periodicVoronoiAniso bit-for-bit on f1, edge, cell.
	for _, uv := range [][2]float64{{0.0, 0.0}, {0.13, 0.77}, {0.5, 0.5}, {0.99, 0.01}} {
		lf1, ledge, lcell := periodicVoronoiAniso(uv[0], uv[1], 6, 6, 42)
		ex := periodicVoronoiEx(uv[0], uv[1], 6, 6, 42, metricEuclidean, 0.25)
		if ex[0] != lf1 || ex[1] != ledge || ex[2] != lcell {
			t.Fatalf("uv=%v: euclidean mismatch: got %v, want [%v %v %v]", uv, ex[:3], lf1, ledge, lcell)
		}
		if ex[3] < ex[0]-1e-12 {
			t.Fatalf("uv=%v: f2 (%v) < f1 (%v)", uv, ex[3], ex[0])
		}
		if ex[5] != ex[1] {
			t.Fatalf("uv=%v: f2_minus_f1 (%v) != edge (%v)", uv, ex[5], ex[1])
		}
	}

	// Seamless periodicity across u=0/1 and v=0/1 for all metrics and outputs.
	for _, metric := range []int{metricEuclidean, metricManhattan, metricChebychev} {
		for _, s := range []float64{0.0, 0.25, 0.63, 0.91} {
			a := periodicVoronoiEx(0, s, 5, 5, 99, metric, 0.3)
			b := periodicVoronoiEx(1, s, 5, 5, 99, metric, 0.3)
			c := periodicVoronoiEx(s, 0, 5, 5, 99, metric, 0.3)
			d := periodicVoronoiEx(s, 1, 5, 5, 99, metric, 0.3)
			for k := range 6 {
				if math.Abs(a[k]-b[k]) > 1e-9 {
					t.Errorf("metric %d out %d not u-periodic at v=%v: %v vs %v", metric, k, s, a[k], b[k])
				}
				if math.Abs(c[k]-d[k]) > 1e-9 {
					t.Errorf("metric %d out %d not v-periodic at u=%v: %v vs %v", metric, k, s, c[k], d[k])
				}
			}
		}
	}

	// Different metrics produce distinct distances.
	euc := periodicVoronoiEx(0.37, 0.61, 4, 4, 7, metricEuclidean, 0.25)
	man := periodicVoronoiEx(0.37, 0.61, 4, 4, 7, metricManhattan, 0.25)
	che := periodicVoronoiEx(0.37, 0.61, 4, 4, 7, metricChebychev, 0.25)
	if euc[0] == man[0] || euc[0] == che[0] || man[0] == che[0] {
		t.Errorf("expected distinct metric f1 values, got euc=%v man=%v che=%v", euc[0], man[0], che[0])
	}

	// End-to-end YAML synthesis for new Voronoi outputs and metrics.
	for _, out := range []string{"f2", "smooth_f1", "f2_minus_f1"} {
		for _, metric := range texMetrics {
			src := "version: 1\nlayers:\n  - {pattern: voronoi, period: 4, output: " + out + ", metric: " + metric + ", smoothness: 0.3, color: ['#000000', '#ffffff']}\n"
			st := mustTexture(t, src)
			res, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64, Seed: 1})
			if err != nil {
				t.Fatalf("voronoi %s/%s: %v", out, metric, err)
			}
			if res.BaseColor == nil {
				t.Fatalf("voronoi %s/%s: nil BaseColor", out, metric)
			}
		}
	}
}

func TestTexNodesPerlinAndMusgrave(t *testing.T) {
	patterns := []string{"perlin", "musgrave", "ridged", "hetero_terrain", "fbm"}
	for _, pat := range patterns {
		src := "version: 1\nlayers:\n  - {pattern: " + pat + ", period: 4, octaves: 4, lacunarity: 2.2, gain: 0.55, color: ['#000000', '#ffffff'], height: 0.5}\n"
		st := mustTexture(t, src)
		res, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64, Seed: 3})
		if err != nil {
			t.Fatalf("%s: %v", pat, err)
		}
		// Check non-constant output.
		lo, hi := uint8(255), uint8(0)
		for i := 0; i < len(res.BaseColor.Pix); i += 4 {
			v := res.BaseColor.Pix[i]
			if v < lo {
				lo = v
			}
			if v > hi {
				hi = v
			}
		}
		if hi-lo < 20 {
			t.Errorf("%s: expected varied output, got range [%d, %d]", pat, lo, hi)
		}
	}

	// Check strict seamlessness and [0, 1] range of the underlying generators.
	gens := []struct {
		name string
		fn   func(u, v float64) float64
	}{
		{"perlin", func(u, v float64) float64 { return periodicPerlinFBM(u, v, 4, 4, 4, 2.1, 0.55, 11) }},
		{"musgrave", func(u, v float64) float64 { return periodicMusgrave(u, v, 4, 4, 4, 2.1, 0.55, 11) }},
		{"ridged", func(u, v float64) float64 { return periodicRidged(u, v, 4, 4, 4, 2.1, 0.55, 11) }},
		{"hetero_terrain", func(u, v float64) float64 { return periodicHeteroTerrain(u, v, 4, 4, 4, 2.1, 0.55, 11) }},
		{"fbm_custom", func(u, v float64) float64 { return periodicFBMCustom(u, v, 4, 4, 4, 2.1, 0.55, 11) }},
	}
	for _, g := range gens {
		for _, s := range []float64{0.0, 0.21, 0.5, 0.83} {
			u0, u1 := g.fn(0, s), g.fn(1, s)
			v0, v1 := g.fn(s, 0), g.fn(s, 1)
			if math.Abs(u0-u1) > 1e-9 {
				t.Errorf("%s not u-periodic at v=%v: %v vs %v", g.name, s, u0, u1)
			}
			if math.Abs(v0-v1) > 1e-9 {
				t.Errorf("%s not v-periodic at u=%v: %v vs %v", g.name, s, v0, v1)
			}
			for _, x := range []float64{u0, v0} {
				if x < 0 || x > 1 {
					t.Errorf("%s out of [0,1]: %v", g.name, x)
				}
			}
		}
	}
}

func TestTexNodesWaveCheckerGradients(t *testing.T) {
	// Wave seamlessness for bands & rings across sine/triangle/saw with distortion and angle.
	for waveIdx, waveName := range []string{"sine", "triangle", "saw"} {
		l := &texLayer{wave: waveIdx, distortion: 2.5, detail: 3, angle: 0.7}
		for _, s := range []float64{0.0, 0.19, 0.5, 0.87} {
			u0 := texWave(l, 0, s, 4, 4, 17, 0)
			u1 := texWave(l, 1, s, 4, 4, 17, 0)
			v0 := texWave(l, s, 0, 4, 4, 17, 0)
			v1 := texWave(l, s, 1, 4, 4, 17, 0)
			for outIdx := range 2 {
				if math.Abs(u0[outIdx]-u1[outIdx]) > 1e-9 {
					t.Errorf("wave %s out %d not u-periodic: %v vs %v", waveName, outIdx, u0[outIdx], u1[outIdx])
				}
				if math.Abs(v0[outIdx]-v1[outIdx]) > 1e-9 {
					t.Errorf("wave %s out %d not v-periodic: %v vs %v", waveName, outIdx, v0[outIdx], v1[outIdx])
				}
			}
		}
		for _, out := range []string{"bands", "rings"} {
			src := "version: 1\nlayers:\n  - {pattern: wave, output: " + out + ", wave: " + waveName + ", period: 6, distortion: 2, detail: 3, angle: 0.5, color: ['#000000', '#ffffff']}\n"
			st := mustTexture(t, src)
			if _, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64}); err != nil {
				t.Fatalf("wave %s/%s: %v", out, waveName, err)
			}
		}
	}

	// Checker: crisp 0/1, 50% balance, scale & scaleY.
	st := mustTexture(t, "version: 1\nlayers:\n  - {pattern: checker, scale: 4, scaleY: 2, color: ['#000000', '#ffffff']}\n")
	res, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64})
	if err != nil {
		t.Fatal(err)
	}
	white, black := 0, 0
	for i := 0; i < len(res.BaseColor.Pix); i += 4 {
		switch res.BaseColor.Pix[i] {
		case 255:
			white++
		case 0:
			black++
		default:
			t.Fatalf("checker produced non-binary pixel %d", res.BaseColor.Pix[i])
		}
	}
	if white != black {
		t.Errorf("checker white=%d black=%d, want equal", white, black)
	}

	// Gradients: linear, spherical, diagonal.
	if got := texLinearGradient(0.25, 0.5, 1, 1, 0); math.Abs(got-0.25) > 1e-9 {
		t.Errorf("linear_gradient(0.25, 0.5) = %v, want 0.25", got)
	}
	if got := texSphericalGradient(0.5, 0.5, 1, 1); math.Abs(got-1.0) > 1e-9 {
		t.Errorf("spherical_gradient center = %v, want 1", got)
	}
	if got := texSphericalGradient(0, 0, 1, 1); got != 0 {
		t.Errorf("spherical_gradient corner = %v, want 0", got)
	}
	if got := texDiagonalGradient(0.5, 0.5, 1, 1); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("diagonal_gradient center = %v, want 0.5", got)
	}
	for _, pat := range []string{"linear_gradient", "spherical_gradient", "diagonal_gradient"} {
		st := mustTexture(t, "version: 1\nlayers:\n  - {pattern: "+pat+", period: 2, color: ['#000000', '#ffffff']}\n")
		if _, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64}); err != nil {
			t.Fatalf("%s: %v", pat, err)
		}
	}
}

func TestTexNodesColorRamp(t *testing.T) {
	stops := [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 1}}
	pos := []float64{0.2, 0.5, 0.8}

	// Clamping outside first/last stop.
	c, _ := rampColorEx(stops, pos, rampLinear, 0.1, 1)
	if c != stops[0] {
		t.Errorf("below first stop: got %v, want %v", c, stops[0])
	}
	c, _ = rampColorEx(stops, pos, rampLinear, 0.9, 1)
	if c != stops[2] {
		t.Errorf("above last stop: got %v, want %v", c, stops[2])
	}

	// Linear midpoint between 0.2 and 0.5 is at 0.35 -> 0.5 red.
	c, _ = rampColorEx(stops, pos, rampLinear, 0.35, 1)
	if math.Abs(c[0]-0.5) > 1e-9 || c[1] != 0 || c[2] != 0 {
		t.Errorf("linear midpoint: got %v, want [0.5 0 0]", c)
	}

	// Constant holds left stop until next stop.
	c, _ = rampColorEx(stops, pos, rampConstant, 0.49, 1)
	if c != stops[0] {
		t.Errorf("constant before 0.5: got %v, want %v", c, stops[0])
	}
	c, _ = rampColorEx(stops, pos, rampConstant, 0.51, 1)
	if c != stops[1] {
		t.Errorf("constant after 0.5: got %v, want %v", c, stops[1])
	}

	// Ease at t=0.25 gives 3*(0.25)^2 - 2*(0.25)^3 = 0.15625.
	c, _ = rampColorEx(stops, pos, rampEase, 0.2+0.25*0.3, 1)
	if math.Abs(c[0]-0.15625) > 1e-9 {
		t.Errorf("ease at t=0.25: got %v, want 0.15625", c[0])
	}

	// B-Spline stays smooth and inside [0, 1].
	c, _ = rampColorEx(stops, pos, rampBSpline, 0.5, 1)
	for k := range 3 {
		if c[k] < 0 || c[k] > 1 {
			t.Errorf("bspline channel %d out of [0,1]: %v", k, c[k])
		}
	}

	// YAML parsing with unsorted explicit stops, mixed stops, and rampInterp on color & emissive.
	src := `version: 1
layers:
  - pattern: linear_gradient
    rampInterp: constant
    color:
      - {pos: 0.75, color: '#0000ff'}
      - {pos: 0.25, color: '#ff0000'}
      - '#00ff00'
    emissive:
      - {pos: 0.0, color: '#000000'}
      - {pos: 0.5, color: '#ffffff'}
`
	st := mustTexture(t, src)
	if len(st.layers[0].colorPos) != 3 || st.layers[0].colorPos[0] != 0.25 || st.layers[0].colorPos[1] != 0.75 || st.layers[0].colorPos[2] != 1.0 {
		t.Errorf("expected sorted colorPos [0.25 0.75 1], got %v", st.layers[0].colorPos)
	}
	res, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64})
	if err != nil {
		t.Fatal(err)
	}
	if res.Emissive == nil {
		t.Fatal("expected Emissive map")
	}
	// At x=0 (u=0.5/64 < 0.25), constant ramp returns first sorted stop (#ff0000).
	px0 := res.BaseColor.NRGBAAt(0, 0)
	if px0.R < 250 || px0.G > 5 || px0.B > 5 {
		t.Errorf("x=0 expected red, got %+v", px0)
	}
	// At x=50 (u=50.5/64 > 0.75), constant ramp returns second sorted stop (#0000ff).
	px50 := res.BaseColor.NRGBAAt(50, 0)
	if px50.R > 5 || px50.G > 5 || px50.B < 250 {
		t.Errorf("x=50 expected blue, got %+v", px50)
	}
}

func TestTexNodesTransformsAndMath(t *testing.T) {
	// mapRange modes.
	if got := evalMapRange(0.5, [4]float64{0, 1, 10, 20}, true, mapInterpLinear, 0); math.Abs(got-15) > 1e-9 {
		t.Errorf("mapRange linear: got %v, want 15", got)
	}
	if got := evalMapRange(1.5, [4]float64{0, 1, 0, 1}, true, mapInterpLinear, 0); got != 1 {
		t.Errorf("mapRange clamped: got %v, want 1", got)
	}
	if got := evalMapRange(1.5, [4]float64{0, 1, 0, 1}, false, mapInterpLinear, 0); math.Abs(got-1.5) > 1e-9 {
		t.Errorf("mapRange unclamped: got %v, want 1.5", got)
	}
	if got := evalMapRange(0.25, [4]float64{0, 1, 0, 1}, true, mapInterpSmoothstep, 0); math.Abs(got-0.15625) > 1e-9 {
		t.Errorf("mapRange smoothstep: got %v, want 0.15625", got)
	}
	if got := evalMapRange(0.25, [4]float64{0, 1, 0, 1}, true, mapInterpSmootherstep, 0); math.Abs(got-fade5(0.25)) > 1e-9 {
		t.Errorf("mapRange smootherstep: got %v, want %v", got, fade5(0.25))
	}
	if got := evalMapRange(0.4, [4]float64{0, 1, 0, 1}, true, mapInterpStepped, 5); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("mapRange stepped: got %v, want 0.5", got)
	}

	// Math ops.
	mathCases := []struct {
		op   int
		a, b float64
		want float64
	}{
		{mathAbs, -0.7, 0, 0.7},
		{mathSin, math.Pi / 2, 0, 1.0},
		{mathCos, 0, 0, 1.0},
		{mathFract, 2.35, 0, 0.35},
		{mathSnap, 0.73, 0.25, 0.5},
		{mathMin, 0.3, 0.8, 0.3},
		{mathMax, 0.3, 0.8, 0.8},
		{mathPingPong, 1.3, 1.0, 0.7},
	}
	for _, tc := range mathCases {
		if got := evalMathOp(tc.op, tc.a, tc.b); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("math op %d(%v, %v) = %v, want %v", tc.op, tc.a, tc.b, got, tc.want)
		}
	}

	// HSV: shifting pure red by +1/3 gives pure green; saturation 0 gives grayscale.
	g := applyHSV([3]float64{1, 0, 0}, [3]float64{1.0 / 3.0, 1, 1})
	if math.Abs(g[0]) > 1e-6 || math.Abs(g[1]-1) > 1e-6 || math.Abs(g[2]) > 1e-6 {
		t.Errorf("HSV +1/3 hue on red: got %v, want [0 1 0]", g)
	}
	gray := applyHSV([3]float64{1, 0, 0}, [3]float64{0, 0, 0.5})
	if math.Abs(gray[0]-0.5) > 1e-6 || math.Abs(gray[1]-0.5) > 1e-6 || math.Abs(gray[2]-0.5) > 1e-6 {
		t.Errorf("HSV sat=0 val=0.5 on red: got %v, want [0.5 0.5 0.5]", gray)
	}

	// BrightnessContrast: neutral [0, 0] is identity; brightness +0.2 shifts up.
	bc := applyBrightnessContrast([3]float64{0.5, 0.5, 0.5}, [2]float64{0.2, 0.0})
	if math.Abs(bc[0]-0.7) > 1e-9 {
		t.Errorf("BC +0.2 on 0.5: got %v, want 0.7", bc[0])
	}

	// YAML integration: mapRange + mathWith + hsv + brightnessContrast.
	src := `version: 1
color: '#ff0000'
layers:
  - {name: base, pattern: linear_gradient, mapRange: [0, 1, 0.2, 0.8], mapInterp: smoothstep}
  - {pattern: checker, scale: 2, math: min, mathWith: base, color: ['#204080', '#804020'], hsv: [0.1, 1.1, 0.9], brightnessContrast: [0.05, 0.1]}
  - {pattern: linear_gradient, hsv: [0.333333, 1.0, 1.0]}
`
	st := mustTexture(t, src)
	if _, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64}); err != nil {
		t.Fatal(err)
	}
}

func TestTexNodesBlendModes(t *testing.T) {
	dst := [3]float64{0.4, 0.6, 0.2}
	src := [3]float64{0.7, 0.3, 0.8}

	check := func(mode int, want [3]float64) {
		t.Helper()
		got := blendColor(mode, dst, src, 1.0)
		for k := range 3 {
			if math.Abs(got[k]-want[k]) > 1e-9 {
				t.Errorf("blend %d ch %d: got %v, want %v", mode, k, got[k], want[k])
			}
		}
	}

	check(blendDarken, [3]float64{0.4, 0.3, 0.2})
	check(blendLighten, [3]float64{0.7, 0.6, 0.8})
	check(blendDifference, [3]float64{0.3, 0.3, 0.6})
	check(blendExclusion, [3]float64{
		0.4 + 0.7 - 2*0.4*0.7,
		0.6 + 0.3 - 2*0.6*0.3,
		0.2 + 0.8 - 2*0.2*0.8,
	})
	check(blendColorDodge, [3]float64{
		min(1.0, 0.4/(1.0-0.7)),
		min(1.0, 0.6/(1.0-0.3)),
		min(1.0, 0.2/(1.0-0.8)),
	})
	check(blendColorBurn, [3]float64{
		max(0.0, 1.0-(1.0-0.4)/0.7),
		max(0.0, 1.0-(1.0-0.6)/0.3),
		max(0.0, 1.0-(1.0-0.2)/0.8),
	})
	check(blendSoftLight, [3]float64{
		(1-0.4)*0.4*0.7 + 0.4*(1-(1-0.4)*(1-0.7)),
		(1-0.6)*0.6*0.3 + 0.6*(1-(1-0.6)*(1-0.3)),
		(1-0.2)*0.2*0.8 + 0.2*(1-(1-0.2)*(1-0.8)),
	})

	// All blend modes parse and synthesize cleanly.
	for _, b := range texBlends {
		doc := "version: 1\ncolor: '#806040'\nlayers:\n  - {pattern: checker, scale: 2, blend: " + b + ", color: ['#4080c0', '#c04080']}\n"
		st := mustTexture(t, doc)
		if _, err := SynthesizeProcTex(ProcTexOptions{Stack: st, Size: 64}); err != nil {
			t.Fatalf("blend %s: %v", b, err)
		}
	}
}

func TestTexNodesValidationErrors(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{"version: 1\nlayers:\n  - {pattern: voronoi, metric: bogus}\n", "unknown metric"},
		{"version: 1\nlayers:\n  - {pattern: wave, wave: square}\n", "does not support"},
		{"version: 1\nlayers:\n  - {pattern: perlin, lacunarity: 0}\n", "lacunarity"},
		{"version: 1\nlayers:\n  - {pattern: musgrave, gain: -1}\n", "gain"},
		{"version: 1\nlayers:\n  - {pattern: checker, scale: 0}\n", "scale"},
		{"version: 1\nlayers:\n  - {pattern: fbm, mapInterp: cubic}\n", "unknown mapInterp"},
		{"version: 1\nlayers:\n  - {pattern: fbm, math: divide}\n", "unknown math"},
		{"version: 1\nlayers:\n  - {pattern: fbm, rampInterp: cubic}\n", "unknown rampInterp"},
		{"version: 1\nlayers:\n  - {pattern: fbm, blend: bogus}\n", "unknown blend"},
		{"version: 1\nlayers:\n  - {pattern: fbm, hsv: [0, -0.5, 1]}\n", "non-negative"},
		{"version: 1\nlayers:\n  - {pattern: fbm, color: [{pos: 1.5, color: '#ffffff'}]}\n", "pos must be in"},
		{"version: 1\nlayers:\n  - {pattern: fbm, color: [{bogus: 1, color: '#ffffff'}]}\n", "unknown colour stop key"},
	}
	for _, tc := range cases {
		st, ds := ParseTexture("bad.texture.yaml", []byte(tc.src))
		if st != nil || len(ds) == 0 {
			t.Errorf("%q: expected error containing %q, got none", tc.src, tc.want)
			continue
		}
		found := false
		for _, d := range ds {
			if strings.Contains(d.Message, tc.want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%q: diagnostics %v do not mention %q", tc.src, ds, tc.want)
		}
	}
}
