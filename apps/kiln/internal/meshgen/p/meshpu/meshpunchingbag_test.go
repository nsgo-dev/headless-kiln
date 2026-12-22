package meshpu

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

func TestMeshPunchingBagPresetsAndValidity(t *testing.T) {
	presets := []string{"heavy", "speedbag", "freestanding", "doubleend", "rack", "wooden"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "punchingbag",
				"-preset", preset,
				"-out", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s failed with exit %d: stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mpbgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 2 {
				t.Fatalf("unexpected mesh counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", preset, doc.BoundsMax)
			}

			// Verify internal mesh geometry directly for finite positions, unit normals, and valid indices.
			built, _, err := mpbgBuildScene(mpbgOptions{
				Preset: preset,
				Scale:  1.0,
				Bags:   3,
				Gloves: true,
				Chains: true,
				Color:  "black",
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mpbgBuildScene(%s): %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s has invalid counts: pos=%d idx=%d", p.Material.Name, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s vertex %d non-finite: %v", p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal %d not unit length: %v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("part %s index %d out of range [0, %d)", p.Material.Name, idx, nPos)
						}
					}
				}
			}

			// Verify exported GLB parses cleanly with gltf.Load.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB materials=%d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshPunchingBagFlagsAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Scale flag: 2.0 doubles height compared to 1.0.
	_, rep1, err := mpbgBuildScene(mpbgOptions{Preset: "heavy", Scale: 1.0, Bags: 3, Gloves: true, Chains: true, Color: "black", Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mpbgBuildScene(mpbgOptions{Preset: "heavy", Scale: 2.0, Bags: 3, Gloves: true, Chains: true, Color: "black", Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("scale 2 height=%v, want ~2x %v", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: boundsMin=%v", rep2.BoundsMin)
	}

	// Gloves toggle removes boxing_gloves material slot.
	_, repNoGloves, err := mpbgBuildScene(mpbgOptions{Preset: "heavy", Scale: 1.0, Bags: 3, Gloves: false, Chains: true, Color: "black", Seed: 1})
	if err != nil {
		t.Fatalf("no gloves: %v", err)
	}
	if repNoGloves.Vertices >= rep1.Vertices {
		t.Fatalf("expected fewer vertices without gloves: with=%d without=%d", rep1.Vertices, repNoGloves.Vertices)
	}
	for _, m := range repNoGloves.Materials {
		if m == "boxing_gloves" {
			t.Fatalf("unexpected boxing_gloves material when -gloves=false")
		}
	}

	// Chains toggle reduces vertex count.
	_, repNoChains, err := mpbgBuildScene(mpbgOptions{Preset: "heavy", Scale: 1.0, Bags: 3, Gloves: true, Chains: false, Color: "black", Seed: 1})
	if err != nil {
		t.Fatalf("no chains: %v", err)
	}
	if repNoChains.Vertices >= rep1.Vertices {
		t.Fatalf("expected fewer vertices without chains: with=%d without=%d", rep1.Vertices, repNoChains.Vertices)
	}

	// Rack -bags=1 vs -bags=4 increases triangles and span.
	_, repRack1, err := mpbgBuildScene(mpbgOptions{Preset: "rack", Scale: 1.0, Bags: 1, Gloves: true, Chains: true, Color: "red", Seed: 2})
	if err != nil {
		t.Fatalf("rack 1: %v", err)
	}
	_, repRack4, err := mpbgBuildScene(mpbgOptions{Preset: "rack", Scale: 1.0, Bags: 4, Gloves: true, Chains: true, Color: "red", Seed: 2})
	if err != nil {
		t.Fatalf("rack 4: %v", err)
	}
	if repRack4.Triangles <= repRack1.Triangles {
		t.Fatalf("rack 4 tris (%d) should exceed rack 1 tris (%d)", repRack4.Triangles, repRack1.Triangles)
	}
	w1 := repRack1.BoundsMax[0] - repRack1.BoundsMin[0]
	w4 := repRack4.BoundsMax[0] - repRack4.BoundsMin[0]
	if w4 <= w1 {
		t.Fatalf("rack 4 width (%.3f) should exceed rack 1 width (%.3f)", w4, w1)
	}

	// All color variants succeed via CLI plain text output.
	for _, col := range []string{"black", "red", "leather", "vintage"} {
		outPath := filepath.Join(dir, "heavy_"+col+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "punchingbag",
			"-preset", "heavy",
			"-color", col,
			"-gloves=false",
			"-chains=false",
			"-scale", "1.2",
			"-seed", "42",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("color %s exit %d: stderr=%s", col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "color="+col) {
			t.Fatalf("unexpected plain output for color %s: %q", col, stdout.String())
		}
	}
}

func TestMeshPunchingBagDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "punchingbag",
			"-preset", "rack",
			"-bags", "2",
			"-color", "vintage",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshPunchingBagCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "punchingbag"},
		{"gen", "mesh", "punchingbag", "extra.glb", "-out", outPath},
		{"gen", "mesh", "punchingbag", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "punchingbag", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "punchingbag", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "punchingbag", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "punchingbag", "-bags", "0", "-out", outPath},
		{"gen", "mesh", "punchingbag", "-bags", "5", "-out", outPath},
		{"gen", "mesh", "punchingbag", "-color", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
