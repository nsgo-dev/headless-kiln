package meshi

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

func TestMeshIceCreamTruckAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minWidth     float64
		minDepth     float64
		minHeight    float64
	}{
		{"retro", 12, 2.2, 5.2, 3.0},
		{"gelato", 12, 2.1, 4.5, 2.7},
		{"beach", 12, 2.4, 5.0, 3.0},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "icecreamtruck",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mictrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if !doc.Open || !doc.Lit || !doc.HasEmissive {
				t.Fatalf("expected open/lit/emissive true by default: %+v", doc)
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
			if spanX < tc.minWidth || spanZ < tc.minDepth || spanY < tc.minHeight {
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
			built, _, err := mictrBuild(mictrOptions{
				Style: tc.name,
				Open:  true,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mictrBuild failed: %v", err)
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

func TestMeshIceCreamTruckFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "retro_a.glb")
	outB := filepath.Join(dir, "retro_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "icecreamtruck",
			"-style", "retro",
			"-width", "2.3",
			"-depth", "5.8",
			"-height", "2.6",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=retro") || !strings.Contains(stdout.String(), out) {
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

	// Compare -open=true vs -open=false and -lit=false.
	_, repOpenLit, err := mictrBuild(mictrOptions{Style: "retro", Open: true, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("open+lit build: %v", err)
	}
	_, repClosedUnlit, err := mictrBuild(mictrOptions{Style: "retro", Open: false, Lit: false, Seed: 7})
	if err != nil {
		t.Fatalf("closed+unlit build: %v", err)
	}
	if repClosedUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	if repClosedUnlit.Open || repClosedUnlit.Lit {
		t.Fatalf("expected Open=false and Lit=false in report: %+v", repClosedUnlit)
	}
	if repClosedUnlit.BoundsMax[0] >= repOpenLit.BoundsMax[0] {
		t.Fatalf("expected -open=false to narrow curbside +X extent: closed=%v open=%v",
			repClosedUnlit.BoundsMax[0], repOpenLit.BoundsMax[0])
	}
	if repClosedUnlit.Triangles >= repOpenLit.Triangles {
		t.Fatalf("expected -open=false -lit=false to have fewer triangles: closed=%d open=%d",
			repClosedUnlit.Triangles, repOpenLit.Triangles)
	}
	if math.Abs(repClosedUnlit.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected closed truck grounded on y=0, got %v", repClosedUnlit.BoundsMin[1])
	}
}

func TestMeshIceCreamTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "icecreamtruck"},
		{"gen", "mesh", "icecreamtruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "icecreamtruck", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "icecreamtruck", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "icecreamtruck", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "icecreamtruck", "-height", "-3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
