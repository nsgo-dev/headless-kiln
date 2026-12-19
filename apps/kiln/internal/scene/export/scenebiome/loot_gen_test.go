package scenebiome

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildLootAllTypesAndGLBRoundTrip(t *testing.T) {
	types := LootTypes()
	if len(types) != 8 {
		t.Fatalf("LootTypes() count = %d, want 8", len(types))
	}

	for _, lt := range types {
		t.Run(lt, func(t *testing.T) {
			sc, stats, err := BuildLoot(LootSpec{
				Type:  lt,
				State: LootStateOpen,
				Tier:  LootTierRare,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildLoot(%s): %v", lt, err)
			}
			if stats.Type != lt || stats.State != LootStateOpen || stats.Tier != LootTierRare {
				t.Errorf("unexpected stats header: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Errorf("empty geometry: verts=%d tris=%d", stats.Vertices, stats.Triangles)
			}
			if !stats.HasTangents {
				t.Errorf("expected tangents for %s", lt)
			}
			if len(stats.Materials) == 0 {
				t.Errorf("expected materials for %s", lt)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("expected Y=0 ground alignment for %s, got minY=%.6f", lt, stats.Bounds.Min[1])
			}
			for axis := range 3 {
				if stats.Bounds.Max[axis] <= stats.Bounds.Min[axis] {
					t.Errorf("degenerate bounds on axis %d: %+v", axis, stats.Bounds)
				}
			}

			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", lt, err)
			}
			if report.Meshes == 0 || len(glb) == 0 {
				t.Fatalf("empty GLB export for %s", lt)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", lt, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Nodes) == 0 {
				t.Errorf("loaded glTF for %s has no meshes/nodes", lt)
			}
		})
	}
}

func TestBuildLootStatesDistinctGeometry(t *testing.T) {
	states := LootStates()
	if len(states) != 3 {
		t.Fatalf("LootStates() count = %d, want 3", len(states))
	}

	var glbs [][]byte
	var tris []int
	for _, st := range states {
		sc, stats, err := BuildLoot(LootSpec{
			Type:  LootTypeTreasureChest,
			State: st,
			Tier:  LootTierEpic,
			Seed:  11,
		})
		if err != nil {
			t.Fatalf("BuildLoot(state=%s): %v", st, err)
		}
		if stats.State != st {
			t.Errorf("stats.State = %q, want %q", stats.State, st)
		}
		if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
			t.Errorf("state %s not Y=0 grounded: minY=%v", st, stats.Bounds.Min[1])
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(state=%s): %v", st, err)
		}
		glbs = append(glbs, glb)
		tris = append(tris, stats.Triangles)
	}

	for i := 0; i < len(states); i++ {
		for j := i + 1; j < len(states); j++ {
			if bytes.Equal(glbs[i], glbs[j]) {
				t.Errorf("treasure-chest states %s and %s produced identical GLBs", states[i], states[j])
			}
			if tris[i] == tris[j] {
				t.Errorf("treasure-chest states %s and %s have identical triangle count %d", states[i], states[j], tris[i])
			}
		}
	}

	// Open chest with coin mound should have more triangles than looted or closed chest.
	if tris[1] <= tris[0] || tris[1] <= tris[2] {
		t.Errorf("expected open chest (%d tris) to exceed closed (%d) and looted (%d)", tris[1], tris[0], tris[2])
	}
}

func TestBuildLootAllTiers(t *testing.T) {
	tiers := LootTiers()
	if len(tiers) != 4 {
		t.Fatalf("LootTiers() count = %d, want 4", len(tiers))
	}

	var glbs [][]byte
	for _, tier := range tiers {
		sc, stats, err := BuildLoot(LootSpec{
			Type:  LootTypeTreasureChest,
			State: LootStateOpen,
			Tier:  tier,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildLoot(tier=%s): %v", tier, err)
		}
		if stats.Tier != tier {
			t.Errorf("stats.Tier = %q, want %q", stats.Tier, tier)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(tier=%s): %v", tier, err)
		}
		glbs = append(glbs, glb)
	}

	for i := 0; i < len(glbs); i++ {
		for j := i + 1; j < len(glbs); j++ {
			if bytes.Equal(glbs[i], glbs[j]) {
				t.Errorf("tiers %s and %s produced identical GLBs", tiers[i], tiers[j])
			}
		}
	}
}

func TestBuildLootDeterminismAndSceneDoc(t *testing.T) {
	spec := LootSpec{
		Type:   LootTypeTreasureVault,
		State:  LootStateOpen,
		Tier:   LootTierLegendary,
		Width:  6.0,
		Depth:  4.8,
		Height: 2.8,
		Seed:   42,
	}
	scA, stA, err := BuildLoot(spec)
	if err != nil {
		t.Fatalf("BuildLoot A: %v", err)
	}
	scB, stB, err := BuildLoot(spec)
	if err != nil {
		t.Fatalf("BuildLoot B: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("loot GLB export is not deterministic")
	}
	if stA.Vertices != stB.Vertices || stA.Triangles != stB.Triangles || stA.Bounds != stB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", stA, stB)
	}

	doc, encoded, err := BuildLootSceneDoc(stA, "vault.glb")
	if err != nil {
		t.Fatalf("BuildLootSceneDoc: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
	if len(encoded) == 0 {
		t.Fatalf("encoded scene YAML is empty")
	}
	decoded, err := sceneformat.Parse(encoded)
	if err != nil {
		t.Fatalf("sceneformat.Parse: %v", err)
	}
	if err := sceneformat.Validate(decoded); err != nil {
		t.Fatalf("sceneformat.Validate(decoded): %v", err)
	}
}

func TestBuildLootValidationErrors(t *testing.T) {
	cases := []LootSpec{
		{Type: "unknown-loot"},
		{Type: LootTypeTreasureChest, State: "unknown-state"},
		{Type: LootTypeTreasureChest, Tier: "unknown-tier"},
		{Type: LootTypeTreasureChest, Width: -1.0},
		{Type: LootTypeTreasureChest, Depth: math.NaN()},
		{Type: LootTypeTreasureChest, Height: math.Inf(1)},
	}
	for i, tc := range cases {
		if _, _, err := BuildLoot(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
