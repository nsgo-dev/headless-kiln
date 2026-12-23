package meshst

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

func TestMeshStonehengeAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		hasEmissive  bool
	}{
		{name: "classic", minSubmeshes: 4, hasEmissive: false},
		{name: "highland", minSubmeshes: 4, hasEmissive: false},
		{name: "arcane", minSubmeshes: 6, hasEmissive: true},
	}
	dir := t.TempDir()

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "stonehenge",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh stonehenge %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msthResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("expected non-empty >=%d-submesh asset, got verts=%d tris=%d submeshes=%d",
					tc.minSubmeshes, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < 4.0 {
				t.Fatalf("expected monument height >= 4.0m, got %v", doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			built, _, err := msthBuild(msthOptions{
				Style:  tc.name,
				Width:  msthDefaultWidth,
				Depth:  msthDefaultDepth,
				Height: msthDefaultHeight,
				Ruined: msthDefaultRuined,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("msthBuild: %v", err)
			}
			foundEmissive := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
						foundEmissive = true
					}
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh counts in %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					for i, pos := range m.Positions {
						if !msthVec3Finite(pos.X, pos.Y, pos.Z) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
					}
					for i, n := range m.Normals {
						if !msthVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("non-finite normal at %d in %s", i, p.Material.Name)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal length %v at %d in %s", l, i, p.Material.Name)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range %d in %s", idx, len(m.Positions), p.Material.Name)
						}
					}
				}
			}
			if foundEmissive != tc.hasEmissive {
				t.Fatalf("style %s: emissive=%v, want %v", tc.name, foundEmissive, tc.hasEmissive)
			}
		})
	}
}

func TestMeshStonehengeRuinedAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Ruined ratio 0 vs 1 builds cleanly and changes geometry.
	_, repIntact, err := msthBuild(msthOptions{
		Style:  "classic",
		Width:  20,
		Depth:  20,
		Height: 5.0,
		Ruined: 0.0,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("build intact: %v", err)
	}
	_, repRuined, err := msthBuild(msthOptions{
		Style:  "classic",
		Width:  20,
		Depth:  20,
		Height: 5.0,
		Ruined: 1.0,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("build ruined: %v", err)
	}
	if repIntact.Triangles == repRuined.Triangles && repIntact.Vertices == repRuined.Vertices {
		t.Fatalf("expected ruined=0 and ruined=1 to produce different geometry, both had verts=%d tris=%d",
			repIntact.Vertices, repIntact.Triangles)
	}

	// Custom dimensions produce expected footprint & grounded minY.
	_, repCustom, err := msthBuild(msthOptions{
		Style:  "highland",
		Width:  16.0,
		Depth:  12.0,
		Height: 7.5,
		Ruined: 0.25,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("build custom: %v", err)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom minY not grounded: %v", repCustom.BoundsMin[1])
	}
	spanX := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]
	spanZ := repCustom.BoundsMax[2] - repCustom.BoundsMin[2]
	if spanX <= spanZ {
		t.Fatalf("expected width>depth footprint (16x12), got spanX=%.2f spanZ=%.2f", spanX, spanZ)
	}
	if repCustom.BoundsMax[1] < 6.0 {
		t.Fatalf("expected tall custom height near 7.5m, got %.2f", repCustom.BoundsMax[1])
	}

	// Byte-identical determinism across repeated runs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "stonehenge",
			"-style", "arcane",
			"-width", "22",
			"-depth", "22",
			"-height", "6.2",
			"-ruined", "0.45",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s exit %d: %s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=arcane") || !strings.Contains(stdout.String(), "ruined=0.45") {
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshStonehengeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "stonehenge"},
		{"gen", "mesh", "stonehenge", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stonehenge", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "stonehenge", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "stonehenge", "-width", "0", "-o", outPath},
		{"gen", "mesh", "stonehenge", "-depth", "-5", "-o", outPath},
		{"gen", "mesh", "stonehenge", "-height", "0", "-o", outPath},
		{"gen", "mesh", "stonehenge", "-ruined", "-0.1", "-o", outPath},
		{"gen", "mesh", "stonehenge", "-ruined", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func msthVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}
