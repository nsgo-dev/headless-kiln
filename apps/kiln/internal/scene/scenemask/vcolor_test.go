package scenemask

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeConcaveCornerMesh() render3d.Mesh {
	// L-shaped concave corner: horizontal floor (y=0, normal +Y) meeting vertical wall (z=0, normal +Z).
	// Shared crease runs along (x, 0, 0) for x in [-1, 1].
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			// Floor: y=0, z in [0, 2]
			{X: -1, Y: 0, Z: 0}, // 0: crease left
			{X: 1, Y: 0, Z: 0},  // 1: crease right
			{X: 1, Y: 0, Z: 2},  // 2: floor front-right
			{X: -1, Y: 0, Z: 2}, // 3: floor front-left
			{X: 0, Y: 0, Z: 0},  // 4: crease center (deepest concave corner)
			// Wall: z=0, y in [0, 2]
			{X: -1, Y: 2, Z: 0}, // 5: wall top-left
			{X: 1, Y: 2, Z: 0},  // 6: wall top-right
		},
		Indices: []uint32{
			// Floor triangles (CCW looking from +Y -> normal +Y)
			0, 3, 4,
			4, 3, 2,
			4, 2, 1,
			// Wall triangles (CCW looking from +Z -> normal +Z)
			0, 4, 5,
			4, 6, 5,
			4, 1, 6,
		},
	}
}

func makeHardEdgedCubeMesh() render3d.Mesh {
	// 6 faces, 24 split vertices (hard edges) on [-1, 1]^3.
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -1, Y: -1, Z: 1}, {X: 1, Y: -1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: -1, Y: 1, Z: 1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 1, Y: -1, Z: -1}, {X: -1, Y: -1, Z: -1}, {X: -1, Y: 1, Z: -1}, {X: 1, Y: 1, Z: -1}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: -1, Z: 1}, {X: 1, Y: -1, Z: -1}, {X: 1, Y: 1, Z: -1}, {X: 1, Y: 1, Z: 1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -1, Y: -1, Z: -1}, {X: -1, Y: -1, Z: 1}, {X: -1, Y: 1, Z: 1}, {X: -1, Y: 1, Z: -1}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: -1}, {X: -1, Y: 1, Z: -1}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -1, Y: -1, Z: -1}, {X: 1, Y: -1, Z: -1}, {X: 1, Y: -1, Z: 1}, {X: -1, Y: -1, Z: 1}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, v := range f.verts {
			m.Positions = append(m.Positions, v)
			m.Normals = append(m.Normals, f.n)
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func TestVertexColorHeightAndSlope(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: -2, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 2, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: -1, Z: 0}, // downward -> slope 0
			{X: 1, Y: 0, Z: 0},  // vertical -> slope 0
			{X: 0, Y: 1, Z: 0},  // upward   -> slope 1
		},
		Indices: []uint32{0, 1, 2},
	}

	b := makeTestBuilt("tree", m, nil)
	rep, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight})
	if err != nil {
		t.Fatalf("BakeVertexColors(height): %v", err)
	}
	if rep.TotalVertices != 3 || rep.PartsProcessed != 1 || rep.Mode != "height" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	vc := b.Drawables[0].Parts[0].VertexColors
	wantH := []float32{0, 0.5, 1}
	for i, w := range wantH {
		if math.Abs(float64(vc[i].X-w)) > 1e-5 || vc[i].Y != vc[i].X || vc[i].Z != vc[i].X || vc[i].W != 1 {
			t.Errorf("height[%d] = %v, want (%v,%v,%v,1)", i, vc[i], w, w, w)
		}
	}

	b2 := makeTestBuilt("slope", m, nil)
	if _, err := sceneproject.BakeVertexColors(b2, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorSlope}); err != nil {
		t.Fatalf("BakeVertexColors(slope): %v", err)
	}
	vc2 := b2.Drawables[0].Parts[0].VertexColors
	wantS := []float32{0, 0, 1}
	for i, w := range wantS {
		if math.Abs(float64(vc2[i].X-w)) > 1e-5 || vc2[i].W != 1 {
			t.Errorf("slope[%d] = %v, want %v", i, vc2[i], w)
		}
	}
}

func TestVertexColorPositionNormalAndSolid(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -2, Y: 0, Z: 4},
			{X: 2, Y: 4, Z: 4},
			{X: 0, Y: 2, Z: 8},
		},
		Normals: []math3d.Vec3{
			{X: -1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: -1},
		},
		Indices: []uint32{0, 1, 2},
	}

	bPos := makeTestBuilt("pos", m, nil)
	if _, err := sceneproject.BakeVertexColors(bPos, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorPosition}); err != nil {
		t.Fatalf("position: %v", err)
	}
	vcPos := bPos.Drawables[0].Parts[0].VertexColors
	if vcPos[0].Sub(math3d.Vec4{X: 0, Y: 0, Z: 0, W: 1}).Len() > 1e-5 {
		t.Errorf("pos[0] = %v, want (0,0,0,1)", vcPos[0])
	}
	if vcPos[1].Sub(math3d.Vec4{X: 1, Y: 1, Z: 0, W: 1}).Len() > 1e-5 {
		t.Errorf("pos[1] = %v, want (1,1,0,1)", vcPos[1])
	}
	if vcPos[2].Sub(math3d.Vec4{X: 0.5, Y: 0.5, Z: 1, W: 1}).Len() > 1e-5 {
		t.Errorf("pos[2] = %v, want (0.5,0.5,1,1)", vcPos[2])
	}

	bNrm := makeTestBuilt("nrm", m, nil)
	if _, err := sceneproject.BakeVertexColors(bNrm, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorNormal}); err != nil {
		t.Fatalf("normal: %v", err)
	}
	vcNrm := bNrm.Drawables[0].Parts[0].VertexColors
	if vcNrm[0].Sub(math3d.Vec4{X: 0, Y: 0.5, Z: 0.5, W: 1}).Len() > 1e-5 {
		t.Errorf("normal[0] = %v, want (0,0.5,0.5,1)", vcNrm[0])
	}
	if vcNrm[1].Sub(math3d.Vec4{X: 0.5, Y: 1, Z: 0.5, W: 1}).Len() > 1e-5 {
		t.Errorf("normal[1] = %v, want (0.5,1,0.5,1)", vcNrm[1])
	}
	if vcNrm[2].Sub(math3d.Vec4{X: 0.5, Y: 0.5, Z: 0, W: 1}).Len() > 1e-5 {
		t.Errorf("normal[2] = %v, want (0.5,0.5,0,1)", vcNrm[2])
	}

	hexCol, err := scenevetclinic.ParseHexColor("#ff800080")
	if err != nil {
		t.Fatalf("ParseHexColor: %v", err)
	}
	bSolid := makeTestBuilt("solid", m, nil)
	if _, err := sceneproject.BakeVertexColors(bSolid, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorSolid, SolidColor: &hexCol}); err != nil {
		t.Fatalf("solid: %v", err)
	}
	vcSolid := bSolid.Drawables[0].Parts[0].VertexColors
	for i, c := range vcSolid {
		if math.Abs(float64(c.X-1)) > 1e-3 || math.Abs(float64(c.Y-128.0/255.0)) > 1e-3 || c.Z != 0 || math.Abs(float64(c.W-128.0/255.0)) > 1e-3 {
			t.Errorf("solid[%d] = %v, want #ff800080", i, c)
		}
	}
}

func TestVertexColorAO(t *testing.T) {
	corner := makeConcaveCornerMesh()
	b1 := makeTestBuilt("corner1", corner, nil)
	rep1, err := sceneproject.BakeVertexColors(b1, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorAO, Samples: 64})
	if err != nil {
		t.Fatalf("AO bake: %v", err)
	}
	if rep1.Samples != 64 {
		t.Fatalf("report Samples = %d, want 64", rep1.Samples)
	}
	vc1 := b1.Drawables[0].Parts[0].VertexColors
	// Vertex 4 is at the inner crease (0,0,0); vertex 2 is out at the exposed floor corner (1,0,2).
	if vc1[4].X >= vc1[2].X {
		t.Errorf("expected crease vertex AO (%v) < exposed corner AO (%v)", vc1[4].X, vc1[2].X)
	}
	if vc1[4].X > 0.75 {
		t.Errorf("expected crease vertex AO to be occluded (<0.75), got %v", vc1[4].X)
	}
	if vc1[2].X < 0.75 {
		t.Errorf("expected exposed floor corner AO to be mostly open (>0.75), got %v", vc1[2].X)
	}

	// Verify 100% determinism on a second independent run.
	b2 := makeTestBuilt("corner2", makeConcaveCornerMesh(), nil)
	if _, err := sceneproject.BakeVertexColors(b2, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorAO, Samples: 64}); err != nil {
		t.Fatalf("AO bake 2: %v", err)
	}
	vc2 := b2.Drawables[0].Parts[0].VertexColors
	for i := range vc1 {
		if vc1[i] != vc2[i] {
			t.Fatalf("AO nondeterministic at vertex %d: %v vs %v", i, vc1[i], vc2[i])
		}
	}
}

func TestVertexColorCurvatureDirty(t *testing.T) {
	// 1. Flat quad -> curvature == 0.5 everywhere.
	flat := makeTestBuilt("flat", makeUnitQuad(0), nil)
	if _, err := sceneproject.BakeVertexColors(flat, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorCurvature}); err != nil {
		t.Fatalf("flat curvature: %v", err)
	}
	for i, c := range flat.Drawables[0].Parts[0].VertexColors {
		if math.Abs(float64(c.X-0.5)) > 1e-4 {
			t.Errorf("flat curvature[%d] = %v, want 0.5", i, c.X)
		}
	}

	// 2. Hard-edged cube -> convex corners welded, all > 0.5 (ridge / edge wear).
	cube := makeTestBuilt("cube", makeHardEdgedCubeMesh(), nil)
	if _, err := sceneproject.BakeVertexColors(cube, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorCurvature}); err != nil {
		t.Fatalf("cube curvature: %v", err)
	}
	for i, c := range cube.Drawables[0].Parts[0].VertexColors {
		if c.X <= 0.55 {
			t.Errorf("convex cube vertex[%d] curvature = %v, want > 0.55", i, c.X)
		}
	}

	// 3. Concave L-corner -> crease vertex 4 is concave (< 0.5, dirty crevice).
	corner := makeTestBuilt("corner", makeConcaveCornerMesh(), nil)
	if _, err := sceneproject.BakeVertexColors(corner, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorCurvature}); err != nil {
		t.Fatalf("corner curvature: %v", err)
	}
	vcCurv := corner.Drawables[0].Parts[0].VertexColors
	if vcCurv[4].X >= 0.45 {
		t.Errorf("concave crease curvature = %v, want < 0.45", vcCurv[4].X)
	}

	// 4. "dirty" alias produces identical results to "curvature".
	cornerDirty := makeTestBuilt("corner_dirty", makeConcaveCornerMesh(), nil)
	if _, err := sceneproject.BakeVertexColors(cornerDirty, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorDirty}); err != nil {
		t.Fatalf("corner dirty: %v", err)
	}
	vcDirty := cornerDirty.Drawables[0].Parts[0].VertexColors
	for i := range vcCurv {
		if vcCurv[i] != vcDirty[i] {
			t.Fatalf("dirty != curvature at %d: %v vs %v", i, vcDirty[i], vcCurv[i])
		}
	}
}

func TestVertexColorChannelPacking(t *testing.T) {
	b := makeTestBuilt("packed", makeConcaveCornerMesh(), nil)
	rep, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{
		Channels: scenevetclinic.VColorChannels{
			R: scenevetclinic.VColorHeight,
			G: scenevetclinic.VColorAO,
			B: scenevetclinic.VColorCurvature,
			A: scenevetclinic.VColorSlope,
		},
		Samples: 32,
	})
	if err != nil {
		t.Fatalf("channel pack: %v", err)
	}
	if rep.Mode != "pack" || rep.Channels["r"] != "height" || rep.Channels["g"] != "ao" ||
		rep.Channels["b"] != "curvature" || rep.Channels["a"] != "slope" {
		t.Fatalf("unexpected pack report: %+v", rep)
	}
	vc := b.Drawables[0].Parts[0].VertexColors
	// Vertex 5 is at wall top (y=2) -> height R == 1.
	if math.Abs(float64(vc[5].X-1)) > 1e-5 {
		t.Errorf("v5 R (height) = %v, want 1", vc[5].X)
	}
	// Vertex 4 is at floor/wall crease (y=0) -> height R == 0, AO G < exposed v2, curvature B < 0.45.
	if vc[4].X != 0 {
		t.Errorf("v4 R (height) = %v, want 0", vc[4].X)
	}
	if vc[4].Y >= vc[2].Y {
		t.Errorf("v4 G (ao=%v) should be < v2 G (ao=%v)", vc[4].Y, vc[2].Y)
	}
	if vc[4].Z >= 0.45 {
		t.Errorf("v4 B (curvature=%v) should be < 0.45", vc[4].Z)
	}
	// Vertex 2 is on horizontal floor (normal +Y) -> slope A == 1.
	if math.Abs(float64(vc[2].W-1)) > 1e-5 {
		t.Errorf("v2 A (slope) = %v, want 1", vc[2].W)
	}
	// Vertex 5 is on vertical wall (normal +Z) -> slope A == 0.
	if math.Abs(float64(vc[5].W)) > 1e-5 {
		t.Errorf("v5 A (slope) = %v, want 0", vc[5].W)
	}
}

func TestVertexColorPostOps(t *testing.T) {
	// 1. Smooth blurs a sharp spike on a 5-vertex quad.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0},
			{X: 1, Y: -1, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: -1, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0}, // center connected to all 4 corners
		},
		Indices: []uint32{0, 1, 4, 1, 2, 4, 2, 3, 4, 3, 0, 4},
	}
	spike := []math3d.Vec4{
		{X: 0, Y: 0, Z: 0, W: 1},
		{X: 0, Y: 0, Z: 0, W: 1},
		{X: 0, Y: 0, Z: 0, W: 1},
		{X: 0, Y: 0, Z: 0, W: 1},
		{X: 1, Y: 1, Z: 1, W: 1},
	}
	b := makeTestBuilt("smooth", m, spike)
	if _, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Smooth: 1}); err != nil {
		t.Fatalf("smooth: %v", err)
	}
	vc := b.Drawables[0].Parts[0].VertexColors
	// Center had 1 and 4 neighbors at 0 -> damped Laplacian 0.5*1 + 0.5*0 = 0.5.
	if math.Abs(float64(vc[4].X-0.5)) > 1e-5 {
		t.Errorf("smoothed center = %v, want 0.5", vc[4].X)
	}
	if vc[0].X <= 0 {
		t.Errorf("smoothed corner should increase above 0, got %v", vc[0].X)
	}

	// 2. Levels + Invert.
	b2 := makeTestBuilt("levels", makeUnitQuad(0), nil)
	// Quad Y goes from -1 to 1 -> height is 0 for v0,v1 and 1 for v2,v3; add a mid vertex to test levels.
	m2 := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},   // height 0.0
			{X: 1, Y: 0.5, Z: 0}, // height 0.5
			{X: 0, Y: 1, Z: 0},   // height 1.0
		},
		Indices: []uint32{0, 1, 2},
	}
	b2 = makeTestBuilt("levels", m2, nil)
	if _, err := sceneproject.BakeVertexColors(b2, scenevetclinic.VColorOptions{
		Bake:      scenevetclinic.VColorHeight,
		HasLevels: true,
		LevelsMin: 0.25,
		LevelsMax: 0.75,
		Invert:    true,
	}); err != nil {
		t.Fatalf("levels+invert: %v", err)
	}
	vc2 := b2.Drawables[0].Parts[0].VertexColors
	// v0: height 0 -> levels 0 -> invert 1 (alpha stays 1).
	// v1: height 0.5 -> levels 0.5 -> invert 0.5 (alpha stays 1).
	// v2: height 1.0 -> levels 1.0 -> invert 0 (alpha stays 1).
	want := []float32{1, 0.5, 0}
	for i, w := range want {
		if math.Abs(float64(vc2[i].X-w)) > 1e-5 || vc2[i].W != 1 {
			t.Errorf("levels+invert[%d] = %v, want (%v, ..., 1)", i, vc2[i], w)
		}
	}
}

func TestVertexColorValidation(t *testing.T) {
	b := makeTestBuilt("v", makeUnitQuad(0), nil)
	cases := []scenevetclinic.VColorOptions{
		{}, // nothing requested
		{Bake: "bogus"},
		{Bake: scenevetclinic.VColorAO, Channels: scenevetclinic.VColorChannels{R: scenevetclinic.VColorHeight}},
		{Bake: scenevetclinic.VColorAO, Samples: 4},
		{Bake: scenevetclinic.VColorAO, Samples: 256},
		{Bake: scenevetclinic.VColorHeight, Smooth: -1},
		{Bake: scenevetclinic.VColorHeight, HasLevels: true, LevelsMin: 0.8, LevelsMax: 0.2},
		{Bake: scenevetclinic.VColorHeight, AODistance: -1},
	}
	for i, tc := range cases {
		if _, err := sceneproject.BakeVertexColors(b, tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
	if _, _, err := scenevetclinic.ParseVColorField("nope"); err == nil {
		t.Error("ParseVColorField(nope): expected error")
	}
	if _, err := scenevetclinic.ParseHexColor("#12345"); err == nil {
		t.Error("ParseHexColor(#12345): expected error")
	}
	if _, _, err := scenevetclinic.ParseVColorLevels("0.5,0.5"); err == nil {
		t.Error("ParseVColorLevels(0.5,0.5): expected error")
	}
}
