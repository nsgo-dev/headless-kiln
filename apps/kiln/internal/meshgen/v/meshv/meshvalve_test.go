package meshv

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

func TestMeshValveAllPresetsAndValidity(t *testing.T) {
	presets := []string{"gate", "manifold", "brass", "ball", "christmas", "puzzle"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "valve",
				"-preset", preset,
				"-spokes", "5",
				"-gauge=true",
				"-flanges=true",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s: exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mvlvResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s: unmarshal json: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || doc.Spokes != 5 || !doc.Gauge || !doc.Flanges ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("preset %s: unexpected doc: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded at Y=0, got boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("preset %s: expected positive height, got boundsMax=%v", preset, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("preset %s: read glb: %v", preset, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("preset %s: gltf.Load failed: %v", preset, err)
			}
			if len(g.Materials) < 5 {
				t.Fatalf("preset %s: expected >= 5 materials, got %d", preset, len(g.Materials))
			}

			// Verify mesh geometry invariants directly from mvlvBuildScene.
			built, _, err := mvlvBuildScene(mvlvOptions{
				Preset:  preset,
				Scale:   1.0,
				Spokes:  5,
				Gauge:   true,
				Flanges: true,
				Color:   mvlvDefaultColorForPreset(preset),
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("preset %s: mvlvBuildScene: %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s: mismatched attribute counts", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite position %v", preset, p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s: non-unit normal %v (len=%v)", preset, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshValveFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "valve",
			"-preset", "christmas",
			"-scale", "1.25",
			"-spokes", "6",
			"-gauge=true",
			"-flanges=true",
			"-color", "blue",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d, stderr=%s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB output for identical flags and seed")
	}

	// Toggle -gauge, -flanges, -spokes, -scale, and -color variations.
	_, rep4, err := mvlvBuildScene(mvlvOptions{Preset: "gate", Scale: 1.0, Spokes: 4, Gauge: false, Flanges: false, Color: "rusted", Seed: 1})
	if err != nil {
		t.Fatalf("rep4: %v", err)
	}
	_, rep6, err := mvlvBuildScene(mvlvOptions{Preset: "gate", Scale: 2.0, Spokes: 6, Gauge: true, Flanges: true, Color: "yellow", Seed: 1})
	if err != nil {
		t.Fatalf("rep6: %v", err)
	}
	if rep6.Triangles <= rep4.Triangles {
		t.Fatalf("expected 6-spoke + gauge + flanges (%d tris) > 4-spoke without gauge/flanges (%d tris)", rep6.Triangles, rep4.Triangles)
	}
	// Check 2x scale produces taller bounds.
	if rep6.BoundsMax[1] <= rep4.BoundsMax[1]*1.5 {
		t.Fatalf("expected 2x scale to increase height significantly: rep4=%v rep6=%v", rep4.BoundsMax, rep6.BoundsMax)
	}

	// Plain text output check with all colors.
	for _, color := range []string{"red", "yellow", "blue", "brass", "rusted"} {
		outColor := filepath.Join(dir, "color_"+color+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "valve",
			"-preset", "gate",
			"-color", color,
			"-out", outColor,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s: exit %d, stderr=%s", color, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outColor) || !strings.Contains(stdout.String(), "color="+color) {
			t.Fatalf("color %s: unexpected stdout %q", color, stdout.String())
		}
	}
}

func TestMeshValveCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "valve"},
		{"gen", "mesh", "valve", "extra.glb", "-out", outPath},
		{"gen", "mesh", "valve", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "valve", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "valve", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "valve", "-spokes", "3", "-out", outPath},
		{"gen", "mesh", "valve", "-spokes", "7", "-out", outPath},
		{"gen", "mesh", "valve", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
