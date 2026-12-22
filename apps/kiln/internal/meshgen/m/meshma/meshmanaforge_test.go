package meshma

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

func TestMeshManaForgeStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"arcane", 6},
		{"dwarven", 6},
		{"crystal", 6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "manaforge",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmfgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Width != mmfgDefaultWidth ||
				doc.Depth != mmfgDefaultDepth || doc.Height != mmfgDefaultHeight ||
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

			built, _, err := mmfgBuildScene(mmfgOptions{
				style:  tc.name,
				width:  mmfgDefaultWidth,
				depth:  mmfgDefaultDepth,
				height: mmfgDefaultHeight,
				seed:   mmfgDefaultSeed,
			})
			if err != nil {
				t.Fatalf("mmfgBuildScene(%s): %v", tc.name, err)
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

func TestMeshManaForgeDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "manaforge",
			"-style", "crystal",
			"-width", "3.2",
			"-depth", "3.0",
			"-height", "4.2",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=crystal") {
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
		t.Fatalf("expected byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Non-uniform dimensions scale bounds proportionally and keep unit normals and y=0 grounding.
	_, repBase, err := mmfgBuildScene(mmfgOptions{style: "dwarven", width: 2.6, depth: 2.6, height: 3.0, seed: 5})
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	builtScaled, repScaled, err := mmfgBuildScene(mmfgOptions{style: "dwarven", width: 5.2, depth: 3.9, height: 4.5, seed: 5})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	baseSpanX := repBase.BoundsMax[0] - repBase.BoundsMin[0]
	scaledSpanX := repScaled.BoundsMax[0] - repScaled.BoundsMin[0]
	if math.Abs(scaledSpanX-2.0*baseSpanX) > 1e-3 {
		t.Fatalf("width scaling mismatch: base=%.4f scaled=%.4f", baseSpanX, scaledSpanX)
	}
	baseSpanY := repBase.BoundsMax[1] - repBase.BoundsMin[1]
	scaledSpanY := repScaled.BoundsMax[1] - repScaled.BoundsMin[1]
	if math.Abs(scaledSpanY-1.5*baseSpanY) > 1e-3 || math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("height scaling mismatch: base=%.4f scaled=%.4f minY=%.5f", baseSpanY, scaledSpanY, repScaled.BoundsMin[1])
	}
	for _, d := range builtScaled.Drawables {
		for _, part := range d.Parts {
			for _, n := range part.Mesh.Normals {
				mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(mag-1.0) > 1e-3 {
					t.Fatalf("non-uniform scaling broke unit normal: %+v (len=%v)", n, mag)
				}
			}
		}
	}

	// Distinct styles produce distinct triangle counts and material sets.
	_, repArcane, _ := mmfgBuildScene(mmfgOptions{style: "arcane", width: 2.6, depth: 2.6, height: 3.0, seed: 1})
	_, repDwarven, _ := mmfgBuildScene(mmfgOptions{style: "dwarven", width: 2.6, depth: 2.6, height: 3.0, seed: 1})
	_, repCrystal, _ := mmfgBuildScene(mmfgOptions{style: "crystal", width: 2.6, depth: 2.6, height: 3.0, seed: 1})
	if repArcane.Triangles == repDwarven.Triangles && repDwarven.Triangles == repCrystal.Triangles {
		t.Fatalf("expected distinct geometry across styles, got identical tris=%d", repArcane.Triangles)
	}
}

func TestMeshManaForgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "manaforge"},
		{"gen", "mesh", "manaforge", "extra.glb", "-o", outPath},
		{"gen", "mesh", "manaforge", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "manaforge", "-width", "0", "-o", outPath},
		{"gen", "mesh", "manaforge", "-width", "20", "-o", outPath},
		{"gen", "mesh", "manaforge", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "manaforge", "-depth", "15", "-o", outPath},
		{"gen", "mesh", "manaforge", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "manaforge", "-height", "25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
