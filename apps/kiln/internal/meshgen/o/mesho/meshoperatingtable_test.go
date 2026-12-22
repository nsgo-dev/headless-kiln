package mesho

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

func TestMeshOperatingTableAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"modern", "vintage", "dental", "cyber", "field", "abandoned"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, doc, err := moptBuild(moptOptions{
				preset: preset,
				scale:  1.0,
				lamp:   true,
				tray:   true,
				lit:    true,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("moptBuild(%s): %v", preset, err)
			}
			if doc.Preset != preset || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.2 {
				t.Fatalf("preset %s height unexpectedly low with lamp: boundsMax=%v", preset, doc.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s attribute length mismatch", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s vertex %d non-finite: %+v", preset, p.Material.Name, i, pos)
						}
						if pos.Y < -1e-4 {
							t.Fatalf("preset %s part %s vertex %d below ground: y=%v", preset, p.Material.Name, i, pos.Y)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s normal %d not unit length: len=%v", preset, p.Material.Name, i, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s index %d out of range %d", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshOperatingTableFlagsAndFinishes(t *testing.T) {
	// Toggle lamp and tray off -> fewer vertices and lower height.
	_, fullDoc, err := moptBuild(moptOptions{preset: "modern", scale: 1.0, lamp: true, tray: true, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, bareDoc, err := moptBuild(moptOptions{preset: "modern", scale: 1.0, lamp: false, tray: false, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareDoc.Vertices >= fullDoc.Vertices {
		t.Fatalf("expected bare table verts (%d) < full table verts (%d)", bareDoc.Vertices, fullDoc.Vertices)
	}
	if bareDoc.BoundsMax[1] >= fullDoc.BoundsMax[1] {
		t.Fatalf("expected bare table height (%v) < lamp table height (%v)", bareDoc.BoundsMax[1], fullDoc.BoundsMax[1])
	}

	// Uniform scaling doubles extents while keeping grounded on y=0.
	_, scaledDoc, err := moptBuild(moptOptions{preset: "modern", scale: 2.0, lamp: true, tray: true, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledDoc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled table not grounded: %v", scaledDoc.BoundsMin)
	}
	if math.Abs(scaledDoc.BoundsMax[1]-fullDoc.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", fullDoc.BoundsMax[1]*2.0, scaledDoc.BoundsMax[1])
	}

	// Lit vs unlit lens emissive behavior.
	litBuilt, _, err := moptBuild(moptOptions{preset: "cyber", scale: 1.0, lamp: true, tray: true, lit: true, seed: 3})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := moptBuild(moptOptions{preset: "cyber", scale: 1.0, lamp: true, tray: true, lit: false, seed: 3})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	var litEmissive, unlitEmissive float32
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "operatingtable_lens" {
			litEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "operatingtable_lens" {
			unlitEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if litEmissive <= 0 || unlitEmissive != 0 {
		t.Fatalf("expected lit emissive > 0 (%v) and unlit == 0 (%v)", litEmissive, unlitEmissive)
	}

	// All explicit finishes resolve cleanly.
	for _, fin := range []string{"steel", "clinical", "vintage", "rusted", "cyber"} {
		_, doc, err := moptBuild(moptOptions{preset: "modern", scale: 1.0, lamp: true, tray: true, lit: true, finish: fin, seed: 1})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		if doc.Finish != fin {
			t.Fatalf("expected finish %q, got %q", fin, doc.Finish)
		}
	}
}

func TestMeshOperatingTableDeterminismAndCLI(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "modern_1.glb")
	out2 := filepath.Join(dir, "modern_2.glb")

	runJSON := func(out string) moptTblResult {
		var stdout, stderr bytes.Buffer
		args := []string{
			"gen", "mesh", "operatingtable",
			"-preset", "modern",
			"-finish", "steel",
			"-scale", "1.1",
			"-lamp=true",
			"-tray=true",
			"-lit=true",
			"-seed", "77",
			"-json",
			"-out", out,
		}
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshoperatingtable exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc moptTblResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	doc1 := runJSON(out1)
	doc2 := runJSON(out2)

	if !doc1.OK || doc1.Command != "gen" || doc1.Output != out1 ||
		doc1.Preset != "modern" || doc1.Finish != "steel" || doc1.Vertices <= 0 || doc1.Triangles <= 0 {
		t.Fatalf("unexpected doc1: %+v", doc1)
	}
	if doc1.Vertices != doc2.Vertices || doc1.Triangles != doc2.Triangles || doc1.BoundsMax != doc2.BoundsMax {
		t.Fatalf("non-deterministic reports: %+v vs %+v", doc1, doc2)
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
		t.Fatalf("expected identical deterministic GLB bytes")
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc1.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc1.Submeshes, len(g.Materials))
	}

	// Plain-text run for abandoned preset.
	outAb := filepath.Join(dir, "abandoned.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "operatingtable",
		"-preset", "abandoned",
		"-lit=false",
		"-out", outAb,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshoperatingtable abandoned exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAb) || !strings.Contains(stdout.String(), "preset=abandoned") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshOperatingTableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "operatingtable"},
		{"gen", "mesh", "operatingtable", "extra.glb", "-out", outPath},
		{"gen", "mesh", "operatingtable", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "operatingtable", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "operatingtable", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "operatingtable", "-finish", "gold", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
