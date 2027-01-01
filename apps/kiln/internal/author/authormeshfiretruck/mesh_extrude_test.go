package authormeshfiretruck

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mextTestQuadBuilt() *scenemodel.Built {
	// Two CCW triangles forming a 1x1 horizontal quad on Y=0 facing +Y.
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 0},
	}
	normals := []math3d.Vec3{
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	uvs := []math3d.Vec2{
		{X: 0, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 1},
		{X: 1, Y: 0},
	}
	indices := []uint32{
		0, 1, 2,
		0, 2, 3,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quad")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quad",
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
							Name:      "hull",
							BaseColor: math3d.Vec4{X: 0.4, Y: 0.45, Z: 0.5, W: 1},
							Roughness: 0.4,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mextTestCubeBuilt() *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 1, Z: 1},
		{X: 0, Y: 1, Z: 1},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2, // -Z
		4, 5, 6, 4, 6, 7, // +Z
		0, 1, 5, 0, 5, 4, // -Y
		3, 7, 6, 3, 6, 2, // +Y
		0, 4, 7, 0, 7, 3, // -X
		1, 2, 6, 1, 6, 5, // +X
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
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "panel",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.55, Z: 0.6, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshExtrudeSelectAllQuad(t *testing.T) {
	built := mextTestQuadBuilt()
	opts := DefaultMeshExtrudeOptions()
	opts.Distance = 0.25
	opts.Select = "all"

	rep, err := ExtrudeMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ExtrudeMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.TrianglesBefore != 2 {
		t.Fatalf("TrianglesBefore = %d, want 2", rep.TrianglesBefore)
	}
	if rep.FacesExtruded != 2 || rep.FacesUnchanged != 0 {
		t.Fatalf("FacesExtruded=%d FacesUnchanged=%d, want 2 and 0", rep.FacesExtruded, rep.FacesUnchanged)
	}
	if rep.TrianglesAfter != 14 {
		t.Fatalf("TrianglesAfter = %d, want 14 (2*7)", rep.TrianglesAfter)
	}
	if math.Abs(rep.BoundsMin[1]-0) > 1e-6 || math.Abs(rep.BoundsMax[1]-0.25) > 1e-6 {
		t.Fatalf("Y bounds = [%v, %v], want [0, 0.25]", rep.BoundsMin[1], rep.BoundsMax[1])
	}
	if math.Abs(rep.BoundsMin[0]-0) > 1e-6 || math.Abs(rep.BoundsMax[0]-1) > 1e-6 ||
		math.Abs(rep.BoundsMin[2]-0) > 1e-6 || math.Abs(rep.BoundsMax[2]-1) > 1e-6 {
		t.Fatalf("XZ bounds = [%v..%v, %v..%v], want [0..1, 0..1]", rep.BoundsMin[0], rep.BoundsMax[0], rep.BoundsMin[2], rep.BoundsMax[2])
	}

	m := &built.Drawables[0].Parts[0].Mesh
	if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
		t.Fatalf("attribute lengths mismatch: pos=%d norm=%d uv=%d", len(m.Positions), len(m.Normals), len(m.UVs))
	}
	// First triangle is the cap of triangle 0: normal should be +Y.
	if math.Abs(float64(m.Normals[0].Y)-1) > 1e-5 {
		t.Fatalf("cap normal = %+v, want (0,1,0)", m.Normals[0])
	}

	// Negative distance recesses downward.
	recessed := mextTestQuadBuilt()
	negOpts := DefaultMeshExtrudeOptions()
	negOpts.Distance = -0.15
	negRep, err := ExtrudeMeshBuilt(recessed, negOpts)
	if err != nil {
		t.Fatalf("negative distance ExtrudeMeshBuilt: %v", err)
	}
	if math.Abs(negRep.BoundsMin[1]-(-0.15)) > 1e-6 || math.Abs(negRep.BoundsMax[1]-0) > 1e-6 {
		t.Fatalf("negative Y bounds = [%v, %v], want [-0.15, 0]", negRep.BoundsMin[1], negRep.BoundsMax[1])
	}
}

func TestMeshExtrudeSelectDirectionalCube(t *testing.T) {
	// Select "up" on a unit cube: only the 2 top triangles extrude.
	built := mextTestCubeBuilt()
	opts := DefaultMeshExtrudeOptions()
	opts.Distance = 0.4
	opts.Select = "up"
	opts.MinDot = 0.5

	rep, err := ExtrudeMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ExtrudeMeshBuilt up: %v", err)
	}
	if rep.TrianglesBefore != 12 {
		t.Fatalf("TrianglesBefore = %d, want 12", rep.TrianglesBefore)
	}
	if rep.FacesExtruded != 2 || rep.FacesUnchanged != 10 {
		t.Fatalf("up: FacesExtruded=%d FacesUnchanged=%d, want 2 and 10", rep.FacesExtruded, rep.FacesUnchanged)
	}
	if rep.TrianglesAfter != 2*7+10 {
		t.Fatalf("up: TrianglesAfter = %d, want 24", rep.TrianglesAfter)
	}
	if math.Abs(rep.BoundsMax[1]-1.4) > 1e-5 {
		t.Fatalf("up: BoundsMax[1] = %v, want 1.4", rep.BoundsMax[1])
	}
	if math.Abs(rep.BoundsMin[0]) > 1e-5 || math.Abs(rep.BoundsMax[0]-1) > 1e-5 ||
		math.Abs(rep.BoundsMin[1]) > 1e-5 ||
		math.Abs(rep.BoundsMin[2]) > 1e-5 || math.Abs(rep.BoundsMax[2]-1) > 1e-5 {
		t.Fatalf("up: non-top bounds moved: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}

	// Select "down": only 2 bottom triangles extrude downward.
	downBuilt := mextTestCubeBuilt()
	downOpts := DefaultMeshExtrudeOptions()
	downOpts.Distance = 0.3
	downOpts.Select = "down"
	downRep, err := ExtrudeMeshBuilt(downBuilt, downOpts)
	if err != nil {
		t.Fatalf("ExtrudeMeshBuilt down: %v", err)
	}
	if downRep.FacesExtruded != 2 || downRep.FacesUnchanged != 10 {
		t.Fatalf("down: FacesExtruded=%d FacesUnchanged=%d, want 2 and 10", downRep.FacesExtruded, downRep.FacesUnchanged)
	}
	if math.Abs(downRep.BoundsMin[1]-(-0.3)) > 1e-5 || math.Abs(downRep.BoundsMax[1]-1) > 1e-5 {
		t.Fatalf("down: Y bounds = [%v, %v], want [-0.3, 1]", downRep.BoundsMin[1], downRep.BoundsMax[1])
	}

	// Select "sides": 8 side triangles extrude outward along +-X and +-Z.
	sidesBuilt := mextTestCubeBuilt()
	sidesOpts := DefaultMeshExtrudeOptions()
	sidesOpts.Distance = 0.2
	sidesOpts.Select = "sides"
	sidesRep, err := ExtrudeMeshBuilt(sidesBuilt, sidesOpts)
	if err != nil {
		t.Fatalf("ExtrudeMeshBuilt sides: %v", err)
	}
	if sidesRep.FacesExtruded != 8 || sidesRep.FacesUnchanged != 4 {
		t.Fatalf("sides: FacesExtruded=%d FacesUnchanged=%d, want 8 and 4", sidesRep.FacesExtruded, sidesRep.FacesUnchanged)
	}
	if math.Abs(sidesRep.BoundsMin[1]) > 1e-5 || math.Abs(sidesRep.BoundsMax[1]-1) > 1e-5 {
		t.Fatalf("sides: Y bounds should remain [0, 1], got [%v, %v]", sidesRep.BoundsMin[1], sidesRep.BoundsMax[1])
	}
	if math.Abs(sidesRep.BoundsMin[0]-(-0.2)) > 1e-5 || math.Abs(sidesRep.BoundsMax[0]-1.2) > 1e-5 {
		t.Fatalf("sides: X bounds = [%v, %v], want [-0.2, 1.2]", sidesRep.BoundsMin[0], sidesRep.BoundsMax[0])
	}
}

func TestMeshExtrudeInsetTaper(t *testing.T) {
	built := mextTestQuadBuilt()
	opts := DefaultMeshExtrudeOptions()
	opts.Distance = 0.5
	opts.Inset = 0.5
	opts.Select = "all"

	_, err := ExtrudeMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ExtrudeMeshBuilt inset: %v", err)
	}

	// Triangle 0 has base vertices (0,0,0), (0,0,1), (1,0,1) -> centroid (1/3, 0, 2/3).
	// With Inset=0.5 and Distance=0.5 along +Y, cap vertex 0 should be at:
	// lerp((0,0,0), (1/3,0,2/3), 0.5) + (0,0.5,0) = (1/6, 0.5, 1/3).
	m := &built.Drawables[0].Parts[0].Mesh
	c0 := m.Positions[0]
	wantX, wantY, wantZ := 1.0/6.0, 0.5, 1.0/3.0
	if math.Abs(float64(c0.X)-wantX) > 1e-5 ||
		math.Abs(float64(c0.Y)-wantY) > 1e-5 ||
		math.Abs(float64(c0.Z)-wantZ) > 1e-5 {
		t.Fatalf("tapered cap vertex 0 = %+v, want (%.5f, %.5f, %.5f)", c0, wantX, wantY, wantZ)
	}
}

func TestMeshExtrudeRandomAndJitterDeterminism(t *testing.T) {
	opts := DefaultMeshExtrudeOptions()
	opts.Distance = 0.2
	opts.Select = "random"
	opts.Ratio = 0.5
	opts.Jitter = 0.5
	opts.Seed = 42

	b1 := mextTestCubeBuilt()
	r1, err := ExtrudeMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}

	b2 := mextTestCubeBuilt()
	r2, err := ExtrudeMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}

	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("determinism violated: r1=%+v r2=%+v", r1, r2)
	}
	p1 := b1.Drawables[0].Parts[0].Mesh.Positions
	p2 := b2.Drawables[0].Parts[0].Mesh.Positions
	if len(p1) != len(p2) {
		t.Fatalf("position count mismatch: %d vs %d", len(p1), len(p2))
	}
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("position[%d] differs across identical seeds: %+v vs %+v", i, p1[i], p2[i])
		}
	}
	if r1.FacesExtruded == 0 || r1.FacesExtruded == 12 {
		t.Fatalf("expected partial random selection on cube with ratio=0.5, got %d/12", r1.FacesExtruded)
	}
	// With Distance=0.2 and Jitter=0.5, max extrusion is 0.3 so bounds must stay within [-0.3, 1.3].
	for axis := range 3 {
		if r1.BoundsMin[axis] < -0.3-1e-5 || r1.BoundsMax[axis] > 1.3+1e-5 {
			t.Fatalf("axis %d out of jitter envelope [-0.3, 1.3]: [%v, %v]", axis, r1.BoundsMin[axis], r1.BoundsMax[axis])
		}
	}

	// Different seed should yield a different mesh.
	optsDiff := opts
	optsDiff.Seed = 999
	b3 := mextTestCubeBuilt()
	_, err = ExtrudeMeshBuilt(b3, optsDiff)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	p3 := b3.Drawables[0].Parts[0].Mesh.Positions
	same := len(p1) == len(p3)
	if same {
		for i := range p1 {
			if p1[i] != p3[i] {
				same = false
				break
			}
		}
	}
	if same {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestMeshExtrudeInvalidOptions(t *testing.T) {
	if _, err := ExtrudeMeshBuilt(nil, DefaultMeshExtrudeOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	base := DefaultMeshExtrudeOptions()
	cases := []struct {
		name   string
		mutate func(*MeshExtrudeOptions)
	}{
		{"zero distance", func(o *MeshExtrudeOptions) { o.Distance = 0 }},
		{"nan distance", func(o *MeshExtrudeOptions) { o.Distance = math.NaN() }},
		{"inf distance", func(o *MeshExtrudeOptions) { o.Distance = math.Inf(1) }},
		{"negative inset", func(o *MeshExtrudeOptions) { o.Inset = -0.01 }},
		{"inset too high", func(o *MeshExtrudeOptions) { o.Inset = 0.96 }},
		{"invalid select", func(o *MeshExtrudeOptions) { o.Select = "diagonal" }},
		{"minDot negative", func(o *MeshExtrudeOptions) { o.MinDot = -0.1 }},
		{"minDot over 1", func(o *MeshExtrudeOptions) { o.MinDot = 1.1 }},
		{"random ratio zero", func(o *MeshExtrudeOptions) { o.Select = "random"; o.Ratio = 0 }},
		{"ratio too low", func(o *MeshExtrudeOptions) { o.Ratio = 0.001 }},
		{"ratio too high", func(o *MeshExtrudeOptions) { o.Ratio = 1.5 }},
		{"jitter negative", func(o *MeshExtrudeOptions) { o.Jitter = -0.1 }},
		{"jitter over 1", func(o *MeshExtrudeOptions) { o.Jitter = 1.2 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, err := ExtrudeMeshBuilt(mextTestQuadBuilt(), o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := ExtrudeMeshGLB("", "out.glb", base); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := ExtrudeMeshGLB("in.glb", "", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func TestMeshExtrudeGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-extruded.glb")

	glb, _, err := sceneexportglb.ExportGLB(mextTestCubeBuilt(), nil)
	if err != nil {
		t.Fatalf("export test cube: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write test cube: %v", err)
	}

	opts := DefaultMeshExtrudeOptions()
	opts.Distance = 0.25
	opts.Inset = 0.3
	opts.Select = "up"

	rep, err := ExtrudeMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ExtrudeMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath {
		t.Fatalf("unexpected paths in report: %+v", rep)
	}
	if rep.FacesExtruded != 1 || rep.TrianglesAfter != 20 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if math.Abs(rep.BoundsMax[1]-1.25) > 1e-4 {
		t.Fatalf("BoundsMax[1] = %v, want 1.25", rep.BoundsMax[1])
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Materials) == 0 || doc.Materials[0].Name != "panel" {
		t.Fatalf("material not preserved: %+v", doc.Materials)
	}
}
