package meshcan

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

// mcnnfTestStyles are the cannon styles that build each field cannon style.
var mcnnfTestStyles = map[string]string{"field": "napoleonic", "naval": "carronade", "fortress": "siege-gun"}

func TestMeshCannonFieldAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name     string
		minMats  int
		checkMat string
	}{
		{"field", 9, "field_bronze_barrel"},
		{"naval", 9, "naval_cast_iron_barrel"},
		{"fortress", 9, "fortress_siege_iron_barrel"},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mcnnfBuildScene(mcnnfOptions{
				Style: tc.name,
				Elev:  mcnnfDefaultElev,
				Ammo:  true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mcnnfBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name || !rep.Ammo || math.Abs(rep.Elev-mcnnfDefaultElev) > 1e-6 {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minMats {
				t.Fatalf("unexpected geometry counts: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
				t.Fatalf("style %s non-positive dimensions: %+v", tc.name, rep)
			}

			foundMat := false
			for _, mName := range rep.Materials {
				if mName == tc.checkMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("style %s missing expected material %q in %v", tc.name, tc.checkMat, rep.Materials)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s invalid mesh part %q: verts=%d indices=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s attribute length mismatch on %q", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position at %d: %v", tc.name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal at %d: %v (len=%v)", tc.name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV at %d: %v", tc.name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s index out of bounds: %d >= %d", tc.name, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cannon",
				"-style", mcnnfTestStyles[tc.name],
				"-ammo",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcnnfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Submeshes < tc.minMats || doc.Style != mcnnfTestStyles[tc.name] {
				t.Fatalf("unexpected CLI JSON result: %+v", doc)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s expected >= %d materials in GLB, got %d", tc.name, tc.minMats, len(g.Materials))
			}
		})
	}
}

func TestMeshCannonFieldElevAmmoCustomDimsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	args := []string{
		"gen", "mesh", "cannon",
		"-style", "napoleonic",
		"-width", "2.15",
		"-length", "3.85",
		"-height", "1.60",
		"-elevation", "14.5",
		"-ammo",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) ||
		!strings.Contains(stdoutA.String(), "style=napoleonic") ||
		!strings.Contains(stdoutA.String(), "elev=14.5") ||
		!strings.Contains(stdoutA.String(), "ammo=true") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-o", outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: %d stderr=%s", code, stderrB.String())
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical GLB output for identical flags and seed")
	}

	// Verify custom dimensions and grounding.
	_, repCustom, err := mcnnfBuildScene(mcnnfOptions{
		Style:  "fortress",
		Width:  2.5,
		Depth:  4.2,
		Height: 1.9,
		Elev:   10,
		Ammo:   true,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("mcnnfBuildScene custom: %v", err)
	}
	if math.Abs(repCustom.Width-2.5) > 1e-3 || math.Abs(repCustom.Depth-4.2) > 1e-3 || math.Abs(repCustom.Height-1.9) > 1e-3 {
		t.Fatalf("custom dimensions = (%.4f, %.4f, %.4f), want (2.5, 4.2, 1.9)", repCustom.Width, repCustom.Depth, repCustom.Height)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom dimensions not grounded: %v", repCustom.BoundsMin)
	}

	// Verify -elev pitches barrel visibly higher at 25 deg vs -5 deg.
	_, repLow, err := mcnnfBuildScene(mcnnfOptions{Style: "naval", Elev: -5, Ammo: true, Seed: 3})
	if err != nil {
		t.Fatalf("mcnnfBuildScene low elev: %v", err)
	}
	_, repHigh, err := mcnnfBuildScene(mcnnfOptions{Style: "naval", Elev: 25, Ammo: true, Seed: 3})
	if err != nil {
		t.Fatalf("mcnnfBuildScene high elev: %v", err)
	}
	if repHigh.Height <= repLow.Height+0.10 {
		t.Fatalf("expected +25 deg elevation to raise muzzle height over -5 deg: high=%.4f low=%.4f", repHigh.Height, repLow.Height)
	}

	// Verify -ammo=false omits cannonball pyramid and sponge-rammer tool.
	_, repAmmo, err := mcnnfBuildScene(mcnnfOptions{Style: "field", Elev: 5, Ammo: true, Seed: 11})
	if err != nil {
		t.Fatalf("mcnnfBuildScene ammo=true: %v", err)
	}
	_, repNoAmmo, err := mcnnfBuildScene(mcnnfOptions{Style: "field", Elev: 5, Ammo: false, Seed: 11})
	if err != nil {
		t.Fatalf("mcnnfBuildScene ammo=false: %v", err)
	}
	if repNoAmmo.Triangles >= repAmmo.Triangles {
		t.Fatalf("expected ammo=false to reduce triangles: ammo=%d noAmmo=%d", repAmmo.Triangles, repNoAmmo.Triangles)
	}
	for _, mName := range repNoAmmo.Materials {
		if mName == "cannon_iron_shot" || mName == "cannon_rammer_wool" {
			t.Fatalf("expected ammo=false to omit %q, got materials=%v", mName, repNoAmmo.Materials)
		}
	}
}

func TestMeshCannonFieldCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cannon", "-style", "napoleonic"},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "-width", "0", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "-length", "0", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "-elevation", "-6", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "-elevation", "26", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "napoleonic", "-barrel-color", "#202020", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "carronade", "-material", "olive", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "wwii", "-ammo", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "naval", "-width", "2", "-o", outPath},
		{"gen", "mesh", "cannon", "-style", "siege", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
