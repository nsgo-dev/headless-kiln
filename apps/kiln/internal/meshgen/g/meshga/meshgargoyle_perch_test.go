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

func TestMeshGargoylePerchAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"horned", "chimera", "mossy"}
	for _, style := range styles {
		for _, lit := range []bool{false, true} {
			name := style + "_unlit"
			if lit {
				name = style + "_lit"
			}
			t.Run(name, func(t *testing.T) {
				built, rep, err := mgrgpBuild(mgrgpOptions{
					Style: style,
					Wings: mgrgpDefaultWings,
					Lit:   lit,
					Seed:  42,
				})
				if err != nil {
					t.Fatalf("mgrgpBuild(%s, lit=%t): %v", style, lit, err)
				}
				if rep.Style != style || rep.Lit != lit {
					t.Fatalf("unexpected report header: %+v", rep)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
					t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", name, rep.Vertices, rep.Triangles, rep.Submeshes)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s not grounded at Y=0: boundsMin=%v", name, rep.BoundsMin)
				}
				if rep.Height <= 0.8 || rep.Width <= 0.5 || rep.Depth <= 0.6 {
					t.Fatalf("%s unexpectedly small: w=%.3f h=%.3f d=%.3f", name, rep.Width, rep.Height, rep.Depth)
				}

				foundEyeMat := false
				foundMoss := false
				for _, dr := range built.Drawables {
					for _, part := range dr.Parts {
						if part.Material.Name == "gargoyle_abbey_moss" {
							foundMoss = true
						}
						isEyeMat := strings.HasSuffix(part.Material.Name, "_glow") || part.Material.Name == "gargoyle_obsidian_socket"
						if isEyeMat {
							foundEyeMat = true
							hasEmissive := part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0
							if lit && !hasEmissive {
								t.Fatalf("%s lit eye material %s has zero emissive", name, part.Material.Name)
							}
							if !lit && hasEmissive {
								t.Fatalf("%s unlit eye material %s unexpectedly has emissive %v", name, part.Material.Name, part.Material.Emissive)
							}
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
				if !foundEyeMat {
					t.Fatalf("%s missing eye/lantern glow material (got %v)", name, rep.Materials)
				}
				if style == "mossy" && !foundMoss {
					t.Fatalf("%s missing moss material (got %v)", name, rep.Materials)
				}
			})
		}
	}
}

func TestMeshGargoylePerchFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: two identical builds produce identical GLB bytes.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mgrgpOptions{
		Style: "horned",
		Wings: 0.72,
		Lit:   true,
		Seed:  77,
	}
	if _, err := mgrgpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgrgpWriteGLB(outB, opts); err != nil {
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

	// Wing spread check: wings=1.0 produces a substantially wider wingspan than wings=0.0 across all styles.
	for _, style := range []string{"horned", "chimera", "mossy"} {
		_, repFolded, err := mgrgpBuild(mgrgpOptions{Style: style, Wings: 0.0, Seed: 1})
		if err != nil {
			t.Fatalf("build %s folded: %v", style, err)
		}
		_, repSpread, err := mgrgpBuild(mgrgpOptions{Style: style, Wings: 1.0, Seed: 1})
		if err != nil {
			t.Fatalf("build %s spread: %v", style, err)
		}
		if repSpread.Width <= repFolded.Width+0.25 {
			t.Fatalf("expected %s wings=1.0 to expand width: folded=%.4f spread=%.4f", style, repFolded.Width, repSpread.Width)
		}
	}

	// Custom dimensions check (non-uniform scaling) + unit normal preservation.
	builtScaled, repScaled, err := mgrgpBuild(mgrgpOptions{
		Style:  "chimera",
		Width:  1.65,
		Depth:  1.95,
		Height: 1.40,
		Wings:  0.80,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(repScaled.Width-1.65) > 1e-3 || math.Abs(repScaled.Depth-1.95) > 1e-3 || math.Abs(repScaled.Height-1.40) > 1e-3 {
		t.Fatalf("scaled bounds mismatch: got %.4fx%.4fx%.4f", repScaled.Width, repScaled.Height, repScaled.Depth)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded at Y=0: boundsMin=%v", repScaled.BoundsMin)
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
	if _, err := mgrgpWriteGLB(outSeed1, mgrgpOptions{Style: "mossy", Wings: 0.65, Seed: 1}); err != nil {
		t.Fatalf("write seed1: %v", err)
	}
	if _, err := mgrgpWriteGLB(outSeed2, mgrgpOptions{Style: "mossy", Wings: 0.65, Seed: 999}); err != nil {
		t.Fatalf("write seed2: %v", err)
	}
	b1, _ := os.ReadFile(outSeed1)
	b2, _ := os.ReadFile(outSeed2)
	if bytes.Equal(b1, b2) {
		t.Fatalf("expected different seeds to produce distinct GLB bytes")
	}
}

func TestMeshGargoylePerchCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHorned := filepath.Join(dir, "horned_gargoyle.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gargoyle",
		"-preset", "horned",
		"-wings", "0.85",
		"-lit=1",
		"-seed", "19",
		"-json",
		"-o", outHorned,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gargoyle horned exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrgpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHorned ||
		doc.Style != "horned" || math.Abs(doc.Wings-0.85) > 1e-6 || !doc.Lit || doc.Seed != 19 ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHorned)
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

	// Plain text run for mossy with -lit=0.
	outMossy := filepath.Join(dir, "mossy_gargoyle.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gargoyle",
		"-preset", "mossy-abbey",
		"-wings", "0.40",
		"-lit=0",
		"-o", outMossy,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gargoyleperch mossy exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMossy) || !strings.Contains(stdout.String(), "preset=mossy-abbey") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGargoylePerchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "gargoyle", "-preset", "horned"}},
		{name: "bad_preset", args: []string{"gen", "mesh", "gargoyle", "-o", outPath, "-preset", "unknown"}},
		{name: "scale_on_horned", args: []string{"gen", "mesh", "gargoyle", "-o", outPath, "-preset", "horned", "-scale", "2"}},
		{name: "wings_on_perched", args: []string{"gen", "mesh", "gargoyle", "-o", outPath, "-preset", "perched", "-wings", "0.5"}},
		{name: "neg_width", args: []string{"gen", "mesh", "gargoyle", "-preset", "horned", "-o", outPath, "-width", "-1"}},
		{name: "neg_depth", args: []string{"gen", "mesh", "gargoyle", "-preset", "horned", "-o", outPath, "-depth", "-0.5"}},
		{name: "neg_height", args: []string{"gen", "mesh", "gargoyle", "-preset", "horned", "-o", outPath, "-height", "-2"}},
		{name: "wings_neg", args: []string{"gen", "mesh", "gargoyle", "-preset", "horned", "-o", outPath, "-wings", "-0.1"}},
		{name: "wings_gt1", args: []string{"gen", "mesh", "gargoyle", "-preset", "horned", "-o", outPath, "-wings", "1.2"}},
		{name: "extra_pos", args: []string{"gen", "mesh", "gargoyle", "-preset", "horned", "-o", outPath, "extra"}},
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
