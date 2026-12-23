package meshlo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshLootBoxAllPresetsAndValidity(t *testing.T) {
	presets := []string{"scifi", "airdrop", "weaponcase", "legendary", "cyber", "open"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mltbBuild(mltbOptions{
				Preset: preset,
				Rarity: "epic",
				Scale:  1.0,
				Open:   false,
				Beacon: false,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mltbBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty mesh: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("preset %s expected >= 5 material submeshes, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.2 {
				t.Fatalf("preset %s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
			}
			if preset == "open" && !rep.Open {
				t.Fatalf("preset open should report Open=true")
			}

			// Verify all vertices, normals, UVs, and indices in every drawable part.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %s invalid counts: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset %s part %s attribute mismatch", preset, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("preset %s part %s non-finite position at %d: %v", preset, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("preset %s part %s non-unit normal at %d: len=%v", preset, part.Material.Name, i, l)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("preset %s part %s index[%d]=%d >= %d", preset, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshLootBoxFlagsAndRarities(t *testing.T) {
	// Test all rarities produce distinct emissive colors.
	rarities := []string{"common", "rare", "epic", "legendary", "mythic"}
	seenColors := make(map[[3]float32]string)
	for _, r := range rarities {
		built, rep, err := mltbBuild(mltbOptions{Preset: "scifi", Rarity: r, Scale: 1.0, Seed: 1})
		if err != nil {
			t.Fatalf("rarity %s: %v", r, err)
		}
		if rep.Rarity != r {
			t.Fatalf("expected rarity %q, got %q", r, rep.Rarity)
		}
		found := false
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name == "lootbox_emissive_"+r {
				found = true
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenColors[key]; dup {
					t.Fatalf("rarity %s shares emissive color with %s", r, prev)
				}
				seenColors[key] = r
			}
		}
		if !found {
			t.Fatalf("rarity %s missing emissive material", r)
		}
	}

	// Test -open changes height relative to closed.
	_, closedRep, err := mltbBuild(mltbOptions{Preset: "weaponcase", Rarity: "rare", Scale: 1.0, Open: false, Seed: 3})
	if err != nil {
		t.Fatalf("closed weaponcase: %v", err)
	}
	_, openRep, err := mltbBuild(mltbOptions{Preset: "weaponcase", Rarity: "rare", Scale: 1.0, Open: true, Seed: 3})
	if err != nil {
		t.Fatalf("open weaponcase: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.15 {
		t.Fatalf("expected open lid to raise boundsMax Y: closed=%v open=%v", closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}

	// Test -beacon increases height and vertex count.
	_, noBeacon, err := mltbBuild(mltbOptions{Preset: "scifi", Rarity: "legendary", Scale: 1.0, Beacon: false, Seed: 5})
	if err != nil {
		t.Fatalf("no beacon: %v", err)
	}
	_, withBeacon, err := mltbBuild(mltbOptions{Preset: "scifi", Rarity: "legendary", Scale: 1.0, Beacon: true, Seed: 5})
	if err != nil {
		t.Fatalf("with beacon: %v", err)
	}
	if withBeacon.Vertices <= noBeacon.Vertices || withBeacon.BoundsMax[1] <= noBeacon.BoundsMax[1]+0.4 {
		t.Fatalf("expected beacon to add mast geometry: without=(verts=%d maxY=%.3f) with=(verts=%d maxY=%.3f)",
			noBeacon.Vertices, noBeacon.BoundsMax[1], withBeacon.Vertices, withBeacon.BoundsMax[1])
	}

	// Test -scale scales bounds proportionally and stays grounded at y=0.
	_, unitRep, err := mltbBuild(mltbOptions{Preset: "legendary", Rarity: "mythic", Scale: 1.0, Seed: 9})
	if err != nil {
		t.Fatalf("unit scale: %v", err)
	}
	_, scaledRep, err := mltbBuild(mltbOptions{Preset: "legendary", Rarity: "mythic", Scale: 2.5, Seed: 9})
	if err != nil {
		t.Fatalf("scaled: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled model not grounded: minY=%v", scaledRep.BoundsMin[1])
	}
	if math.Abs(scaledRep.BoundsMax[1]-unitRep.BoundsMax[1]*2.5) > 1e-3 {
		t.Fatalf("expected scaled maxY %.4f, got %.4f", unitRep.BoundsMax[1]*2.5, scaledRep.BoundsMax[1])
	}
}

func TestMeshLootBoxDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")
	opts := mltbOptions{
		Preset: "airdrop",
		Rarity: "legendary",
		Scale:  1.25,
		Open:   true,
		Beacon: true,
		Seed:   777,
	}
	if _, err := mltbWriteGLB(out1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := mltbWriteGLB(out2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output for identical options and seed (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshLootBoxCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCyber := filepath.Join(dir, "cyber.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lootbox",
		"-preset", "cyber",
		"-rarity", "mythic",
		"-scale", "1.2",
		"-open", "1",
		"-beacon",
		"-seed", "19",
		"-json",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lootbox cyber exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mltbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCyber ||
		doc.Preset != "cyber" || doc.Rarity != "mythic" || !doc.Open || !doc.Beacon ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCyber)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for open preset.
	outOpen := filepath.Join(dir, "open.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "lootbox",
		"-preset", "open",
		"-rarity", "epic",
		"-o", outOpen,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lootbox open exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOpen) || !strings.Contains(stdout.String(), "preset=open") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLootBoxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lootbox"},
		{"gen", "mesh", "lootbox", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lootbox", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "lootbox", "-rarity", "ultra", "-o", outPath},
		{"gen", "mesh", "lootbox", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "lootbox", "-scale", "-1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
