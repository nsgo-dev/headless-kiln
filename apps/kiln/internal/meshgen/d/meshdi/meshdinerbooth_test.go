package meshdi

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

func TestMeshDinerBoothAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"retro", "curved", "cafe", "fastfood", "noir", "cyber"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			built, rep, err := mdnbBuild(mdnbOptions{
				preset: preset,
				scale:  1.0,
				props:  true,
				lamp:   true,
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mdnbBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("preset %s: unexpected counts: verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded boundsMin.Y=0, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8 {
				t.Fatalf("preset %s: unexpectedly short booth height: %v", preset, rep.BoundsMax[1])
			}

			// Validate every submesh's vertices, normals, UVs, and triangle indices.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s material %s: invalid mesh counts pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s material %s: attribute length mismatch", preset, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s material %s: non-finite position at %d: %+v", preset, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s material %s: non-unit normal at %d: %+v (len=%v)", preset, part.Material.Name, i, n, l)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s material %s: index %d out of bounds (%d) at %d", preset, part.Material.Name, idx, len(m.Positions), i)
						}
					}
				}
			}

			// Run through the CLI with -json and verify GLB loads cleanly.
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "dinerbooth",
				"-preset", preset,
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshdinerbooth %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mdnbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc: %+v", doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: gltf materials=%d, want %d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshDinerBoothFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLB outputs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outSeed2 := filepath.Join(dir, "det_seed2.glb")
	for _, tc := range []struct {
		path string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outSeed2, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dinerbooth",
			"-preset", "retro",
			"-color", "teal",
			"-seed", tc.seed,
			"-out", tc.path,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed with exit %d: %s", tc.path, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=retro") || !strings.Contains(stdout.String(), "color=teal") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read %s: %v", outSeed2, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB output for same seed, got %d vs %d bytes", len(bytesA), len(bytesB))
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}

	// Scale check: -scale 2.0 doubles bounding height while remaining grounded at Y=0.
	_, rep1, err := mdnbBuild(mdnbOptions{preset: "retro", scale: 1.0, props: true, lamp: true, seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mdnbBuild(mdnbOptions{preset: "retro", scale: 2.0, props: true, lamp: true, seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", rep2.BoundsMin)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Props and lamp toggle checks.
	_, repNoProps, err := mdnbBuild(mdnbOptions{preset: "retro", scale: 1.0, props: false, lamp: true, seed: 1})
	if err != nil {
		t.Fatalf("build props=false: %v", err)
	}
	if repNoProps.Triangles >= rep1.Triangles {
		t.Fatalf("expected fewer triangles with props=false: %d >= %d", repNoProps.Triangles, rep1.Triangles)
	}

	_, repNoLamp, err := mdnbBuild(mdnbOptions{preset: "retro", scale: 1.0, props: false, lamp: false, seed: 1})
	if err != nil {
		t.Fatalf("build props=false lamp=false: %v", err)
	}
	if repNoLamp.Triangles >= repNoProps.Triangles {
		t.Fatalf("expected fewer triangles with lamp=false: %d >= %d", repNoLamp.Triangles, repNoProps.Triangles)
	}
	for _, mat := range repNoLamp.Materials {
		if mat == "diner_lamp" {
			t.Fatalf("expected diner_lamp material omitted when props=false and lamp=false")
		}
	}

	// Verify all color overrides build cleanly.
	for _, col := range []string{"red", "teal", "burgundy", "tan", "black", "cyber"} {
		_, repCol, err := mdnbBuild(mdnbOptions{preset: "retro", scale: 1.0, props: true, lamp: true, color: col, seed: 1})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if repCol.Color != col {
			t.Fatalf("color %s: report color=%q", col, repCol.Color)
		}
	}
}

func TestMeshDinerBoothCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dinerbooth"},
		{"gen", "mesh", "dinerbooth", "extra.glb", "-out", outPath},
		{"gen", "mesh", "dinerbooth", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "dinerbooth", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "dinerbooth", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "dinerbooth", "-scale", "100", "-out", outPath},
		{"gen", "mesh", "dinerbooth", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
