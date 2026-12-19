package authorcore

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mshrMakeBoxBuilt(minX, minY, minZ, maxX, maxY, maxZ float32) *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ},
		{X: maxX, Y: minY, Z: minZ},
		{X: maxX, Y: maxY, Z: minZ},
		{X: minX, Y: maxY, Z: minZ},
		{X: minX, Y: minY, Z: maxZ},
		{X: maxX, Y: minY, Z: maxZ},
		{X: maxX, Y: maxY, Z: maxZ},
		{X: minX, Y: maxY, Z: maxZ},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2, // -Z
		4, 5, 6, 4, 6, 7, // +Z
		0, 1, 5, 0, 5, 4, // -Y
		3, 7, 6, 3, 6, 2, // +Y
		0, 4, 7, 0, 7, 3, // -X
		1, 2, 6, 1, 6, 5, // +X
	}
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "box",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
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

func mshrMakeSegmentedColumnBuilt(ySteps int, height float32) *scenemodel.Built {
	var positions []math3d.Vec3
	var indices []uint32
	for s := 0; s <= ySteps; s++ {
		y := height * float32(s) / float32(ySteps)
		positions = append(positions,
			math3d.Vec3{X: 0, Y: y, Z: 0},
			math3d.Vec3{X: 1, Y: y, Z: 0},
			math3d.Vec3{X: 1, Y: y, Z: 1},
			math3d.Vec3{X: 0, Y: y, Z: 1},
		)
	}
	for s := 0; s < ySteps; s++ {
		base := uint32(s * 4)
		next := uint32((s + 1) * 4)
		for side := uint32(0); side < 4; side++ {
			nSide := (side + 1) % 4
			a, b, c, d := base+side, base+nSide, next+nSide, next+side
			indices = append(indices, a, b, c, a, c, d)
		}
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("col")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"col": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "col",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
					},
				},
			},
		},
		Meshes: 1,
	}
}

func TestMeshShearPivotMinCenterOrigin(t *testing.T) {
	// Pivot = "min" on box [0,1]x[1,3]x[0,1] (height=2), Factor=0.5 along y->x:
	// base (y=1) stays at x in [0,1]; top (y=3) shifts by +1.0 to x in [1,2].
	bMin := mshrMakeBoxBuilt(0, 1, 0, 1, 3, 1)
	opts := DefaultMeshShearOptions()
	opts.Factor = 0.5
	opts.Pivot = "min"
	rep, err := ShearMeshBuilt(bMin, opts)
	if err != nil {
		t.Fatalf("ShearMeshBuilt min: %v", err)
	}
	if rep.Axis != "y" || rep.ShearAxis != "x" || rep.Pivot != "min" {
		t.Fatalf("unexpected report axes/pivot: %+v", rep)
	}
	if math.Abs(rep.MaxDisplacement-1.0) > 1e-5 {
		t.Fatalf("expected MaxDisplacement=1.0, got %v", rep.MaxDisplacement)
	}
	if math.Abs(rep.BoundsMin[0]-0.0) > 1e-5 || math.Abs(rep.BoundsMax[0]-2.0) > 1e-5 {
		t.Fatalf("expected X bounds [0, 2], got [%v, %v]", rep.BoundsMin[0], rep.BoundsMax[0])
	}
	for _, p := range bMin.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y)-1.0) < 1e-5 && (p.X < -1e-5 || p.X > 1.0+1e-5) {
			t.Fatalf("base vertex shifted unexpectedly: %+v", p)
		}
		if math.Abs(float64(p.Y)-3.0) < 1e-5 && (p.X < 1.0-1e-5 || p.X > 2.0+1e-5) {
			t.Fatalf("top vertex not shifted by +1.0: %+v", p)
		}
	}

	// Pivot = "center" on box [0,1]x[1,3]x[0,1] (center y=2), Factor=0.5:
	// base (y=1) shifts by -0.5; top (y=3) shifts by +0.5 -> X bounds [-0.5, 1.5].
	bCenter := mshrMakeBoxBuilt(0, 1, 0, 1, 3, 1)
	opts.Pivot = "center"
	repC, err := ShearMeshBuilt(bCenter, opts)
	if err != nil {
		t.Fatalf("ShearMeshBuilt center: %v", err)
	}
	if math.Abs(repC.MaxDisplacement-0.5) > 1e-5 {
		t.Fatalf("expected center MaxDisplacement=0.5, got %v", repC.MaxDisplacement)
	}
	if math.Abs(repC.BoundsMin[0]-(-0.5)) > 1e-5 || math.Abs(repC.BoundsMax[0]-1.5) > 1e-5 {
		t.Fatalf("expected center X bounds [-0.5, 1.5], got [%v, %v]", repC.BoundsMin[0], repC.BoundsMax[0])
	}

	// Pivot = "origin" on box [0,1]x[1,3]x[0,1], Factor=0.5:
	// base (y=1) shifts by +0.5; top (y=3) shifts by +1.5 -> X bounds [0.5, 2.5].
	bOrigin := mshrMakeBoxBuilt(0, 1, 0, 1, 3, 1)
	opts.Pivot = "origin"
	repO, err := ShearMeshBuilt(bOrigin, opts)
	if err != nil {
		t.Fatalf("ShearMeshBuilt origin: %v", err)
	}
	if math.Abs(repO.MaxDisplacement-1.5) > 1e-5 {
		t.Fatalf("expected origin MaxDisplacement=1.5, got %v", repO.MaxDisplacement)
	}
	if math.Abs(repO.BoundsMin[0]-0.5) > 1e-5 || math.Abs(repO.BoundsMax[0]-2.5) > 1e-5 {
		t.Fatalf("expected origin X bounds [0.5, 2.5], got [%v, %v]", repO.BoundsMin[0], repO.BoundsMax[0])
	}
}

func TestMeshShearAngle45(t *testing.T) {
	b := mshrMakeBoxBuilt(0, 0, 0, 1, 2, 1)
	opts := DefaultMeshShearOptions()
	opts.Factor = 0.2 // must be overridden by Angle=45
	opts.Angle = 45.0
	rep, err := ShearMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ShearMeshBuilt angle=45: %v", err)
	}
	if math.Abs(rep.Factor-1.0) > 1e-9 {
		t.Fatalf("expected Factor=1.0 for 45 deg, got %v", rep.Factor)
	}
	if math.Abs(rep.MaxDisplacement-2.0) > 1e-5 {
		t.Fatalf("expected MaxDisplacement=2.0, got %v", rep.MaxDisplacement)
	}
	if math.Abs(rep.BoundsMax[0]-3.0) > 1e-5 {
		t.Fatalf("expected BoundsMax[0]=3.0, got %v", rep.BoundsMax[0])
	}
}

func TestMeshShearDeformLimits(t *testing.T) {
	// Column height 4 with 4 segments: rings at y = 0, 1, 2, 3, 4.
	// Limits [0.25, 0.75] -> active band y in [1, 3].
	// With Factor=1.0, Pivot="min":
	// y=0 -> disp 0, y=1 -> disp 0, y=2 -> disp 1, y=3 -> disp 2, y=4 -> disp 2.
	b := mshrMakeSegmentedColumnBuilt(4, 4.0)
	opts := DefaultMeshShearOptions()
	opts.Factor = 1.0
	opts.LimitMin = 0.25
	opts.LimitMax = 0.75

	rep, err := ShearMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ShearMeshBuilt limits: %v", err)
	}
	if math.Abs(rep.MaxDisplacement-2.0) > 1e-5 {
		t.Fatalf("expected MaxDisplacement=2.0, got %v", rep.MaxDisplacement)
	}
	if rep.LimitMin != 0.25 || rep.LimitMax != 0.75 {
		t.Fatalf("unexpected limits in report: [%v, %v]", rep.LimitMin, rep.LimitMax)
	}

	// Ring vertex 0 of each ring started at X=0.
	expectedX := []float64{0, 0, 1, 2, 2}
	pos := b.Drawables[0].Parts[0].Mesh.Positions
	for ring, wantX := range expectedX {
		gotX := float64(pos[ring*4].X)
		if math.Abs(gotX-wantX) > 1e-5 {
			t.Fatalf("ring %d (y=%v): got X=%v, want %v", ring, pos[ring*4].Y, gotX, wantX)
		}
	}
}

func TestMeshShearAllAxisPairs(t *testing.T) {
	pairs := [][2]string{
		{"x", "y"},
		{"x", "z"},
		{"y", "x"},
		{"y", "z"},
		{"z", "x"},
		{"z", "y"},
	}
	axisIdx := map[string]int{"x": 0, "y": 1, "z": 2}

	for _, pair := range pairs {
		b := mshrMakeBoxBuilt(0, 0, 0, 2, 2, 2)
		opts := DefaultMeshShearOptions()
		opts.Axis = pair[0]
		opts.ShearAxis = pair[1]
		opts.Factor = 0.5
		opts.Pivot = "min"

		rep, err := ShearMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("pair %v: %v", pair, err)
		}
		if rep.Axis != pair[0] || rep.ShearAxis != pair[1] {
			t.Fatalf("pair %v: report axes %s->%s", pair, rep.Axis, rep.ShearAxis)
		}
		if math.Abs(rep.MaxDisplacement-1.0) > 1e-5 {
			t.Fatalf("pair %v: expected MaxDisplacement=1.0, got %v", pair, rep.MaxDisplacement)
		}
		sIdx := axisIdx[pair[1]]
		if math.Abs(rep.BoundsMax[sIdx]-3.0) > 1e-5 {
			t.Fatalf("pair %v: expected BoundsMax[%d]=3.0, got %v", pair, sIdx, rep.BoundsMax[sIdx])
		}
		for i := range 3 {
			if i != sIdx && math.Abs(rep.BoundsMax[i]-2.0) > 1e-5 {
				t.Fatalf("pair %v: non-shear axis %d changed to %v", pair, i, rep.BoundsMax[i])
			}
		}
	}

	// Verify auto-chosen perpendicular ShearAxis defaults.
	autoCases := []struct{ axis, wantShear string }{
		{"y", "x"},
		{"x", "y"},
		{"z", "x"},
	}
	for _, tc := range autoCases {
		b := mshrMakeBoxBuilt(0, 0, 0, 1, 1, 1)
		rep, err := ShearMeshBuilt(b, MeshShearOptions{Axis: tc.axis, Factor: 0.5})
		if err != nil {
			t.Fatalf("auto axis %s: %v", tc.axis, err)
		}
		if rep.ShearAxis != tc.wantShear {
			t.Fatalf("auto axis %s: got ShearAxis=%q, want %q", tc.axis, rep.ShearAxis, tc.wantShear)
		}
	}
}

func TestMeshShearDeterminismAndNormals(t *testing.T) {
	opts := DefaultMeshShearOptions()
	opts.Axis = "y"
	opts.ShearAxis = "z"
	opts.Angle = 30.0
	opts.RecomputeNormals = true

	b1 := mshrMakeBoxBuilt(0, 0, 0, 1, 2, 1)
	b2 := mshrMakeBoxBuilt(0, 0, 0, 1, 2, 1)
	r1, err := ShearMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := ShearMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if r1 != r2 {
		t.Fatalf("reports differ:\n%+v\n%+v", r1, r2)
	}
	m1 := b1.Drawables[0].Parts[0].Mesh
	m2 := b2.Drawables[0].Parts[0].Mesh
	for i := range m1.Positions {
		if m1.Positions[i] != m2.Positions[i] || m1.Normals[i] != m2.Normals[i] {
			t.Fatalf("vertex %d mismatch between deterministic runs", i)
		}
		n := m1.Normals[i]
		nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(nLen-1.0) > 1e-4 {
			t.Fatalf("recomputed normal %d not unit length: %v (%+v)", i, nLen, n)
		}
	}

	// RecomputeNormals=false preserves original normals.
	bNoNorm := mshrMakeBoxBuilt(0, 0, 0, 1, 2, 1)
	opts.RecomputeNormals = false
	if _, err := ShearMeshBuilt(bNoNorm, opts); err != nil {
		t.Fatalf("RecomputeNormals=false: %v", err)
	}
	for i, n := range bNoNorm.Drawables[0].Parts[0].Mesh.Normals {
		if n != (math3d.Vec3{Y: 1}) {
			t.Fatalf("normal %d modified despite RecomputeNormals=false: %+v", i, n)
		}
	}
}

func TestMeshShearInvalidOptions(t *testing.T) {
	if _, err := ShearMeshBuilt(nil, DefaultMeshShearOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	cases := []struct {
		name string
		opts MeshShearOptions
	}{
		{"same_axis_y", MeshShearOptions{Axis: "y", ShearAxis: "y", Factor: 0.5}},
		{"same_axis_x", MeshShearOptions{Axis: "X", ShearAxis: "x", Factor: 0.5}},
		{"angle_85", MeshShearOptions{Axis: "y", Angle: 85}},
		{"angle_neg85", MeshShearOptions{Axis: "y", Angle: -85}},
		{"angle_90", MeshShearOptions{Axis: "y", Angle: 90}},
		{"angle_nan", MeshShearOptions{Axis: "y", Angle: math.NaN()}},
		{"factor_inf", MeshShearOptions{Axis: "y", Factor: math.Inf(1)}},
		{"bad_axis", MeshShearOptions{Axis: "w", Factor: 0.5}},
		{"bad_shear_axis", MeshShearOptions{Axis: "y", ShearAxis: "w", Factor: 0.5}},
		{"bad_pivot", MeshShearOptions{Axis: "y", Pivot: "top", Factor: 0.5}},
		{"limits_equal", MeshShearOptions{Axis: "y", LimitMin: 0.5, LimitMax: 0.5}},
		{"limits_inverted", MeshShearOptions{Axis: "y", LimitMin: 0.8, LimitMax: 0.2}},
		{"limits_neg", MeshShearOptions{Axis: "y", LimitMin: -0.1, LimitMax: 1.0}},
		{"limits_over1", MeshShearOptions{Axis: "y", LimitMin: 0.0, LimitMax: 1.2}},
	}

	for _, tc := range cases {
		b := mshrMakeBoxBuilt(0, 0, 0, 1, 1, 1)
		if _, err := ShearMeshBuilt(b, tc.opts); err == nil {
			t.Errorf("case %s: expected error, got nil", tc.name)
		}
	}
}

func TestMeshShearGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")

	b := mshrMakeBoxBuilt(0, 0, 0, 1, 2, 1)
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshShearOptions()
	opts.Factor = 0.5
	rep, err := ShearMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ShearMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.PrimitivesProcessed != 1 {
		t.Fatalf("unexpected GLB report: %+v", rep)
	}
	if math.Abs(rep.BoundsMax[0]-2.0) > 1e-4 {
		t.Fatalf("expected BoundsMax[0]=2.0, got %v", rep.BoundsMax[0])
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}
