package sceneterraingen

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func f64ptr(v float64) *float64 { return &v }

func boolptr(v bool) *bool { return &v }

func TestCurveMeshCatenarySag(t *testing.T) {
	const sag = 0.6
	spec := scenescatter.CurveMeshSpec{
		Spline:          scenescatter.CurveSplinePolyline,
		Profile:         scenescatter.CurveProfileRibbon,
		Width:           0.1,
		Segments:        16,
		Sag:             sag,
		Points:          []scenescatter.CurveControlPoint{{Pos: [3]float64{0, 4, 0}}, {Pos: [3]float64{6, 4, 0}}},
		DoubleSided:     boolptr(true),
		Caps:            boolptr(false),
		UVScale:         f64ptr(1.0),
		VertexColorT:    true,
		ProfileSegments: 8,
	}
	sc, stats, err := BuildCurveMesh(spec)
	if err != nil {
		t.Fatalf("BuildCurveMesh failed: %v", err)
	}
	if stats.ArcLength <= 6.0 {
		t.Fatalf("expected sagged arc length > 6.0, got %v", stats.ArcLength)
	}

	m := sc.Built.Drawables[0].Parts[0].Mesh
	// Ribbon has 2 vertices per ring; ring 0 is at x=0, ring 8 is midpoint x=3, ring 16 is at x=6.
	startY := 0.5 * (m.Positions[0].Y + m.Positions[1].Y)
	midY := 0.5 * (m.Positions[8*2].Y + m.Positions[8*2+1].Y)
	endY := 0.5 * (m.Positions[16*2].Y + m.Positions[16*2+1].Y)

	if math.Abs(float64(startY)-4.0) > 1e-4 {
		t.Errorf("start Y pinned expected 4.0, got %v", startY)
	}
	if math.Abs(float64(endY)-4.0) > 1e-4 {
		t.Errorf("end Y pinned expected 4.0, got %v", endY)
	}
	if math.Abs(float64(midY)-(4.0-sag)) > 1e-4 {
		t.Errorf("midpoint Y expected %v (sag %v), got %v", 4.0-sag, sag, midY)
	}

	// Verify vertex color R encodes normalized arc-length t in [0, 1].
	vc := sc.Built.Drawables[0].Parts[0].VertexColors
	if len(vc) != len(m.Positions) {
		t.Fatalf("expected %d vertex colors, got %d", len(m.Positions), len(vc))
	}
	if math.Abs(float64(vc[0].X)) > 1e-5 {
		t.Errorf("start vertex color R expected 0, got %v", vc[0].X)
	}
	if math.Abs(float64(vc[8*2].X)-0.5) > 1e-4 {
		t.Errorf("midpoint vertex color R expected 0.5, got %v", vc[8*2].X)
	}
	if math.Abs(float64(vc[16*2].X)-1.0) > 1e-5 {
		t.Errorf("end vertex color R expected 1, got %v", vc[16*2].X)
	}
}

func TestCurveMeshBishopFramesNoTwistFlip(t *testing.T) {
	// Planar S-curve in XZ with an inflection point where Frenet-Serret normal would flip 180 degrees.
	spec := scenescatter.CurveMeshSpec{
		Spline:   scenescatter.CurveSplineCatmullRom,
		Profile:  scenescatter.CurveProfileRibbon,
		Width:    0.4,
		Segments: 16,
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{0, 0, 0}},
			{Pos: [3]float64{2, 0, 1}},
			{Pos: [3]float64{4, 0, -1}},
			{Pos: [3]float64{6, 0, 0}},
		},
	}
	sc, _, err := BuildCurveMesh(spec)
	if err != nil {
		t.Fatalf("BuildCurveMesh failed: %v", err)
	}
	m := sc.Built.Drawables[0].Parts[0].Mesh
	// Every ribbon vertex normal must stay pointing upward (+Y) with zero flip across the inflection.
	for i, n := range m.Normals {
		if n.Y < 0.99 {
			t.Fatalf("vertex %d normal flipped across S-curve inflection: %+v", i, n)
		}
	}
}

func TestCurveMeshProfilesTaperTwistClosedAndUVs(t *testing.T) {
	// 1. Rect beam with taper and UV scale
	rectSpec := scenescatter.CurveMeshSpec{
		Spline:   scenescatter.CurveSplinePolyline,
		Profile:  scenescatter.CurveProfileRect,
		Width:    0.4,
		Height:   0.2,
		Segments: 4,
		Taper:    f64ptr(0.5),
		UVScale:  f64ptr(2.0),
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{0, 0, 0}},
			{Pos: [3]float64{0, 0, 5}},
		},
	}
	sc, st, err := BuildCurveMesh(rectSpec)
	if err != nil {
		t.Fatalf("rect BuildCurveMesh failed: %v", err)
	}
	if math.Abs(st.ArcLength-5.0) > 1e-5 {
		t.Fatalf("rect arc length expected 5.0, got %v", st.ArcLength)
	}
	m := sc.Built.Drawables[0].Parts[0].Mesh
	// Rect has 8 vertices per ring, 5 rings -> ring 4 starts at index 32.
	endV := m.UVs[4*8].Y
	if math.Abs(float64(endV)-10.0) > 1e-4 {
		t.Errorf("expected end UV.V = arcLength*uvScale = 10.0, got %v", endV)
	}
	// Check taper at end ring: width 0.4 * 0.5 = 0.2 -> |X| <= 0.1001
	var maxAbsX float64
	for j := 0; j < 8; j++ {
		ax := math.Abs(float64(m.Positions[4*8+j].X))
		if ax > maxAbsX {
			maxAbsX = ax
		}
	}
	if math.Abs(maxAbsX-0.1) > 1e-4 {
		t.Errorf("expected tapered end half-width 0.1, got %v", maxAbsX)
	}

	// 2. Closed loop with twist and no caps
	closedSpec := scenescatter.CurveMeshSpec{
		Spline:          scenescatter.CurveSplineCatmullRom,
		Profile:         scenescatter.CurveProfileCircle,
		Radius:          0.08,
		Segments:        10,
		ProfileSegments: 8,
		TwistDeg:        360,
		Closed:          true,
		Points: []scenescatter.CurveControlPoint{
			{Pos: [3]float64{1, 0, 0}},
			{Pos: [3]float64{0, 0, 1}},
			{Pos: [3]float64{-1, 0, 0}},
			{Pos: [3]float64{0, 0, -1}},
		},
	}
	_, cst, err := BuildCurveMesh(closedSpec)
	if err != nil {
		t.Fatalf("closed BuildCurveMesh failed: %v", err)
	}
	if !cst.Closed || cst.Caps {
		t.Fatalf("closed curve should report Closed=true, Caps=false, got %+v", cst)
	}

	// 3. Custom profile (given CW, must auto-orient CCW) + explicit Bezier handles + YAML parsing
	yamlDoc := `
name: custom_rail
spline: bezier
profile: custom
segments: 8
uvScale: 1.5
color: "#336699"
profilePoints:
  - [-0.1, -0.05]
  - [-0.1, 0.05]
  - [0.1, 0.05]
  - [0.1, -0.05]
points:
  - pos: [0, 0, 0]
    radius: 1.2
    tilt: 15
    handleOut: [0.5, 0.2, 0]
  - [2, 0.5, 0]
`
	parsed, err := scenescatter.ParseCurveSpec([]byte(yamlDoc))
	if err != nil {
		t.Fatalf("ParseCurveSpec failed: %v", err)
	}
	_, yst, err := BuildCurveMesh(parsed)
	if err != nil {
		t.Fatalf("custom YAML BuildCurveMesh failed: %v", err)
	}
	if yst.Profile != scenescatter.CurveProfileCustom || yst.Spline != scenescatter.CurveSplineBezier || !yst.HasTangents || !yst.Caps {
		t.Fatalf("unexpected custom YAML stats: %+v", yst)
	}
}

func TestCurveMeshValidationErrors(t *testing.T) {
	if _, err := scenescatter.ParseCurvePointsFlag("0,0,0"); err == nil {
		t.Error("expected error for single point")
	}
	if _, err := scenescatter.ParseCurveSpec([]byte("unknownField: 1\npoints:\n  - [0,0,0]\n  - [1,0,0]\n")); err == nil {
		t.Error("expected strict YAML error for unknown field")
	}
	_, _, err := BuildCurveMesh(scenescatter.CurveMeshSpec{
		Closed: true,
		Points: []scenescatter.CurveControlPoint{{Pos: [3]float64{0, 0, 0}}, {Pos: [3]float64{1, 0, 0}}},
	})
	if err == nil {
		t.Error("expected error for closed curve with < 3 points")
	}
}
