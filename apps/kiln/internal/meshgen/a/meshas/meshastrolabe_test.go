package meshas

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

func TestMeshAstrolabeAllPresetsAndFinishes(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name      string
		finish    string
		wantGlow  bool
		minSub    int
		minHeight float64
	}{
		{name: "planispheric", finish: "brass", wantGlow: false, minSub: 3, minHeight: 0.25},
		{name: "mariner", finish: "bronze", wantGlow: false, minSub: 3, minHeight: 0.28},
		{name: "spherical", finish: "gold", wantGlow: false, minSub: 4, minHeight: 0.45},
		{name: "arcane", finish: "arcane", wantGlow: true, minSub: 5, minHeight: 0.55},
		{name: "pedestal", finish: "silver", wantGlow: false, minSub: 4, minHeight: 0.45},
		{name: "monument", finish: "bronze", wantGlow: false, minSub: 4, minHeight: 2.00},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "astrolabe",
				"-preset", tc.name,
				"-finish", tc.finish,
				"-rotation", "48.5",
				"-rings", "4",
				"-seed", "77",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mastResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.finish || doc.Glow != tc.wantGlow {
				t.Fatalf("unexpected preset/finish/glow: %+v", doc)
			}
			if doc.Submeshes < tc.minSub || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("expected height >= %.2f, got %.4f", tc.minHeight, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb materials=%d, want %d", len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("expected non-empty meshes in GLB")
			}
		})
	}
}

func TestMeshAstrolabeFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{
		"gen", "mesh", "astrolabe",
		"-preset", "arcane",
		"-finish", "gold",
		"-scale", "1.5",
		"-rotation", "125",
		"-rings", "5",
		"-glow",
		"-seed", "1337",
	}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string(nil), argsBase...), "-out", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=arcane") || !strings.Contains(stdout.String(), "rings=5") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Ring count affects geometry on spherical preset.
	_, rep2, err := mastBuildScene(mastOptions{
		Preset: "spherical", Finish: "brass", Scale: 1, Rotation: 20, Rings: 2, Seed: 7,
	})
	if err != nil {
		t.Fatalf("build 2 rings: %v", err)
	}
	_, rep5, err := mastBuildScene(mastOptions{
		Preset: "spherical", Finish: "brass", Scale: 1, Rotation: 20, Rings: 5, Seed: 7,
	})
	if err != nil {
		t.Fatalf("build 5 rings: %v", err)
	}
	if rep5.Triangles <= rep2.Triangles {
		t.Fatalf("expected 5 rings (%d tris) > 2 rings (%d tris)", rep5.Triangles, rep2.Triangles)
	}

	// Explicit -glow=false overrides arcane default; -glow=true adds crystal submesh to planispheric.
	_, repArcNoGlow, err := mastBuildScene(mastOptions{
		Preset: "arcane", Finish: "arcane", Scale: 1, Rotation: 0, Rings: 3, Glow: false, GlowSet: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build arcane no-glow: %v", err)
	}
	if repArcNoGlow.Glow {
		t.Fatalf("expected glow=false when explicitly disabled")
	}
	_, repPlanGlow, err := mastBuildScene(mastOptions{
		Preset: "planispheric", Finish: "brass", Scale: 2.0, Rotation: 90, Rings: 3, Glow: true, GlowSet: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build planispheric glow: %v", err)
	}
	if !repPlanGlow.Glow || repPlanGlow.Submeshes != 4 {
		t.Fatalf("expected planispheric with glow to have 4 submeshes, got %+v", repPlanGlow)
	}
}

func TestMeshAstrolabeMeshValidity(t *testing.T) {
	for _, preset := range []string{"planispheric", "mariner", "spherical", "arcane", "pedestal", "monument"} {
		built, rep, err := mastBuildScene(mastOptions{
			Preset: preset, Finish: "brass", Scale: 1.0, Rotation: 60.0, Rings: 3, Glow: true, GlowSet: true, Seed: 99,
		})
		if err != nil {
			t.Fatalf("build %s: %v", preset, err)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s not grounded on y=0: minY=%v", preset, rep.BoundsMin[1])
		}
		for _, drawable := range built.Drawables {
			for _, part := range drawable.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", preset, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched attribute lengths in %s", preset, part.Material.Name)
				}
				nVerts := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s index out of range %d >= %d", preset, idx, nVerts)
					}
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d", preset, i)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s non-unit normal at %d: len=%v", preset, i, nLen)
					}
				}
			}
		}
	}
}

func TestMeshAstrolabeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "astrolabe"},
		{"gen", "mesh", "astrolabe", "extra.glb", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-rotation", "-5", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-rotation", "365", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-rings", "1", "-out", outPath},
		{"gen", "mesh", "astrolabe", "-rings", "6", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
