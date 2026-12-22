package authormeshweld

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

func mvxlMakeUnitCubeBuilt(minX, minY, minZ, maxX, maxY, maxZ float32) *scenemodel.Built {
	// 8 corners of an axis-aligned box, 12 outward CCW triangles.
	positions := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ}, // 0
		{X: maxX, Y: minY, Z: minZ}, // 1
		{X: maxX, Y: maxY, Z: minZ}, // 2
		{X: minX, Y: maxY, Z: minZ}, // 3
		{X: minX, Y: minY, Z: maxZ}, // 4
		{X: maxX, Y: minY, Z: maxZ}, // 5
		{X: maxX, Y: maxY, Z: maxZ}, // 6
		{X: minX, Y: maxY, Z: maxZ}, // 7
	}
	indices := []uint32{
		// +Z
		4, 5, 6, 4, 6, 7,
		// -Z
		1, 0, 3, 1, 3, 2,
		// +X
		5, 1, 2, 5, 2, 6,
		// -X
		0, 4, 7, 0, 7, 3,
		// +Y
		7, 6, 2, 7, 2, 3,
		// -Y
		0, 1, 5, 0, 5, 4,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cube")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "cube_mat",
					BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1},
					Roughness: 0.7,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mvxlMakeTwoMaterialBuilt() *scenemodel.Built {
	b1 := mvxlMakeUnitCubeBuilt(0, 0, 0, 1, 1, 1)
	b2 := mvxlMakeUnitCubeBuilt(1, 0, 0, 2, 1, 1)
	p1 := b1.Drawables[0].Parts[0]
	p1.Material.Name = "red_mat"
	p1.Material.BaseColor = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
	p2 := b2.Drawables[0].Parts[0]
	p2.MeshID = 1
	p2.MaterialID = 1
	p2.Material.Name = "blue_mat"
	p2.Material.BaseColor = math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("blocks")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"blocks": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "blocks",
			Parts:  []scenemodel.Part{p1, p2},
		}},
		Meshes:    2,
		Materials: 2,
	}
}

func TestMeshVoxelUnitCubeSolidExact(t *testing.T) {
	b := mvxlMakeUnitCubeBuilt(0, 0, 0, 1, 1, 1)
	opts := DefaultMeshVoxelOptions()
	opts.Resolution = 4
	opts.Solid = true

	rep, err := VoxelMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("VoxelMeshBuilt failed: %v", err)
	}

	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.GridX != 4 || rep.GridY != 4 || rep.GridZ != 4 {
		t.Fatalf("grid = %dx%dx%d, want 4x4x4", rep.GridX, rep.GridY, rep.GridZ)
	}
	if math.Abs(rep.VoxelSize-0.25) > 1e-12 {
		t.Fatalf("VoxelSize = %v, want 0.25", rep.VoxelSize)
	}
	if rep.VoxelsOccupied != 64 {
		t.Fatalf("VoxelsOccupied = %d, want 64", rep.VoxelsOccupied)
	}
	if rep.FacesEmitted != 96 {
		t.Fatalf("FacesEmitted = %d, want 96", rep.FacesEmitted)
	}
	if rep.InternalFacesCulled != 288 {
		t.Fatalf("InternalFacesCulled = %d, want 288", rep.InternalFacesCulled)
	}
	if rep.TrianglesBefore != 12 {
		t.Fatalf("TrianglesBefore = %d, want 12", rep.TrianglesBefore)
	}
	if rep.TrianglesAfter != 192 {
		t.Fatalf("TrianglesAfter = %d, want 192", rep.TrianglesAfter)
	}
	for a := range 3 {
		if math.Abs(rep.BoundsMin[a]-0) > 1e-9 || math.Abs(rep.BoundsMax[a]-1) > 1e-9 {
			t.Fatalf("bounds[%d] = [%v, %v], want [0, 1]", a, rep.BoundsMin[a], rep.BoundsMax[a])
		}
	}

	// Verify mesh normals are axis-aligned unit vectors and UVs are in [0, 1].
	mesh := b.Drawables[0].Parts[0].Mesh
	if len(mesh.Positions) != 96*4 || len(mesh.Normals) != 96*4 || len(mesh.UVs) != 96*4 || len(mesh.Indices) != 192*3 {
		t.Fatalf("unexpected mesh counts: pos=%d norm=%d uv=%d idx=%d",
			len(mesh.Positions), len(mesh.Normals), len(mesh.UVs), len(mesh.Indices))
	}
	for i, n := range mesh.Normals {
		sumAbs := math.Abs(float64(n.X)) + math.Abs(float64(n.Y)) + math.Abs(float64(n.Z))
		lenN := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(sumAbs-1) > 1e-5 || math.Abs(lenN-1) > 1e-5 {
			t.Fatalf("normal[%d] = %v is not axis-aligned unit normal", i, n)
		}
	}
	for i, uv := range mesh.UVs {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("uv[%d] = %v out of [0,1]", i, uv)
		}
	}
	// Verify outward winding matches normal for every triangle.
	for i := 0; i < len(mesh.Indices); i += 3 {
		p0 := mesh.Positions[mesh.Indices[i]]
		p1 := mesh.Positions[mesh.Indices[i+1]]
		p2 := mesh.Positions[mesh.Indices[i+2]]
		n := mesh.Normals[mesh.Indices[i]]
		e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
		e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
		cx := e1.Y*e2.Z - e1.Z*e2.Y
		cy := e1.Z*e2.X - e1.X*e2.Z
		cz := e1.X*e2.Y - e1.Y*e2.X
		dot := cx*n.X + cy*n.Y + cz*n.Z
		if dot <= 0 {
			t.Fatalf("triangle %d has inward winding: dot=%v", i/3, dot)
		}
	}
}

func TestMeshVoxelUnitCubeHollowShell(t *testing.T) {
	b := mvxlMakeUnitCubeBuilt(0, 0, 0, 1, 1, 1)
	opts := DefaultMeshVoxelOptions()
	opts.Resolution = 4
	opts.Solid = false

	rep, err := VoxelMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("VoxelMeshBuilt hollow failed: %v", err)
	}
	if rep.VoxelsOccupied != 56 {
		t.Fatalf("VoxelsOccupied = %d, want 56 (64 - 8 inner)", rep.VoxelsOccupied)
	}
	// Outer surface (96) + inner 2x2x2 cavity walls (24) = 120 faces.
	if rep.FacesEmitted != 120 {
		t.Fatalf("FacesEmitted = %d, want 120", rep.FacesEmitted)
	}
	if rep.InternalFacesCulled != 56*6-120 {
		t.Fatalf("InternalFacesCulled = %d, want %d", rep.InternalFacesCulled, 56*6-120)
	}
	if rep.TrianglesAfter != 240 {
		t.Fatalf("TrianglesAfter = %d, want 240", rep.TrianglesAfter)
	}
}

func TestMeshVoxelExplicitVoxelSize(t *testing.T) {
	b := mvxlMakeUnitCubeBuilt(0, 0, 0, 1, 1, 1)
	opts := MeshVoxelOptions{
		VoxelSize:     0.5,
		Solid:         true,
		KeepMaterials: true,
	}

	rep, err := VoxelMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("VoxelMeshBuilt explicit voxel size failed: %v", err)
	}
	if rep.GridX != 2 || rep.GridY != 2 || rep.GridZ != 2 {
		t.Fatalf("grid = %dx%dx%d, want 2x2x2", rep.GridX, rep.GridY, rep.GridZ)
	}
	if rep.VoxelsOccupied != 8 || rep.FacesEmitted != 24 || rep.InternalFacesCulled != 24 || rep.TrianglesAfter != 48 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Exceeding 256 cells per axis must fail safely.
	b2 := mvxlMakeUnitCubeBuilt(0, 0, 0, 1, 1, 1)
	if _, err := VoxelMeshBuilt(b2, MeshVoxelOptions{VoxelSize: 0.001, Solid: true}); err == nil {
		t.Fatalf("expected error when grid exceeds 256 per axis")
	}
}

func TestMeshVoxelBevelAndMaterials(t *testing.T) {
	// KeepMaterials=true preserves both materials on two touching cubes.
	bKeep := mvxlMakeTwoMaterialBuilt()
	opts := DefaultMeshVoxelOptions()
	opts.Resolution = 4
	opts.Bevel = 0.1
	opts.KeepMaterials = true

	repKeep, err := VoxelMeshBuilt(bKeep, opts)
	if err != nil {
		t.Fatalf("VoxelMeshBuilt multi-material failed: %v", err)
	}
	if repKeep.PrimitivesProcessed != 2 {
		t.Fatalf("PrimitivesProcessed = %d, want 2", repKeep.PrimitivesProcessed)
	}
	if len(bKeep.Drawables[0].Parts) != 2 {
		t.Fatalf("parts = %d, want 2 preserved materials", len(bKeep.Drawables[0].Parts))
	}
	if bKeep.Drawables[0].Parts[0].Material.Name != "red_mat" || bKeep.Drawables[0].Parts[1].Material.Name != "blue_mat" {
		t.Fatalf("unexpected material names: %q, %q",
			bKeep.Drawables[0].Parts[0].Material.Name, bKeep.Drawables[0].Parts[1].Material.Name)
	}

	// Verify bevel inset shrank quad widths from voxelSize to (1-bevel)*voxelSize.
	m := bKeep.Drawables[0].Parts[0].Mesh
	p0, p1 := m.Positions[0], m.Positions[1]
	edgeLen := math.Sqrt(
		float64((p1.X-p0.X)*(p1.X-p0.X) + (p1.Y-p0.Y)*(p1.Y-p0.Y) + (p1.Z-p0.Z)*(p1.Z-p0.Z)),
	)
	wantEdge := (1.0 - opts.Bevel) * repKeep.VoxelSize
	if math.Abs(edgeLen-wantEdge) > 1e-5 {
		t.Fatalf("beveled quad edge = %v, want %v", edgeLen, wantEdge)
	}

	// KeepMaterials=false merges into a single part.
	bMerge := mvxlMakeTwoMaterialBuilt()
	opts.KeepMaterials = false
	if _, err := VoxelMeshBuilt(bMerge, opts); err != nil {
		t.Fatalf("VoxelMeshBuilt KeepMaterials=false failed: %v", err)
	}
	if len(bMerge.Drawables[0].Parts) != 1 {
		t.Fatalf("parts = %d, want 1 when KeepMaterials=false", len(bMerge.Drawables[0].Parts))
	}
}

func TestMeshVoxelDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "voxels1.glb")
	out2 := filepath.Join(dir, "voxels2.glb")

	rawGLB, _, err := sceneexportglb.ExportGLB(mvxlMakeUnitCubeBuilt(0, 0, 0, 1, 1, 1), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, rawGLB, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshVoxelOptions()
	opts.Resolution = 4
	opts.Solid = true

	rep1, err := VoxelMeshFile(inPath, out1, opts)
	if err != nil {
		t.Fatalf("VoxelMeshFile run 1: %v", err)
	}
	rep2, err := VoxelMeshFile(inPath, out2, opts)
	if err != nil {
		t.Fatalf("VoxelMeshFile run 2: %v", err)
	}

	if rep1.VoxelsOccupied != 64 || rep1.FacesEmitted != 96 || rep1.InternalFacesCulled != 288 || rep1.TrianglesAfter != 192 {
		t.Fatalf("unexpected GLB report: %+v", rep1)
	}
	if rep1.VoxelsOccupied != rep2.VoxelsOccupied || rep1.FacesEmitted != rep2.FacesEmitted {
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
		t.Fatalf("VoxelMeshFile output is not byte-deterministic")
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("round-tripped GLB has no meshes")
	}
}

func TestMeshVoxelInvalidOptions(t *testing.T) {
	b := mvxlMakeUnitCubeBuilt(0, 0, 0, 1, 1, 1)

	badOpts := []MeshVoxelOptions{
		{Resolution: 0},
		{Resolution: 1},
		{Resolution: 257},
		{Resolution: 16, VoxelSize: -0.1},
		{Resolution: 16, VoxelSize: math.NaN()},
		{Resolution: 16, VoxelSize: math.Inf(1)},
		{Resolution: 16, Bevel: -0.01},
		{Resolution: 16, Bevel: 0.25},
		{Resolution: 16, Bevel: math.NaN()},
	}
	for _, opts := range badOpts {
		if _, err := VoxelMeshBuilt(b, opts); err == nil {
			t.Fatalf("expected error for invalid options %+v", opts)
		}
	}

	if _, err := VoxelMeshBuilt(nil, DefaultMeshVoxelOptions()); err == nil {
		t.Fatalf("expected error for nil scene")
	}
	if _, err := VoxelMeshBuilt(&scenemodel.Built{}, DefaultMeshVoxelOptions()); err == nil {
		t.Fatalf("expected error for empty scene")
	}
	if _, err := VoxelMeshFile("", "out.glb", DefaultMeshVoxelOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := VoxelMeshFile("in.glb", "", DefaultMeshVoxelOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
