package meshli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshLifeboatAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"solas", 7, 2.20},
		{"wooden", 6, 1.40},
		{"raft", 7, 1.50},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "lifeboat",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlfbtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Chocks || !doc.Lit || !doc.HasEmissive {
				t.Fatalf("unexpected metadata: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s too short: BoundsMax[1]=%v, want >= %v", tc.name, doc.BoundsMax[1], tc.minHeight)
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

			built, _, err := mlfbtBuild(mlfbtOptions{
				Style:  tc.name,
				Chocks: true,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mlfbtBuild failed: %v", err)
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
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s", i, p.Material.Name)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal len=%v at %d in %s", nl, i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshLifeboatFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "lifeboat",
			"-style", "solas",
			"-width", "2.8",
			"-depth", "8.0",
			"-height", "2.7",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=solas") || !strings.Contains(stdout.String(), "chocks=true") {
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

	// Flag effects: -chocks=false reduces triangles and keeps hull grounded at y=0.
	for _, style := range []string{"solas", "wooden", "raft"} {
		_, repChocks, err := mlfbtBuild(mlfbtOptions{Style: style, Chocks: true, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("build %s with chocks: %v", style, err)
		}
		_, repNoChocks, err := mlfbtBuild(mlfbtOptions{Style: style, Chocks: false, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("build %s without chocks: %v", style, err)
		}
		if repNoChocks.Triangles >= repChocks.Triangles {
			t.Fatalf("style %s: expected -chocks=false to reduce triangles: with=%d without=%d", style, repChocks.Triangles, repNoChocks.Triangles)
		}
		if math.Abs(repNoChocks.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s without chocks not grounded on y=0: BoundsMin[1]=%v", style, repNoChocks.BoundsMin[1])
		}

		// Flag effect: -lit=false disables emissive beacon material.
		_, repUnlit, err := mlfbtBuild(mlfbtOptions{Style: style, Chocks: true, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("build %s unlit: %v", style, err)
		}
		if !repChocks.HasEmissive {
			t.Fatalf("style %s with -lit=true should have HasEmissive=true", style)
		}
		if repUnlit.HasEmissive {
			t.Fatalf("style %s with -lit=false should have HasEmissive=false", style)
		}
	}
}

func TestMeshLifeboatUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "lifeboat"}},
		{"bad_style", []string{"gen", "mesh", "lifeboat", "-o", out, "-style", "kayak"}},
		{"bad_width_zero", []string{"gen", "mesh", "lifeboat", "-o", out, "-width", "0"}},
		{"bad_width_neg", []string{"gen", "mesh", "lifeboat", "-o", out, "-width", "-2"}},
		{"bad_depth_zero", []string{"gen", "mesh", "lifeboat", "-o", out, "-depth", "0"}},
		{"bad_height_neg", []string{"gen", "mesh", "lifeboat", "-o", out, "-height", "-1"}},
		{"extra_arg", []string{"gen", "mesh", "lifeboat", "-o", out, "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json error envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "lifeboat", "-json", "-style", "unknown", "-o", out}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json error exit=%d, want %d", code, ExitUsage)
	}
	var res clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json error: %v\n%s", err, stdout.String())
	}
	if res.OK || res.Error == "" {
		t.Fatalf("expected error envelope, got %+v", res)
	}
}
