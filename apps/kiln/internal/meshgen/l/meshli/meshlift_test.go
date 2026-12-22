package meshli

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

func TestMeshLiftAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"scissor", "carlift", "freight", "palletjack", "enginehoist", "scifi"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "lift",
				"-preset", preset,
				"-elevation", "0.5",
				"-rails=true",
				"-scale", "1.0",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshlift %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mlftResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s expected grounded at Y=0, got boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s expected positive height, got boundsMax=%v", preset, doc.BoundsMax)
			}
			if preset == "scifi" && doc.Color != "scifi" {
				t.Fatalf("expected scifi preset default color to be scifi, got %q", doc.Color)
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
				t.Fatalf("%s expected %d GLB materials, got %d", preset, doc.Submeshes, len(g.Materials))
			}

			// Validate built mesh buffers directly.
			built, _, err := mlftBuild(mlftOptions{
				Preset:    preset,
				Scale:     1.0,
				Elevation: 0.5,
				Rails:     true,
				Color:     doc.Color,
				Seed:      7,
			})
			if err != nil {
				t.Fatalf("mlftBuild(%s): %v", preset, err)
			}
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid buffer lengths: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d", preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", preset, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%f)", preset, part.Material.Name, i, n, nLen)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("%s part %s index out of range at %d: %d >= %d", preset, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshLiftElevationRailsScaleAndColors(t *testing.T) {
	// Elevation increases height on scissor and enginehoist.
	_, lowScissor, err := mlftBuild(mlftOptions{Preset: "scissor", Scale: 1, Elevation: 0.0, Rails: true, Color: "yellow", Seed: 1})
	if err != nil {
		t.Fatalf("low scissor: %v", err)
	}
	_, highScissor, err := mlftBuild(mlftOptions{Preset: "scissor", Scale: 1, Elevation: 1.0, Rails: true, Color: "yellow", Seed: 1})
	if err != nil {
		t.Fatalf("high scissor: %v", err)
	}
	if highScissor.BoundsMax[1] <= lowScissor.BoundsMax[1]+1.5 {
		t.Fatalf("expected scissor elevation=1.0 to raise height significantly: low=%.3f high=%.3f", lowScissor.BoundsMax[1], highScissor.BoundsMax[1])
	}

	// Rails toggle changes geometry count.
	_, noRails, err := mlftBuild(mlftOptions{Preset: "scissor", Scale: 1, Elevation: 0.4, Rails: false, Color: "yellow", Seed: 1})
	if err != nil {
		t.Fatalf("no rails: %v", err)
	}
	if noRails.Triangles >= lowScissor.Triangles {
		t.Fatalf("expected rails=false to have fewer triangles: noRails=%d withRails=%d", noRails.Triangles, lowScissor.Triangles)
	}

	// Scale doubles height while staying grounded at Y=0.
	_, scaled, err := mlftBuild(mlftOptions{Preset: "carlift", Scale: 2.0, Elevation: 0.5, Rails: true, Color: "blue", Seed: 3})
	if err != nil {
		t.Fatalf("scaled carlift: %v", err)
	}
	_, unscaled, err := mlftBuild(mlftOptions{Preset: "carlift", Scale: 1.0, Elevation: 0.5, Rails: true, Color: "blue", Seed: 3})
	if err != nil {
		t.Fatalf("unscaled carlift: %v", err)
	}
	if math.Abs(scaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled carlift not grounded: minY=%v", scaled.BoundsMin[1])
	}
	if math.Abs(scaled.BoundsMax[1]-unscaled.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.3f == 2 * %.3f", scaled.BoundsMax[1], unscaled.BoundsMax[1])
	}

	// All 5 color schemes succeed via CLI.
	dir := t.TempDir()
	for _, col := range []string{"yellow", "blue", "red", "orange", "scifi"} {
		out := filepath.Join(dir, "lift_"+col+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "lift",
			"-preset", "palletjack",
			"-color", col,
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s failed: exit=%d stderr=%s", col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "color="+col) || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected plain output for %s: %q", col, stdout.String())
		}
	}
}

func TestMeshLiftDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "lift",
			"-preset", "enginehoist",
			"-elevation", "0.65",
			"-rails=true",
			"-color", "red",
			"-scale", "1.1",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(aBytes), len(bBytes))
	}
}

func TestMeshLiftCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "lift"},
		{"gen", "mesh", "lift", "extra.glb", "-out", outPath},
		{"gen", "mesh", "lift", "-preset", "forklift", "-out", outPath},
		{"gen", "mesh", "lift", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "lift", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "lift", "-elevation", "-0.1", "-out", outPath},
		{"gen", "mesh", "lift", "-elevation", "1.2", "-out", outPath},
		{"gen", "mesh", "lift", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
