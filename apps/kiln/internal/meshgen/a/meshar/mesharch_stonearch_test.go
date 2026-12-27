package meshar

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshStoneArchAllStylesAndMeshValidity(t *testing.T) {
	cases := []struct {
		style        string
		wantSubmesh  int
		wantMaterial string
	}{
		{style: "roman", wantSubmesh: 4, wantMaterial: "carved_travertine"},
		{style: "gothic", wantSubmesh: 5, wantMaterial: "forged_iron"},
		{style: "canyon", wantSubmesh: 4, wantMaterial: "canyon_sandstone"},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := msarOptions{
				Style:  tc.style,
				Width:  msarDefaultWidth,
				Depth:  msarDefaultDepth,
				Height: msarDefaultHeight,
				Seed:   42,
			}
			built, rep, err := msarBuild(opts)
			if err != nil {
				t.Fatalf("msarBuild(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, tc.style)
			}
			if rep.Submeshes != tc.wantSubmesh {
				t.Fatalf("%s: expected %d submeshes, got %d (%v)", tc.style, tc.wantSubmesh, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", tc.style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", tc.style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= opts.Height*0.8 {
				t.Fatalf("%s: expected height near %v, got maxY=%v", tc.style, opts.Height, rep.BoundsMax[1])
			}

			foundMat := false
			for _, m := range rep.Materials {
				if m == tc.wantMaterial {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s: expected material %q in %v", tc.style, tc.wantMaterial, rep.Materials)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", tc.style, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", tc.style, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", tc.style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", tc.style, part.Material.Name, i)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d", tc.style, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := msarLen(n)
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", tc.style, part.Material.Name, i, l)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", tc.style, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshStoneArchDimensionProportions(t *testing.T) {
	dims := []struct {
		name   string
		width  float64
		depth  float64
		height float64
	}{
		{name: "compact", width: 2.2, depth: 0.8, height: 2.8},
		{name: "wide_low", width: 10.0, depth: 2.0, height: 4.0},
		{name: "tall_monumental", width: 7.5, depth: 3.2, height: 12.0},
	}

	for _, style := range []string{"roman", "gothic", "canyon"} {
		for _, d := range dims {
			t.Run(style+"_"+d.name, func(t *testing.T) {
				_, rep, err := msarBuild(msarOptions{
					Style:  style,
					Width:  d.width,
					Depth:  d.depth,
					Height: d.height,
					Seed:   7,
				})
				if err != nil {
					t.Fatalf("msarBuild(%s, %s): %v", style, d.name, err)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-5 {
					t.Fatalf("%s/%s: not grounded at y=0, minY=%v", style, d.name, rep.BoundsMin[1])
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
					t.Fatalf("%s/%s: unexpected geometry summary: %+v", style, d.name, rep)
				}
			})
		}
	}
}

func TestMeshStoneArchDeterminism(t *testing.T) {
	for _, style := range []string{"roman", "gothic", "canyon"} {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outA := filepath.Join(dir, "a.glb")
			outB := filepath.Join(dir, "b.glb")
			outC := filepath.Join(dir, "c.glb")

			opts1 := msarOptions{Style: style, Width: 5.6, Depth: 1.8, Height: 6.2, Seed: 101}
			opts2 := msarOptions{Style: style, Width: 5.6, Depth: 1.8, Height: 6.2, Seed: 202}

			if _, err := msarWriteGLB(outA, opts1); err != nil {
				t.Fatalf("write a: %v", err)
			}
			if _, err := msarWriteGLB(outB, opts1); err != nil {
				t.Fatalf("write b: %v", err)
			}
			if _, err := msarWriteGLB(outC, opts2); err != nil {
				t.Fatalf("write c: %v", err)
			}

			bytesA, err := os.ReadFile(outA)
			if err != nil {
				t.Fatalf("read a: %v", err)
			}
			bytesB, err := os.ReadFile(outB)
			if err != nil {
				t.Fatalf("read b: %v", err)
			}
			bytesC, err := os.ReadFile(outC)
			if err != nil {
				t.Fatalf("read c: %v", err)
			}

			if !bytes.Equal(bytesA, bytesB) {
				t.Fatalf("%s: expected identical GLB bytes for same seed", style)
			}
			if bytes.Equal(bytesA, bytesC) {
				t.Fatalf("%s: expected distinct GLB bytes for different seeds", style)
			}
		})
	}
}

func TestMeshStoneArchCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGothic := filepath.Join(dir, "gothic.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{msarCommand}, []string{
		"gen", "mesh", "arch",
		"-style", "gothic",
		"-width", "6.0",
		"-depth", "2.0",
		"-height", "7.0",
		"-seed", "19",
		"-json",
		"-o", outGothic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh arch gothic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msarResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGothic ||
		doc.Style != "gothic" || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outGothic)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in gothic GLB, got %d", len(g.Materials))
	}

	// Plain text output check for canyon style.
	outCanyon := filepath.Join(dir, "canyon.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{msarCommand}, []string{
		"gen", "mesh", "arch",
		"-style", "canyon",
		"-o", outCanyon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh arch canyon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCanyon) ||
		!strings.Contains(stdout.String(), "style=canyon") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshStoneArchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "arch"},
		{"gen", "mesh", "arch", "extra.glb", "-o", outPath},
		{"gen", "mesh", "arch", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "arch", "-width", "0", "-o", outPath},
		{"gen", "mesh", "arch", "-width", "100", "-o", outPath},
		{"gen", "mesh", "arch", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "arch", "-depth", "50", "-o", outPath},
		{"gen", "mesh", "arch", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "arch", "-height", "99", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{msarCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
