package meshal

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

func TestMeshRuneAltarStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		value          string
		name           string
		defaultPillars int
		minMaterials   int
	}{
		{"arcane-enchanting", "enchanting", 4, 7},
		{"druidic-table", "druidic", 6, 7},
		{"obsidian-shrine", "obsidian", 4, 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "altar",
				"-style", tc.value,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrnaAltarResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Pillars != tc.defaultPillars ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("style %s degenerate bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mrnaBuildScene(mrnaOptions{
				style: tc.name,
				glow:  1.0,
				seed:  1,
			})
			if err != nil {
				t.Fatalf("mrnaBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %d mismatched attribute counts", tc.name, part.MeshID)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid index count %d", tc.name, part.MeshID, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position: %+v", tc.name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal %+v (len=%v)", tc.name, n, mag)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV: %+v", tc.name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s index %d out of range [0, %d)", tc.name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshRuneAltarFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "altar",
			"-style", "obsidian-shrine",
			"-width", "3.0",
			"-depth", "2.8",
			"-height", "2.9",
			"-pillars", "6",
			"-glow-intensity", "1.5",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=obsidian-shrine") || !strings.Contains(stdout.String(), "pillars=6") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("expected deterministic byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Varying pillar count changes triangle count.
	_, rep2, err := mrnaBuildScene(mrnaOptions{style: "enchanting", pillars: 2, glow: 1.0, seed: 1})
	if err != nil {
		t.Fatalf("build 2 pillars: %v", err)
	}
	_, rep6, err := mrnaBuildScene(mrnaOptions{style: "enchanting", pillars: 6, glow: 1.0, seed: 1})
	if err != nil {
		t.Fatalf("build 6 pillars: %v", err)
	}
	if rep6.Triangles <= rep2.Triangles {
		t.Fatalf("expected more triangles with 6 pillars (%d) than 2 pillars (%d)", rep6.Triangles, rep2.Triangles)
	}

	// Glow = 0 disables emissive intensity cleanly.
	builtZero, _, err := mrnaBuildScene(mrnaOptions{style: "druidic", glow: 0, seed: 1})
	if err != nil {
		t.Fatalf("build glow=0: %v", err)
	}
	for _, d := range builtZero.Drawables {
		for _, part := range d.Parts {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive when glow=0, got %+v on %s", e, part.Material.Name)
			}
		}
	}
}

func TestMeshRuneAltarUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "altar", "-style", "arcane-enchanting"},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "extra.glb", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "druidic-table", "-candles=false", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "temple", "-glow-intensity", "2", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "-width", "0", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "-pillars", "1", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "-pillars", "9", "-o", outPath},
		{"gen", "mesh", "altar", "-style", "arcane-enchanting", "-glow-intensity", "-0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
