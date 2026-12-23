package meshgo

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

func TestMeshGolfCartAllStyles(t *testing.T) {
	styles := []string{"course", "utility", "shuttle"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mglfcBuild(mglfcOptions{
				Style: style,
				Roof:  true,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mglfcBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 7 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.Width < 1.0 || rep.Depth < 2.0 || rep.Height < 1.5 {
				t.Fatalf("%s unexpectedly small dimensions: w=%.2f d=%.2f h=%.2f", style, rep.Width, rep.Depth, rep.Height)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("%s part %q has 0 vertices", style, p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %q attribute length mismatch: pos=%d norm=%d uv=%d",
							style, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %q invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %q non-finite pos[%d]=%v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %q non-unit normal[%d] len=%v", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %q non-finite uv[%d]=%v", style, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", style, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}

			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := mglfcWriteGLB(outPath, mglfcOptions{Style: style, Roof: true, Lit: true, Seed: 42}); err != nil {
				t.Fatalf("mglfcWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb(%s): %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("%s GLB material count=%d, want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshGolfCartRoofLitAndDimensions(t *testing.T) {
	builtRoof, repRoof, err := mglfcBuild(mglfcOptions{
		Style: "course",
		Roof:  true,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("roof build: %v", err)
	}

	builtOpen, repOpen, err := mglfcBuild(mglfcOptions{
		Style: "course",
		Roof:  false,
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}

	if repOpen.Triangles >= repRoof.Triangles {
		t.Fatalf("expected fewer triangles without roof: open=%d roof=%d", repOpen.Triangles, repRoof.Triangles)
	}
	if repOpen.Height >= repRoof.Height-0.2 {
		t.Fatalf("expected lower height without roof: open=%.3f roof=%.3f", repOpen.Height, repRoof.Height)
	}
	for _, mName := range repOpen.Materials {
		if mName == "golfcart_glass" {
			t.Fatalf("did not expect windshield glass material when -roof=false")
		}
	}

	// Verify emissive headlights/taillights respond to -lit.
	hasLitEmissive := false
	for _, p := range builtRoof.Drawables[0].Parts {
		if p.Material.Name == "golfcart_headlight" && p.Material.Emissive.X > 0.5 {
			hasLitEmissive = true
		}
	}
	if !hasLitEmissive {
		t.Fatalf("expected emissive headlight when -lit=true")
	}
	for _, p := range builtOpen.Drawables[0].Parts {
		if (p.Material.Name == "golfcart_headlight" || p.Material.Name == "golfcart_taillight") &&
			(p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0) {
			t.Fatalf("expected zero emissive for %s when -lit=false, got %v", p.Material.Name, p.Material.Emissive)
		}
	}

	// Verify explicit dimension overrides produce exact bounds and stay grounded.
	builtCustom, repCustom, err := mglfcBuild(mglfcOptions{
		Style:  "shuttle",
		Width:  1.40,
		Depth:  3.40,
		Height: 2.05,
		Roof:   true,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("custom dimensions build: %v", err)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom cart not grounded: boundsMin=%v", repCustom.BoundsMin)
	}
	if math.Abs(repCustom.Width-1.40) > 1e-3 || math.Abs(repCustom.Depth-3.40) > 1e-3 || math.Abs(repCustom.Height-2.05) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got (%.4f, %.4f, %.4f), want (1.40, 3.40, 2.05)",
			repCustom.Width, repCustom.Depth, repCustom.Height)
	}
	for _, p := range builtCustom.Drawables[0].Parts {
		for i, n := range p.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("scaled part %q non-unit normal[%d] len=%v", p.Material.Name, i, l)
			}
		}
	}
}

func TestMeshGolfCartDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mglfcOptions{
		Style: "utility",
		Roof:  true,
		Lit:   true,
		Seed:  99,
	}
	if _, err := mglfcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mglfcWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshGolfCartCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCourse := filepath.Join(dir, "course.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "golfcart",
		"-style", "course",
		"-width", "1.25",
		"-depth", "2.45",
		"-height", "1.80",
		"-roof=true",
		"-lit=true",
		"-seed", "12",
		"-json",
		"-o", outCourse,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh golfcart course exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mglfcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCourse ||
		doc.Style != "course" || !doc.Roof || !doc.Lit ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCourse)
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

	// Plain text run for utility style.
	outUtility := filepath.Join(dir, "utility.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "golfcart",
		"-style", "utility",
		"-roof=false",
		"-o", outUtility,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh golfcart utility exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outUtility) || !strings.Contains(stdout.String(), "style=utility") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGolfCartCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "golfcart"},
		{"gen", "mesh", "golfcart", "extra.glb", "-o", outPath},
		{"gen", "mesh", "golfcart", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "golfcart", "-width", "0", "-o", outPath},
		{"gen", "mesh", "golfcart", "-width", "-1.2", "-o", outPath},
		{"gen", "mesh", "golfcart", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "golfcart", "-depth", "-2.0", "-o", outPath},
		{"gen", "mesh", "golfcart", "-height", "0", "-o", outPath},
		{"gen", "mesh", "golfcart", "-height", "-1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
