package meshla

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

func TestMeshLanternPostAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style      string
		wantHeight float64
		minMats    int
	}{
		{style: "timber", wantHeight: 3.2, minMats: 6},
		{style: "victorian", wantHeight: 3.6, minMats: 5},
		{style: "elven", wantHeight: 3.8, minMats: 5},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "lanternpost",
				"-style", tc.style,
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh lanternpost %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mlnpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("%s expected lit=true and hasEmissive=true: %+v", tc.style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: %+v", tc.style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s expected grounded at Y=0, got boundsMin=%v", tc.style, doc.BoundsMin)
			}
			if math.Abs(doc.Height-tc.wantHeight) > 1e-3 {
				t.Fatalf("%s expected default height %.2f, got %.4f", tc.style, tc.wantHeight, doc.Height)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s expected %d GLB materials, got %d", tc.style, doc.Submeshes, len(g.Materials))
			}

			built, _, err := mlnpBuild(mlnpOptions{
				Style: tc.style,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mlnpBuild(%s): %v", tc.style, err)
			}
			hasEmissivePart := false
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						hasEmissivePart = true
					}
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid buffer lengths: pos=%d idx=%d", tc.style, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d", tc.style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", tc.style, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%f)", tc.style, part.Material.Name, i, n, nLen)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite uv at %d: %+v", tc.style, part.Material.Name, i, uv)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("%s part %s index out of range at %d: %d >= %d", tc.style, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
			if !hasEmissivePart {
				t.Fatalf("%s expected at least one emissive material when lit=true", tc.style)
			}
		})
	}
}

func TestMeshLanternPostLitToggleAndDimensions(t *testing.T) {
	// Unlit mode disables emissive across all styles.
	for _, style := range []string{"timber", "victorian", "elven"} {
		built, rep, err := mlnpBuild(mlnpOptions{
			Style: style,
			Lit:   false,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("unlit %s: %v", style, err)
		}
		if rep.Lit || rep.HasEmissive {
			t.Fatalf("unlit %s expected Lit=false and HasEmissive=false: %+v", style, rep)
		}
		for _, d := range built.Drawables {
			for _, part := range d.Parts {
				if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
					t.Fatalf("unlit %s part %s unexpectedly emissive: %+v", style, part.Material.Name, part.Material.Emissive)
				}
			}
		}
	}

	// Custom height, width, depth scaling preserves grounding and unit normals.
	built, rep, err := mlnpBuild(mlnpOptions{
		Style:  "elven",
		Height: 4.5,
		Width:  2.0,
		Depth:  0.8,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled elven: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled elven not grounded: minY=%v", rep.BoundsMin[1])
	}
	if math.Abs(rep.Height-4.5) > 1e-3 || math.Abs(rep.Width-2.0) > 1e-3 || math.Abs(rep.Depth-0.8) > 1e-3 {
		t.Fatalf("scaled elven dimensions got (%.3f, %.3f, %.3f), want (2.0, 4.5, 0.8)", rep.Width, rep.Height, rep.Depth)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
					t.Fatalf("non-uniform scaled normal not unit at %d: %+v (len=%f)", i, n, nLen)
				}
			}
		}
	}

	// Plain text CLI output check.
	dir := t.TempDir()
	out := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lanternpost",
		"-style", "victorian",
		"-height", "3.4",
		"-lit=false",
		"-o", out,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=victorian") || !strings.Contains(stdout.String(), "lit=false") || !strings.Contains(stdout.String(), out) {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLanternPostDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "lanternpost",
			"-style", "timber",
			"-height", "3.3",
			"-lit=true",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}
	{
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "lanternpost",
			"-style", "timber",
			"-height", "3.3",
			"-lit=true",
			"-seed", "99",
			"-o", outC,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed 99 run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(aBytes), len(bBytes))
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("expected different seeds to produce distinct GLB geometry")
	}
}

func TestMeshLanternPostCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "lanternpost"},
		{"gen", "mesh", "lanternpost", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lanternpost", "-style", "cyberpunk", "-o", outPath},
		{"gen", "mesh", "lanternpost", "-height", "-1.0", "-o", outPath},
		{"gen", "mesh", "lanternpost", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "lanternpost", "-depth", "-0.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
