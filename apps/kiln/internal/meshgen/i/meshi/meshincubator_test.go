package meshi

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

func TestMeshIncubatorAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{
		mincPresetSpecimen,
		mincPresetLab,
		mincPresetHatchery,
		mincPresetNeonatal,
		mincPresetFarm,
		mincPresetBroken,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mincOptions{
				preset: preset,
				scale:  1.0,
				glow:   true,
				eggs:   4,
				color:  mincDefaultColorForPreset(preset),
				seed:   42,
			}
			built, rep, err := mincBuild(opts)
			if err != nil {
				t.Fatalf("mincBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 6 {
				t.Fatalf("preset %s: got %d submeshes, want 6", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at Y=0: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("preset %s degenerate height: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid geometry counts", preset, p.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s attribute length mismatch", preset, p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s non-finite position at %d: %v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						if math.IsNaN(float64(n.X)) || math.IsInf(float64(n.X), 0) ||
							math.IsNaN(float64(n.Y)) || math.IsInf(float64(n.Y), 0) ||
							math.IsNaN(float64(n.Z)) || math.IsInf(float64(n.Z), 0) {
							t.Fatalf("preset %s part %s non-finite normal at %d: %v", preset, p.Material.Name, i, n)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s index[%d]=%d >= %d", preset, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshIncubatorFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mincOptions{
		preset: mincPresetSpecimen,
		scale:  1.25,
		glow:   true,
		eggs:   4,
		color:  mincColorCyan,
		seed:   99,
	}
	if _, err := mincWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mincWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic across identical runs")
	}

	// Scale proportional check.
	_, rep1, err := mincBuild(mincOptions{preset: mincPresetLab, scale: 1.0, glow: true, eggs: 4, color: mincColorClinical, seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mincBuild(mincOptions{preset: mincPresetLab, scale: 2.0, glow: true, eggs: 4, color: mincColorClinical, seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x height with -scale 2: got %.4f vs %.4f", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}

	// Eggs count changes geometry in hatchery and farm presets.
	for _, preset := range []string{mincPresetHatchery, mincPresetFarm} {
		_, r1, err := mincBuild(mincOptions{preset: preset, scale: 1.0, glow: true, eggs: 1, color: mincDefaultColorForPreset(preset), seed: 3})
		if err != nil {
			t.Fatalf("%s eggs=1: %v", preset, err)
		}
		_, r6, err := mincBuild(mincOptions{preset: preset, scale: 1.0, glow: true, eggs: 6, color: mincDefaultColorForPreset(preset), seed: 3})
		if err != nil {
			t.Fatalf("%s eggs=6: %v", preset, err)
		}
		if r6.Triangles <= r1.Triangles {
			t.Fatalf("%s expected more triangles for 6 eggs (%d) than 1 egg (%d)", preset, r6.Triangles, r1.Triangles)
		}
	}

	// Glow toggle controls fluid material emissive intensity.
	builtGlow, _, err := mincBuild(mincOptions{preset: mincPresetSpecimen, scale: 1.0, glow: true, eggs: 4, color: mincColorGreen, seed: 1})
	if err != nil {
		t.Fatalf("glow=true: %v", err)
	}
	builtDark, _, err := mincBuild(mincOptions{preset: mincPresetSpecimen, scale: 1.0, glow: false, eggs: 4, color: mincColorGreen, seed: 1})
	if err != nil {
		t.Fatalf("glow=false: %v", err)
	}
	var glowMag, darkMag float32
	for _, p := range builtGlow.Drawables[0].Parts {
		if p.Material.Name == "incubator_fluid" {
			glowMag = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Name == "incubator_fluid" {
			darkMag = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
	}
	if glowMag <= 0 || darkMag != 0 {
		t.Fatalf("expected glowMag>0 and darkMag==0, got glow=%v dark=%v", glowMag, darkMag)
	}
}

func TestMeshIncubatorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHatchery := filepath.Join(dir, "hatchery.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "incubator",
		"-preset", "hatchery",
		"-scale", "1.1",
		"-glow=true",
		"-eggs", "5",
		"-color", "amber",
		"-seed", "17",
		"-json",
		"-out", outHatchery,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshincubator hatchery exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mincResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHatchery ||
		doc.Preset != "hatchery" || !doc.Glow || doc.Eggs != 5 || doc.Color != "amber" ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded hatchery at Y=0: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outHatchery)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run across all color themes via broken preset.
	outBroken := filepath.Join(dir, "broken.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "incubator",
		"-preset", "broken",
		"-glow=false",
		"-color", "green",
		"-out", outBroken,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshincubator broken exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBroken) || !strings.Contains(stdout.String(), "preset=broken") || !strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshIncubatorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "incubator"},
		{"gen", "mesh", "incubator", "extra.glb", "-out", outPath},
		{"gen", "mesh", "incubator", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "incubator", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "incubator", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "incubator", "-eggs", "0", "-out", outPath},
		{"gen", "mesh", "incubator", "-eggs", "7", "-out", outPath},
		{"gen", "mesh", "incubator", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
