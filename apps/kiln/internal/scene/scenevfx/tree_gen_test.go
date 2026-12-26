package scenevfx

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestTreeGenPresetsAndDualMaterials(t *testing.T) {
	presets := []struct {
		name      string
		wantLeaf  bool
		minHeight float64
		maxHeight float64
	}{
		{TreePresetOak, true, 5.0, 10.5},
		{TreePresetPine, true, 7.0, 12.0},
		{TreePresetBirch, true, 5.5, 10.5},
		{TreePresetDead, false, 4.5, 9.0},
		{TreePresetBush, true, 1.0, 3.5},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			sc, stats, err := BuildTree(TreeSpec{
				Preset:     tc.name,
				Seed:       DefaultTreeSeed,
				WindColors: true,
			})
			if err != nil {
				t.Fatalf("BuildTree(%s): %v", tc.name, err)
			}
			if stats.Preset != tc.name {
				t.Fatalf("preset = %q, want %q", stats.Preset, tc.name)
			}
			if stats.Branches <= 0 || stats.BarkTriangles <= 0 || stats.BarkVertices <= 0 {
				t.Fatalf("expected bark geometry: %+v", stats)
			}
			if !stats.HasTangents || !stats.HasWindColors {
				t.Fatalf("expected tangents and wind colors: %+v", stats)
			}

			parts := sc.Built.Drawables[0].Parts
			if tc.wantLeaf {
				if len(parts) != 2 {
					t.Fatalf("expected 2 parts (bark + foliage), got %d", len(parts))
				}
				if stats.LeafCards <= 0 || stats.LeafTriangles != 2*stats.LeafCards {
					t.Fatalf("unexpected leaf card counts: cards=%d tris=%d", stats.LeafCards, stats.LeafTriangles)
				}
				if parts[0].Material.DoubleSided {
					t.Fatalf("bark material should be single-sided")
				}
				if !parts[1].Material.DoubleSided {
					t.Fatalf("foliage material should be double-sided")
				}
			} else {
				if len(parts) != 1 {
					t.Fatalf("dead preset expected 1 part (bark only), got %d", len(parts))
				}
				if stats.LeafCards != 0 || stats.LeafTriangles != 0 || stats.LeafVertices != 0 {
					t.Fatalf("dead preset expected 0 leaves: %+v", stats)
				}
			}

			treeH := stats.Bounds.Max[1] - stats.Bounds.Min[1]
			if treeH < tc.minHeight || treeH > tc.maxHeight {
				t.Fatalf("tree height %.2f out of expected range [%.2f, %.2f] (bounds=%+v)",
					treeH, tc.minHeight, tc.maxHeight, stats.Bounds)
			}

			// Verify GLB export succeeds cleanly for every preset.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", tc.name, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestTreeGenCanopyNormalsAndUVs(t *testing.T) {
	sc, stats, err := BuildTree(TreeSpec{
		Preset: TreePresetOak,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}
	if stats.LeafCards == 0 {
		t.Fatalf("expected leaf cards")
	}

	leafMesh := sc.Built.Drawables[0].Parts[1].Mesh
	if len(leafMesh.Positions) != stats.LeafCards*4 {
		t.Fatalf("expected 4 verts per leaf card, got %d vs %d*4", len(leafMesh.Positions), stats.LeafCards)
	}
	if len(leafMesh.Normals) != len(leafMesh.Positions) || len(leafMesh.Tangents) != len(leafMesh.Positions) {
		t.Fatalf("missing foliage normals or tangents")
	}

	// Recompute canopy center used for spherical outward normal transfer.
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	for _, p := range leafMesh.Positions {
		minX, maxX = min(minX, float64(p.X)), max(maxX, float64(p.X))
		minY, maxY = min(minY, float64(p.Y)), max(maxY, float64(p.Y))
		minZ, maxZ = min(minZ, float64(p.Z)), max(maxZ, float64(p.Z))
	}
	cx := 0.5 * (minX + maxX)
	cy := minY + 0.42*(maxY-minY)
	cz := 0.5 * (minZ + maxZ)

	for i, p := range leafMesh.Positions {
		n := leafMesh.Normals[i]
		nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(nLen-1.0) > 1e-3 {
			t.Fatalf("leaf normal %d not unit length: %.6f", i, nLen)
		}
		dx, dy, dz := float64(p.X)-cx, float64(p.Y)-cy, float64(p.Z)-cz
		dLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if dLen > 1e-4 {
			dot := (float64(n.X)*dx + float64(n.Y)*dy + float64(n.Z)*dz) / dLen
			if dot < 0.99 {
				t.Fatalf("leaf vertex %d normal does not point outward from canopy center: dot=%.4f", i, dot)
			}
		}
		uv := leafMesh.UVs[i]
		if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
			t.Fatalf("leaf UV %d out of [0,1]^2: %+v", i, uv)
		}
	}
}

func TestTreeGenWindVertexColors(t *testing.T) {
	sc, _, err := BuildTree(TreeSpec{
		Preset:     TreePresetOak,
		Seed:       42,
		WindColors: true,
	})
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}

	barkPart := sc.Built.Drawables[0].Parts[0]
	leafPart := sc.Built.Drawables[0].Parts[1]

	if len(barkPart.VertexColors) != len(barkPart.Mesh.Positions) || len(barkPart.Mesh.LinearColors) != len(barkPart.Mesh.Positions) {
		t.Fatalf("bark missing COLOR_0")
	}
	if len(leafPart.VertexColors) != len(leafPart.Mesh.Positions) || len(leafPart.Mesh.LinearColors) != len(leafPart.Mesh.Positions) {
		t.Fatalf("foliage missing COLOR_0")
	}

	var hasTrunkBaseZeroR, hasHighR, hasZeroG, hasHighG bool
	for i, c := range barkPart.VertexColors {
		if c.X < -1e-5 || c.X > 1+1e-5 || c.Y < -1e-5 || c.Y > 1+1e-5 || c.Z < -1e-5 || c.Z > 1+1e-5 || math.Abs(float64(c.W)-1.0) > 1e-5 {
			t.Fatalf("bark vertex color %d out of range: %+v", i, c)
		}
		if c.X < 0.02 {
			hasTrunkBaseZeroR = true
		}
		if c.X > 0.75 {
			hasHighR = true
		}
		if c.Y == 0 {
			hasZeroG = true
		}
		if c.Y > 0.5 {
			hasHighG = true
		}
	}
	if !hasTrunkBaseZeroR || !hasHighR || !hasZeroG || !hasHighG {
		t.Fatalf("expected full wind weight range on bark: zeroR=%v highR=%v zeroG=%v highG=%v",
			hasTrunkBaseZeroR, hasHighR, hasZeroG, hasHighG)
	}

	// Verify per-cluster flutter phase (B channel) is uniform within each 8-vert cluster and varies across clusters.
	distinctPhases := map[int]bool{}
	for i, c := range leafPart.VertexColors {
		if c.X < -1e-5 || c.X > 1+1e-5 || c.Y < -1e-5 || c.Y > 1+1e-5 || c.Z < -1e-5 || c.Z > 1+1e-5 || math.Abs(float64(c.W)-1.0) > 1e-5 {
			t.Fatalf("leaf vertex color %d out of range: %+v", i, c)
		}
		distinctPhases[int(math.Round(float64(c.Z)*1000))] = true
	}
	if len(distinctPhases) < 5 {
		t.Fatalf("expected varied flutter phases across leaf clusters, got %d distinct values", len(distinctPhases))
	}
	// Each crossed pair cluster has 8 vertices sharing the same phase.
	for base := 0; base+7 < len(leafPart.VertexColors); base += 8 {
		p0 := leafPart.VertexColors[base].Z
		for k := 1; k < 8; k++ {
			if leafPart.VertexColors[base+k].Z != p0 {
				t.Fatalf("cluster starting at vert %d has mismatched flutter phase at +%d: %v vs %v",
					base, k, leafPart.VertexColors[base+k].Z, p0)
			}
		}
	}
}

func TestTreeGenDeterminismAndSeedVariation(t *testing.T) {
	specA := TreeSpec{Preset: TreePresetPine, Seed: 123, Height: 8}
	scA1, statsA1, err := BuildTree(specA)
	if err != nil {
		t.Fatalf("BuildTree A1: %v", err)
	}
	scA2, statsA2, err := BuildTree(specA)
	if err != nil {
		t.Fatalf("BuildTree A2: %v", err)
	}
	if statsA1 != statsA2 {
		t.Fatalf("non-deterministic stats: %+v vs %+v", statsA1, statsA2)
	}
	glbA1, _, err := sceneexportglb.ExportGLB(scA1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A1: %v", err)
	}
	glbA2, _, err := sceneexportglb.ExportGLB(scA2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A2: %v", err)
	}
	if !bytes.Equal(glbA1, glbA2) {
		t.Fatalf("expected byte-identical GLB for identical seed")
	}

	scB, _, err := BuildTree(TreeSpec{Preset: TreePresetPine, Seed: 456, Height: 8})
	if err != nil {
		t.Fatalf("BuildTree B: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if bytes.Equal(glbA1, glbB) {
		t.Fatalf("expected different seeds to produce distinct GLB geometry")
	}
}

func TestTreeGenOverridesAndValidation(t *testing.T) {
	zero := 0.0
	sc, stats, err := BuildTree(TreeSpec{
		Preset:      TreePresetOak,
		Seed:        99,
		Height:      5.0,
		TrunkRadius: 0.25,
		Levels:      2,
		Branches:    5,
		Gnarl:       &zero,
		LeafDensity: &zero,
		BarkColor:   "#332211",
		LeafColor:   "#115522",
	})
	if err != nil {
		t.Fatalf("BuildTree with overrides: %v", err)
	}
	if stats.LeafCards != 0 || len(sc.Built.Drawables[0].Parts) != 1 {
		t.Fatalf("leaf-density 0 should strip all leaves: stats=%+v parts=%d", stats, len(sc.Built.Drawables[0].Parts))
	}
	if stats.Levels != 2 {
		t.Fatalf("expected levels=2, got %d", stats.Levels)
	}

	neg := -1.0
	badCases := []TreeSpec{
		{Preset: "palm"},
		{Preset: TreePresetOak, Height: -3},
		{Preset: TreePresetOak, TrunkRadius: -0.1},
		{Preset: TreePresetOak, Levels: 5},
		{Preset: TreePresetOak, Branches: -1},
		{Preset: TreePresetOak, Gnarl: &neg},
		{Preset: TreePresetOak, LeafDensity: &neg},
		{Preset: TreePresetOak, LeafSize: -0.5},
		{Preset: TreePresetOak, BarkColor: "not-a-color"},
		{Preset: TreePresetOak, LeafColor: "#123"},
	}
	for i, bad := range badCases {
		if _, _, err := BuildTree(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
