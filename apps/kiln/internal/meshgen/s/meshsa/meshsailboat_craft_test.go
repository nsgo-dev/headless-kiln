package meshsa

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

func TestMeshSailboatCraftAllStylesAndMeshValidity(t *testing.T) {
	cases := []struct {
		style        string
		wantSubmesh  int
		wantMaterial string
	}{
		{style: "sloop", wantSubmesh: 6, wantMaterial: "fiberglass_hull"},
		{style: "cutter", wantSubmesh: 6, wantMaterial: "tanbark_canvas"},
		{style: "outrigger", wantSubmesh: 5, wantMaterial: "woven_pandanus"},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mslbcOptions{
				Style:  tc.style,
				Width:  mslbcDefaultWidth,
				Depth:  mslbcDefaultDepth,
				Height: mslbcDefaultHeight,
				Sail:   mslbcDefaultSail,
				Seed:   42,
			}
			built, rep, err := mslbcBuild(opts)
			if err != nil {
				t.Fatalf("mslbcBuild(%s): %v", tc.style, err)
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
			if rep.BoundsMax[1] <= opts.Height*0.85 {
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
						l := mslbcLen(n)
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

func TestMeshSailboatCraftSailVariationAndDimensions(t *testing.T) {
	dims := []struct {
		name   string
		width  float64
		depth  float64
		height float64
		sail   float64
	}{
		{name: "compact_flat", width: 1.6, depth: 4.5, height: 5.0, sail: 0.0},
		{name: "standard_full", width: 2.8, depth: 8.5, height: 9.6, sail: 1.0},
		{name: "ocean_cruiser", width: 5.2, depth: 16.0, height: 19.0, sail: 0.6},
	}

	for _, style := range []string{"sloop", "cutter", "outrigger"} {
		for _, d := range dims {
			t.Run(style+"_"+d.name, func(t *testing.T) {
				_, rep, err := mslbcBuild(mslbcOptions{
					Style:  style,
					Width:  d.width,
					Depth:  d.depth,
					Height: d.height,
					Sail:   d.sail,
					Seed:   7,
				})
				if err != nil {
					t.Fatalf("mslbcBuild(%s, %s): %v", style, d.name, err)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-5 {
					t.Fatalf("%s/%s: not grounded at y=0, minY=%v", style, d.name, rep.BoundsMin[1])
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
					t.Fatalf("%s/%s: unexpected geometry summary: %+v", style, d.name, rep)
				}
			})
		}

		// Verify -sail genuinely changes the billow geometry (distinct GLB output between sail=0 and sail=1).
		t.Run(style+"_sail_billow_diff", func(t *testing.T) {
			dir := t.TempDir()
			flatPath := filepath.Join(dir, "flat.glb")
			fullPath := filepath.Join(dir, "full.glb")
			optsFlat := mslbcOptions{Style: style, Width: 2.8, Depth: 8.5, Height: 9.6, Sail: 0.0, Seed: 11}
			optsFull := mslbcOptions{Style: style, Width: 2.8, Depth: 8.5, Height: 9.6, Sail: 1.0, Seed: 11}
			if _, err := mslbcWriteGLB(flatPath, optsFlat); err != nil {
				t.Fatalf("write flat: %v", err)
			}
			if _, err := mslbcWriteGLB(fullPath, optsFull); err != nil {
				t.Fatalf("write full: %v", err)
			}
			bFlat, err := os.ReadFile(flatPath)
			if err != nil {
				t.Fatalf("read flat: %v", err)
			}
			bFull, err := os.ReadFile(fullPath)
			if err != nil {
				t.Fatalf("read full: %v", err)
			}
			if bytes.Equal(bFlat, bFull) {
				t.Fatalf("%s: expected distinct GLB geometry for sail=0.0 vs sail=1.0", style)
			}
		})
	}
}

func TestMeshSailboatCraftDeterminism(t *testing.T) {
	for _, style := range []string{"sloop", "cutter", "outrigger"} {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outA := filepath.Join(dir, "a.glb")
			outB := filepath.Join(dir, "b.glb")
			outC := filepath.Join(dir, "c.glb")

			opts1 := mslbcOptions{Style: style, Width: 2.8, Depth: 8.5, Height: 9.6, Sail: 0.75, Seed: 101}
			opts2 := mslbcOptions{Style: style, Width: 2.8, Depth: 8.5, Height: 9.6, Sail: 0.75, Seed: 202}

			if _, err := mslbcWriteGLB(outA, opts1); err != nil {
				t.Fatalf("write a: %v", err)
			}
			if _, err := mslbcWriteGLB(outB, opts1); err != nil {
				t.Fatalf("write b: %v", err)
			}
			if _, err := mslbcWriteGLB(outC, opts2); err != nil {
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

func TestMeshSailboatCraftCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCutter := filepath.Join(dir, "cutter.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sailboat",
		"-style", "tanbark-cutter",
		"-width", "3.2",
		"-depth", "9.5",
		"-height", "10.8",
		"-sail", "0.85",
		"-seed", "19",
		"-json",
		"-o", outCutter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sailboat cutter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mslbcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCutter ||
		doc.Style != "cutter" || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outCutter)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in cutter GLB, got %d", len(g.Materials))
	}

	// Plain text output check for outrigger style.
	outProa := filepath.Join(dir, "outrigger.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sailboat",
		"-style", "outrigger",
		"-o", outProa,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sailboat outrigger exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outProa) ||
		!strings.Contains(stdout.String(), "style=outrigger") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSailboatCraftCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop"},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-width", "100", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-depth", "120", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-height", "120", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-sail", "-0.1", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-sail", "1.5", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "coastal-sloop", "-lit=false", "-o", outPath},
		{"gen", "mesh", "sailboat", "-style", "ketch", "-sail", "0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
