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

func TestMeshIVStandPresetsAndMeshValidity(t *testing.T) {
	presets := []string{
		mivsPresetHospital,
		mivsPresetICU,
		mivsPresetBlood,
		mivsPresetField,
		mivsPresetVintage,
		mivsPresetSciFi,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			spec := mivsSpecForPreset(preset)
			opts := mivsOptions{
				Preset: preset,
				Scale:  1.0,
				Bags:   spec.defaultBags,
				Pumps:  spec.defaultPumps,
				Lit:    true,
				Finish: spec.defaultFinish,
				Seed:   42,
			}
			built, rep, err := mivsBuild(opts)
			if err != nil {
				t.Fatalf("mivsBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected mesh stats for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: BoundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.5 || rep.BoundsMax[1] > 2.5 {
				t.Fatalf("preset %s unexpected height: BoundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every submesh's vertices, normals, UVs, and triangle indices.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid mesh sizes: verts=%d indices=%d",
							preset, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s attribute count mismatch", preset, part.Material.Name)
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
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s non-unit normal at %d: %v (len=%v)", preset, part.Material.Name, i, n, l)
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

func TestMeshIVStandDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mivsOptions{
		Preset: mivsPresetICU,
		Scale:  1.15,
		Bags:   4,
		Pumps:  3,
		Lit:    true,
		Finish: mivsFinishClinical,
		Seed:   777,
	}
	if _, err := mivsWriteGLB(outA, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := mivsWriteGLB(outB, opts); err != nil {
		t.Fatalf("second write: %v", err)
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
}

func TestMeshIVStandCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run for hospital preset with explicit overrides.
	outHospital := filepath.Join(dir, "hospital.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ivstand",
		"-preset", "hospital",
		"-scale", "1.2",
		"-bags", "3",
		"-pumps", "2",
		"-lit=true",
		"-finish", "rusted",
		"-seed", "19",
		"-json",
		"-out", outHospital,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshivstand hospital exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mivsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHospital ||
		doc.Preset != "hospital" || doc.Finish != "rusted" ||
		doc.Bags != 3 || doc.Pumps != 2 || !doc.Lit ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHospital)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for ICU preset relying on preset defaults (4 bags, 3 pumps).
	outICU := filepath.Join(dir, "icu.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ivstand",
		"-preset", "icu",
		"-out", outICU,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshivstand icu exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outICU) || !strings.Contains(outText, "preset=icu") ||
		!strings.Contains(outText, "bags=4") || !strings.Contains(outText, "pumps=3") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}

	// Unlit scifi run with all finishes exercised.
	for _, fin := range []string{"chrome", "clinical", "olive", "rusted", "scifi"} {
		outFin := filepath.Join(dir, "fin-"+fin+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "ivstand",
			"-preset", "scifi",
			"-finish", fin,
			"-lit=false",
			"-pumps", "0",
			"-bags", "1",
			"-out", outFin,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshivstand finish=%s exit %d, stderr=%s", fin, code, stderr.String())
		}
		if _, err := os.Stat(outFin); err != nil {
			t.Fatalf("expected file %s: %v", outFin, err)
		}
	}
}

func TestMeshIVStandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ivstand"},
		{"gen", "mesh", "ivstand", "extra.glb", "-out", outPath},
		{"gen", "mesh", "ivstand", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "ivstand", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "ivstand", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "ivstand", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "ivstand", "-bags", "0", "-out", outPath},
		{"gen", "mesh", "ivstand", "-bags", "5", "-out", outPath},
		{"gen", "mesh", "ivstand", "-pumps", "-1", "-out", outPath},
		{"gen", "mesh", "ivstand", "-pumps", "4", "-out", outPath},
		{"gen", "mesh", "ivstand", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
