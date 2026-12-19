package sceneterraingen

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func nurbsTestPoints() []scenescatter.CurveControlPoint {
	return []scenescatter.CurveControlPoint{
		{Pos: [3]float64{0, 0, 0}},
		{Pos: [3]float64{1, 2, 0}},
		{Pos: [3]float64{3, 2, 1}},
		{Pos: [3]float64{4, 0, 0}},
		{Pos: [3]float64{6, 1, -1}},
	}
}

func nearAxes3(a, b [3]float64, eps float64) bool {
	return math.Abs(a[0]-b[0]) <= eps && math.Abs(a[1]-b[1]) <= eps && math.Abs(a[2]-b[2]) <= eps
}

func TestCurveNURBSEndpointOrderAndWeights(t *testing.T) {
	pts := nurbsTestPoints()
	sample := func(spec scenescatter.CurveMeshSpec) []scenescatter.CurveSample {
		t.Helper()
		s, err := scenescatter.SampleCurve(spec)
		if err != nil {
			t.Fatalf("SampleCurve: %v", err)
		}
		return s
	}

	// Endpoint clamps the curve onto its first and last control points; the uniform knot vector does not.
	clamped := sample(scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineNURBS, Endpoint: true, Segments: 8, Points: pts})
	if !nearAxes3(clamped[0].Pos, pts[0].Pos, 1e-9) || !nearAxes3(clamped[len(clamped)-1].Pos, pts[4].Pos, 1e-9) {
		t.Fatalf("endpoint curve misses its end points: %v .. %v", clamped[0].Pos, clamped[len(clamped)-1].Pos)
	}
	// Order 4 over 5 points has 2 knot spans of 8 segments each.
	if len(clamped) != 2*8+1 {
		t.Fatalf("endpoint order-4 samples = %d, want 17", len(clamped))
	}
	uniform := sample(scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineNURBS, Segments: 8, Points: pts})
	if nearAxes3(uniform[0].Pos, pts[0].Pos, 1e-3) {
		t.Fatalf("uniform NURBS should start inside the hull, got %v", uniform[0].Pos)
	}
	// A uniform cubic B-spline starts at (P0 + 4 P1 + P2) / 6.
	want := [3]float64{(0 + 4 + 3) / 6.0, (0 + 8 + 2) / 6.0, (0 + 0 + 1) / 6.0}
	if !nearAxes3(uniform[0].Pos, want, 1e-9) {
		t.Fatalf("uniform cubic start = %v, want %v", uniform[0].Pos, want)
	}

	// Order 2 is the control polygon itself.
	linear := sample(scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineNURBS, Order: 2, Segments: 4, Points: pts})
	for i, p := range pts {
		if !nearAxes3(linear[i*4].Pos, p.Pos, 1e-9) {
			t.Fatalf("order-2 sample %d = %v, want control point %v", i*4, linear[i*4].Pos, p.Pos)
		}
	}

	// An order above the point count drops to the point count, like Blender.
	_, st, err := BuildCurveMesh(scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineNURBS, Order: 6, Endpoint: true, Points: pts[:3]})
	if err != nil {
		t.Fatalf("BuildCurveMesh order 6 on 3 points: %v", err)
	}
	if st.Order != 3 || st.Spline != scenescatter.CurveSplineNURBS {
		t.Fatalf("stats order = %d spline = %s, want 3 nurbs", st.Order, st.Spline)
	}

	// A heavier weight pulls the curve toward its point.
	mid := func(w float64) float64 {
		p := append([]scenescatter.CurveControlPoint(nil), pts...)
		p[2].Weight = f64ptr(w)
		s := sample(scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineNURBS, Endpoint: true, Segments: 8, Points: p})
		best := math.Inf(1)
		for _, c := range s {
			best = min(best, scenecore1.CVecDist(c.Pos, pts[2].Pos))
		}
		return best
	}
	if d1, d5 := mid(1), mid(5); d5 >= d1*0.5 {
		t.Fatalf("weight 5 distance %v should be well under weight 1 distance %v", d5, d1)
	}

	// Per-point radius rides the same basis: a clamped curve starts and ends at its end radii.
	r := append([]scenescatter.CurveControlPoint(nil), pts...)
	r[0].Radius = f64ptr(2)
	r[4].Radius = f64ptr(0.5)
	rs := sample(scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineNURBS, Endpoint: true, Segments: 8, Points: r})
	if math.Abs(rs[0].Radius-2) > 1e-9 || math.Abs(rs[len(rs)-1].Radius-0.5) > 1e-9 {
		t.Fatalf("clamped radius ends = %v, %v, want 2, 0.5", rs[0].Radius, rs[len(rs)-1].Radius)
	}
}

func TestCurveNURBSClosedSeamAndDeterminism(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{
		Spline:          scenescatter.CurveSplineNURBS,
		Order:           3,
		Closed:          true,
		Segments:        6,
		ProfileSegments: 8,
		UVScale:         f64ptr(2),
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{2, 0, 0}},
			{Pos: [3]float64{0, 0.5, 2}, Weight: f64ptr(2)},
			{Pos: [3]float64{-2, 0, 0}},
			{Pos: [3]float64{0, -0.5, -2}},
		},
	}
	s, err := scenescatter.SampleCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	// A periodic spline over 4 points has 4 knot spans and ends exactly where it starts.
	if len(s) != 4*6+1 || s[0].Pos != s[len(s)-1].Pos {
		t.Fatalf("closed samples = %d, seam %v vs %v", len(s), s[0].Pos, s[len(s)-1].Pos)
	}
	// The seam is smooth: the curve keeps its direction across it.
	in := scenescatter.CVecNormalize(scenescatter.SVecSub(s[len(s)-1].Pos, s[len(s)-2].Pos))
	out := scenescatter.CVecNormalize(scenescatter.SVecSub(s[1].Pos, s[0].Pos))
	if scenescatter.CVecDot(in, out) < 0.98 {
		t.Fatalf("closed seam turns: in %v out %v", in, out)
	}

	scA, stA, err := BuildCurveMesh(spec)
	if err != nil {
		t.Fatal(err)
	}
	scB, stB, err := BuildCurveMesh(spec)
	if err != nil {
		t.Fatal(err)
	}
	if stA != stB || !stA.Closed || stA.Caps {
		t.Fatalf("closed stats %+v vs %+v", stA, stB)
	}
	a, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("closed NURBS GLB bytes differ between runs")
	}
	// V tiles along cumulative arc length: the last ring sits at arcLength * uvScale.
	m := scA.Built.Drawables[0].Parts[0].Mesh
	lastV := float64(m.UVs[len(m.UVs)-1].Y)
	if math.Abs(lastV-stA.ArcLength*2) > 1e-3 {
		t.Fatalf("last V = %v, want arc length %v * 2", lastV, stA.ArcLength)
	}
}

func TestCurveTaperCurveScalesRings(t *testing.T) {
	keys := [][2]float64{{0, 0.2}, {0.3, 1.5}, {1, 0}}
	spec := scenescatter.CurveMeshSpec{
		Spline:          scenescatter.CurveSplinePolyline,
		Radius:          0.1,
		Segments:        20,
		ProfileSegments: 8,
		Caps:            boolptr(false),
		TaperCurve:      keys,
		Points:          []scenescatter.CurveControlPoint{{Pos: [3]float64{0, 0, 0}}, {Pos: [3]float64{0, 0, 10}}},
	}
	sc, st, err := BuildCurveMesh(spec)
	if err != nil {
		t.Fatal(err)
	}
	m := sc.Built.Drawables[0].Parts[0].Mesh
	ring := len(m.Positions) / st.SamplePoints
	norm, err := scenescatter.NormalizeCurveSpec(spec)
	if err != nil {
		t.Fatal(err)
	}
	scaleAt := scenescatter.CurveScaleFunc(norm)
	for i := range st.SamplePoints {
		tt := float64(i) / 20
		var r float64
		for j := range ring {
			p := m.Positions[i*ring+j]
			r = max(r, math.Hypot(float64(p.X), float64(p.Y)))
		}
		if want := 0.1 * scaleAt(tt); math.Abs(r-want) > 1e-5 {
			t.Fatalf("ring %d radius %v, want %v", i, r, want)
		}
		// The monotone cubic passes through each key and never overshoots the keys around it.
		if s := scaleAt(tt); s < 0 || s > 1.5+1e-12 {
			t.Fatalf("taper scale %v at t %v leaves [0, 1.5]", s, tt)
		}
		// UVs keep tiling along arc length whatever the radius.
		if v := float64(m.UVs[i*ring].Y); math.Abs(v-tt*10) > 1e-4 {
			t.Fatalf("ring %d V %v, want %v", i, v, tt*10)
		}
	}
	for _, k := range keys {
		if math.Abs(scaleAt(k[0])-k[1]) > 1e-12 {
			t.Fatalf("taper curve misses key %v: %v", k, scaleAt(k[0]))
		}
	}

	// The taper curve multiplies the linear taper.
	lin := 0.5
	norm.Taper = &lin
	if got, want := scenescatter.CurveScaleFunc(norm)(0.3), 1.5*(1+(0.5-1)*0.3); math.Abs(got-want) > 1e-12 {
		t.Fatalf("taper x taper curve = %v, want %v", got, want)
	}
}

func TestCurveNURBSAndTaperValidation(t *testing.T) {
	pts := nurbsTestPoints()
	bad := map[string]scenescatter.CurveMeshSpec{
		"order without nurbs":    {Order: 3, Points: pts},
		"endpoint without nurbs": {Endpoint: true, Points: pts},
		"weight without nurbs":   {Points: []scenescatter.CurveControlPoint{{Pos: [3]float64{0, 0, 0}, Weight: f64ptr(2)}, {Pos: [3]float64{1, 0, 0}}}},
		"order 1":                {Spline: scenescatter.CurveSplineNURBS, Order: 1, Points: pts},
		"order 7":                {Spline: scenescatter.CurveSplineNURBS, Order: 7, Points: pts},
		"zero weight":            {Spline: scenescatter.CurveSplineNURBS, Points: []scenescatter.CurveControlPoint{{Pos: [3]float64{0, 0, 0}, Weight: f64ptr(0)}, {Pos: [3]float64{1, 0, 0}}}},
		"closed endpoint":        {Spline: scenescatter.CurveSplineNURBS, Closed: true, Endpoint: true, Points: pts},
		"nurbs sag":              {Spline: scenescatter.CurveSplineNURBS, Sag: 0.5, Points: pts},
		"one taper key":          {TaperCurve: [][2]float64{{0, 1}}, Points: pts},
		"taper t out of range":   {TaperCurve: [][2]float64{{0, 1}, {1.5, 1}}, Points: pts},
		"taper t not increasing": {TaperCurve: [][2]float64{{0, 1}, {0.5, 1}, {0.5, 2}}, Points: pts},
		"negative taper scale":   {TaperCurve: [][2]float64{{0, 1}, {1, -1}}, Points: pts},
	}
	for name, spec := range bad {
		if _, _, err := BuildCurveMesh(spec); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := scenescatter.ParseCurveTaperFlag("0,1;1"); err == nil {
		t.Error("expected error for a key without a scale")
	}
	keys, err := scenescatter.ParseCurveTaperFlag(" 0,0.2; 0.5,1 ;1,0 ")
	if err != nil || len(keys) != 3 || keys[1] != [2]float64{0.5, 1} {
		t.Fatalf("ParseCurveTaperFlag = %v, %v", keys, err)
	}

	yamlDoc := `
spline: nurbs
order: 3
endpoint: true
taperCurve: [[0, 1], [1, 0.25]]
points:
  - [0, 0, 0]
  - pos: [1, 1, 0]
    weight: 3
  - [2, 0, 0]
`
	spec, err := scenescatter.ParseCurveSpec([]byte(yamlDoc))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Order != 3 || !spec.Endpoint || len(spec.TaperCurve) != 2 || spec.Points[1].Weight == nil || *spec.Points[1].Weight != 3 {
		t.Fatalf("parsed spec %+v", spec)
	}
	if _, _, err := BuildCurveMesh(spec); err != nil {
		t.Fatal(err)
	}
}
