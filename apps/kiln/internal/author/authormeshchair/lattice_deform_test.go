package authormeshchair

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func latdTestPrism() *scenemodel.Built {
	// Square prism along y spanning [0, 2] with half-width 0.5 and 8 segments.
	return mtwsMakePrismBuilt(1, 0, 2, 0, 0, 0.5, 8)
}

func latdPositions(b *scenemodel.Built) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			out = append(out, p.Mesh.Positions...)
		}
	}
	return out
}

func TestLatticeWeightsPartitionOfUnity(t *testing.T) {
	for _, interp := range []string{"linear", "cardinal", "catmull-rom", "bspline"} {
		for _, u := range []float64{0, 0.25, 0.5, 0.9} {
			w := latticeWeights(u, interp)
			if sum := w[0] + w[1] + w[2] + w[3]; math.Abs(sum-1) > 1e-12 {
				t.Errorf("%s t=%v: weights sum %v, want 1", interp, u, sum)
			}
		}
	}
}

func TestLatticeIdentityLeavesMeshUnchanged(t *testing.T) {
	for _, interp := range []string{"linear", "cardinal", "catmull-rom", "bspline"} {
		for _, res := range [][3]int{{2, 2, 2}, {3, 4, 5}, {1, 3, 1}} {
			b := latdTestPrism()
			before := latdPositions(b)
			normals := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Normals...)
			opts := DefaultLatticeDeformOptions()
			opts.Res, opts.Interp = res, interp
			rep, err := LatticeDeformBuilt(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.VerticesMoved != 0 || rep.MaxDisplacement != 0 || rep.DisplacedPoints != 0 {
				t.Fatalf("%s %v: identity lattice moved geometry: %+v", interp, res, rep)
			}
			after := latdPositions(b)
			for i := range before {
				if before[i] != after[i] {
					t.Fatalf("%s %v: vertex %d moved %v -> %v", interp, res, i, before[i], after[i])
				}
			}
			for i, n := range b.Drawables[0].Parts[0].Mesh.Normals {
				if n != normals[i] {
					t.Fatalf("%s %v: normal %d changed", interp, res, i)
				}
			}
		}
	}
}

func TestLatticeUniformOffsetTranslates(t *testing.T) {
	for _, interp := range []string{"linear", "bspline", "cardinal"} {
		b := latdTestPrism()
		before := latdPositions(b)
		opts := DefaultLatticeDeformOptions()
		opts.Res, opts.Interp = [3]int{3, 3, 3}, interp
		for k := range 3 {
			for j := range 3 {
				for i := range 3 {
					opts.Points = append(opts.Points, LatticePointOffset{I: i, J: j, K: k, Offset: [3]float64{0.1, -0.2, 0.3}})
				}
			}
		}
		if _, err := LatticeDeformBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		for i, p := range latdPositions(b) {
			want := [3]float64{float64(before[i].X) + 0.1, float64(before[i].Y) - 0.2, float64(before[i].Z) + 0.3}
			if math.Abs(float64(p.X)-want[0]) > 1e-5 || math.Abs(float64(p.Y)-want[1]) > 1e-5 || math.Abs(float64(p.Z)-want[2]) > 1e-5 {
				t.Fatalf("%s: vertex %d = %v, want %v", interp, i, p, want)
			}
		}
	}
}

func TestLatticeCornerPointMovesNearbyVertices(t *testing.T) {
	// Lattice spans x,z in [-0.5, 0.5] and y in [0, 2]; point (1,1,1) is the corner at (0.5, 2, 0.5).
	near := math3d.Vec3{X: 0.5, Y: 2, Z: 0.5}
	far := math3d.Vec3{X: -0.5, Y: 0, Z: -0.5}
	offset := [3]float64{0.3, 0.4, 0}

	b := latdTestPrism()
	before := latdPositions(b)
	opts := DefaultLatticeDeformOptions()
	opts.Interp = "linear"
	opts.Points = []LatticePointOffset{{I: 1, J: 1, K: 1, Offset: offset}}
	rep, err := LatticeDeformBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.DisplacedPoints != 1 || rep.VerticesMoved == 0 {
		t.Fatalf("report %+v", rep)
	}
	for i, p := range latdPositions(b) {
		switch before[i] {
		case near:
			// Linear interpolation passes through control points, so the corner vertex follows its point exactly.
			if math.Abs(float64(p.X)-0.8) > 1e-6 || math.Abs(float64(p.Y)-2.4) > 1e-6 || p.Z != 0.5 {
				t.Fatalf("corner vertex moved to %v, want (0.8, 2.4, 0.5)", p)
			}
		case far:
			if p != far {
				t.Fatalf("opposite corner moved to %v", p)
			}
		}
	}

	// B-spline approximates: the corner vertex still moves the most and the opposite corner barely moves.
	b = latdTestPrism()
	opts.Interp = "bspline"
	if _, err := LatticeDeformBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	var dNear, dFar float64
	for i, p := range latdPositions(b) {
		dx, dy, dz := float64(p.X-before[i].X), float64(p.Y-before[i].Y), float64(p.Z-before[i].Z)
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		switch before[i] {
		case near:
			dNear = d
		case far:
			dFar = d
		}
	}
	if dNear <= dFar || dNear < 0.1 {
		t.Fatalf("bspline: near corner moved %v, far corner %v", dNear, dFar)
	}
}

func TestLatticePresets(t *testing.T) {
	radiusAt := func(b *scenemodel.Built, y float32) float64 {
		r := 0.0
		for _, p := range latdPositions(b) {
			if math.Abs(float64(p.Y-y)) < 0.13 {
				r = max(r, math.Hypot(float64(p.X), float64(p.Z)))
			}
		}
		return r
	}
	orig := radiusAt(latdTestPrism(), 1)

	bulge := latdTestPrism()
	opts := DefaultLatticeDeformOptions()
	opts.Res, opts.Preset, opts.Interp = [3]int{2, 5, 2}, "bulge", "linear"
	if _, err := LatticeDeformBuilt(bulge, opts); err != nil {
		t.Fatal(err)
	}
	if got := radiusAt(bulge, 1); got <= orig*1.2 {
		t.Fatalf("bulge middle radius %v, want > %v", got, orig*1.2)
	}

	pinch := latdTestPrism()
	opts.Preset = "pinch"
	if _, err := LatticeDeformBuilt(pinch, opts); err != nil {
		t.Fatal(err)
	}
	if got := radiusAt(pinch, 1); got >= orig*0.8 {
		t.Fatalf("pinch middle radius %v, want < %v", got, orig*0.8)
	}

	taper := latdTestPrism()
	opts.Res, opts.Preset = [3]int{2, 2, 2}, "taper"
	if _, err := LatticeDeformBuilt(taper, opts); err != nil {
		t.Fatal(err)
	}
	if top, bottom := radiusAt(taper, 2), radiusAt(taper, 0); top >= bottom*0.75 {
		t.Fatalf("taper top radius %v, bottom %v", top, bottom)
	}

	twist := latdTestPrism()
	opts.Res, opts.Preset, opts.Strength = [3]int{2, 9, 2}, "twist", 0.5
	rep, err := LatticeDeformBuilt(twist, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.VerticesMoved == 0 {
		t.Fatal("twist moved nothing")
	}
	for _, n := range twist.Drawables[0].Parts[0].Mesh.Normals {
		if l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)); math.Abs(l-1) > 1e-4 {
			t.Fatalf("twist normal length %v", l)
		}
	}
}

func TestLatticeDeterministic(t *testing.T) {
	run := func() []math3d.Vec3 {
		b := latdTestPrism()
		opts := DefaultLatticeDeformOptions()
		opts.Res, opts.Preset = [3]int{3, 4, 3}, "twist"
		opts.Points = []LatticePointOffset{{I: 2, J: 3, K: 0, Offset: [3]float64{0.1, 0.2, -0.3}}}
		if _, err := LatticeDeformBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		return append(latdPositions(b), b.Drawables[0].Parts[0].Mesh.Normals...)
	}
	a, b := run(), run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("run differs at %d: %v vs %v", i, a[i], b[i])
		}
	}
}

func TestLatticeGroupMask(t *testing.T) {
	b := latdTestPrism()
	other := mtwsMakePrismBuilt(1, 0, 2, 3, 0, 0.5, 2)
	other.Drawables[0].Object = "wall"
	other.Drawables[0].Node.Name = "wall"
	b.Drawables = append(b.Drawables, other.Drawables[0])
	wallBefore := append([]math3d.Vec3(nil), other.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultLatticeDeformOptions()
	opts.Preset, opts.Groups = "taper", []string{"PRISM"}
	rep, err := LatticeDeformBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.PrimitivesProcessed != 1 || rep.VerticesMoved == 0 || rep.LatticeMax[0] > 0.5+1e-6 {
		t.Fatalf("report %+v", rep)
	}
	for i, p := range b.Drawables[1].Parts[0].Mesh.Positions {
		if p != wallBefore[i] {
			t.Fatalf("unmatched drawable vertex %d moved", i)
		}
	}
}

func TestLatticeOptionErrors(t *testing.T) {
	cases := []LatticeDeformOptions{
		{Res: [3]int{0, 2, 2}},
		{Res: [3]int{2, 2, 65}},
		{Res: [3]int{2, 2, 2}, Interp: "cubic"},
		{Res: [3]int{2, 2, 2}, Preset: "melt"},
		{Res: [3]int{2, 2, 2}, Axis: "w"},
		{Res: [3]int{2, 2, 2}, Strength: math.NaN()},
		{Res: [3]int{2, 2, 2}, Preset: "bulge"},
		{Res: [3]int{2, 2, 2}, Points: []LatticePointOffset{{I: 2}}},
	}
	for i, o := range cases {
		if err := NormalizeLatticeDeformOptions(&o); err == nil {
			t.Errorf("case %d: expected error for %+v", i, o)
		}
	}
	if _, err := ParseLatticePoints("0,0,0:1,2"); err == nil {
		t.Error("expected error for short offset")
	}
	pts, err := ParseLatticePoints("0,1,0:0.5,0,0; 1,1,1:0,-1,0;")
	if err != nil || len(pts) != 2 || pts[1].Offset[1] != -1 || pts[0].J != 1 {
		t.Fatalf("ParseLatticePoints = %+v, %v", pts, err)
	}
	if _, err := ParseLatticeRes("2,2"); err == nil {
		t.Error("expected error for two-component res")
	}
}
