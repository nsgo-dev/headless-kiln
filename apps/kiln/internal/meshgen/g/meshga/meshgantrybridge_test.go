package meshga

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

func TestMeshGantryBridgeAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		material     string
		minSubmeshes int
		minSpanX     float64
		minDepthZ    float64
		minHeightY   float64
	}{
		{"catwalk", "galvanized", 10, 10.5, 1.8, 6.0},
		{"highway", "weathered", 10, 16.5, 2.5, 7.2},
		{"hangar", "titanium", 10, 12.5, 3.5, 6.5},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gantrybridge",
				"-style", tc.name,
				"-material", tc.material,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgntbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name || doc.Material != tc.material {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("expected lit and hasEmissive true by default: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
			spanY := doc.BoundsMax[1] - doc.BoundsMin[1]
			spanZ := doc.BoundsMax[2] - doc.BoundsMin[2]
			if spanX < tc.minSpanX || spanZ < tc.minDepthZ || spanY < tc.minHeightY {
				t.Fatalf("style %s bounds too small: span=(%.2f, %.2f, %.2f)", tc.name, spanX, spanY, spanZ)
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
				t.Fatalf("glb materials=%d, want submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Validate raw mesh buffers directly.
			built, _, err := mgntbBuild(mgntbOptions{
				Style:    tc.name,
				Material: tc.material,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mgntbBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("index count not multiple of 3 in %s", p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal len=%v at %d in %s", nl, i, p.Material.Name)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s", i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshGantryBridgeFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "gantry_a.glb")
	outB := filepath.Join(dir, "gantry_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gantrybridge",
			"-style", "highway",
			"-material", "painted",
			"-span", "18.0",
			"-width", "2.6",
			"-height", "6.2",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=highway") || !strings.Contains(stdout.String(), "material=painted") || !strings.Contains(stdout.String(), out) {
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Compare -lit=true vs -lit=false.
	_, repLit, err := mgntbBuild(mgntbOptions{Style: "hangar", Material: "titanium", Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	_, repUnlit, err := mgntbBuild(mgntbOptions{Style: "hangar", Material: "titanium", Lit: false, Seed: 7})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit HasEmissive=true and unlit HasEmissive=false: lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
	if repUnlit.Lit {
		t.Fatalf("expected Lit=false in unlit report: %+v", repUnlit)
	}
	if math.Abs(repUnlit.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected unlit gantry grounded on y=0, got %v", repUnlit.BoundsMin[1])
	}
}

func TestMeshGantryBridgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gantrybridge"},
		{"gen", "mesh", "gantrybridge", "extra.glb", "-out", outPath},
		{"gen", "mesh", "gantrybridge", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "gantrybridge", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "gantrybridge", "-span", "-1", "-out", outPath},
		{"gen", "mesh", "gantrybridge", "-width", "-2", "-out", outPath},
		{"gen", "mesh", "gantrybridge", "-height", "-3", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
