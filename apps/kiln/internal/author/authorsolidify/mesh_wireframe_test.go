package authorsolidify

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

func mwfrTestCubeBuilt() *scenemodel.Built {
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
	node := scene3d.NewNode("cage")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cage": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cage",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "steel",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.7, W: 1},
							Metallic:  0.8,
							Roughness: 0.3,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mwfrTestFlatQuadBuilt() *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 1},
		{X: 0, Y: 0, Z: 1},
	}
	indices := []uint32{
		0, 2, 1,
		0, 3, 2,
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("panel")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"panel": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "panel",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "plate",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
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

func TestMeshWireframeCubeCreaseFiltering(t *testing.T) {
	// CreaseAngleDeg=0 keeps all 18 unique edges (12 cube edges + 6 face diagonals).
	bAll := mwfrTestCubeBuilt()
	optsAll := DefaultMeshWireframeOptions()
	optsAll.CreaseAngleDeg = 0
	repAll, err := WireframeMeshBuilt(bAll, optsAll)
	if err != nil {
		t.Fatalf("WireframeMeshBuilt(crease=0): %v", err)
	}
	if repAll.PrimitivesProcessed != 1 || repAll.TrianglesBefore != 12 {
		t.Fatalf("unexpected header stats: %+v", repAll)
	}
	if repAll.EdgesTotal != 18 || repAll.EdgesEmitted != 18 {
		t.Fatalf("expected 18/18 edges with crease=0, got %d/%d", repAll.EdgesEmitted, repAll.EdgesTotal)
	}
	if repAll.HubsEmitted != 8 {
		t.Fatalf("expected 8 corner hubs, got %d", repAll.HubsEmitted)
	}
	// Each strut: 4 * sides = 24 tris; each octa hub: 8 tris.
	wantTrisAll := 18*(4*optsAll.Sides) + 8*8
	if repAll.TrianglesAfter != wantTrisAll {
		t.Fatalf("TrianglesAfter=%d, want %d", repAll.TrianglesAfter, wantTrisAll)
	}

	// Verify unit normals and outward bounds expansion.
	part := bAll.Drawables[0].Parts[0]
	if part.Material.Name != "steel" {
		t.Fatalf("expected material preserved, got %q", part.Material.Name)
	}
	if len(part.Mesh.Normals) != len(part.Mesh.Positions) || len(part.Mesh.UVs) != len(part.Mesh.Positions) {
		t.Fatalf("expected matching normals/UVs counts: pos=%d nrm=%d uv=%d",
			len(part.Mesh.Positions), len(part.Mesh.Normals), len(part.Mesh.UVs))
	}
	for i, n := range part.Mesh.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] not unit length: %v (len=%v)", i, n, l)
		}
	}
	hubR := optsAll.Radius * mwfrHubScale
	if math.Abs(repAll.BoundsMin[0]-(-hubR)) > 1e-4 || math.Abs(repAll.BoundsMax[0]-(1+hubR)) > 1e-4 {
		t.Fatalf("unexpected bounds: min=%v max=%v (hubR=%v)", repAll.BoundsMin, repAll.BoundsMax, hubR)
	}

	// CreaseAngleDeg=10 strips the 6 coplanar face diagonals, leaving 12 structural edges.
	bCrease := mwfrTestCubeBuilt()
	optsCrease := DefaultMeshWireframeOptions()
	optsCrease.CreaseAngleDeg = 10
	repCrease, err := WireframeMeshBuilt(bCrease, optsCrease)
	if err != nil {
		t.Fatalf("WireframeMeshBuilt(crease=10): %v", err)
	}
	if repCrease.EdgesTotal != 18 || repCrease.EdgesEmitted != 12 {
		t.Fatalf("expected 12/18 edges with crease=10, got %d/%d", repCrease.EdgesEmitted, repCrease.EdgesTotal)
	}
	if repCrease.HubsEmitted != 8 {
		t.Fatalf("expected 8 corner hubs with crease=10, got %d", repCrease.HubsEmitted)
	}
	wantTrisCrease := 12*(4*optsCrease.Sides) + 8*8
	if repCrease.TrianglesAfter != wantTrisCrease {
		t.Fatalf("TrianglesAfter=%d, want %d", repCrease.TrianglesAfter, wantTrisCrease)
	}
}

func TestMeshWireframeBoundaryOnlyFlatQuad(t *testing.T) {
	b := mwfrTestFlatQuadBuilt()
	opts := DefaultMeshWireframeOptions()
	opts.BoundaryOnly = true
	opts.Sides = 4

	rep, err := WireframeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("WireframeMeshBuilt(boundaryOnly): %v", err)
	}
	if rep.EdgesTotal != 5 || rep.EdgesEmitted != 4 {
		t.Fatalf("expected 4/5 boundary edges on flat quad, got %d/%d", rep.EdgesEmitted, rep.EdgesTotal)
	}
	if rep.HubsEmitted != 4 {
		t.Fatalf("expected 4 corner hubs on flat quad, got %d", rep.HubsEmitted)
	}
	wantTris := 4*(4*4) + 4*8
	if rep.TrianglesAfter != wantTris {
		t.Fatalf("TrianglesAfter=%d, want %d", rep.TrianglesAfter, wantTris)
	}
}

func TestMeshWireframeReplaceFalseAndHubsToggle(t *testing.T) {
	// Replace=false preserves original 12 cube triangles + wireframe struts.
	bOverlay := mwfrTestCubeBuilt()
	optsOverlay := DefaultMeshWireframeOptions()
	optsOverlay.CreaseAngleDeg = 10
	optsOverlay.Replace = false
	optsOverlay.Hubs = true
	repOverlay, err := WireframeMeshBuilt(bOverlay, optsOverlay)
	if err != nil {
		t.Fatalf("WireframeMeshBuilt(replace=false): %v", err)
	}
	if len(bOverlay.Drawables[0].Parts) != 2 {
		t.Fatalf("expected 2 parts when Replace=false, got %d", len(bOverlay.Drawables[0].Parts))
	}
	wantOverlayTris := 12 + 12*(4*optsOverlay.Sides) + 8*8
	if repOverlay.TrianglesAfter != wantOverlayTris {
		t.Fatalf("TrianglesAfter=%d, want %d", repOverlay.TrianglesAfter, wantOverlayTris)
	}

	// Hubs=false emits zero hubs and fewer triangles.
	bNoHubs := mwfrTestCubeBuilt()
	optsNoHubs := DefaultMeshWireframeOptions()
	optsNoHubs.CreaseAngleDeg = 10
	optsNoHubs.Hubs = false
	repNoHubs, err := WireframeMeshBuilt(bNoHubs, optsNoHubs)
	if err != nil {
		t.Fatalf("WireframeMeshBuilt(hubs=false): %v", err)
	}
	if repNoHubs.HubsEmitted != 0 {
		t.Fatalf("expected 0 hubs when Hubs=false, got %d", repNoHubs.HubsEmitted)
	}
	wantNoHubTris := 12 * (4 * optsNoHubs.Sides)
	if repNoHubs.TrianglesAfter != wantNoHubTris {
		t.Fatalf("TrianglesAfter=%d, want %d", repNoHubs.TrianglesAfter, wantNoHubTris)
	}
}

func TestMeshWireframeGLBDeterminismAndInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "wire1.glb")
	out2 := filepath.Join(dir, "wire2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mwfrTestCubeBuilt(), nil)
	if err != nil {
		t.Fatalf("export test cube glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write test cube glb: %v", err)
	}

	opts := DefaultMeshWireframeOptions()
	opts.CreaseAngleDeg = 10
	opts.Sides = 8
	opts.Radius = 0.03

	rep1, err := WireframeMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("WireframeMeshGLB run 1: %v", err)
	}
	rep2, err := WireframeMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("WireframeMeshGLB run 2: %v", err)
	}
	if rep1.EdgesEmitted != 12 || rep2.EdgesEmitted != 12 || rep1.TrianglesAfter != rep2.TrianglesAfter {
		t.Fatalf("mismatch across deterministic runs: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("expected byte-identical GLB outputs across runs")
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Invalid options and error cases.
	if _, err := WireframeMeshBuilt(nil, opts); err == nil {
		t.Fatalf("expected error on nil built scene")
	}
	badOpts := []MeshWireframeOptions{
		{Radius: 0, Sides: 6},
		{Radius: -0.01, Sides: 6},
		{Radius: math.NaN(), Sides: 6},
		{Radius: math.Inf(1), Sides: 6},
		{Radius: 0.02, Sides: 2},
		{Radius: 0.02, Sides: 25},
		{Radius: 0.02, Sides: 6, CreaseAngleDeg: -1},
		{Radius: 0.02, Sides: 6, CreaseAngleDeg: 181},
		{Radius: 0.02, Sides: 6, CreaseAngleDeg: math.NaN()},
	}
	for i, bo := range badOpts {
		if _, err := WireframeMeshBuilt(mwfrTestCubeBuilt(), bo); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, bo)
		}
		if _, err := WireframeMeshGLB(inPath, out1, bo); err == nil {
			t.Fatalf("GLB case %d (%+v): expected error, got nil", i, bo)
		}
	}
	if _, err := WireframeMeshGLB("", out1, opts); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := WireframeMeshGLB(inPath, "", opts); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := WireframeMeshGLB(filepath.Join(dir, "missing.glb"), out1, opts); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
