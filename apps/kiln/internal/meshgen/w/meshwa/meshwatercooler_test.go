package meshwa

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

func TestMeshWaterCoolerAllPresets(t *testing.T) {
	presets := []string{"office", "fountain", "bottlefiller", "modern", "vintage", "rack"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mwclOptions{
				Preset: preset,
				Scale:  1.0,
				Cups:   true,
				Level:  0.72,
				Seed:   1,
			}
			built, rep, err := mwclBuildScene(opts)
			if err != nil {
				t.Fatalf("mwclBuildScene(%s) failed: %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %q invalid mesh counts: verts=%d indices=%d", preset, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %q attribute length mismatch", preset, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %q non-finite position at %d: %v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						if math.IsNaN(float64(n.X)) || math.IsInf(float64(n.X), 0) ||
							math.IsNaN(float64(n.Y)) || math.IsInf(float64(n.Y), 0) ||
							math.IsNaN(float64(n.Z)) || math.IsInf(float64(n.Z), 0) {
							t.Fatalf("preset %s part %q non-finite normal at %d: %v", preset, p.Material.Name, i, n)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %q index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshWaterCoolerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mwclOptions{Preset: "office", Scale: 1.0, Cups: true, Level: 0.72, Color: "white", Seed: 42}
	if _, err := mwclWriteGLB(outA, opts); err != nil {
		t.Fatalf("mwclWriteGLB A: %v", err)
	}
	if _, err := mwclWriteGLB(outB, opts); err != nil {
		t.Fatalf("mwclWriteGLB B: %v", err)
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Scale test: scale=2.0 doubles height compared to scale=1.0.
	_, rep1, err := mwclBuildScene(mwclOptions{Preset: "office", Scale: 1.0, Cups: false, Level: 0.72, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mwclBuildScene(mwclOptions{Preset: "office", Scale: 2.0, Cups: false, Level: 0.72, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Cups flag toggles paper cup dispenser & wastebasket geometry.
	_, repCups, err := mwclBuildScene(mwclOptions{Preset: "office", Scale: 1.0, Cups: true, Level: 0.72, Seed: 1})
	if err != nil {
		t.Fatalf("cups=true: %v", err)
	}
	if repCups.Vertices <= rep1.Vertices {
		t.Fatalf("expected -cups=true to add vertices (%d <= %d)", repCups.Vertices, rep1.Vertices)
	}

	// Level flag affects water geometry between 0.2 and 0.95.
	builtLow, _, err := mwclBuildScene(mwclOptions{Preset: "office", Scale: 1.0, Cups: false, Level: 0.2, Seed: 1})
	if err != nil {
		t.Fatalf("level 0.2: %v", err)
	}
	builtHigh, _, err := mwclBuildScene(mwclOptions{Preset: "office", Scale: 1.0, Cups: false, Level: 0.95, Seed: 1})
	if err != nil {
		t.Fatalf("level 0.95: %v", err)
	}
	waterMaxY := func(partsCount int, fn func(i int) (string, float32)) float32 {
		var maxY float32
		for i := 0; i < partsCount; i++ {
			name, y := fn(i)
			if name == "water" && y > maxY {
				maxY = y
			}
		}
		return maxY
	}
	partMaxY := func(builtParts int, get func(int) (string, []float32)) float32 {
		return waterMaxY(builtParts, func(i int) (string, float32) {
			name, ys := get(i)
			var m float32
			for _, y := range ys {
				if y > m {
					m = y
				}
			}
			return name, m
		})
	}
	lowY := partMaxY(len(builtLow.Drawables[0].Parts), func(i int) (string, []float32) {
		p := builtLow.Drawables[0].Parts[i]
		ys := make([]float32, len(p.Mesh.Positions))
		for j, v := range p.Mesh.Positions {
			ys[j] = v.Y
		}
		return p.Material.Name, ys
	})
	highY := partMaxY(len(builtHigh.Drawables[0].Parts), func(i int) (string, []float32) {
		p := builtHigh.Drawables[0].Parts[i]
		ys := make([]float32, len(p.Mesh.Positions))
		for j, v := range p.Mesh.Positions {
			ys[j] = v.Y
		}
		return p.Material.Name, ys
	})
	if highY <= lowY+0.15 {
		t.Fatalf("expected level=0.95 water maxY (%.3f) to be significantly higher than level=0.2 (%.3f)", highY, lowY)
	}

	// Color overrides apply cleanly.
	for _, col := range []string{"white", "black", "steel", "beige"} {
		_, repCol, err := mwclBuildScene(mwclOptions{Preset: "modern", Scale: 1.0, Cups: false, Level: 0.5, Color: col, Seed: 3})
		if err != nil {
			t.Fatalf("color %s: %v", col, err)
		}
		if repCol.Color != col {
			t.Fatalf("expected color %q, got %q", col, repCol.Color)
		}
	}
}

func TestMeshWaterCoolerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOffice := filepath.Join(dir, "office.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "watercooler",
		"-preset", "office",
		"-scale", "1.1",
		"-cups=true",
		"-level", "0.80",
		"-color", "white",
		"-seed", "7",
		"-json",
		"-out", outOffice,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwatercooler office exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOffice ||
		doc.Preset != "office" || doc.Color != "white" || !doc.Cups ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outOffice)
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

	// Plain text run for rack preset.
	outRack := filepath.Join(dir, "rack.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "watercooler",
		"-preset", "rack",
		"-cups=false",
		"-level", "0.65",
		"-out", outRack,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwatercooler rack exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRack) || !strings.Contains(stdout.String(), "preset=rack") || !strings.Contains(stdout.String(), "cups=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWaterCoolerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "watercooler"},
		{"gen", "mesh", "watercooler", "extra.glb", "-out", outPath},
		{"gen", "mesh", "watercooler", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "watercooler", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "watercooler", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "watercooler", "-level", "0.1", "-out", outPath},
		{"gen", "mesh", "watercooler", "-level", "0.99", "-out", outPath},
		{"gen", "mesh", "watercooler", "-color", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
