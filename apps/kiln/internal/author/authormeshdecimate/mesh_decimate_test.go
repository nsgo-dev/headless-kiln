package authormeshdecimate

import (
	"bytes"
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

// mdcmBuildSubdivSphere builds a UV-mapped subdivided box/sphere (Levels=2 => 192 triangles)
// by subdividing a unit cube with Loop subdivision.
func mdcmBuildSubdivSphere(t *testing.T, levels int) *scenemodel.Built {
	t.Helper()
	b := mdcmBuildUVSplitCube()
	if _, err := SubdivBuilt(b, SubdivOptions{Scheme: SubdivLoop, Levels: levels, CreaseAngleDeg: 180}); err != nil {
		t.Fatalf("SubdivBuilt: %v", err)
	}
	return b
}

// mdcmBuildOpenGrid builds an open planar grid in the XY plane (z = 0) spanning [-1, 1]^2
// with n x n quads (2*n*n triangles) and (n+1)*(n+1) vertices.
func mdcmBuildOpenGrid(n int) *scenemodel.Built {
	vertsPerSide := n + 1
	positions := make([]math3d.Vec3, 0, vertsPerSide*vertsPerSide)
	normals := make([]math3d.Vec3, 0, vertsPerSide*vertsPerSide)
	uvs := make([]math3d.Vec2, 0, vertsPerSide*vertsPerSide)
	for j := range vertsPerSide {
		v := float32(j) / float32(n)
		y := -1.0 + 2.0*v
		for i := range vertsPerSide {
			u := float32(i) / float32(n)
			x := -1.0 + 2.0*u
			positions = append(positions, math3d.Vec3{X: x, Y: y, Z: 0})
			normals = append(normals, math3d.Vec3{Z: 1})
			uvs = append(uvs, math3d.Vec2{X: u, Y: v})
		}
	}
	indices := make([]uint32, 0, n*n*6)
	for j := range n {
		for i := range n {
			a := uint32(j*vertsPerSide + i)
			b := a + 1
			c := a + uint32(vertsPerSide)
			d := c + 1
			indices = append(indices, a, b, d, a, d, c)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("grid")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grid": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "grid",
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
							Name:      "grid_mat",
							BaseColor: math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.8, W: 1},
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

func TestMeshDecimateRatioAndBounds(t *testing.T) {
	b := mdcmBuildSubdivSphere(t, 2)
	origMesh := &b.Drawables[0].Parts[0].Mesh
	if got := len(origMesh.Indices) / 3; got != 192 {
		t.Fatalf("expected 192 triangles before decimation, got %d", got)
	}

	var origMin, origMax [3]float64
	hasOrig := false
	for _, p := range origMesh.Positions {
		mdcmIncludeBounds([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, &origMin, &origMax, &hasOrig)
	}

	opts := DefaultMeshDecimateOptions()
	opts.Ratio = 0.5
	rep, err := DecimateMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("DecimateMeshBuilt: %v", err)
	}

	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.TrianglesBefore != 192 {
		t.Fatalf("TrianglesBefore = %d, want 192", rep.TrianglesBefore)
	}
	if rep.TrianglesAfter > 96 || rep.TrianglesAfter < 1 {
		t.Fatalf("TrianglesAfter = %d, want in [1, 96]", rep.TrianglesAfter)
	}
	if rep.EdgesCollapsed <= 0 {
		t.Fatalf("expected EdgesCollapsed > 0, got %d", rep.EdgesCollapsed)
	}
	if rep.ReductionRatio <= 0 || rep.ReductionRatio > 0.5+1e-9 {
		t.Fatalf("ReductionRatio = %v, want <= 0.5", rep.ReductionRatio)
	}

	// Bounding box should stay closely preserved.
	for axis := range 3 {
		if math.Abs(rep.BoundsMin[axis]-origMin[axis]) > 0.05 {
			t.Fatalf("BoundsMin[%d] drifted: orig=%v after=%v", axis, origMin[axis], rep.BoundsMin[axis])
		}
		if math.Abs(rep.BoundsMax[axis]-origMax[axis]) > 0.05 {
			t.Fatalf("BoundsMax[%d] drifted: orig=%v after=%v", axis, origMax[axis], rep.BoundsMax[axis])
		}
	}

	// Normals and UVs should match vertex count and normals should be unit-length.
	m := &b.Drawables[0].Parts[0].Mesh
	if len(m.Normals) != len(m.Positions) {
		t.Fatalf("Normals len=%d != Positions len=%d", len(m.Normals), len(m.Positions))
	}
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("UVs len=%d != Positions len=%d", len(m.UVs), len(m.Positions))
	}
	for i, n := range m.Normals {
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("normal[%d] not unit length: len=%v", i, l)
		}
	}
}

func TestMeshDecimateTargetTris(t *testing.T) {
	b := mdcmBuildSubdivSphere(t, 2)
	opts := DefaultMeshDecimateOptions()
	opts.TargetTris = 40
	rep, err := DecimateMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("DecimateMeshBuilt: %v", err)
	}
	if rep.TrianglesBefore != 192 {
		t.Fatalf("TrianglesBefore = %d, want 192", rep.TrianglesBefore)
	}
	if rep.TrianglesAfter > 40 || rep.TrianglesAfter < 4 {
		t.Fatalf("TrianglesAfter = %d, want in [4, 40]", rep.TrianglesAfter)
	}
	if rep.EdgesCollapsed <= 0 {
		t.Fatalf("expected EdgesCollapsed > 0, got %d", rep.EdgesCollapsed)
	}
}

func TestMeshDecimateMaxError(t *testing.T) {
	// 1) Planar grid: interior edges are coplanar (zero QEM error), so MaxError=1e-9
	// should collapse interior edges cleanly while reporting near-zero error.
	grid := mdcmBuildOpenGrid(4) // 32 triangles, 9 interior vertices, 16 perimeter vertices
	opts := DefaultMeshDecimateOptions()
	opts.Ratio = 0.2
	opts.MaxError = 1e-9
	opts.PreserveBorders = true

	repGrid, err := DecimateMeshBuilt(grid, opts)
	if err != nil {
		t.Fatalf("DecimateMeshBuilt grid: %v", err)
	}
	if repGrid.EdgesCollapsed == 0 || repGrid.TrianglesAfter >= repGrid.TrianglesBefore {
		t.Fatalf("expected flat interior edges to collapse under MaxError=1e-9, got %+v", repGrid)
	}
	if repGrid.MaxCollapseError > 1e-9 {
		t.Fatalf("MaxCollapseError = %g exceeded 1e-9", repGrid.MaxCollapseError)
	}

	// 2) Curved subdivided sphere: every edge collapse incurs nonzero curvature error > 1e-9,
	// so MaxError=1e-9 should stop before deforming the curved silhouette.
	sphere := mdcmBuildSubdivSphere(t, 2)
	repSphere, err := DecimateMeshBuilt(sphere, opts)
	if err != nil {
		t.Fatalf("DecimateMeshBuilt sphere: %v", err)
	}
	if repSphere.EdgesCollapsed != 0 || repSphere.TrianglesAfter != repSphere.TrianglesBefore {
		t.Fatalf("expected curved sphere to stop before deforming under MaxError=1e-9, got %+v", repSphere)
	}
}

func TestMeshDecimatePreserveBorders(t *testing.T) {
	// Open 4x4 subdivided quad (32 triangles, 25 vertices: 16 perimeter, 9 interior).
	grid := mdcmBuildOpenGrid(4)

	// Record all original perimeter vertex keys.
	origPerimeter := make(map[mdcmPosKey]bool)
	for _, p := range grid.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.X)) > 1.0-1e-4 || math.Abs(float64(p.Y)) > 1.0-1e-4 {
			origPerimeter[mdcmQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))] = true
		}
	}
	if len(origPerimeter) != 16 {
		t.Fatalf("expected 16 perimeter vertices, got %d", len(origPerimeter))
	}

	opts := DefaultMeshDecimateOptions()
	opts.Ratio = 0.25
	opts.PreserveBorders = true

	rep, err := DecimateMeshBuilt(grid, opts)
	if err != nil {
		t.Fatalf("DecimateMeshBuilt preserve-borders: %v", err)
	}
	if rep.EdgesCollapsed == 0 || rep.TrianglesAfter >= rep.TrianglesBefore {
		t.Fatalf("expected interior decimation on open grid, got %+v", rep)
	}

	// Every single original perimeter vertex must still exist at its exact position.
	afterKeys := make(map[mdcmPosKey]bool)
	for _, p := range grid.Drawables[0].Parts[0].Mesh.Positions {
		afterKeys[mdcmQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))] = true
	}
	for pk := range origPerimeter {
		if !afterKeys[pk] {
			t.Fatalf("perimeter vertex %+v was lost when PreserveBorders=true", pk)
		}
	}

	// With PreserveBorders=false, the open flat quad can simplify further than 14 triangles.
	gridFree := mdcmBuildOpenGrid(4)
	optsFree := DefaultMeshDecimateOptions()
	optsFree.Ratio = 0.1
	optsFree.PreserveBorders = false
	repFree, err := DecimateMeshBuilt(gridFree, optsFree)
	if err != nil {
		t.Fatalf("DecimateMeshBuilt free-borders: %v", err)
	}
	if repFree.TrianglesAfter >= rep.TrianglesAfter {
		t.Fatalf("expected PreserveBorders=false (%d tris) to reduce more than PreserveBorders=true (%d tris)",
			repFree.TrianglesAfter, rep.TrianglesAfter)
	}
}

func TestMeshDecimateDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	out1 := filepath.Join(dir, "lod1-a.glb")
	out2 := filepath.Join(dir, "lod1-b.glb")

	b := mdcmBuildSubdivSphere(t, 2)
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	opts := DefaultMeshDecimateOptions()
	opts.Ratio = 0.5

	rep1, err := DecimateMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("DecimateMeshGLB run 1: %v", err)
	}
	rep2, err := DecimateMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("DecimateMeshGLB run 2: %v", err)
	}

	if rep1.TrianglesAfter != rep2.TrianglesAfter || rep1.VerticesAfter != rep2.VerticesAfter || rep1.EdgesCollapsed != rep2.EdgesCollapsed {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("GLB outputs differ across deterministic runs (%d vs %d bytes)", len(b1), len(b2))
	}

	// Verify output GLB parses cleanly and preserves materials.
	parsed, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 {
		t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}
}

func TestMeshDecimateInvalidOptions(t *testing.T) {
	b := mdcmBuildSubdivSphere(t, 1)

	if _, err := DecimateMeshBuilt(nil, DefaultMeshDecimateOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badRatioLow := DefaultMeshDecimateOptions()
	badRatioLow.Ratio = 0.001
	if _, err := DecimateMeshBuilt(b, badRatioLow); err == nil {
		t.Fatal("expected error for ratio < 0.01")
	}

	badRatioHigh := DefaultMeshDecimateOptions()
	badRatioHigh.Ratio = 1.5
	if _, err := DecimateMeshBuilt(b, badRatioHigh); err == nil {
		t.Fatal("expected error for ratio > 1.0")
	}

	badRatioNaN := DefaultMeshDecimateOptions()
	badRatioNaN.Ratio = math.NaN()
	if _, err := DecimateMeshBuilt(b, badRatioNaN); err == nil {
		t.Fatal("expected error for NaN ratio")
	}

	badTarget := DefaultMeshDecimateOptions()
	badTarget.TargetTris = -5
	if _, err := DecimateMeshBuilt(b, badTarget); err == nil {
		t.Fatal("expected error for negative TargetTris")
	}

	badErr := DefaultMeshDecimateOptions()
	badErr.MaxError = -0.1
	if _, err := DecimateMeshBuilt(b, badErr); err == nil {
		t.Fatal("expected error for negative MaxError")
	}

	if _, err := DecimateMeshGLB("", "out.glb", DefaultMeshDecimateOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := DecimateMeshGLB("in.glb", "", DefaultMeshDecimateOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}

// mdcmBuildUVSplitCube builds a unit cube [-0.5, 0.5]^3 with 24 vertices
// (4 per face, hard-edge normals, per-face UVs and vertex colors) and 12 triangles.
func mdcmBuildUVSplitCube() *scenemodel.Built {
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
