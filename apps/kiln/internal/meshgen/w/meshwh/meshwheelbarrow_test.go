package meshwh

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

func TestMeshWheelbarrowAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"steel", "medieval", "garden", "mining", "concrete", "tipped"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "wheelbarrow",
				"-preset", preset,
				"-seed", "42",
				"-out", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshwheelbarrow %s failed (exit %d): stdout=%s stderr=%s", preset, code, stdout.String(), stderr.String())
			}

			var doc mwhbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("expected non-empty multi-material mesh, got %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded wheelbarrow (boundsMin[1] == 0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1]+0.2 {
				t.Fatalf("expected positive height, boundsMin=%v boundsMax=%v", doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) < 4 {
				t.Fatalf("expected >= 4 materials in GLB, got %d", len(g.Materials))
			}
		})
	}
}

func TestMeshWheelbarrowLoadsColorsShovelAndScale(t *testing.T) {
	dir := t.TempDir()

	// Verify all load options build cleanly and non-empty loads add geometry over "none".
	builtEmpty, repEmpty, err := mwhbBuildWheelbarrow(mwhbOptions{
		Preset: "steel",
		Scale:  1.0,
		Load:   "none",
		Color:  "blue",
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("build empty steel barrow: %v", err)
	}
	if len(builtEmpty.Drawables) != 1 {
		t.Fatalf("expected 1 drawable, got %d", len(builtEmpty.Drawables))
	}

	loads := []string{"dirt", "bricks", "ore", "logs", "concrete"}
	for _, ld := range loads {
		_, rep, err := mwhbBuildWheelbarrow(mwhbOptions{
			Preset: "steel",
			Scale:  1.0,
			Load:   ld,
			Color:  "red",
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("build load %s: %v", ld, err)
		}
		if rep.Triangles <= repEmpty.Triangles {
			t.Fatalf("load %s tris=%d should exceed empty tris=%d", ld, rep.Triangles, repEmpty.Triangles)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("load %s not grounded: boundsMin=%v", ld, rep.BoundsMin)
		}
	}

	// Verify all color presets.
	for _, col := range []string{"blue", "red", "yellow", "wood", "rusted"} {
		_, rep, err := mwhbBuildWheelbarrow(mwhbOptions{
			Preset: "steel",
			Scale:  1.0,
			Load:   "dirt",
			Color:  col,
			Seed:   3,
		})
		if err != nil {
			t.Fatalf("build color %s: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("color = %q, want %q", rep.Color, col)
		}
	}

	// Verify explicit shovel toggle adds geometry.
	shovelTrue := true
	shovelFalse := false
	_, repNoShovel, err := mwhbBuildWheelbarrow(mwhbOptions{Preset: "steel", Scale: 1.0, Load: "dirt", Shovel: &shovelFalse, Seed: 1})
	if err != nil {
		t.Fatalf("build without shovel: %v", err)
	}
	_, repWithShovel, err := mwhbBuildWheelbarrow(mwhbOptions{Preset: "steel", Scale: 1.0, Load: "dirt", Shovel: &shovelTrue, Seed: 1})
	if err != nil {
		t.Fatalf("build with shovel: %v", err)
	}
	if repWithShovel.Triangles <= repNoShovel.Triangles {
		t.Fatalf("expected shovel to increase triangle count: with=%d without=%d", repWithShovel.Triangles, repNoShovel.Triangles)
	}

	// Verify uniform scale doubles bounds while remaining grounded on Y = 0.
	_, rep2x, err := mwhbBuildWheelbarrow(mwhbOptions{Preset: "steel", Scale: 2.0, Load: "dirt", Shovel: &shovelFalse, Seed: 1})
	if err != nil {
		t.Fatalf("build 2x scale: %v", err)
	}
	if math.Abs(rep2x.BoundsMin[1]) > 1e-4 {
		t.Fatalf("2x scale not grounded: %v", rep2x.BoundsMin)
	}
	h1 := repNoShovel.BoundsMax[1] - repNoShovel.BoundsMin[1]
	h2 := rep2x.BoundsMax[1] - rep2x.BoundsMin[1]
	if math.Abs(h2-2*h1) > 1e-3 {
		t.Fatalf("expected 2x height (%.4f), got %.4f", 2*h1, h2)
	}

	// Plain-text CLI summary output check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "wheelbarrow",
		"-preset", "concrete",
		"-color", "yellow",
		"-shovel",
		"-scale", "1.2",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=concrete") ||
		!strings.Contains(stdout.String(), "shovel=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWheelbarrowDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "wheelbarrow", "-preset", "mining", "-load", "ore", "-color", "rusted", "-shovel", "-seed", "99", "-out", outA}
	argsB := []string{"gen", "mesh", "wheelbarrow", "-preset", "mining", "-load", "ore", "-color", "rusted", "-shovel", "-seed", "99", "-out", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("expected deterministic byte-identical GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Validate positions, unit normals, UVs, and index bounds across all parts.
	built, _, err := mwhbBuildWheelbarrow(mwhbOptions{Preset: "tipped", Load: "dirt", Color: "blue", Seed: 5})
	if err != nil {
		t.Fatalf("build tipped: %v", err)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d",
					p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("part %s non-triangle index count %d", p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("part %s non-finite position at %d: %v", p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("part %s non-unit normal at %d: %v (len=%v)", p.Material.Name, i, n, l)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("part %s out-of-range index at %d: %d >= %d", p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshWheelbarrowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "wb.glb")

	cases := [][]string{
		{"gen", "mesh", "wheelbarrow"},
		{"gen", "mesh", "wheelbarrow", "extra.glb", "-out", outPath},
		{"gen", "mesh", "wheelbarrow", "-preset", "hoverbarrow", "-out", outPath},
		{"gen", "mesh", "wheelbarrow", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "wheelbarrow", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "wheelbarrow", "-load", "gold", "-out", outPath},
		{"gen", "mesh", "wheelbarrow", "-color", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
