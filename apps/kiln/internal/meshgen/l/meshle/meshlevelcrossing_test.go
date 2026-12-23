package meshle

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

func TestMeshLevelCrossingAllStyles(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"american", 6},
		{"japanese", 6},
		{"rural", 6},
	}

	for _, tc := range styles {
		t.Run("style_"+tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "levelcrossing",
				"-style", tc.name,
				"-width", "4.8",
				"-depth", "1.3",
				"-height", "4.2",
				"-open", "0.25",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh levelcrossing %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlvxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Lit || doc.Submeshes < tc.minSubmeshes || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected metrics for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 3.5 {
				t.Fatalf("expected %s tall mast height, bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minSubmeshes {
				t.Fatalf("%s: expected >= %d materials, got %d", tc.name, tc.minSubmeshes, len(g.Materials))
			}
		})
	}

	// Plain-text output check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "levelcrossing",
		"-style", "japanese",
		"-open", "0.5",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=japanese") || !strings.Contains(stdout.String(), "open=0.50") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLevelCrossingOpenLitDeterminismAndIntegrity(t *testing.T) {
	dir := t.TempDir()

	// Byte-identical determinism check.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "levelcrossing",
			"-style", "american",
			"-width", "5.0",
			"-open", "0.35",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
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
		t.Fatalf("expected byte-identical GLB outputs for identical seed and options")
	}

	// Raising barrier arm (-open 0 -> 1) increases height and decreases horizontal span.
	for _, style := range []string{"american", "japanese", "rural"} {
		_, repDown, err := mlvxBuildScene(mlvxOptions{
			Style: style, Width: 5.5, Depth: 1.2, Height: 4.0, Open: 0.0, Lit: true, Seed: 1,
		})
		if err != nil {
			t.Fatalf("%s down build: %v", style, err)
		}
		_, repUp, err := mlvxBuildScene(mlvxOptions{
			Style: style, Width: 5.5, Depth: 1.2, Height: 4.0, Open: 1.0, Lit: true, Seed: 1,
		})
		if err != nil {
			t.Fatalf("%s up build: %v", style, err)
		}
		if repUp.BoundsMax[1] <= repDown.BoundsMax[1]+1.0 {
			t.Fatalf("%s: expected raised arm height (%.3f) significantly taller than lowered (%.3f)", style, repUp.BoundsMax[1], repDown.BoundsMax[1])
		}
		if style != "rural" && repUp.BoundsMax[0] >= repDown.BoundsMax[0]-2.0 {
			t.Fatalf("%s: expected raised arm X extent (%.3f) significantly shorter than lowered (%.3f)", style, repUp.BoundsMax[0], repDown.BoundsMax[0])
		}
		if math.Abs(repUp.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: expected raised gate grounded at y=0, got %v", style, repUp.BoundsMin)
		}
	}

	// -lit toggle controls emissive signal materials.
	builtLit, _, err := mlvxBuildScene(mlvxOptions{
		Style: "japanese", Width: 4.5, Depth: 1.2, Height: 4.0, Open: 0.0, Lit: true, Seed: 7,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mlvxBuildScene(mlvxOptions{
		Style: "japanese", Width: 4.5, Depth: 1.2, Height: 4.0, Open: 0.0, Lit: false, Seed: 7,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	foundLitEmissive := false
	for _, dr := range builtLit.Drawables {
		for _, part := range dr.Parts {
			e := part.Material.Emissive
			if e.X > 0.5 || e.Y > 0.5 || e.Z > 0.5 {
				foundLitEmissive = true
			}
		}
	}
	if !foundLitEmissive {
		t.Fatalf("expected emissive signal material when -lit=true")
	}
	for _, dr := range builtDark.Drawables {
		for _, part := range dr.Parts {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive when -lit=false, got %+v on %s", e, part.Material.Name)
			}
		}
	}

	// Mesh integrity across all styles: finite positions/normals/UVs, unit normals, valid indices.
	for _, style := range []string{"american", "japanese", "rural"} {
		built, _, err := mlvxBuildScene(mlvxOptions{
			Style: style, Width: 4.5, Depth: 1.2, Height: 4.0, Open: 0.4, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s build: %v", style, err)
		}
		for _, dr := range built.Drawables {
			for _, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh counts: pos=%d idx=%d", style, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched attribute lengths: pos=%d nrm=%d uv=%d", style, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) {
						t.Fatalf("%s NaN position at vertex %d", style, i)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s non-unit normal at vertex %d: len=%v", style, i, nLen)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s index %d out of range [0,%d)", style, idx, len(m.Positions))
					}
				}
			}
		}
	}
}

func TestMeshLevelCrossingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "levelcrossing"},
		{"gen", "mesh", "levelcrossing", "extra.glb", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-width", "20", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-depth", "9", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-height", "12.0", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "levelcrossing", "-open", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
