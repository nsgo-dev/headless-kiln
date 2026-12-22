package meshda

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

func TestMeshDaggerAllPresets(t *testing.T) {
	presets := []string{"rondel", "stiletto", "kris", "kukri", "kunai", "ritual"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mdgrOptions{
				Preset: preset,
				Finish: "steel",
				Scale:  1.0,
				Count:  1,
				Sheath: false,
				Stand:  false,
				Seed:   42,
			}
			built, rep, err := mdgrBuildScene(opts)
			if err != nil {
				t.Fatalf("mdgrBuildScene(%s) error: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("preset %s: unexpected counts verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s: expected grounded minY=0, got %v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("preset %s: degenerate bounds min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			// Validate every submesh's vertices, normals, UVs, and triangle indices.
			if len(built.Drawables) != 1 {
				t.Fatalf("preset %s: expected 1 drawable, got %d", preset, len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %s: invalid mesh sizes pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset %s part %s: mismatched attribute lengths", preset, part.Material.Name)
				}
				for i, p := range m.Positions {
					if !mdgrFinite32(p.X) || !mdgrFinite32(p.Y) || !mdgrFinite32(p.Z) {
						t.Fatalf("preset %s part %s: non-finite position at %d: %v", preset, part.Material.Name, i, p)
					}
					n := m.Normals[i]
					if !mdgrFinite32(n.X) || !mdgrFinite32(n.Y) || !mdgrFinite32(n.Z) {
						t.Fatalf("preset %s part %s: non-finite normal at %d: %v", preset, part.Material.Name, i, n)
					}
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("preset %s part %s: non-unit normal at %d (len=%v)", preset, part.Material.Name, i, nLen)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("preset %s part %s: index %d out of range (%d >= %d)", preset, part.Material.Name, i, idx, len(m.Positions))
					}
				}
			}

			if preset == "ritual" {
				foundAccent := false
				for _, name := range rep.Materials {
					if name == "dagger_accent" {
						foundAccent = true
					}
				}
				if !foundAccent {
					t.Fatalf("ritual preset should include dagger_accent material slot, got %v", rep.Materials)
				}
			}
		})
	}
}

func TestMeshDaggerFlagsAndFinishes(t *testing.T) {
	baseOpts := mdgrOptions{
		Preset: "kunai",
		Finish: "steel",
		Scale:  1.0,
		Count:  1,
		Seed:   7,
	}
	_, baseRep, err := mdgrBuildScene(baseOpts)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Count = 3 should triple geometry and widen Z span.
	fanOpts := baseOpts
	fanOpts.Count = 3
	_, fanRep, err := mdgrBuildScene(fanOpts)
	if err != nil {
		t.Fatalf("fan build: %v", err)
	}
	if fanRep.Triangles != baseRep.Triangles*3 {
		t.Fatalf("count=3 triangles=%d, want %d", fanRep.Triangles, baseRep.Triangles*3)
	}
	baseSpanZ := baseRep.BoundsMax[2] - baseRep.BoundsMin[2]
	fanSpanZ := fanRep.BoundsMax[2] - fanRep.BoundsMin[2]
	if fanSpanZ <= baseSpanZ {
		t.Fatalf("count=3 Z span (%v) should exceed count=1 (%v)", fanSpanZ, baseSpanZ)
	}

	// Sheath should add dagger_scabbard and increase triangles.
	sheathOpts := baseOpts
	sheathOpts.Sheath = true
	_, sheathRep, err := mdgrBuildScene(sheathOpts)
	if err != nil {
		t.Fatalf("sheath build: %v", err)
	}
	if sheathRep.Triangles <= baseRep.Triangles {
		t.Fatalf("sheath should add triangles: got %d vs base %d", sheathRep.Triangles, baseRep.Triangles)
	}
	hasScabbard := false
	for _, m := range sheathRep.Materials {
		if m == "dagger_scabbard" {
			hasScabbard = true
		}
	}
	if !hasScabbard {
		t.Fatalf("sheath should add dagger_scabbard material, got %v", sheathRep.Materials)
	}

	// Stand should elevate height and stay grounded at y=0.
	standOpts := baseOpts
	standOpts.Stand = true
	_, standRep, err := mdgrBuildScene(standOpts)
	if err != nil {
		t.Fatalf("stand build: %v", err)
	}
	if math.Abs(standRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("stand should be grounded at y=0, got %v", standRep.BoundsMin[1])
	}
	if standRep.BoundsMax[1] <= baseRep.BoundsMax[1] {
		t.Fatalf("stand should increase height: got %v vs base %v", standRep.BoundsMax[1], baseRep.BoundsMax[1])
	}

	// Scale = 2.0 should double bounding box dimensions.
	scaledOpts := baseOpts
	scaledOpts.Scale = 2.0
	_, scaledRep, err := mdgrBuildScene(scaledOpts)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	baseLenX := baseRep.BoundsMax[0] - baseRep.BoundsMin[0]
	scaledLenX := scaledRep.BoundsMax[0] - scaledRep.BoundsMin[0]
	if math.Abs(scaledLenX-baseLenX*2.0) > 1e-4 {
		t.Fatalf("scale=2.0 length X=%v, want %v", scaledLenX, baseLenX*2.0)
	}

	// All finishes should build cleanly with distinct blade material colors.
	finishes := []string{"steel", "obsidian", "silver", "gilded", "arcane"}
	seenBlade := make(map[[3]float32]string)
	for _, fin := range finishes {
		opts := baseOpts
		opts.Preset = "ritual"
		opts.Finish = fin
		built, _, err := mdgrBuildScene(opts)
		if err != nil {
			t.Fatalf("finish %s build: %v", fin, err)
		}
		bc := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]float32{bc.X, bc.Y, bc.Z}
		if prev, dup := seenBlade[key]; dup {
			t.Fatalf("finish %s shares identical blade base color with %s", fin, prev)
		}
		seenBlade[key] = fin
	}
}

func TestMeshDaggerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mdgrOptions{
		Preset: "kris",
		Finish: "arcane",
		Scale:  1.25,
		Count:  2,
		Sheath: true,
		Stand:  true,
		Seed:   99,
	}
	if _, err := mdgrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdgrWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic GLB bytes for identical options and seed")
	}
}

func TestMeshDaggerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRitual := filepath.Join(dir, "ritual.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dagger",
		"-preset", "ritual",
		"-finish", "arcane",
		"-scale", "1.5",
		"-sheath",
		"-stand",
		"-count", "1",
		"-seed", "17",
		"-json",
		"-out", outRitual,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdagger ritual exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdgrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRitual ||
		doc.Preset != "ritual" || doc.Finish != "arcane" || !doc.Sheath || !doc.Stand ||
		doc.Count != 1 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outRitual)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for kunai throwing set.
	outKunai := filepath.Join(dir, "kunai.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "dagger",
		"-preset", "kunai",
		"-finish", "obsidian",
		"-count", "3",
		"-out", outKunai,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdagger kunai exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outKunai) ||
		!strings.Contains(stdout.String(), "preset=kunai") ||
		!strings.Contains(stdout.String(), "count=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDaggerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dagger"},
		{"gen", "mesh", "dagger", "extra.glb", "-out", outPath},
		{"gen", "mesh", "dagger", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "dagger", "-finish", "bronze", "-out", outPath},
		{"gen", "mesh", "dagger", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "dagger", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "dagger", "-count", "0", "-out", outPath},
		{"gen", "mesh", "dagger", "-count", "4", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mdgrFinite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
