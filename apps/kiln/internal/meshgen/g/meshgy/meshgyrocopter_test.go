package meshgy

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

func TestMeshGyrocopterAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style      string
		wantHeight float64
		minMats    int
	}{
		{style: "sport", wantHeight: 2.7, minMats: 10},
		{style: "enclosed", wantHeight: 2.8, minMats: 10},
		{style: "scrap", wantHeight: 2.6, minMats: 10},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gyrocopter",
				"-style", tc.style,
				"-spin", "25",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh gyrocopter %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mgyrcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive || math.Abs(doc.Spin-25) > 1e-4 {
				t.Fatalf("%s expected lit=true, hasEmissive=true, spin=25: %+v", tc.style, doc)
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

			built, _, err := mgyrcBuild(mgyrcOptions{
				Style: tc.style,
				Spin:  25,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mgyrcBuild(%s): %v", tc.style, err)
			}
			emissiveParts := 0
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						emissiveParts++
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
			if emissiveParts < 2 {
				t.Fatalf("%s expected at least 2 emissive materials (landing lamp + strobe) when lit=true, got %d", tc.style, emissiveParts)
			}
		})
	}
}

func TestMeshGyrocopterSpinLitAndDimensions(t *testing.T) {
	// Unlit mode disables emissive across all styles.
	for _, style := range []string{"sport", "enclosed", "scrap"} {
		built, rep, err := mgyrcBuild(mgyrcOptions{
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

	// Spin phase changes overhead rotor orientation (width vs depth envelope changes between 0 and 90 degrees).
	_, rep0, err := mgyrcBuild(mgyrcOptions{Style: "sport", Spin: 0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("spin 0: %v", err)
	}
	_, rep90, err := mgyrcBuild(mgyrcOptions{Style: "sport", Spin: 90, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("spin 90: %v", err)
	}
	if math.Abs(rep0.Width-rep90.Width) < 0.5 || math.Abs(rep0.Depth-rep90.Depth) < 0.5 {
		t.Fatalf("expected -spin 0 vs 90 to rotate overhead rotor envelope: spin0=(%.2fx%.2f) spin90=(%.2fx%.2f)",
			rep0.Width, rep0.Depth, rep90.Width, rep90.Depth)
	}

	// Custom height, width, depth scaling preserves grounding and unit normals.
	built, rep, err := mgyrcBuild(mgyrcOptions{
		Style:  "enclosed",
		Height: 3.1,
		Width:  6.4,
		Depth:  5.2,
		Spin:   45,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled enclosed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled enclosed not grounded: minY=%v", rep.BoundsMin[1])
	}
	if math.Abs(rep.Height-3.1) > 1e-3 || math.Abs(rep.Width-6.4) > 1e-3 || math.Abs(rep.Depth-5.2) > 1e-3 {
		t.Fatalf("scaled enclosed dimensions got (%.3f, %.3f, %.3f), want (6.4, 3.1, 5.2)", rep.Width, rep.Height, rep.Depth)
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
		"gen", "mesh", "gyrocopter",
		"-style", "scrap",
		"-spin", "60",
		"-lit=false",
		"-o", out,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=scrap") || !strings.Contains(stdout.String(), "lit=false") || !strings.Contains(stdout.String(), out) {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGyrocopterDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gyrocopter",
			"-style", "scrap",
			"-spin", "30",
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
			"gen", "mesh", "gyrocopter",
			"-style", "scrap",
			"-spin", "30",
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

func TestMeshGyrocopterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "gyrocopter"},
		{"gen", "mesh", "gyrocopter", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gyrocopter", "-style", "helicopter", "-o", outPath},
		{"gen", "mesh", "gyrocopter", "-height", "-1.0", "-o", outPath},
		{"gen", "mesh", "gyrocopter", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "gyrocopter", "-depth", "-0.2", "-o", outPath},
		{"gen", "mesh", "gyrocopter", "-spin", "NaN", "-o", outPath},
		{"gen", "mesh", "gyrocopter", "-spin", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
