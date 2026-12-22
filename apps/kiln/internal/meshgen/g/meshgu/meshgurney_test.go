package meshgu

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

func TestMeshGurneyPresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name          string
		defaultFinish string
		minMaterials  int
	}{
		{name: "er", defaultFinish: "hospital", minMaterials: 6},
		{name: "ambulance", defaultFinish: "orange", minMaterials: 6},
		{name: "icu", defaultFinish: "hospital", minMaterials: 6},
		{name: "morgue", defaultFinish: "chrome", minMaterials: 6},
		{name: "abandoned", defaultFinish: "rusted", minMaterials: 6},
		{name: "scifi", defaultFinish: "scifi", minMaterials: 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "gurney",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshgurney %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgnyResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Finish != tc.defaultFinish ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.8 {
				t.Fatalf("preset %s unexpectedly short: bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("preset %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			// Verify mesh integrity directly from builder.
			built, _, err := mgnyBuildScene(mgnyOptions{
				Preset:  tc.name,
				Scale:   1.0,
				Rails:   true,
				IV:      true,
				Incline: 15.0,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mgnyBuildScene %s: %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("preset %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s indices not multiple of 3", tc.name, p.Material.Name)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s has non-finite position %v", tc.name, p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s has non-unit normal %v (len=%v)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshGurneyFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gurney",
			"-preset", "abandoned",
			"-finish", "rusted",
			"-scale", "1.0",
			"-rails=true",
			"-iv=true",
			"-incline", "25",
			"-seed", "123",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=abandoned") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Scale check: -scale 2.0 doubles height.
	_, baseRep, err := mgnyBuildScene(mgnyOptions{
		Preset:  "er",
		Scale:   1.0,
		Rails:   true,
		IV:      true,
		Incline: 15,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	_, scaledRep, err := mgnyBuildScene(mgnyOptions{
		Preset:  "er",
		Scale:   2.0,
		Rails:   true,
		IV:      true,
		Incline: 15,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-baseRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", baseRep.BoundsMax[1]*2.0, scaledRep.BoundsMax[1])
	}

	// -iv=false reduces total height and omits glass/IV submesh on ER preset.
	_, noIVRep, err := mgnyBuildScene(mgnyOptions{
		Preset:  "er",
		Scale:   1.0,
		Rails:   true,
		IV:      false,
		Incline: 15,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("no-iv build: %v", err)
	}
	if noIVRep.BoundsMax[1] >= baseRep.BoundsMax[1]-0.3 {
		t.Fatalf("expected -iv=false to lower max Y: withIV=%.3f withoutIV=%.3f", baseRep.BoundsMax[1], noIVRep.BoundsMax[1])
	}

	// -rails=false changes vertex count.
	_, noRailsRep, err := mgnyBuildScene(mgnyOptions{
		Preset:  "er",
		Scale:   1.0,
		Rails:   false,
		IV:      false,
		Incline: 15,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("no-rails build: %v", err)
	}
	if noRailsRep.Vertices == noIVRep.Vertices {
		t.Fatalf("expected -rails=false to alter geometry vertex count")
	}

	// -incline 50 raises backrest compared to -incline 0 (without IV/rails masking height).
	_, flatRep, err := mgnyBuildScene(mgnyOptions{
		Preset:  "er",
		Scale:   1.0,
		Rails:   false,
		IV:      false,
		Incline: 0,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("flat build: %v", err)
	}
	_, tiltedRep, err := mgnyBuildScene(mgnyOptions{
		Preset:  "er",
		Scale:   1.0,
		Rails:   false,
		IV:      false,
		Incline: 50,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("tilted build: %v", err)
	}
	if tiltedRep.BoundsMax[1] <= flatRep.BoundsMax[1]+0.15 {
		t.Fatalf("expected -incline 50 to raise backrest: flat=%.3f tilted=%.3f", flatRep.BoundsMax[1], tiltedRep.BoundsMax[1])
	}

	// Explicit -finish override works for every supported finish.
	for _, fin := range []string{"hospital", "chrome", "orange", "rusted", "scifi"} {
		_, finRep, err := mgnyBuildScene(mgnyOptions{
			Preset:  "er",
			Scale:   1.0,
			Rails:   true,
			IV:      true,
			Incline: 10,
			Finish:  fin,
			Seed:    1,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if finRep.Finish != fin {
			t.Fatalf("expected finish %q, got %q", fin, finRep.Finish)
		}
	}
}

func TestMeshGurneyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gurney"},
		{"gen", "mesh", "gurney", "extra.glb", "-out", outPath},
		{"gen", "mesh", "gurney", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "gurney", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "gurney", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "gurney", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "gurney", "-incline", "-5", "-out", outPath},
		{"gen", "mesh", "gurney", "-incline", "65", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
