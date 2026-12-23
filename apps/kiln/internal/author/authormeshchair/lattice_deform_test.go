package authormeshchair

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// latdMakePrismBuilt builds a subdivided square prism along axisIdx (x=0, y=1, z=2) spanning [axisStart, axisStart+length] with `steps` segments and a square cross-section centred at (cU, cV) with half-width `halfW`.
func latdMakePrismBuilt(axisIdx int, axisStart, length, cU, cV, halfW float64, steps int) *scenemodel.Built {
	uIdx := (axisIdx + 1) % 3
	vIdx := (axisIdx + 2) % 3

	corners := [4][2]float64{
		{-halfW, -halfW},
		{+halfW, -halfW},
		{+halfW, +halfW},
		{-halfW, +halfW},
	}

	positions := make([]math3d.Vec3, 0, (steps+1)*4)
	uvs := make([]math3d.Vec2, 0, (steps+1)*4)
	for s := 0; s <= steps; s++ {
		frac := float64(s) / float64(steps)
		aVal := axisStart + frac*length
		for c := range 4 {
			var p [3]float64
			p[axisIdx] = aVal
			p[uIdx] = cU + corners[c][0]
			p[vIdx] = cV + corners[c][1]
			positions = append(positions, math3d.Vec3{
				X: float32(p[0]),
				Y: float32(p[1]),
				Z: float32(p[2]),
			})
			uvs = append(uvs, math3d.Vec2{
				X: float32(c) / 4.0,
				Y: float32(frac),
			})
		}
	}

	var indices []uint32
	for s := 0; s < steps; s++ {
		base := uint32(s * 4)
		next := uint32((s + 1) * 4)
		for c := range 4 {
			cNext := uint32((c + 1) % 4)
			v0 := base + uint32(c)
			v1 := base + cNext
			v2 := next + cNext
			v3 := next + uint32(c)
			indices = append(indices, v0, v1, v2, v0, v2, v3)
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		UVs:       uvs,
		Indices:   indices,
	}
	msphRecalcSmoothNormals(&mesh)
	_ = mesh.GenerateTangents()

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prism")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prism": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prism",
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "pillar",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.6,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func latdTestPrism() *scenemodel.Built {
	// Square prism along y spanning [0, 2] with half-width 0.5 and 8 segments.
	return latdMakePrismBuilt(1, 0, 2, 0, 0, 0.5, 8)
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
	other := latdMakePrismBuilt(1, 0, 2, 3, 0, 0.5, 2)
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
		{Res: [3]int{2, 2, 2}, Cage: LatticeCage{TopScaleX: 1, TopScaleZ: 1, BottomScaleX: 1, BottomScaleZ: 1, FrontScaleY: 1, BackScaleY: -1}},
		{Res: [3]int{2, 2, 2}, Cage: LatticeCage{TopScaleX: 1, TopScaleZ: 1, BottomScaleX: 1, BottomScaleZ: 1, FrontScaleY: 1, BackScaleY: 1, TopShiftX: math.Inf(1)}},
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

// latdTestPillar is a 2x2x2 box (x and z in [-1, 1], y in [0, 2]) in four 0.5 m rings, each ring holding the four corners and an off-centre point (0.3, y, -0.2).
func latdTestPillar() *scenemodel.Built {
	var pos []math3d.Vec3
	for r := range 5 {
		y := float32(r) * 0.5
		pos = append(pos, math3d.Vec3{X: -1, Y: y, Z: -1}, math3d.Vec3{X: 1, Y: y, Z: -1}, math3d.Vec3{X: 1, Y: y, Z: 1}, math3d.Vec3{X: -1, Y: y, Z: 1}, math3d.Vec3{X: 0.3, Y: y, Z: -0.2})
	}
	var idx []uint32
	for r := range uint32(4) {
		b, t := r*5, (r+1)*5
		for s := range uint32(4) {
			n := (s + 1) % 4
			idx = append(idx, b+s, b+n, t+n, b+s, t+n, t+s)
		}
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("pillar")
	root.AddChild(node)
	return &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"pillar": node}, Drawables: []*scenemodel.Drawable{{Node: node, Object: "pillar", Parts: []scenemodel.Part{{Mesh: render3d.Mesh{Positions: pos, Indices: idx}}}}}, Meshes: 1, Materials: 1}
}

// TestLatticeCageMatchesMeshlattice holds the cage presets and flags to the numbers kiln meshlattice produced at -resolution 2,2,2 before it was merged into kiln lattice: vertex 6, (1, 0.5, -1) on the pillar, with -top-scale-x 1.3 -top-shift-z 0.2 -back-scale-y 0.8 -bottom-scale-z 0.9.
func TestLatticeCageMatchesMeshlattice(t *testing.T) {
	cases := []struct {
		preset, interp string
		strength       float64
		want           [3]float64
	}{
		{"none", "linear", 0.6, [3]float64{1.045, 0.44, -0.925}},
		{"none", "smooth", 1, [3]float64{1.046875, 0.4375, -0.884375}},
		{"cartoon-lean", "linear", 1, [3]float64{1.08125, 0.4, -0.79375}},
		{"cartoon-lean", "smooth", 1.7, [3]float64{0.95882815, 0.39375, -0.6310469}},
		{"keystone", "smooth", 1, [3]float64{0.896875, 0.4375, -0.884375}},
		{"wedge", "linear", 1.7, [3]float64{1.1275, 0.33, -0.7875}},
		{"squash-stretch", "linear", 1, [3]float64{1.2848707, 0.28, -1.0555865}},
		{"perspective", "linear", 1.7, [3]float64{0.487875, 0.126, -0.7875}},
		{"perspective", "smooth", 0.6, [3]float64{0.80828124, 0.4175, -0.930625}},
	}
	for _, c := range cases {
		b := latdTestPillar()
		opts := DefaultLatticeDeformOptions()
		opts.Preset, opts.Interp, opts.Strength = c.preset, c.interp, c.strength
		opts.Cage.TopScaleX, opts.Cage.TopShiftZ, opts.Cage.BackScaleY, opts.Cage.BottomScaleZ = 1.3, 0.2, 0.8, 0.9
		rep, err := LatticeDeformBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Cage == nil || rep.Cage.TopScaleX != 1.3 {
			t.Fatalf("%s: report cage %+v", c.preset, rep.Cage)
		}
		got := b.Drawables[0].Parts[0].Mesh.Positions[6]
		for a, g := range [3]float32{got.X, got.Y, got.Z} {
			if math.Abs(float64(g)-c.want[a]) > 1e-5 {
				t.Fatalf("%s %s strength %v: vertex 6 = %v, want %v", c.preset, c.interp, c.strength, got, c.want)
			}
		}
	}
}

func TestLatticeCagePresets(t *testing.T) {
	run := func(preset string, strength float64) []math3d.Vec3 {
		b := latdTestPillar()
		opts := DefaultLatticeDeformOptions()
		opts.Preset, opts.Interp, opts.Strength = preset, "linear", strength
		if _, err := LatticeDeformBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts[0].Mesh.Positions
	}
	near := func(got float32, want float64) bool { return math.Abs(float64(got)-want) < 1e-5 }

	// Bottom ring holds vertices 0..3, top ring 20..23.
	if p := run("keystone", 1); !near(p[1].X-p[0].X, 1.5) || !near(p[21].X-p[20].X, 2.6) || !near(p[2].Z, 1) {
		t.Fatalf("keystone: bottom width %v, top width %v", p[1].X-p[0].X, p[21].X-p[20].X)
	}
	if p := run("wedge", 1); !near(p[20].Y, 2) || !near(p[22].Y, 0.5) || !near(p[2].Y, 0) {
		t.Fatalf("wedge: back top %v, front top %v, front bottom %v", p[20].Y, p[22].Y, p[2].Y)
	}
	p := run("squash-stretch", 1)
	dx, dy, dz := float64(p[21].X-p[20].X), float64(p[22].Y-p[2].Y), float64(p[22].Z-p[21].Z)
	if math.Abs(dy-1.4) > 1e-5 || math.Abs(dx*dy*dz-8) > 1e-3 {
		t.Fatalf("squash-stretch: size %v x %v x %v", dx, dy, dz)
	}
	if p := run("perspective", 1); !near(p[21].X-p[20].X, 1.3) || !near(p[22].X-p[23].X, 2) || !near(p[20].Y, 1.4) || !near(p[22].Y, 2) {
		t.Fatalf("perspective: back top %v..%v y %v, front top %v..%v y %v", p[20].X, p[21].X, p[20].Y, p[23].X, p[22].X, p[22].Y)
	}
	if p := run("cartoon-lean", 1); p[1].X-p[0].X >= 2 || p[21].X-p[20].X <= 2 || (p[20].X+p[21].X)/2 <= 0.1 || (p[20].Z+p[23].Z)/2 <= 0.05 {
		t.Fatalf("cartoon-lean: bottom width %v, top %v..%v", p[1].X-p[0].X, p[20], p[21])
	}
	orig := latdTestPillar().Drawables[0].Parts[0].Mesh.Positions
	for i, q := range run("cartoon-lean", 0) {
		if q != orig[i] {
			t.Fatalf("strength 0 moved vertex %d", i)
		}
	}
}

func TestLatticeCageAtHigherResolution(t *testing.T) {
	// The cage is linear in each axis, so a linear lattice of any resolution reproduces the 2x2x2 cage.
	var want []math3d.Vec3
	for _, res := range [][3]int{{2, 2, 2}, {3, 5, 4}} {
		b := latdTestPillar()
		opts := DefaultLatticeDeformOptions()
		opts.Res, opts.Preset, opts.Interp, opts.Strength = res, "keystone", "linear", 1
		opts.Cage.TopShiftX = 0.4
		if _, err := LatticeDeformBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		got := b.Drawables[0].Parts[0].Mesh.Positions
		if want == nil {
			want = got
			continue
		}
		for i := range got {
			if math.Abs(float64(got[i].X-want[i].X))+math.Abs(float64(got[i].Y-want[i].Y))+math.Abs(float64(got[i].Z-want[i].Z)) > 1e-5 {
				t.Fatalf("res %v vertex %d = %v, want %v", res, i, got[i], want[i])
			}
		}
	}
}

func TestLatticeSmoothInterp(t *testing.T) {
	for _, interp := range []string{"linear", "smooth"} {
		b := latdTestPillar()
		opts := DefaultLatticeDeformOptions()
		opts.Interp, opts.Cage.TopScaleX, opts.Strength = interp, 2, 1
		if _, err := LatticeDeformBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		// Ring 1 sits a quarter of the way up: linear moves x = 1 to 1.25, smoothstep(0.25) = 0.15625 to 1.15625; the top ring reaches 2 either way.
		want := map[string]float64{"linear": 1.25, "smooth": 1.15625}[interp]
		if math.Abs(float64(pos[6].X)-want) > 1e-5 || math.Abs(float64(pos[21].X)-2) > 1e-5 {
			t.Fatalf("%s: ring 1 x %v (want %v), top x %v", interp, pos[6].X, want, pos[21].X)
		}
	}
}
