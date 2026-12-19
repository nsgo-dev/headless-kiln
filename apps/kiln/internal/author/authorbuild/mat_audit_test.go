package authorbuild

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func maudTestBuildFixtureGLB(t *testing.T) []byte {
	t.Helper()

	makeTri := func(z float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: -0.5, Y: 0, Z: z},
				{X: 0.5, Y: 0, Z: z},
				{X: 0, Y: 1, Z: z},
			},
			Normals: []math3d.Vec3{
				{Z: 1},
				{Z: 1},
				{Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0, Y: 0},
				{X: 1, Y: 0},
				{X: 0.5, Y: 1},
			},
			Indices: []uint32{0, 1, 2},
		}
	}

	// Build a valid base GLB with 5 used drawables, then inject an orphan material
	// and exact material parameters into the JSON chunk so all 7 audit rules trigger.
	nodes := make(map[string]*scene3d.Node)
	drawables := make([]*scenemodel.Drawable, 0, 5)
	names := []string{"part_wood_a", "part_wood_b", "part_midmetal", "part_mirror", "part_blend_ds"}
	for i, name := range names {
		n := scene3d.NewNode(name)
		nodes[name] = n
		drawables = append(drawables, &scenemodel.Drawable{
			Object: name,
			Node:   n,
			Parts: []scenemodel.Part{
				{
					Mesh:       makeTri(float32(i) * 0.2),
					MeshID:     uint32(i + 1),
					MaterialID: uint32(i + 1),
					Material: scenemodel.Material{
						Name:      name + "_mat",
						BaseColor: math3d.Vec4{X: 0.5, Y: 0.4, Z: 0.3, W: 1},
						Metallic:  0.0,
						Roughness: 0.6,
						IOR:       1.5,
						AlphaMode: render3d.AlphaOpaque,
					},
				},
			},
		})
	}

	built := &scenemodel.Built{
		Nodes3D:   sceneformat.Nodes3D{Objects: nodes},
		Drawables: drawables,
		Meshes:    len(drawables),
		Materials: len(drawables),
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}

	c, err := MaudUnpackGLB(glbBytes)
	if err != nil {
		t.Fatalf("maudUnpackGLB fixture: %v", err)
	}

	// Replace materials with 6 explicit test materials:
	// 0: wood_a (clean dielectric)
	// 1: wood_b (duplicate identical to material 0, different name)
	// 2: mid_metal (non-PBR metallic 0.5 + doubleSided OPAQUE)
	// 3: mirror (zero roughness 0.0)
	// 4: fake_blend (BLEND with alpha=1.0 and no baseColorTexture)
	// 5: orphan_unused (never referenced by any primitive)
	mats := []map[string]any{
		{
			"name": "wood_a",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.4, 0.25, 0.15, 1.0},
				"metallicFactor":  0.0,
				"roughnessFactor": 0.7,
			},
		},
		{
			"name": "wood_b_dup",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.4, 0.25, 0.15, 1.0},
				"metallicFactor":  0.0,
				"roughnessFactor": 0.7,
			},
			"alphaMode":   "OPAQUE",
			"doubleSided": false,
		},
		{
			"name":        "mid_metal",
			"doubleSided": true,
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.6, 0.6, 0.65, 1.0},
				"metallicFactor":  0.5,
				"roughnessFactor": 0.35,
			},
		},
		{
			"name": "mirror",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.9, 0.9, 0.9, 1.0},
				"metallicFactor":  1.0,
				"roughnessFactor": 0.0,
			},
		},
		{
			"name":      "fake_blend",
			"alphaMode": "BLEND",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.2, 0.5, 0.8, 1.0},
				"metallicFactor":  0.0,
				"roughnessFactor": 0.5,
			},
		},
		{
			"name": "orphan_unused",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.1, 0.8, 0.2, 1.0},
				"metallicFactor":  0.0,
				"roughnessFactor": 0.8,
			},
		},
	}

	rawMats, err := json.Marshal(mats)
	if err != nil {
		t.Fatalf("marshal fixture materials: %v", err)
	}
	c.Doc["materials"] = rawMats

	// Assign primitive material indices 0..4 explicitly across the 5 meshes.
	meshes, err := maudParseObjectArray(c.Doc, "meshes")
	if err != nil {
		t.Fatalf("parse fixture meshes: %v", err)
	}
	for i, m := range meshes {
		prims, err := maudParseObjectArray(m, "primitives")
		if err != nil {
			t.Fatalf("parse mesh %d primitives: %v", i, err)
		}
		for _, p := range prims {
			rawIdx, _ := json.Marshal(i)
			p["material"] = rawIdx
		}
		m["primitives"], _ = json.Marshal(prims)
	}
	c.Doc["meshes"], _ = json.Marshal(meshes)

	out, err := MaudPackGLB(c)
	if err != nil {
		t.Fatalf("maudPackGLB fixture: %v", err)
	}
	return out
}

func TestMatAuditDetectsAllIssuesAndFixes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dirty.glb")
	if err := os.WriteFile(inPath, maudTestBuildFixtureGLB(t), 0o644); err != nil {
		t.Fatalf("write dirty.glb: %v", err)
	}

	// 1. Audit-only run (with MaxMaterials=4 so excessive-materials also fires).
	rep, err := AuditMaterialsGLB(inPath, "", MatAuditOptions{MaxMaterials: 4})
	if err != nil {
		t.Fatalf("AuditMaterialsGLB audit-only: %v", err)
	}

	if rep.Pass {
		t.Fatalf("expected Pass=false for dirty GLB")
	}
	if rep.MaterialCount != 6 {
		t.Fatalf("MaterialCount = %d, want 6", rep.MaterialCount)
	}
	if rep.UsedCount != 5 || rep.UnusedCount != 1 {
		t.Fatalf("UsedCount=%d UnusedCount=%d, want 5 and 1", rep.UsedCount, rep.UnusedCount)
	}
	if rep.DuplicateGroups != 1 {
		t.Fatalf("DuplicateGroups = %d, want 1", rep.DuplicateGroups)
	}
	if rep.DoubleSidedCount != 1 {
		t.Fatalf("DoubleSidedCount = %d, want 1", rep.DoubleSidedCount)
	}
	if rep.BlendCount != 1 {
		t.Fatalf("BlendCount = %d, want 1", rep.BlendCount)
	}
	if rep.FixedCount != 0 {
		t.Fatalf("FixedCount = %d, want 0", rep.FixedCount)
	}

	gotCodes := make(map[string]int)
	for _, iss := range rep.Issues {
		gotCodes[iss.Code]++
	}
	wantCodes := []string{
		"unused-material",
		"duplicate-material",
		"double-sided-opaque",
		"opaque-blend",
		"non-pbr-metallic",
		"zero-roughness",
		"excessive-materials",
	}
	for _, code := range wantCodes {
		if gotCodes[code] == 0 {
			t.Errorf("expected issue code %q in %+v", code, rep.Issues)
		}
	}

	// 2. Auto-fix run writing to outPath.
	outPath := filepath.Join(dir, "fixed.glb")
	fixOpts := MatAuditOptions{
		MaxMaterials:   4,
		Dedupe:         true,
		PruneUnused:    true,
		ClampRoughness: 0.04,
		FixOpaqueBlend: true,
	}
	fixRep, err := AuditMaterialsGLB(inPath, outPath, fixOpts)
	if err != nil {
		t.Fatalf("AuditMaterialsGLB fix: %v", err)
	}

	if fixRep.Output != outPath {
		t.Fatalf("Output = %q, want %q", fixRep.Output, outPath)
	}
	if fixRep.FixedCount != 4 {
		// 1 opaque-blend + 1 clamp-roughness + 1 dedupe + 1 prune-unused = 4
		t.Fatalf("FixedCount = %d, want 4", fixRep.FixedCount)
	}
	if fixRep.MaterialCount != 4 {
		t.Fatalf("post-fix MaterialCount = %d, want 4 (6 - 1 dup - 1 unused)", fixRep.MaterialCount)
	}
	if fixRep.UnusedCount != 0 {
		t.Fatalf("post-fix UnusedCount = %d, want 0", fixRep.UnusedCount)
	}
	if fixRep.DuplicateGroups != 0 {
		t.Fatalf("post-fix DuplicateGroups = %d, want 0", fixRep.DuplicateGroups)
	}
	if fixRep.BlendCount != 0 {
		t.Fatalf("post-fix BlendCount = %d, want 0", fixRep.BlendCount)
	}

	postCodes := make(map[string]int)
	for _, iss := range fixRep.Issues {
		postCodes[iss.Code]++
	}
	for _, resolved := range []string{"unused-material", "duplicate-material", "opaque-blend", "zero-roughness", "excessive-materials"} {
		if postCodes[resolved] != 0 {
			t.Errorf("expected %q to be resolved after fix, got %+v", resolved, fixRep.Issues)
		}
	}
	// non-pbr-metallic and double-sided-opaque remain reported.
	if postCodes["non-pbr-metallic"] != 1 || postCodes["double-sided-opaque"] != 1 {
		t.Errorf("expected non-pbr-metallic and double-sided-opaque to remain, got %+v", postCodes)
	}

	// 3. Reload fixed GLB via gltf.Load and verify valid remapped material indices.
	fixedBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read fixed.glb: %v", err)
	}
	loaded, err := gltf.Load(fixedBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load fixed.glb: %v", err)
	}
	if len(loaded.Materials) != 4 {
		t.Fatalf("reloaded Materials = %d, want 4", len(loaded.Materials))
	}
	// Verify primitive 0 and primitive 1 now both point to material 0 (deduplicated).
	c, err := MaudUnpackGLB(fixedBytes)
	if err != nil {
		t.Fatalf("maudUnpackGLB fixed.glb: %v", err)
	}
	meshes, err := maudParseObjectArray(c.Doc, "meshes")
	if err != nil {
		t.Fatalf("parse fixed meshes: %v", err)
	}
	wantMatIdx := []int{0, 0, 1, 2, 3}
	if len(meshes) != len(wantMatIdx) {
		t.Fatalf("reloaded meshes = %d, want %d", len(meshes), len(wantMatIdx))
	}
	for i, m := range meshes {
		prims, _ := maudParseObjectArray(m, "primitives")
		var gotIdx int
		if err := json.Unmarshal(prims[0]["material"], &gotIdx); err != nil {
			t.Fatalf("mesh %d primitive material: %v", i, err)
		}
		if gotIdx != wantMatIdx[i] {
			t.Errorf("mesh %d primitive material = %d, want %d", i, gotIdx, wantMatIdx[i])
		}
	}

	// 4. Verify byte determinism on second run.
	outPath2 := filepath.Join(dir, "fixed2.glb")
	if _, err := AuditMaterialsGLB(inPath, outPath2, fixOpts); err != nil {
		t.Fatalf("AuditMaterialsGLB second run: %v", err)
	}
	fixedBytes2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read fixed2.glb: %v", err)
	}
	if !bytes.Equal(fixedBytes, fixedBytes2) {
		t.Fatalf("fixed GLB output is not byte-deterministic")
	}
}

func TestMatAuditCleanGLBPasses(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "clean.glb")

	n := scene3d.NewNode("cube")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"cube": n}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "cube",
				Node:   n,
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
							Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
							UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
							Indices:   []uint32{0, 1, 2},
						},
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "clean_matte",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Metallic:  0.0,
							Roughness: 0.6,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB clean: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write clean.glb: %v", err)
	}

	rep, err := AuditMaterialsGLB(inPath, "", MatAuditOptions{})
	if err != nil {
		t.Fatalf("AuditMaterialsGLB clean: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected clean GLB to pass, got issues: %+v", rep.Issues)
	}
	if len(rep.Issues) != 0 {
		t.Fatalf("expected 0 issues, got %d", len(rep.Issues))
	}
	if rep.MaterialCount != 1 || rep.UsedCount != 1 || rep.UnusedCount != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
}
