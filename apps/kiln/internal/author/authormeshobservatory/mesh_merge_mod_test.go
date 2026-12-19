package authormeshobservatory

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

func mmrgModTestBoxBuilt(name string, minX, minY, minZ, maxX, maxY, maxZ float32, mat scenemodel.Material) *scenemodel.Built {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: minY, Z: minZ},
			{X: maxX, Y: minY, Z: minZ},
			{X: maxX, Y: maxY, Z: minZ},
			{X: minX, Y: maxY, Z: minZ},
			{X: minX, Y: minY, Z: maxZ},
			{X: maxX, Y: minY, Z: maxZ},
			{X: maxX, Y: maxY, Z: maxZ},
			{X: minX, Y: maxY, Z: maxZ},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		Indices: []uint32{
			0, 1, 2, 0, 2, 3,
			4, 6, 5, 4, 7, 6,
		},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	node.SetParent(root, false)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   mat,
				Mesh:       m,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mmrgModWriteBuiltGLB(t *testing.T, path string, b *scenemodel.Built) {
	t.Helper()
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export test GLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestMeshMergeModIdenticalMaterialBatches(t *testing.T) {
	mat := scenemodel.Material{
		Name:      "stone",
		BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.58, W: 1},
		Roughness: 0.75,
	}
	a := mmrgModTestBoxBuilt("a", 0, 0, 0, 1, 1, 1, mat)
	b := mmrgModTestBoxBuilt("b", 2, 0, 0, 3, 1, 1, mat)

	merged, rep, err := MergeMeshesBuilt([]*scenemodel.Built{a, b}, DefaultMeshMergeModOptions())
	if err != nil {
		t.Fatalf("MergeMeshesBuilt: %v", err)
	}
	if rep.InputFiles != 2 || rep.InputSubmeshes != 2 || rep.OutputSubmeshes != 1 || rep.DrawCallsSaved != 1 {
		t.Fatalf("unexpected submesh counts: %+v", rep)
	}
	if rep.TotalTriangles != 8 || rep.TotalVertices != 16 || !rep.BatchByMaterial {
		t.Fatalf("unexpected geometry totals: %+v", rep)
	}
	if len(merged.Drawables) != 1 || len(merged.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 merged part, got %d drawables", len(merged.Drawables))
	}
	if merged.Drawables[0].Parts[0].Material.Name != "stone" {
		t.Fatalf("expected material stone, got %q", merged.Drawables[0].Parts[0].Material.Name)
	}
}

func TestMeshMergeModDistinctMaterialsPreserved(t *testing.T) {
	matA := scenemodel.Material{
		Name:      "brick",
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.1, W: 1},
		Roughness: 0.8,
	}
	matB := scenemodel.Material{
		Name:      "brass",
		BaseColor: math3d.Vec4{X: 0.9, Y: 0.75, Z: 0.25, W: 1},
		Metallic:  0.9,
		Roughness: 0.25,
	}
	a := mmrgModTestBoxBuilt("a", 0, 0, 0, 1, 1, 1, matA)
	b := mmrgModTestBoxBuilt("b", 2, 0, 0, 3, 1, 1, matB)

	merged, rep, err := MergeMeshesBuilt([]*scenemodel.Built{a, b}, DefaultMeshMergeModOptions())
	if err != nil {
		t.Fatalf("MergeMeshesBuilt: %v", err)
	}
	if rep.OutputSubmeshes != 2 || rep.DrawCallsSaved != 0 {
		t.Fatalf("expected 2 distinct submeshes, got %+v", rep)
	}
	parts := merged.Drawables[0].Parts
	if len(parts) != 2 || parts[0].Material.Name != "brick" || parts[1].Material.Name != "brass" {
		t.Fatalf("materials not preserved: %q, %q", parts[0].Material.Name, parts[1].Material.Name)
	}
}

func TestMeshMergeModBatchByMaterialFalse(t *testing.T) {
	mat := scenemodel.Material{
		Name:      "oak",
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.35, Z: 0.2, W: 1},
		Roughness: 0.7,
	}
	a := mmrgModTestBoxBuilt("a", 0, 0, 0, 1, 1, 1, mat)
	b := mmrgModTestBoxBuilt("b", 2, 0, 0, 3, 1, 1, mat)

	opts := DefaultMeshMergeModOptions()
	opts.BatchByMaterial = false
	_, rep, err := MergeMeshesBuilt([]*scenemodel.Built{a, b}, opts)
	if err != nil {
		t.Fatalf("MergeMeshesBuilt: %v", err)
	}
	if rep.InputSubmeshes != 2 || rep.OutputSubmeshes != 2 || rep.DrawCallsSaved != 0 || rep.BatchByMaterial {
		t.Fatalf("expected separate submeshes when BatchByMaterial=false, got %+v", rep)
	}
}

func TestMeshMergeModSpacingAndRecenter(t *testing.T) {
	mat := scenemodel.Material{
		Name:      "clay",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.4, W: 1},
		Roughness: 0.6,
	}
	// Both boxes initially overlap in X [0, 1] and float at Y [2, 3], Z [4, 6].
	a := mmrgModTestBoxBuilt("a", 0, 2, 4, 1, 3, 6, mat)
	b := mmrgModTestBoxBuilt("b", 0, 2, 4, 1, 3, 6, mat)

	// Spacing = 0.5 separates box A [0, 1] and box B [1.5, 2.5].
	opts := DefaultMeshMergeModOptions()
	opts.BatchByMaterial = false
	opts.Spacing = 0.5
	merged, rep, err := MergeMeshesBuilt([]*scenemodel.Built{a, b}, opts)
	if err != nil {
		t.Fatalf("MergeMeshesBuilt spacing: %v", err)
	}
	if math.Abs(rep.BoundsMin[0]-0.0) > 1e-5 || math.Abs(rep.BoundsMax[0]-2.5) > 1e-5 {
		t.Fatalf("expected X bounds [0, 2.5], got [%v, %v]", rep.BoundsMin[0], rep.BoundsMax[0])
	}
	// Verify submeshes do not overlap in X.
	maxXA := float32(-math.MaxFloat32)
	for _, p := range merged.Drawables[0].Parts[0].Mesh.Positions {
		if p.X > maxXA {
			maxXA = p.X
		}
	}
	minXB := float32(math.MaxFloat32)
	for _, p := range merged.Drawables[0].Parts[1].Mesh.Positions {
		if p.X < minXB {
			minXB = p.X
		}
	}
	if minXB-maxXA < 0.49 {
		t.Fatalf("expected horizontal gap ~0.5, got maxXA=%v minXB=%v", maxXA, minXB)
	}

	// Recenter=true places Y-min at 0 and X/Z centers at 0.
	opts.Recenter = true
	_, repRec, err := MergeMeshesBuilt([]*scenemodel.Built{a, b}, opts)
	if err != nil {
		t.Fatalf("MergeMeshesBuilt recenter: %v", err)
	}
	cx := (repRec.BoundsMin[0] + repRec.BoundsMax[0]) * 0.5
	cz := (repRec.BoundsMin[2] + repRec.BoundsMax[2]) * 0.5
	if math.Abs(cx) > 1e-5 || math.Abs(cz) > 1e-5 || math.Abs(repRec.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected recentered bounds (cx=0, cz=0, ymin=0), got min=%v max=%v", repRec.BoundsMin, repRec.BoundsMax)
	}
}

func TestMeshMergeModDeduplicateVerticesAndRecomputeNormals(t *testing.T) {
	mat := scenemodel.Material{Name: "iron", BaseColor: math3d.Vec4{X: 0.4, Y: 0.4, Z: 0.45, W: 1}, Roughness: 0.5}
	// Two identical overlapping boxes share all 8 vertices with identical normals & UVs.
	a := mmrgModTestBoxBuilt("a", 0, 0, 0, 1, 1, 1, mat)
	b := mmrgModTestBoxBuilt("b", 0, 0, 0, 1, 1, 1, mat)

	opts := DefaultMeshMergeModOptions()
	opts.DeduplicateVertices = true
	opts.RecomputeNormals = true
	merged, rep, err := MergeMeshesBuilt([]*scenemodel.Built{a, b}, opts)
	if err != nil {
		t.Fatalf("MergeMeshesBuilt dedup+normals: %v", err)
	}
	if rep.TotalVertices != 8 {
		t.Fatalf("expected 16 duplicate vertices welded to 8, got %d", rep.TotalVertices)
	}
	normals := merged.Drawables[0].Parts[0].Mesh.Normals
	if len(normals) != 8 {
		t.Fatalf("expected 8 recomputed normals, got %d", len(normals))
	}
	for i, n := range normals {
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal %d not unit length: %v (len=%v)", i, n, l)
		}
	}
}

func TestMeshMergeModGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	mat := scenemodel.Material{
		Name:      "plaster",
		BaseColor: math3d.Vec4{X: 0.9, Y: 0.88, Z: 0.82, W: 1},
		Roughness: 0.85,
	}
	inA := filepath.Join(dir, "a.glb")
	inB := filepath.Join(dir, "b.glb")
	out1 := filepath.Join(dir, "merged1.glb")
	out2 := filepath.Join(dir, "merged2.glb")

	mmrgModWriteBuiltGLB(t, inA, mmrgModTestBoxBuilt("a", 0, 0, 0, 1, 1, 1, mat))
	mmrgModWriteBuiltGLB(t, inB, mmrgModTestBoxBuilt("b", 0, 0, 0, 1, 2, 1, mat))

	opts := DefaultMeshMergeModOptions()
	opts.Spacing = 0.25
	opts.Recenter = true

	rep1, err := MergeMeshesGLB([]string{inA, inB}, out1, opts)
	if err != nil {
		t.Fatalf("MergeMeshesGLB run 1: %v", err)
	}
	rep2, err := MergeMeshesGLB([]string{inA, inB}, out2, opts)
	if err != nil {
		t.Fatalf("MergeMeshesGLB run 2: %v", err)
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
		t.Fatalf("MergeMeshesGLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.OutputSubmeshes != 1 || rep1.DrawCallsSaved != 1 || rep1.TotalTriangles != 8 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep2.TotalTriangles != rep1.TotalTriangles || rep2.TotalVertices != rep1.TotalVertices {
		t.Fatalf("reports differ across runs: %+v vs %+v", rep1, rep2)
	}

	// Verify GLB round-trips cleanly.
	loaded, err := mmrgModLoadGLB(out1)
	if err != nil {
		t.Fatalf("reload merged GLB: %v", err)
	}
	if len(loaded.Drawables) == 0 || len(loaded.Drawables[0].Parts) != 1 {
		t.Fatalf("reloaded GLB unexpected drawables/parts: %d", len(loaded.Drawables))
	}
}

func TestMeshMergeModInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	mat := scenemodel.Material{Name: "m", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
	a := mmrgModTestBoxBuilt("a", 0, 0, 0, 1, 1, 1, mat)

	if _, _, err := MergeMeshesBuilt(nil, DefaultMeshMergeModOptions()); err == nil {
		t.Fatal("expected error for 0 inputs in MergeMeshesBuilt")
	}
	if _, err := MergeMeshesGLB(nil, filepath.Join(dir, "out.glb"), DefaultMeshMergeModOptions()); err == nil {
		t.Fatal("expected error for 0 inputs in MergeMeshesGLB")
	}
	if _, err := MergeMeshesGLB([]string{"a.glb"}, "", DefaultMeshMergeModOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
	badSpacing := DefaultMeshMergeModOptions()
	badSpacing.Spacing = -0.1
	if _, _, err := MergeMeshesBuilt([]*scenemodel.Built{a}, badSpacing); err == nil {
		t.Fatal("expected error for negative spacing")
	}
	badSpacing.Spacing = math.NaN()
	if _, _, err := MergeMeshesBuilt([]*scenemodel.Built{a}, badSpacing); err == nil {
		t.Fatal("expected error for NaN spacing")
	}
	badEps := DefaultMeshMergeModOptions()
	badEps.WeldEpsilon = -1e-4
	if _, _, err := MergeMeshesBuilt([]*scenemodel.Built{a}, badEps); err == nil {
		t.Fatal("expected error for negative weld epsilon")
	}
}
