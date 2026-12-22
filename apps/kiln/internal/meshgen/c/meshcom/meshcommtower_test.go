package meshcom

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

func TestMeshCommTowerAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"relay", 7, 17.5},
		{"tactical", 7, 9.0},
		{"subspace", 5, 21.5},
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			outPath := filepath.Join(dir, st.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "commtower",
				"-o", outPath,
				"-style", st.name,
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", st.name, code, stderr.String(), stdout.String())
			}

			var doc mctwrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != st.name || !doc.HasEmissive {
				t.Fatalf("unexpected style/emissive: style=%q hasEmissive=%v", doc.Style, doc.HasEmissive)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < st.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin[1]=%v", st.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < st.minHeight {
				t.Fatalf("style %s too short: BoundsMax[1]=%v, want >= %v", st.name, doc.BoundsMax[1], st.minHeight)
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

			built, _, err := mctwrBuild(mctwrOptions{Style: st.name, Seed: 42})
			if err != nil {
				t.Fatalf("mctwrBuild failed: %v", err)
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
							t.Fatalf("non-finite UV at %d in %s", i, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshCommTowerDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "commtower",
			"-o", out,
			"-style", "subspace",
			"-width", "7.2",
			"-depth", "7.2",
			"-height", "26.0",
			"-dishes", "4",
			"-seed", "99",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=subspace") || !strings.Contains(stdout.String(), "dishes=4") {
			t.Fatalf("unexpected text output: %q", stdout.String())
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

	// Verify -dishes scales geometry count.
	_, rep1, err := mctwrBuild(mctwrOptions{Style: "relay", Dishes: 1, Seed: 7})
	if err != nil {
		t.Fatalf("build dishes=1: %v", err)
	}
	_, rep5, err := mctwrBuild(mctwrOptions{Style: "relay", Dishes: 5, Seed: 7})
	if err != nil {
		t.Fatalf("build dishes=5: %v", err)
	}
	if rep5.Triangles <= rep1.Triangles {
		t.Fatalf("expected more dishes to increase triangles: dishes1=%d, dishes5=%d", rep1.Triangles, rep5.Triangles)
	}
}

func TestMeshCommTowerErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "commtower"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "commtower", "-o", outPath, "extra"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "commtower", "-o", outPath, "-style", "orbital"}, ExitUsage},
		{"neg_width", []string{"gen", "mesh", "commtower", "-o", outPath, "-width", "-1"}, ExitUsage},
		{"neg_depth", []string{"gen", "mesh", "commtower", "-o", outPath, "-depth", "-2"}, ExitUsage},
		{"neg_height", []string{"gen", "mesh", "commtower", "-o", outPath, "-height", "-5"}, ExitUsage},
		{"bad_dishes_high", []string{"gen", "mesh", "commtower", "-o", outPath, "-dishes", "9"}, ExitUsage},
		{"bad_dishes_neg", []string{"gen", "mesh", "commtower", "-o", outPath, "-dishes", "-1"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
