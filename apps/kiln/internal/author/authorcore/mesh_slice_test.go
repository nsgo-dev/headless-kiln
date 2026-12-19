package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mslcMakeUnitCubeBuilt constructs a closed unit cube spanning [-0.5, 0.5]^3
// with outward normals and UVs.
func mslcMakeUnitCubeBuilt() *scenemodel.Built {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		// +Z front
		{v3(0, 0, 1), [4]math3d.Vec3{v3(-0.5, -0.5, 0.5), v3(0.5, -0.5, 0.5), v3(0.5, 0.5, 0.5), v3(-0.5, 0.5, 0.5)}},
		// -Z back
		{v3(0, 0, -1), [4]math3d.Vec3{v3(0.5, -0.5, -0.5), v3(-0.5, -0.5, -0.5), v3(-0.5, 0.5, -0.5), v3(0.5, 0.5, -0.5)}},
		// +X right
		{v3(1, 0, 0), [4]math3d.Vec3{v3(0.5, -0.5, 0.5), v3(0.5, -0.5, -0.5), v3(0.5, 0.5, -0.5), v3(0.5, 0.5, 0.5)}},
		// -X left
		{v3(-1, 0, 0), [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(-0.5, -0.5, 0.5), v3(-0.5, 0.5, 0.5), v3(-0.5, 0.5, -0.5)}},
		// +Y top
		{v3(0, 1, 0), [4]math3d.Vec3{v3(-0.5, 0.5, 0.5), v3(0.5, 0.5, 0.5), v3(0.5, 0.5, -0.5), v3(-0.5, 0.5, -0.5)}},
		// -Y bottom
		{v3(0, -1, 0), [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(0.5, -0.5, -0.5), v3(0.5, -0.5, 0.5), v3(-0.5, -0.5, 0.5)}},
	}
	uvsQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvsQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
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

func TestMeshSliceUnitCubeAboveCap(t *testing.T) {
	b := mslcMakeUnitCubeBuilt()
	opts := DefaultMeshSliceOptions()
	opts.Axis = "y"
	opts.Offset = 0
	opts.Keep = "above"
	opts.Cap = true

	rep, err := SliceMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SliceMeshBuilt: %v", err)
	}
	if rep.InputTriangles != 12 {
		t.Fatalf("expected 12 input tris, got %d", rep.InputTriangles)
	}
	if rep.SplitTriangles <= 0 {
		t.Fatalf("expected SplitTriangles > 0, got %d", rep.SplitTriangles)
	}
	if rep.CapTriangles < 2 {
		t.Fatalf("expected CapTriangles >= 2, got %d", rep.CapTriangles)
	}
	if rep.CutLoops < 1 {
		t.Fatalf("expected CutLoops >= 1, got %d", rep.CutLoops)
	}
	if rep.OutputTriangles <= rep.CapTriangles {
		t.Fatalf("unexpected OutputTriangles=%d CapTriangles=%d", rep.OutputTriangles, rep.CapTriangles)
	}

	mesh := &b.Drawables[0].Parts[0].Mesh
	for i, p := range mesh.Positions {
		if float64(p.Y) < -1e-5 {
			t.Fatalf("vertex %d has y=%v < -1e-5", i, p.Y)
		}
	}

	// Verify closed bottom cap at y=0 with outward normal (0, -1, 0) and area ~1.0.
	capArea := 0.0
	capCount := 0
	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		p0 := mesh.Positions[mesh.Indices[i]]
		p1 := mesh.Positions[mesh.Indices[i+1]]
		p2 := mesh.Positions[mesh.Indices[i+2]]
		if math.Abs(float64(p0.Y)) < 1e-5 && math.Abs(float64(p1.Y)) < 1e-5 && math.Abs(float64(p2.Y)) < 1e-5 {
			e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
			e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
			cr := mslcCross3(e1, e2)
			if cr[1] >= 0 {
				t.Fatalf("expected bottom cap triangle to face -Y, got cross=%v", cr)
			}
			capArea += 0.5 * mslcVecLen(cr)
			capCount++
		}
	}
	if capCount < 2 {
		t.Fatalf("expected at least 2 cap triangles on y=0, got %d", capCount)
	}
	if math.Abs(capArea-1.0) > 1e-4 {
		t.Fatalf("expected bottom cap area ~1.0, got %v", capArea)
	}
}

func TestMeshSliceUnitCubeBelow(t *testing.T) {
	b := mslcMakeUnitCubeBuilt()
	opts := DefaultMeshSliceOptions()
	opts.Axis = "y"
	opts.Offset = 0
	opts.Keep = "below"
	opts.Cap = true

	rep, err := SliceMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SliceMeshBuilt: %v", err)
	}
	if rep.Keep != "below" || rep.CapTriangles < 2 || rep.CutLoops < 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	mesh := &b.Drawables[0].Parts[0].Mesh
	for i, p := range mesh.Positions {
		if float64(p.Y) > 1e-5 {
			t.Fatalf("vertex %d has y=%v > 1e-5", i, p.Y)
		}
	}
	if rep.BoundsMax[1] > 1e-5 || math.Abs(rep.BoundsMin[1]-(-0.5)) > 1e-5 {
		t.Fatalf("unexpected bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}
}

func TestMeshSliceKeepBothWithGap(t *testing.T) {
	b := mslcMakeUnitCubeBuilt()
	opts := DefaultMeshSliceOptions()
	opts.Axis = "y"
	opts.Offset = 0
	opts.Keep = "both"
	opts.Gap = 0.2
	opts.Cap = true

	rep, err := SliceMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SliceMeshBuilt: %v", err)
	}
	if rep.Keep != "both" || math.Abs(rep.Gap-0.2) > 1e-9 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.CapTriangles < 4 || rep.CutLoops < 2 {
		t.Fatalf("expected caps on both halves, got CapTriangles=%d CutLoops=%d", rep.CapTriangles, rep.CutLoops)
	}

	// Output bounding box should grow from height 1.0 to 1.2 ([-0.6, 0.6]).
	height := rep.BoundsMax[1] - rep.BoundsMin[1]
	if math.Abs(height-1.2) > 1e-4 {
		t.Fatalf("expected Y extent 1.2, got %v (min=%v max=%v)", height, rep.BoundsMin, rep.BoundsMax)
	}

	// Both halves present and separated by >= 0.2 along Y.
	mesh := &b.Drawables[0].Parts[0].Mesh
	maxLower := math.Inf(-1)
	minUpper := math.Inf(1)
	for _, p := range mesh.Positions {
		y := float64(p.Y)
		if y > 0 {
			minUpper = min(minUpper, y)
		} else {
			maxLower = max(maxLower, y)
		}
	}
	if minUpper-maxLower < 0.2-1e-5 {
		t.Fatalf("expected separation >= 0.2, got %v (maxLower=%v minUpper=%v)", minUpper-maxLower, maxLower, minUpper)
	}
}

func TestMeshSliceCustomDiagonalNormal(t *testing.T) {
	b := mslcMakeUnitCubeBuilt()
	opts := DefaultMeshSliceOptions()
	opts.Axis = "custom"
	opts.Normal = [3]float64{1, 1, 0}
	opts.Offset = 0
	opts.Keep = "above"
	opts.Cap = true
	opts.RecomputeNormals = true

	rep, err := SliceMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SliceMeshBuilt: %v", err)
	}
	if rep.Axis != "custom" {
		t.Fatalf("expected axis=custom, got %q", rep.Axis)
	}
	invSqrt2 := 1.0 / math.Sqrt2
	if math.Abs(rep.Normal[0]-invSqrt2) > 1e-6 || math.Abs(rep.Normal[1]-invSqrt2) > 1e-6 || math.Abs(rep.Normal[2]) > 1e-6 {
		t.Fatalf("expected normalized diagonal normal, got %v", rep.Normal)
	}
	if rep.SplitTriangles <= 0 || rep.CapTriangles < 2 || rep.CutLoops < 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	mesh := &b.Drawables[0].Parts[0].Mesh
	for i, p := range mesh.Positions {
		d := float64(p.X)*rep.Normal[0] + float64(p.Y)*rep.Normal[1] + float64(p.Z)*rep.Normal[2]
		if d < -1e-5 {
			t.Fatalf("vertex %d violates half-space: dot=%v", i, d)
		}
	}
}

func TestMeshSliceNoCap(t *testing.T) {
	b := mslcMakeUnitCubeBuilt()
	opts := DefaultMeshSliceOptions()
	opts.Axis = "y"
	opts.Offset = 0
	opts.Keep = "above"
	opts.Cap = false

	rep, err := SliceMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SliceMeshBuilt: %v", err)
	}
	if rep.CapTriangles != 0 || rep.CutLoops != 0 {
		t.Fatalf("expected 0 cap triangles and 0 cut loops, got cap=%d loops=%d", rep.CapTriangles, rep.CutLoops)
	}
	if rep.SplitTriangles <= 0 || rep.OutputTriangles <= 0 {
		t.Fatalf("expected sliced geometry, got %+v", rep)
	}
}

func TestMeshSliceGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "slice1.glb")
	out2 := filepath.Join(dir, "slice2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mslcMakeUnitCubeBuilt(), nil)
	if err != nil {
		t.Fatalf("export cube glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write cube glb: %v", err)
	}

	opts := DefaultMeshSliceOptions()
	opts.Axis = "y"
	opts.Offset = 0.1
	opts.Keep = "both"
	opts.Gap = 0.2
	opts.Cap = true

	rep1, err := SliceMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("SliceMeshGLB run 1: %v", err)
	}
	rep2, err := SliceMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("SliceMeshGLB run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB outputs")
	}
	if rep1.OutputTriangles != rep2.OutputTriangles || rep1.CapTriangles != rep2.CapTriangles || rep1.SplitTriangles != rep2.SplitTriangles {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	// Reload output GLB to confirm valid round-trip.
	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "slice1.glb", scenecore2.ImportOptions{})
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("reload sliced glb failed: err=%v", err)
	}
	if len(sc.Built.Drawables[0].Parts[0].Mesh.Positions) == 0 {
		t.Fatalf("reloaded glb has no positions")
	}
}

func TestMeshSliceInvalidOptions(t *testing.T) {
	if _, err := SliceMeshBuilt(nil, DefaultMeshSliceOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	cases := []struct {
		name   string
		mutate func(*MeshSliceOptions)
	}{
		{"bad axis", func(o *MeshSliceOptions) { o.Axis = "w" }},
		{"custom zero normal", func(o *MeshSliceOptions) { o.Axis = "custom"; o.Normal = [3]float64{0, 0, 0} }},
		{"nan normal", func(o *MeshSliceOptions) { o.Axis = "custom"; o.Normal = [3]float64{math.NaN(), 1, 0} }},
		{"bad keep", func(o *MeshSliceOptions) { o.Keep = "middle" }},
		{"negative gap", func(o *MeshSliceOptions) { o.Gap = -0.1 }},
		{"nan gap", func(o *MeshSliceOptions) { o.Gap = math.NaN() }},
		{"inf offset", func(o *MeshSliceOptions) { o.Offset = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSliceOptions()
			tc.mutate(&opts)
			if _, err := SliceMeshBuilt(mslcMakeUnitCubeBuilt(), opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := SliceMeshGLB("", "out.glb", DefaultMeshSliceOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := SliceMeshGLB("in.glb", "", DefaultMeshSliceOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := SliceMeshGLB(filepath.Join(t.TempDir(), "missing.glb"), filepath.Join(t.TempDir(), "out.glb"), DefaultMeshSliceOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
