package meshpo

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

func TestMeshPowerlineAllPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
	}{
		{"pylon", "galvanized"},
		{"woodpole", "wood"},
		{"urban", "concrete"},
		{"hframe", "wood"},
		{"span", "wood"},
		{"damaged", "wood"},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mpwlBuildScene(mpwlOptions{
				Preset:      tc.name,
				Scale:       1.0,
				TowerHeight: 0,
				Wires:       true,
				Transformer: true,
				Seed:        7,
			})
			if err != nil {
				t.Fatalf("mpwlBuildScene(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name || rep.Finish != tc.defaultFinish {
				t.Fatalf("unexpected preset/finish: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 6 {
				t.Fatalf("unexpected geometry counts: %+v", rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("preset %s invalid height bounds: min=%v max=%v", tc.name, rep.BoundsMin, rep.BoundsMax)
			}

			// Validate every part's positions, normals, UVs, and triangle indices.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s invalid mesh part %q: verts=%d indices=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s attribute length mismatch on %q", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s non-finite position at %d: %v", tc.name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s non-unit normal at %d: %v (len=%v)", tc.name, i, n, l)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s index out of bounds: %d >= %d", tc.name, idx, len(m.Positions))
						}
					}
				}
			}

			// Run through CLI with -json and verify GLB loads cleanly.
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "powerline",
				"-preset", tc.name,
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("CLI %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mpwlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Submeshes != 6 {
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
			if len(g.Materials) != 6 {
				t.Fatalf("preset %s expected 6 materials in GLB, got %d", tc.name, len(g.Materials))
			}
		})
	}
}

func TestMeshPowerlineFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	args := []string{
		"gen", "mesh", "powerline",
		"-preset", "woodpole",
		"-tower-height", "12.5",
		"-scale", "1.2",
		"-finish", "rusted",
		"-wires=true",
		"-transformer=true",
		"-seed", "42",
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-out", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: %d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "preset=woodpole") || !strings.Contains(stdoutA.String(), "finish=rusted") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(append(append([]string(nil), args...), "-out", outB), nil, &stdoutB, &stderrB); code != ExitOK {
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

	// Verify -wires=false and -transformer=false reduce geometry and omit those submeshes.
	_, fullRep, err := mpwlBuildScene(mpwlOptions{
		Preset:      "pylon",
		Scale:       1.0,
		TowerHeight: 16.0,
		Wires:       true,
		Transformer: true,
		Finish:      "galvanized",
		Seed:        3,
	})
	if err != nil {
		t.Fatalf("full pylon: %v", err)
	}

	_, bareRep, err := mpwlBuildScene(mpwlOptions{
		Preset:      "pylon",
		Scale:       1.0,
		TowerHeight: 16.0,
		Wires:       false,
		Transformer: false,
		Finish:      "concrete",
		Seed:        3,
	})
	if err != nil {
		t.Fatalf("bare pylon: %v", err)
	}
	if bareRep.Submeshes >= fullRep.Submeshes || bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected fewer submeshes/triangles without wires & transformer: full=%+v bare=%+v", fullRep, bareRep)
	}
	if bareRep.Finish != "concrete" {
		t.Fatalf("expected finish override concrete, got %q", bareRep.Finish)
	}

	// Verify -scale scales height proportionally.
	_, scaledRep, err := mpwlBuildScene(mpwlOptions{
		Preset:      "pylon",
		Scale:       2.0,
		TowerHeight: 16.0,
		Wires:       false,
		Transformer: false,
		Seed:        3,
	})
	if err != nil {
		t.Fatalf("scaled pylon: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-bareRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scaled max Y: bare=%v scaled=%v", bareRep.BoundsMax[1], scaledRep.BoundsMax[1])
	}
}

func TestMeshPowerlineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "powerline"},
		{"gen", "mesh", "powerline", "extra.glb", "-out", outPath},
		{"gen", "mesh", "powerline", "-out", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "powerline", "-preset", "nuclear", "-out", outPath},
		{"gen", "mesh", "powerline", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "powerline", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "powerline", "-tower-height", "-5", "-out", outPath},
		{"gen", "mesh", "powerline", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
