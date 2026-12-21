package authorseamrepair

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sdefTestCurves are the progression curves with their reference formulas.
var sdefTestCurves = []struct {
	curve BendCurve
	fn    func(float64) float64
}{
	{BendCurveLinear, func(t float64) float64 { return t }},
	{BendCurveSmooth, func(t float64) float64 { return t * t * (3 - 2*t) }},
	{BendCurveQuadratic, func(t float64) float64 { return t * t }},
	{BendCurveBulge, func(t float64) float64 { return math.Sin(math.Pi * t) }},
}

// sdefBeamAlong returns makeTestBeam laid along the given axis: the beam's height runs along axis and its cross-section spans the other two.
func sdefBeamAlong(axis BendAxis, width, height float64, seg int) render3d.Mesh {
	m := makeTestBeam(width, height, seg)
	for i, p := range m.Positions {
		switch axis {
		case BendAxisX:
			m.Positions[i] = math3d.Vec3{X: p.Y, Y: p.X, Z: p.Z}
		case BendAxisZ:
			m.Positions[i] = math3d.Vec3{X: p.X, Y: p.Z, Z: p.Y}
		}
	}
	m.Normals = nil
	m.Tangents = nil
	return m
}

func sdefNoNormals(o BendOptions) BendOptions {
	o.RecalcNormals = false
	o.RecalcNormalsSet = true
	return o
}

func TestSimpleDeformTaperCurves(t *testing.T) {
	const factor = 0.6
	for _, tc := range sdefTestCurves {
		t.Run(string(tc.curve), func(t *testing.T) {
			beam := makeTestBeam(2.0, 4.0, 4)
			out, rep, err := BendMesh(beam, sdefNoNormals(BendOptions{Mode: BendModeTaper, Axis: BendAxisY, Factor: factor, FactorSet: true, Curve: tc.curve}))
			if err != nil {
				t.Fatalf("BendMesh: %v", err)
			}
			if want := sdefReportCurve(tc.curve); rep.Curve != want {
				t.Fatalf("report curve = %q, want %q", rep.Curve, want)
			}
			for i, p := range out.Positions {
				o := beam.Positions[i]
				scale := 1 + factor*tc.fn(float64(o.Y)/4.0)
				if math.Abs(float64(p.X)-float64(o.X)*scale) > 1e-5 || math.Abs(float64(p.Z)-float64(o.Z)*scale) > 1e-5 || p.Y != o.Y {
					t.Fatalf("vertex %d at y=%.2f: got %v, want x,z scaled by %.5f from %v", i, o.Y, p, scale, o)
				}
			}
		})
	}
}

func TestSimpleDeformTwistCurves(t *testing.T) {
	const angle = 120.0
	for _, tc := range sdefTestCurves {
		t.Run(string(tc.curve), func(t *testing.T) {
			beam := makeTestBeam(2.0, 4.0, 4)
			out, _, err := BendMesh(beam, sdefNoNormals(BendOptions{Mode: BendModeTwist, Axis: BendAxisY, AngleDeg: angle, AngleSet: true, Curve: tc.curve}))
			if err != nil {
				t.Fatalf("BendMesh: %v", err)
			}
			for i, p := range out.Positions {
				o := beam.Positions[i]
				theta := angle * math.Pi / 180 * tc.fn(float64(o.Y)/4.0)
				c, s := math.Cos(theta), math.Sin(theta)
				wantX := float64(o.X)*c - float64(o.Z)*s
				wantZ := float64(o.X)*s + float64(o.Z)*c
				if math.Abs(float64(p.X)-wantX) > 1e-5 || math.Abs(float64(p.Z)-wantZ) > 1e-5 {
					t.Fatalf("vertex %d at y=%.2f: got (%.5f, %.5f), want (%.5f, %.5f)", i, o.Y, p.X, p.Z, wantX, wantZ)
				}
			}
		})
	}
}

// TestSimpleDeformTwistDirection holds the rotation direction per axis: a positive angle turns the far end counter-clockwise in the plane (b, c) of the secondary and tertiary axes, which is right-handed about x and z and left-handed about y.
func TestSimpleDeformTwistDirection(t *testing.T) {
	cases := []struct {
		axis BendAxis
		a    int
		b, c int
	}{
		{BendAxisX, 0, 1, 2},
		{BendAxisY, 1, 0, 2},
		{BendAxisZ, 2, 0, 1},
	}
	for _, tc := range cases {
		t.Run(string(tc.axis), func(t *testing.T) {
			beam := sdefBeamAlong(tc.axis, 1.0, 2.0, 4)
			out, _, err := BendMesh(beam, sdefNoNormals(BendOptions{Mode: BendModeTwist, Axis: tc.axis, AngleDeg: 90, AngleSet: true}))
			if err != nil {
				t.Fatalf("BendMesh: %v", err)
			}
			checked := 0
			for i, p := range out.Positions {
				o := sdefVec(beam.Positions[i])
				g := sdefVec(p)
				if math.Abs(o[tc.a]-2.0) > 1e-6 {
					continue
				}
				checked++
				// A 90 degree turn maps (b, c) to (-c, b).
				if math.Abs(g[tc.b]+o[tc.c]) > 1e-5 || math.Abs(g[tc.c]-o[tc.b]) > 1e-5 {
					t.Fatalf("far vertex %d: got %v from %v", i, g, o)
				}
			}
			if checked == 0 {
				t.Fatal("no far-end vertices")
			}
		})
	}
}

func TestSimpleDeformCurveNeedsTwistOrTaper(t *testing.T) {
	beam := makeTestBeam(1.0, 2.0, 4)
	for _, mode := range []BendMode{BendModeBend, BendModeStretch} {
		if _, _, err := BendMesh(beam, BendOptions{Mode: mode, Curve: BendCurveSmooth}); err == nil {
			t.Errorf("mode %s with a smooth curve: expected an error", mode)
		}
	}
	if _, _, err := BendMesh(beam, BendOptions{Mode: BendModeTwist, Curve: "ease-in"}); err == nil {
		t.Error("curve ease-in: expected an error")
	}
	// A bulge taper returns to the original width at the far end.
	out, _, err := BendMesh(beam, sdefNoNormals(BendOptions{Mode: BendModeTaper, Factor: 1, FactorSet: true, Curve: BendCurveBulge}))
	if err != nil {
		t.Fatalf("BendMesh: %v", err)
	}
	for i, p := range out.Positions {
		if o := beam.Positions[i]; math.Abs(float64(o.Y)-2) < 1e-6 && (math.Abs(float64(p.X-o.X)) > 1e-5 || math.Abs(float64(p.Z-o.Z)) > 1e-5) {
			t.Fatalf("far vertex %d moved under a bulge taper: %v -> %v", i, o, p)
		}
	}
}

// TestSimpleDeformBendAxis bends a beam along each axis toward each other axis: the far end swings toward +bend-axis and the third axis stays put.
func TestSimpleDeformBendAxis(t *testing.T) {
	axes := []BendAxis{BendAxisX, BendAxisY, BendAxisZ}
	for _, axis := range axes {
		for _, toward := range axes {
			if toward == axis {
				continue
			}
			t.Run(string(axis)+"->"+string(toward), func(t *testing.T) {
				a, _, _ := sdefAxisIndices(axis)
				b, _, _ := sdefAxisIndices(toward)
				c := 3 - a - b
				beam := sdefBeamAlong(axis, 0.2, 2.0, 24)
				out, rep, err := BendMesh(beam, sdefNoNormals(BendOptions{Mode: BendModeBend, Axis: axis, BendAxis: toward, AngleDeg: 90, AngleSet: true}))
				if err != nil {
					t.Fatalf("BendMesh: %v", err)
				}
				if rep.BendAxis != toward {
					t.Fatalf("report bendAxis = %q, want %q", rep.BendAxis, toward)
				}
				R := 2.0 / (math.Pi / 2)
				var sum [3]float64
				n := 0
				for i, p := range out.Positions {
					o := sdefVec(beam.Positions[i])
					g := sdefVec(p)
					if math.Abs(g[c]-o[c]) > 1e-6 {
						t.Fatalf("vertex %d moved along the third axis: %v -> %v", i, o, g)
					}
					if math.Abs(o[a]-2.0) < 1e-6 {
						for k := range 3 {
							sum[k] += g[k]
						}
						n++
					}
				}
				if math.Abs(sum[a]/float64(n)-R) > 0.02 || math.Abs(sum[b]/float64(n)-R) > 0.02 {
					t.Fatalf("far end centre = %v, want %.4f along %s and %s", sum, R, axis, toward)
				}
			})
		}
	}
	beam := makeTestBeam(0.2, 2.0, 4)
	for _, o := range []BendOptions{
		{Mode: BendModeBend, Axis: BendAxisY, BendAxis: BendAxisY},
		{Mode: BendModeTwist, Axis: BendAxisY, BendAxis: BendAxisZ},
		{Mode: BendModeBend, Axis: BendAxisY, BendAxis: "w"},
	} {
		if _, _, err := BendMesh(beam, o); err == nil {
			t.Errorf("%+v: expected an error", o)
		}
	}
}

// TestSimpleDeformPivotOrigin twists an off-centre beam around its own centre and around the world origin.
func TestSimpleDeformPivotOrigin(t *testing.T) {
	beam := makeTestBeam(2.0, 2.0, 4)
	for i, p := range beam.Positions {
		beam.Positions[i] = math3d.Vec3{X: p.X + 5, Y: p.Y, Z: p.Z + 3}
	}
	out, rep, err := BendMesh(beam, sdefNoNormals(BendOptions{Mode: BendModeTwist, AngleDeg: 180, AngleSet: true}))
	if err != nil {
		t.Fatalf("BendMesh center: %v", err)
	}
	if rep.Pivot != "" {
		t.Fatalf("default pivot reported as %q", rep.Pivot)
	}
	for i, p := range out.Positions {
		if r := math.Hypot(float64(p.X)-5, float64(p.Z)-3); math.Abs(r-math.Sqrt2) > 1e-5 {
			t.Fatalf("vertex %d: distance %v from the beam centre, want %v", i, r, math.Sqrt2)
		}
	}
	out, rep, err = BendMesh(beam, sdefNoNormals(BendOptions{Mode: BendModeTwist, AngleDeg: 180, AngleSet: true, Pivot: BendPivotOrigin}))
	if err != nil {
		t.Fatalf("BendMesh origin: %v", err)
	}
	if rep.Pivot != BendPivotOrigin {
		t.Fatalf("pivot reported as %q", rep.Pivot)
	}
	for i, p := range out.Positions {
		o := beam.Positions[i]
		if math.Abs(float64(o.Y)-2) < 1e-6 && (math.Abs(float64(p.X+o.X)) > 1e-4 || math.Abs(float64(p.Z+o.Z)) > 1e-4) {
			t.Fatalf("far vertex %d: got %v, want x and z of %v negated", i, p, o)
		}
	}
	if _, _, err := BendMesh(beam, BendOptions{Pivot: "corner"}); err == nil {
		t.Error("pivot corner: expected an error")
	}
}

// TestSimpleDeformLODs deforms a part's levels of detail like the part itself, measuring the span and counts from the part alone.
func TestSimpleDeformLODs(t *testing.T) {
	mesh := makeTestBeam(0.5, 2.0, 8)
	lodMesh := makeTestBeam(0.5, 2.0, 2)
	// A taller LOD must not stretch the span the part is twisted over.
	lodMesh.Positions = append(lodMesh.Positions, math3d.Vec3{Y: 10})
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{
		Node: scene3d.NewNode("beam"),
		Parts: []scenemodel.Part{{
			Mesh: mesh,
			LODs: []scenemodel.PartLOD{{Mesh: lodMesh, VertexColors: make([]math3d.Vec4, len(lodMesh.Positions))}},
		}},
	}}}
	rep, err := BendBuilt(b, BendOptions{Mode: BendModeTwist, AngleDeg: 90, AngleSet: true})
	if err != nil {
		t.Fatalf("BendBuilt: %v", err)
	}
	if rep.VerticesTotal != len(mesh.Positions) || rep.BoundsBefore.Max[1] != 2 {
		t.Fatalf("report counts the LOD: total %d of %d, bounds %+v", rep.VerticesTotal, len(mesh.Positions), rep.BoundsBefore)
	}
	lod := b.Drawables[0].Parts[0].LODs[0]
	if len(lod.VertexColors) != len(lod.Mesh.Positions) || len(lod.Mesh.Normals) != len(lod.Mesh.Positions) {
		t.Fatalf("LOD attributes lost: %d colours, %d normals for %d positions", len(lod.VertexColors), len(lod.Mesh.Normals), len(lod.Mesh.Positions))
	}
	checked := 0
	for i, p := range lod.Mesh.Positions {
		o := lodMesh.Positions[i]
		if math.Abs(float64(o.Y)-2) > 1e-6 {
			continue
		}
		checked++
		if math.Abs(float64(p.X+o.Z)) > 1e-5 || math.Abs(float64(p.Z-o.X)) > 1e-5 {
			t.Fatalf("LOD top vertex %d not turned 90 degrees: %v -> %v", i, o, p)
		}
	}
	if checked == 0 {
		t.Fatal("no LOD top vertices")
	}
}

func sdefVec(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}
