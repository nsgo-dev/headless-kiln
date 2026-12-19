package authormeshdecimate

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// msbdModBuildUVSplitCube builds a unit cube [-0.5, 0.5]^3 with 24 vertices
// (4 per face, hard-edge normals, per-face UVs and vertex colors) and 12 triangles.
func msbdModBuildUVSplitCube() *scenemodel.Built {
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
		color math3d.Vec4
	}
	faces := []faceDef{
		{
			n: math3d.Vec3{X: 0, Y: 0, Z: 1},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
			},
			color: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1},
		},
		{
			n: math3d.Vec3{X: 0, Y: 0, Z: -1},
			verts: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
			},
			color: math3d.Vec4{X: 0, Y: 1, Z: 0, W: 1},
		},
		{
			n: math3d.Vec3{X: 1, Y: 0, Z: 0},
			verts: [4]math3d.Vec3{
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
			},
			color: math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1},
		},
		{
			n: math3d.Vec3{X: -1, Y: 0, Z: 0},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
			color: math3d.Vec4{X: 1, Y: 1, Z: 0, W: 1},
		},
		{
			n: math3d.Vec3{X: 0, Y: 1, Z: 0},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: 0.5},
				{X: 0.5, Y: 0.5, Z: -0.5},
				{X: -0.5, Y: 0.5, Z: -0.5},
			},
			color: math3d.Vec4{X: 0, Y: 1, Z: 1, W: 1},
		},
		{
			n: math3d.Vec3{X: 0, Y: -1, Z: 0},
			verts: [4]math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: -0.5},
				{X: 0.5, Y: -0.5, Z: 0.5},
				{X: -0.5, Y: -0.5, Z: 0.5},
			},
			color: math3d.Vec4{X: 1, Y: 0, Z: 1, W: 1},
		},
	}

	uvQuad := [4]math3d.Vec2{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 1, Y: 1},
		{X: 0, Y: 1},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	vcols := make([]math3d.Vec4, 0, 24)
	indices := make([]uint32, 0, 36)

	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvQuad[i])
			vcols = append(vcols, f.color)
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
							Positions:    positions,
							Normals:      normals,
							UVs:          uvs,
							LinearColors: vcols,
							Indices:      indices,
						},
						VertexColors: vcols,
						MeshID:       0,
						MaterialID:   0,
						Material: scenemodel.Material{
							Name:      "cube_mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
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

// msbdModBuildOpenQuad builds a 2-triangle open quad on XZ spanning [-1, 1] x [-1, 1] at Y=0.
func msbdModBuildOpenQuad() *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: -1, Y: 0, Z: -1},
		{X: 1, Y: 0, Z: -1},
		{X: 1, Y: 0, Z: 1},
		{X: -1, Y: 0, Z: 1},
	}
	normals := []math3d.Vec3{
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	uvs := []math3d.Vec2{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 1, Y: 1},
		{X: 0, Y: 1},
	}
	indices := []uint32{0, 2, 1, 0, 3, 2}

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
							Name:      "quad_mat",
							BaseColor: math3d.Vec4{X: 0.4, Y: 0.7, Z: 0.4, W: 1},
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

func msbdModCountSpatialBoundaryEdges(m *render3d.Mesh) int {
	spatialID, _ := msbdModWeldPositions(m.Positions)
	tris := msbdModExtractTriangles(m)
	counts := make(map[msbdModSpatialEdge]int, len(tris)*3/2)
	for _, t := range tris {
		s0, s1, s2 := spatialID[t[0]], spatialID[t[1]], spatialID[t[2]]
		counts[msbdModMakeSpatialEdge(s0, s1)]++
		counts[msbdModMakeSpatialEdge(s1, s2)]++
		counts[msbdModMakeSpatialEdge(s2, s0)]++
	}
	boundary := 0
	for _, c := range counts {
		if c != 2 {
			boundary++
		}
	}
	return boundary
}

func TestMeshSubdivSimple(t *testing.T) {
	t.Run("level1", func(t *testing.T) {
		b := msbdModBuildUVSplitCube()
		opts := DefaultMeshSubdivOptions()
		opts.Mode = "simple"
		opts.Levels = 1

		rep, err := SubdivMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("SubdivMeshBuilt simple level 1: %v", err)
		}
		if rep.PrimitivesProcessed != 1 || rep.Mode != "simple" || rep.Levels != 1 {
			t.Fatalf("unexpected report header: %+v", rep)
		}
		if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 48 {
			t.Fatalf("expected triangles 12->48, got %d->%d", rep.TrianglesBefore, rep.TrianglesAfter)
		}
		// Exact bounding box [-0.5, 0.5]^3 must be preserved.
		for a := range 3 {
			if math.Abs(rep.BoundsMin[a]-(-0.5)) > 1e-6 || math.Abs(rep.BoundsMax[a]-0.5) > 1e-6 {
				t.Fatalf("simple level 1 altered bounds axis %d: min=%v max=%v", a, rep.BoundsMin[a], rep.BoundsMax[a])
			}
		}
		part := &b.Drawables[0].Parts[0]
		if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
			t.Fatalf("UVs count %d != Positions %d", len(part.Mesh.UVs), len(part.Mesh.Positions))
		}
		if len(part.VertexColors) != len(part.Mesh.Positions) {
			t.Fatalf("VertexColors count %d != Positions %d", len(part.VertexColors), len(part.Mesh.Positions))
		}
		if nonManifold := msbdModCountSpatialBoundaryEdges(&part.Mesh); nonManifold != 0 {
			t.Fatalf("expected watertight simple cube, got %d non-manifold/boundary spatial edges", nonManifold)
		}
	})

	t.Run("level2", func(t *testing.T) {
		b := msbdModBuildUVSplitCube()
		opts := DefaultMeshSubdivOptions()
		opts.Mode = "simple"
		opts.Levels = 2

		rep, err := SubdivMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("SubdivMeshBuilt simple level 2: %v", err)
		}
		if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 12*16 {
			t.Fatalf("expected triangles 12->192 (16x), got %d->%d", rep.TrianglesBefore, rep.TrianglesAfter)
		}
		for a := range 3 {
			if math.Abs(rep.BoundsMin[a]-(-0.5)) > 1e-6 || math.Abs(rep.BoundsMax[a]-0.5) > 1e-6 {
				t.Fatalf("simple level 2 altered bounds axis %d: min=%v max=%v", a, rep.BoundsMin[a], rep.BoundsMax[a])
			}
		}
	})
}

func TestMeshSubdivLoopCubeWatertight(t *testing.T) {
	b := msbdModBuildUVSplitCube()
	opts := DefaultMeshSubdivOptions()
	opts.Mode = "loop"
	opts.Levels = 1
	opts.RecomputeNormals = true

	rep, err := SubdivMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SubdivMeshBuilt loop level 1: %v", err)
	}
	if rep.Mode != "loop" || rep.Levels != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 48 {
		t.Fatalf("expected triangles 12->48, got %d->%d", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	// Loop subdivision rounds cube corners inward: original 8 corners pull in
	// so the maximum distance from origin drops well below sqrt(3)*0.5 (~0.866).
	part := &b.Drawables[0].Parts[0]
	maxRadius := 0.0
	for _, p := range part.Mesh.Positions {
		r := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
		if r > maxRadius {
			maxRadius = r
		}
	}
	if !(maxRadius < 0.70 && maxRadius > 0.45) {
		t.Fatalf("expected loop level 1 max corner radius to shrink from ~0.866, got %v", maxRadius)
	}

	// Must be 100% watertight across all UV splits (zero cracks / boundary edges).
	if cracks := msbdModCountSpatialBoundaryEdges(&part.Mesh); cracks != 0 {
		t.Fatalf("expected watertight loop cube with zero cracks across UV splits, got %d open/non-manifold edges", cracks)
	}
	// Normals must be recomputed and unit length.
	if len(part.Mesh.Normals) != len(part.Mesh.Positions) {
		t.Fatalf("normals count %d != positions %d", len(part.Mesh.Normals), len(part.Mesh.Positions))
	}
	for i, n := range part.Mesh.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("normal[%d] not unit length: %v (len=%v)", i, n, l)
		}
	}
	// UVs and vertex colors must remain aligned with vertex count.
	if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
		t.Fatalf("UVs count %d != positions %d", len(part.Mesh.UVs), len(part.Mesh.Positions))
	}
	if len(part.VertexColors) != len(part.Mesh.Positions) {
		t.Fatalf("VertexColors count %d != positions %d", len(part.VertexColors), len(part.Mesh.Positions))
	}

	// At level 2, face centers also pull inward so the AABB shrinks strictly inside [-0.5, 0.5]^3.
	b2 := msbdModBuildUVSplitCube()
	opts.Levels = 2
	rep2, err := SubdivMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("SubdivMeshBuilt loop level 2: %v", err)
	}
	if rep2.TrianglesAfter != 192 {
		t.Fatalf("expected 192 triangles at level 2, got %d", rep2.TrianglesAfter)
	}
	for a := range 3 {
		if !(rep2.BoundsMin[a] > -0.5 && rep2.BoundsMin[a] < -0.25) {
			t.Fatalf("expected level 2 BoundsMin[%d] to shrink inward from -0.5, got %v", a, rep2.BoundsMin[a])
		}
		if !(rep2.BoundsMax[a] < 0.5 && rep2.BoundsMax[a] > 0.25) {
			t.Fatalf("expected level 2 BoundsMax[%d] to shrink inward from 0.5, got %v", a, rep2.BoundsMax[a])
		}
	}
	if cracks := msbdModCountSpatialBoundaryEdges(&b2.Drawables[0].Parts[0].Mesh); cracks != 0 {
		t.Fatalf("expected watertight loop level 2 cube, got %d open/non-manifold edges", cracks)
	}
}

func TestMeshSubdivPinBoundaries(t *testing.T) {
	t.Run("pinned", func(t *testing.T) {
		b := msbdModBuildOpenQuad()
		opts := DefaultMeshSubdivOptions()
		opts.Mode = "loop"
		opts.Levels = 2
		opts.PinBoundaries = true

		rep, err := SubdivMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("SubdivMeshBuilt pinned: %v", err)
		}
		if rep.TrianglesBefore != 2 || rep.TrianglesAfter != 32 {
			t.Fatalf("expected triangles 2->32, got %d->%d", rep.TrianglesBefore, rep.TrianglesAfter)
		}
		// Pinned boundary corners must keep exact [-1, 1] XZ coordinates and bounds.
		if math.Abs(rep.BoundsMin[0]-(-1.0)) > 1e-6 || math.Abs(rep.BoundsMax[0]-1.0) > 1e-6 ||
			math.Abs(rep.BoundsMin[2]-(-1.0)) > 1e-6 || math.Abs(rep.BoundsMax[2]-1.0) > 1e-6 {
			t.Fatalf("expected pinned quad bounds [-1,1]x[-1,1], got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		if math.Abs(float64(pos[0].X)-(-1.0)) > 1e-6 || math.Abs(float64(pos[0].Z)-(-1.0)) > 1e-6 {
			t.Fatalf("expected pinned corner 0 at (-1,0,-1), got %v", pos[0])
		}
	})

	t.Run("unpinned", func(t *testing.T) {
		b := msbdModBuildOpenQuad()
		opts := DefaultMeshSubdivOptions()
		opts.Mode = "loop"
		opts.Levels = 1
		opts.PinBoundaries = false

		if _, err := SubdivMeshBuilt(b, opts); err != nil {
			t.Fatalf("SubdivMeshBuilt unpinned: %v", err)
		}
		// Unpinned 90-degree corners pull inward via (3/4)*v + (1/8)*(b0+b1) = (+/-0.75, 0, +/-0.75).
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		for i := range 4 {
			if math.Abs(math.Abs(float64(pos[i].X))-0.75) > 1e-5 || math.Abs(math.Abs(float64(pos[i].Z))-0.75) > 1e-5 {
				t.Fatalf("expected unpinned corner %d at (+/-0.75, 0, +/-0.75), got %v", i, pos[i])
			}
		}
	})
}

func TestMeshSubdivDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "sub1.glb")
	out2 := filepath.Join(dir, "sub2.glb")

	cube := msbdModBuildUVSplitCube()
	raw, _, err := sceneexportglb.ExportGLB(cube, nil)
	if err != nil {
		t.Fatalf("export input cube: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("write input cube: %v", err)
	}

	opts := DefaultMeshSubdivOptions()
	opts.Mode = "loop"
	opts.Levels = 2

	rep1, err := SubdivMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("SubdivMeshGLB run 1: %v", err)
	}
	rep2, err := SubdivMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("SubdivMeshGLB run 2: %v", err)
	}
	if rep1.TrianglesAfter != 192 || rep2.TrianglesAfter != 192 {
		t.Fatalf("expected 192 triangles, got %d / %d", rep1.TrianglesAfter, rep2.TrianglesAfter)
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
		t.Fatalf("SubdivMeshGLB output is not byte-identical across runs")
	}
}

func TestMeshSubdivInvalidOptions(t *testing.T) {
	b := msbdModBuildUVSplitCube()

	for _, lvl := range []int{-1, 0, 5, 10} {
		opts := DefaultMeshSubdivOptions()
		opts.Levels = lvl
		if _, err := SubdivMeshBuilt(b, opts); err == nil {
			t.Fatalf("expected error for Levels=%d, got nil", lvl)
		}
	}

	opts := DefaultMeshSubdivOptions()
	opts.Mode = "catmull"
	if _, err := SubdivMeshBuilt(b, opts); err == nil {
		t.Fatalf("expected error for unsupported mode %q, got nil", opts.Mode)
	}

	if _, err := SubdivMeshBuilt(nil, DefaultMeshSubdivOptions()); err == nil {
		t.Fatalf("expected error for nil built scene, got nil")
	}
}
