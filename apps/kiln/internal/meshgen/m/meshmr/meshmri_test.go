package meshmr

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

func TestMeshMRIAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"mri", "ct", "open", "carm", "scifi", "abandoned"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mmriBuild(mmriOptions{
				Preset:   preset,
				Scale:    1.0,
				TablePos: 0.4,
				Lit:      true,
				Console:  false,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mmriBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.2 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			// Verify mesh integrity across all parts.
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s has invalid buffer lengths", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s attribute count mismatch", preset, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %s non-finite position at %d", preset, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s non-unit normal at %d: len=%v", preset, part.Material.Name, i, l)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("preset %s part %s index out of range at %d: %d >= %d", preset, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshMRIFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: two identical builds produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mmriOptions{
		Preset:   "abandoned",
		Scale:    1.25,
		TablePos: 0.65,
		Lit:      true,
		Console:  true,
		Finish:   "weathered",
		Seed:     99,
	}
	if _, err := mmriWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmriWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Scale check: scaling by 2x doubles height.
	_, rep1, err := mmriBuild(mmriOptions{Preset: "mri", Scale: 1.0, TablePos: 0.35, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mmriBuild(mmriOptions{Preset: "mri", Scale: 2.0, TablePos: 0.35, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: h1=%v h2=%v", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// TablePos check: sliding table into bore shifts max Z inward.
	_, repOut, err := mmriBuild(mmriOptions{Preset: "mri", Scale: 1.0, TablePos: 0.0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build table 0: %v", err)
	}
	_, repIn, err := mmriBuild(mmriOptions{Preset: "mri", Scale: 1.0, TablePos: 1.0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build table 1: %v", err)
	}
	if repIn.BoundsMax[2] >= repOut.BoundsMax[2]-0.1 {
		t.Fatalf("expected table-pos=1.0 to slide inward: maxZ(0)=%v maxZ(1)=%v", repOut.BoundsMax[2], repIn.BoundsMax[2])
	}

	// Console check: -console=true adds cart geometry.
	_, repNoConsole, err := mmriBuild(mmriOptions{Preset: "mri", Scale: 1.0, TablePos: 0.35, Lit: true, Console: false, Seed: 1})
	if err != nil {
		t.Fatalf("build no console: %v", err)
	}
	_, repConsole, err := mmriBuild(mmriOptions{Preset: "mri", Scale: 1.0, TablePos: 0.35, Lit: true, Console: true, Seed: 1})
	if err != nil {
		t.Fatalf("build console: %v", err)
	}
	if repConsole.Vertices <= repNoConsole.Vertices || repConsole.BoundsMax[0] <= repNoConsole.BoundsMax[0] {
		t.Fatalf("expected console cart to add geometry and extend +X: without=%+v with=%+v", repNoConsole, repConsole)
	}

	// Lit check: -lit=false zeroes emissive intensity.
	builtLit, _, err := mmriBuild(mmriOptions{Preset: "scifi", Scale: 1.0, TablePos: 0.35, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, _, err := mmriBuild(mmriOptions{Preset: "scifi", Scale: 1.0, TablePos: 0.35, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build dark: %v", err)
	}
	hasLitEmissive := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "mri_emissive" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
			hasLitEmissive = true
		}
	}
	if !hasLitEmissive {
		t.Fatalf("expected non-zero emissive when -lit=true")
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "mri_emissive" && (p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0) {
			t.Fatalf("expected zero emissive when -lit=false, got %v", p.Material.Emissive)
		}
	}

	// All finishes check.
	for _, finish := range []string{"clinical", "blue", "gray", "weathered", "scifi"} {
		_, rep, err := mmriBuild(mmriOptions{Preset: "mri", Scale: 1.0, TablePos: 0.35, Lit: true, Finish: finish, Seed: 1})
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("got finish %q, want %q", rep.Finish, finish)
		}
	}
}

func TestMeshMRICLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMRI := filepath.Join(dir, "hospital_mri.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mri",
		"-preset", "mri",
		"-scale", "1.1",
		"-table-pos", "0.5",
		"-lit=true",
		"-console=true",
		"-finish", "blue",
		"-seed", "7",
		"-json",
		"-out", outMRI,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmri exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmriResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMRI ||
		doc.Preset != "mri" || doc.Finish != "blue" || !doc.Lit || !doc.Console ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMRI)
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

	// Plain text run for sci-fi scanner.
	outSciFi := filepath.Join(dir, "scifi_med.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mri",
		"-preset", "scifi",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmri scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "finish=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMRICLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mri"},
		{"gen", "mesh", "mri", "extra.glb", "-out", outPath},
		{"gen", "mesh", "mri", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "mri", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "mri", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "mri", "-table-pos", "-0.1", "-out", outPath},
		{"gen", "mesh", "mri", "-table-pos", "1.1", "-out", outPath},
		{"gen", "mesh", "mri", "-finish", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
