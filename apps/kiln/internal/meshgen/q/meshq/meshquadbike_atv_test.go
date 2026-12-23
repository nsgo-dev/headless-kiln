package meshq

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

func TestMeshATVAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		preset     string
		style      string
		wantHeight float64
		minMats    int
	}{
		{preset: "ranch", style: "utility", wantHeight: 1.28, minMats: 9},
		{preset: "motocross", style: "sport", wantHeight: 1.12, minMats: 9},
		{preset: "tactical", style: "tactical", wantHeight: 1.72, minMats: 9},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "quadbike",
				"-preset", tc.preset,
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh quadbike %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc matvqResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.preset {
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

			built, _, err := matvqBuild(matvqOptions{
				Style: tc.style,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("matvqBuild(%s): %v", tc.style, err)
			}
			emissiveCount := 0
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						emissiveCount++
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
			if emissiveCount < 2 {
				t.Fatalf("%s expected at least 2 emissive materials (headlight + taillight) when lit=true, got %d", tc.style, emissiveCount)
			}
		})
	}
}

func TestMeshATVSteerLitAndDimensions(t *testing.T) {
	// Unlit mode disables emissive across all styles.
	for _, style := range []string{"utility", "sport", "tactical"} {
		built, rep, err := matvqBuild(matvqOptions{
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

	// Steering visibly changes front wheel and handlebar geometry while staying grounded.
	dir := t.TempDir()
	straightPath := filepath.Join(dir, "straight.glb")
	leftPath := filepath.Join(dir, "left.glb")
	rightPath := filepath.Join(dir, "right.glb")

	rep0, err := matvqWriteGLB(straightPath, matvqOptions{Style: "sport", Steer: 0, Lit: true, Seed: 11})
	if err != nil {
		t.Fatalf("write straight: %v", err)
	}
	repL, err := matvqWriteGLB(leftPath, matvqOptions{Style: "sport", Steer: -24, Lit: true, Seed: 11})
	if err != nil {
		t.Fatalf("write left: %v", err)
	}
	repR, err := matvqWriteGLB(rightPath, matvqOptions{Style: "sport", Steer: 24, Lit: true, Seed: 11})
	if err != nil {
		t.Fatalf("write right: %v", err)
	}
	if math.Abs(repL.BoundsMin[1]) > 1e-4 || math.Abs(repR.BoundsMin[1]) > 1e-4 {
		t.Fatalf("steered ATVs not grounded: left=%v right=%v", repL.BoundsMin, repR.BoundsMin)
	}
	if repL.Steer != -24 || repR.Steer != 24 || rep0.Steer != 0 {
		t.Fatalf("unexpected steer report values: 0=%v L=%v R=%v", rep0.Steer, repL.Steer, repR.Steer)
	}
	b0, _ := os.ReadFile(straightPath)
	bL, _ := os.ReadFile(leftPath)
	bR, _ := os.ReadFile(rightPath)
	if bytes.Equal(b0, bL) || bytes.Equal(b0, bR) || bytes.Equal(bL, bR) {
		t.Fatalf("expected distinct GLB bytes for steer=0, -24, +24")
	}

	// Custom width, depth, height scaling preserves grounding and unit normals.
	built, rep, err := matvqBuild(matvqOptions{
		Style:  "tactical",
		Width:  1.45,
		Depth:  2.40,
		Height: 1.85,
		Steer:  15,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled tactical: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled tactical not grounded: minY=%v", rep.BoundsMin[1])
	}
	if math.Abs(rep.Width-1.45) > 1e-3 || math.Abs(rep.Depth-2.40) > 1e-3 || math.Abs(rep.Height-1.85) > 1e-3 {
		t.Fatalf("scaled tactical dimensions got (%.3f, %.3f, %.3f), want (1.45, 2.40, 1.85)", rep.Width, rep.Depth, rep.Height)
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
	out := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "quadbike",
		"-preset", "ranch",
		"-steer-angle", "-12.5",
		"-lit=false",
		"-o", out,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=ranch") ||
		!strings.Contains(stdout.String(), "steer=-12.5deg") ||
		!strings.Contains(stdout.String(), "lit=false") ||
		!strings.Contains(stdout.String(), out) {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshATVDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := matvqOptions{
		Style: "utility",
		Steer: 10,
		Lit:   true,
		Seed:  42,
	}
	if _, err := matvqWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := matvqWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("gen mesh quadbike output is not deterministic for identical seed (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshATVCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "quadbike", "-preset", "ranch"},
		{"gen", "mesh", "quadbike", "-preset", "ranch", "extra.glb", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "ranch", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "motocross", "-length", "-0.5", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "tactical", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "ranch", "-steer-angle", "-31", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "ranch", "-steer-angle", "30.5", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "ranch", "-racks", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "utility", "-lit", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
