package meshra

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

func TestMeshRailSwitchAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"harp", "minecart", "motor"}
	for _, style := range styles {
		for _, thrown := range []bool{false, true} {
			name := style + "_normal"
			if thrown {
				name = style + "_thrown"
			}
			t.Run(name, func(t *testing.T) {
				built, rep, err := mrswBuild(mrswOptions{
					Style:  style,
					Thrown: thrown,
					Seed:   42,
				})
				if err != nil {
					t.Fatalf("mrswBuild(%s, thrown=%t): %v", style, thrown, err)
				}
				if rep.Style != style || rep.Thrown != thrown {
					t.Fatalf("unexpected report header: %+v", rep)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
					t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", name, rep.Vertices, rep.Triangles, rep.Submeshes)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s not grounded at Y=0: boundsMin=%v", name, rep.BoundsMin)
				}
				if rep.Height <= 0.5 || rep.Width <= 0.5 || rep.Depth <= 0.3 {
					t.Fatalf("%s unexpectedly small: w=%.3f h=%.3f d=%.3f", name, rep.Width, rep.Height, rep.Depth)
				}

				wantLens := "railswitch_lens_green"
				if thrown {
					wantLens = "railswitch_lens_red"
				}
				foundActiveLens := false

				for _, dr := range built.Drawables {
					for _, part := range dr.Parts {
						if part.Material.Name == wantLens {
							if part.Material.Emissive.X <= 0 && part.Material.Emissive.Y <= 0 && part.Material.Emissive.Z <= 0 {
								t.Fatalf("%s active lens %s has zero emissive", name, wantLens)
							}
							foundActiveLens = true
						}
						m := part.Mesh
						if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
							t.Fatalf("%s part %s has invalid buffer lengths", name, part.Material.Name)
						}
						if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
							t.Fatalf("%s part %s attribute count mismatch", name, part.Material.Name)
						}
						for i, p := range m.Positions {
							if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
								math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
								math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
								t.Fatalf("%s part %s non-finite position at %d", name, part.Material.Name, i)
							}
						}
						for i, uv := range m.UVs {
							if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
								math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
								t.Fatalf("%s part %s non-finite UV at %d", name, part.Material.Name, i)
							}
						}
						for i, n := range m.Normals {
							l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
							if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
								t.Fatalf("%s part %s non-unit normal at %d: len=%v", name, part.Material.Name, i, l)
							}
						}
						maxIdx := uint32(len(m.Positions))
						for i, idx := range m.Indices {
							if idx >= maxIdx {
								t.Fatalf("%s part %s index out of range at %d: %d >= %d", name, part.Material.Name, i, idx, maxIdx)
							}
						}
					}
				}
				if !foundActiveLens {
					t.Fatalf("%s missing active emissive lens material %q (got %v)", name, wantLens, rep.Materials)
				}
			})
		}
	}
}

func TestMeshRailSwitchFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: two identical builds produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mrswOptions{
		Style:  "harp",
		Thrown: true,
		Seed:   77,
	}
	if _, err := mrswWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mrswWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Thrown toggle check: throw rod extends further in +X when thrown=true across all styles.
	for _, style := range []string{"harp", "minecart", "motor"} {
		_, repNormal, err := mrswBuild(mrswOptions{Style: style, Thrown: false, Seed: 1})
		if err != nil {
			t.Fatalf("build %s normal: %v", style, err)
		}
		_, repThrown, err := mrswBuild(mrswOptions{Style: style, Thrown: true, Seed: 1})
		if err != nil {
			t.Fatalf("build %s thrown: %v", style, err)
		}
		if repThrown.BoundsMax[0] <= repNormal.BoundsMax[0]+0.04 {
			t.Fatalf("expected %s thrown rod to extend +X: normal=%.4f thrown=%.4f", style, repNormal.BoundsMax[0], repThrown.BoundsMax[0])
		}
	}

	// Custom dimensions check (non-uniform scaling) + unit normal preservation.
	builtScaled, repScaled, err := mrswBuild(mrswOptions{
		Style:  "motor",
		Width:  1.80,
		Depth:  1.10,
		Height: 0.95,
		Thrown: false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(repScaled.Width-1.80) > 1e-3 || math.Abs(repScaled.Depth-1.10) > 1e-3 || math.Abs(repScaled.Height-0.95) > 1e-3 {
		t.Fatalf("scaled bounds mismatch: got %.4fx%.4fx%.4f", repScaled.Width, repScaled.Height, repScaled.Depth)
	}
	for _, part := range builtScaled.Drawables[0].Parts {
		for i, n := range part.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("non-unit normal after non-uniform scale in %s at %d: len=%v", part.Material.Name, i, l)
			}
		}
	}

	// Different seeds produce distinct GLB bytes.
	outSeed1 := filepath.Join(dir, "seed1.glb")
	outSeed2 := filepath.Join(dir, "seed2.glb")
	if _, err := mrswWriteGLB(outSeed1, mrswOptions{Style: "minecart", Seed: 1}); err != nil {
		t.Fatalf("write seed1: %v", err)
	}
	if _, err := mrswWriteGLB(outSeed2, mrswOptions{Style: "minecart", Seed: 999}); err != nil {
		t.Fatalf("write seed2: %v", err)
	}
	b1, _ := os.ReadFile(outSeed1)
	b2, _ := os.ReadFile(outSeed2)
	if bytes.Equal(b1, b2) {
		t.Fatalf("expected different seeds to produce distinct GLB bytes")
	}
}

func TestMeshRailSwitchCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHarp := filepath.Join(dir, "harp_switch.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "railswitch",
		"-style", "harp",
		"-thrown=1",
		"-seed", "11",
		"-json",
		"-o", outHarp,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh railswitch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrswResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHarp ||
		doc.Style != "harp" || !doc.Thrown || doc.Seed != 11 ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHarp)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for minecart with -thrown=0.
	outMine := filepath.Join(dir, "minecart_switch.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "railswitch",
		"-style", "minecart",
		"-thrown=0",
		"-o", outMine,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh railswitch minecart exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMine) || !strings.Contains(stdout.String(), "style=minecart") || !strings.Contains(stdout.String(), "thrown=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRailSwitchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "railswitch"}},
		{name: "bad_style", args: []string{"gen", "mesh", "railswitch", "-o", outPath, "-style", "unknown"}},
		{name: "neg_width", args: []string{"gen", "mesh", "railswitch", "-o", outPath, "-width", "-1"}},
		{name: "neg_depth", args: []string{"gen", "mesh", "railswitch", "-o", outPath, "-depth", "-0.5"}},
		{name: "neg_height", args: []string{"gen", "mesh", "railswitch", "-o", outPath, "-height", "-2"}},
		{name: "extra_pos", args: []string{"gen", "mesh", "railswitch", "-o", outPath, "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
