package meshdo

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

func TestMeshDolmenAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "portal", minSubmeshes: 6},
		{name: "trilithon", minSubmeshes: 6},
		{name: "barrow", minSubmeshes: 7},
	}
	dir := t.TempDir()

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "dolmen",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh dolmen %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdlmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("expected non-empty >=%d-submesh asset, got verts=%d tris=%d submeshes=%d (%v)",
					tc.minSubmeshes, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < 1.8 {
				t.Fatalf("expected dolmen height >= 1.8m, got %v", doc.BoundsMax[1])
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

			// Verify mesh geometry validity directly via mdlmBuild.
			opts := mdlmDefaultOptions()
			opts.Style = tc.name
			opts.Seed = 42
			built, _, err := mdlmBuild(opts)
			if err != nil {
				t.Fatalf("mdlmBuild: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh counts in %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					for i, pos := range m.Positions {
						if !mdlmVec3Finite(pos.X, pos.Y, pos.Z) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
					}
					for i, n := range m.Normals {
						if !mdlmVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("non-finite normal at %d in %s", i, p.Material.Name)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal length %v at %d in %s", l, i, p.Material.Name)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %d in %s", i, p.Material.Name)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range %d in %s", idx, len(m.Positions), p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshDolmenFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Dimension scaling: doubling width/depth/height doubles bounding extents and preserves unit normals and grounding.
	baseOpts := mdlmDefaultOptions()
	baseOpts.Style = "trilithon"
	baseOpts.Seed = 7
	_, rep1, err := mdlmBuild(baseOpts)
	if err != nil {
		t.Fatalf("build base: %v", err)
	}

	scaledOpts := baseOpts
	scaledOpts.Width *= 2.0
	scaledOpts.Depth *= 1.5
	scaledOpts.Height *= 2.0
	builtScaled, rep2, err := mdlmBuild(scaledOpts)
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled minY not grounded: %v", rep2.BoundsMin[1])
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}
	for _, d := range builtScaled.Drawables {
		for _, p := range d.Parts {
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale at %d in %s: %v", i, p.Material.Name, l)
				}
			}
		}
	}

	// Disabling moss and lichen omits dolmen_moss and dolmen_lichen submeshes.
	plainOpts := mdlmDefaultOptions()
	plainOpts.Style = "portal"
	plainOpts.Moss = false
	plainOpts.Lichen = false
	plainOpts.Curbstones = 0
	_, repPlain, err := mdlmBuild(plainOpts)
	if err != nil {
		t.Fatalf("build plain: %v", err)
	}
	for _, m := range repPlain.Materials {
		if m == "dolmen_moss" || m == "dolmen_lichen" {
			t.Fatalf("unexpected material %q when moss=false and lichen=false", m)
		}
	}

	// Byte-identical determinism across repeated CLI runs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dolmen",
			"-style", "barrow",
			"-width", "4.2",
			"-depth", "3.4",
			"-height", "2.8",
			"-curbstones", "12",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s exit %d: %s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=barrow") || !strings.Contains(stdout.String(), "curbstones=12") {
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

func TestMeshDolmenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "dolmen"},
		{"gen", "mesh", "dolmen", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dolmen", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dolmen", "-width", "0", "-o", outPath},
		{"gen", "mesh", "dolmen", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "dolmen", "-height", "0", "-o", outPath},
		{"gen", "mesh", "dolmen", "-curbstones", "-1", "-o", outPath},
		{"gen", "mesh", "dolmen", "-curbstones", "25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mdlmVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}
