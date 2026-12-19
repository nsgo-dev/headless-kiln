package authormeshobservatory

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

func mnvmMakeBuiltMesh(name string, positions []math3d.Vec3, indices []uint32) *scenemodel.Built {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material:   scenemodel.Material{Name: "level"},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mnvmUnitCubeBuilt() *scenemodel.Built {
	// Unit cube [0,1]^3 with outward-facing CCW triangles.
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0}, // 0
		{X: 1, Y: 0, Z: 0}, // 1
		{X: 1, Y: 1, Z: 0}, // 2
		{X: 0, Y: 1, Z: 0}, // 3
		{X: 0, Y: 0, Z: 1}, // 4
		{X: 1, Y: 0, Z: 1}, // 5
		{X: 1, Y: 1, Z: 1}, // 6
		{X: 0, Y: 1, Z: 1}, // 7
	}
	indices := []uint32{
		// +Z front
		4, 5, 6, 4, 6, 7,
		// -Z back
		1, 0, 3, 1, 3, 2,
		// +X right
		5, 1, 2, 5, 2, 6,
		// -X left
		0, 4, 7, 0, 7, 3,
		// +Y top (normal = (0, 1, 0))
		7, 6, 2, 7, 2, 3,
		// -Y bottom (normal = (0, -1, 0))
		0, 1, 5, 0, 5, 4,
	}
	return mnvmMakeBuiltMesh("cube", positions, indices)
}

func mnvmAppendUpQuad(positions *[]math3d.Vec3, indices *[]uint32, x0, z0, x1, z1, y float32) {
	base := uint32(len(*positions))
	*positions = append(*positions,
		math3d.Vec3{X: x0, Y: y, Z: z1},
		math3d.Vec3{X: x1, Y: y, Z: z1},
		math3d.Vec3{X: x1, Y: y, Z: z0},
		math3d.Vec3{X: x0, Y: y, Z: z0},
	)
	*indices = append(*indices,
		base, base+1, base+2,
		base, base+2, base+3,
	)
}

func mnvmAppendDownQuad(positions *[]math3d.Vec3, indices *[]uint32, x0, z0, x1, z1, y float32) {
	base := uint32(len(*positions))
	*positions = append(*positions,
		math3d.Vec3{X: x0, Y: y, Z: z1},
		math3d.Vec3{X: x1, Y: y, Z: z1},
		math3d.Vec3{X: x1, Y: y, Z: z0},
		math3d.Vec3{X: x0, Y: y, Z: z0},
	)
	*indices = append(*indices,
		base, base+2, base+1,
		base, base+3, base+2,
	)
}

func TestMeshNavMeshUnitCube(t *testing.T) {
	built := mnvmUnitCubeBuilt()
	opts := DefaultMeshNavMeshOptions()
	rep, err := BuildMeshNavMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BuildMeshNavMeshBuilt failed: %v", err)
	}
	if rep.InputTriangles != 12 {
		t.Fatalf("InputTriangles = %d, want 12", rep.InputTriangles)
	}
	if rep.WalkableTriangles != 2 {
		t.Fatalf("WalkableTriangles = %d, want 2", rep.WalkableTriangles)
	}
	if rep.RejectedSlope != 10 {
		t.Fatalf("RejectedSlope = %d, want 10", rep.RejectedSlope)
	}
	if rep.RegionCount != 1 {
		t.Fatalf("RegionCount = %d, want 1", rep.RegionCount)
	}
	if math.Abs(rep.WalkableArea-1.0) > 1e-6 {
		t.Fatalf("WalkableArea = %v, want 1.0", rep.WalkableArea)
	}
	if math.Abs(rep.LargestRegionArea-1.0) > 1e-6 {
		t.Fatalf("LargestRegionArea = %v, want 1.0", rep.LargestRegionArea)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 1 {
		t.Fatalf("expected single drawable/part navmesh, got %d drawables", len(built.Drawables))
	}
	part := built.Drawables[0].Parts[0]
	if part.Material.Name != "navmesh" {
		t.Fatalf("material name = %q, want navmesh", part.Material.Name)
	}
	if len(part.Mesh.Positions) != 4 || len(part.Mesh.Indices) != 6 {
		t.Fatalf("expected 4 welded verts and 6 indices, got %d verts and %d indices",
			len(part.Mesh.Positions), len(part.Mesh.Indices))
	}
}

func TestMeshNavMeshCeilingClearance(t *testing.T) {
	makeFloorAndCeiling := func() *scenemodel.Built {
		var pos []math3d.Vec3
		var idx []uint32
		// Walkable floor at Y = 0
		mnvmAppendUpQuad(&pos, &idx, 0, 0, 2, 2, 0)
		// Overhead ceiling 1.0m above the floor (facing down)
		mnvmAppendDownQuad(&pos, &idx, 0, 0, 2, 2, 1.0)
		return mnvmMakeBuiltMesh("room", pos, idx)
	}

	// AgentHeight = 1.8 > 1.0m ceiling clearance -> rejects both floor triangles.
	optsHigh := DefaultMeshNavMeshOptions()
	optsHigh.AgentHeight = 1.8
	repHigh, err := BuildMeshNavMeshBuilt(makeFloorAndCeiling(), optsHigh)
	if err != nil {
		t.Fatalf("BuildMeshNavMeshBuilt (high agent) failed: %v", err)
	}
	if repHigh.RejectedCeiling != 2 {
		t.Fatalf("RejectedCeiling = %d, want 2", repHigh.RejectedCeiling)
	}
	if repHigh.WalkableTriangles != 0 {
		t.Fatalf("WalkableTriangles = %d, want 0", repHigh.WalkableTriangles)
	}

	// AgentHeight = 0.5 < 1.0m ceiling clearance -> keeps floor triangles.
	optsLow := DefaultMeshNavMeshOptions()
	optsLow.AgentHeight = 0.5
	repLow, err := BuildMeshNavMeshBuilt(makeFloorAndCeiling(), optsLow)
	if err != nil {
		t.Fatalf("BuildMeshNavMeshBuilt (low agent) failed: %v", err)
	}
	if repLow.RejectedCeiling != 0 {
		t.Fatalf("RejectedCeiling = %d, want 0", repLow.RejectedCeiling)
	}
	if repLow.WalkableTriangles < 2 {
		t.Fatalf("WalkableTriangles = %d, want >= 2", repLow.WalkableTriangles)
	}
}

func TestMeshNavMeshMinAreaPrunesSmallIsland(t *testing.T) {
	var pos []math3d.Vec3
	var idx []uint32
	// Large floor: 2x2 = area 4.0
	mnvmAppendUpQuad(&pos, &idx, 0, 0, 2, 2, 0)
	// Disconnected tiny ledge: 0.5 x 0.2 = area 0.1
	mnvmAppendUpQuad(&pos, &idx, 5, 0, 5.5, 0.2, 0)

	built := mnvmMakeBuiltMesh("islands", pos, idx)
	opts := DefaultMeshNavMeshOptions()
	opts.MinArea = 0.5

	rep, err := BuildMeshNavMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BuildMeshNavMeshBuilt failed: %v", err)
	}
	if rep.RegionCount != 1 {
		t.Fatalf("RegionCount = %d, want 1", rep.RegionCount)
	}
	if rep.RejectedSmallRegion != 2 {
		t.Fatalf("RejectedSmallRegion = %d, want 2", rep.RejectedSmallRegion)
	}
	if rep.WalkableTriangles != 2 {
		t.Fatalf("WalkableTriangles = %d, want 2", rep.WalkableTriangles)
	}
	if math.Abs(rep.WalkableArea-4.0) > 1e-6 || math.Abs(rep.LargestRegionArea-4.0) > 1e-6 {
		t.Fatalf("areas = (%v, %v), want (4.0, 4.0)", rep.WalkableArea, rep.LargestRegionArea)
	}
}

func TestMeshNavMeshYOffsetAndHeightBand(t *testing.T) {
	var pos []math3d.Vec3
	var idx []uint32
	// Underwater floor at Y = -1.0
	mnvmAppendUpQuad(&pos, &idx, 0, 0, 2, 2, -1.0)
	// Ground floor at Y = 0.0
	mnvmAppendUpQuad(&pos, &idx, 4, 0, 6, 2, 0.0)
	// High roof at Y = 5.0
	mnvmAppendUpQuad(&pos, &idx, 8, 0, 10, 2, 5.0)

	built := mnvmMakeBuiltMesh("tiers", pos, idx)
	opts := DefaultMeshNavMeshOptions()
	opts.HasMinY = true
	opts.MinY = -0.1
	opts.HasMaxY = true
	opts.MaxY = 2.0
	opts.YOffset = 0.05

	rep, err := BuildMeshNavMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BuildMeshNavMeshBuilt failed: %v", err)
	}
	if rep.RejectedHeightBand != 4 {
		t.Fatalf("RejectedHeightBand = %d, want 4", rep.RejectedHeightBand)
	}
	if rep.WalkableTriangles != 2 {
		t.Fatalf("WalkableTriangles = %d, want 2", rep.WalkableTriangles)
	}
	part := built.Drawables[0].Parts[0]
	for i, v := range part.Mesh.Positions {
		if math.Abs(float64(v.Y)-0.05) > 1e-5 {
			t.Fatalf("vertex %d Y = %v, want 0.05", i, v.Y)
		}
	}
}

func TestMeshNavMeshGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "nav1.glb")
	out2 := filepath.Join(dir, "nav2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mnvmUnitCubeBuilt(), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshNavMeshOptions()
	opts.YOffset = 0.05
	opts.Color = "#22ccff"
	opts.MaterialName = "walkable_mat"

	rep1, err := BuildMeshNavMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("BuildMeshNavMeshGLB 1 failed: %v", err)
	}
	rep2, err := BuildMeshNavMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("BuildMeshNavMeshGLB 2 failed: %v", err)
	}
	if rep1.WalkableTriangles != 2 || rep2.WalkableTriangles != 2 || rep1.RegionCount != 1 {
		t.Fatalf("unexpected reports: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(b1), len(b2))
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 1 || g.Materials[0].Name != "walkable_mat" {
		t.Fatalf("unexpected materials: %+v", g.Materials)
	}
}

func TestMeshNavMeshInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshNavMeshOptions)
	}{
		{"negative-slope", func(o *MeshNavMeshOptions) { o.MaxSlope = -1 }},
		{"slope-90", func(o *MeshNavMeshOptions) { o.MaxSlope = 90 }},
		{"slope-over-max", func(o *MeshNavMeshOptions) { o.MaxSlope = 89.95 }},
		{"slope-nan", func(o *MeshNavMeshOptions) { o.MaxSlope = math.NaN() }},
		{"negative-agent-height", func(o *MeshNavMeshOptions) { o.AgentHeight = -0.1 }},
		{"negative-min-area", func(o *MeshNavMeshOptions) { o.MinArea = -1 }},
		{"negative-y-offset", func(o *MeshNavMeshOptions) { o.YOffset = -0.01 }},
		{"min-y-gt-max-y", func(o *MeshNavMeshOptions) { o.HasMinY = true; o.MinY = 3; o.HasMaxY = true; o.MaxY = 1 }},
		{"bad-color", func(o *MeshNavMeshOptions) { o.Color = "not-a-color" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshNavMeshOptions()
			tc.mutate(&opts)
			if _, err := BuildMeshNavMeshBuilt(mnvmUnitCubeBuilt(), opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := BuildMeshNavMeshBuilt(nil, DefaultMeshNavMeshOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
}
