package meshli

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

func TestMeshLighthouseBeaconAllStylesJSON(t *testing.T) {
	cases := []struct {
		style        string
		defaultColor string
		minMaterials int
		wantHeight   float64
	}{
		{"fresnel", "amber", 6, 6.8},
		{"breakwater", "red", 7, 8.5},
		{"firebeacon", "amber", 5, 5.8},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "lighthousebeacon",
				"-o", outPath,
				"-style", tc.style,
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh lighthousebeacon %s exit %d, stderr=%s stdout=%s",
					tc.style, code, stderr.String(), stdout.String())
			}

			var doc mlhbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.style || doc.BeaconColor != tc.defaultColor || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if len(doc.Materials) < tc.minMaterials || doc.Submeshes != len(doc.Materials) ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if math.Abs(doc.BoundsMax[1]-tc.wantHeight) > 1e-3 {
				t.Fatalf("BoundsMax[1] = %v, want ~%v", doc.BoundsMax[1], tc.wantHeight)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != len(doc.Materials) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(doc.Materials))
			}
		})
	}
}

func TestMeshLighthouseBeaconMeshValidity(t *testing.T) {
	for _, style := range mlhbStyles() {
		for _, lit := range []bool{true, false} {
			name := style + "_unlit"
			if lit {
				name = style + "_lit"
			}
			t.Run(name, func(t *testing.T) {
				built, rep, err := mlhbBuildScene(mlhbOptions{
					Style: style,
					Lit:   lit,
					Seed:  7,
				})
				if err != nil {
					t.Fatalf("mlhbBuildScene(%s): %v", name, err)
				}
				if rep.Vertices == 0 || rep.Triangles == 0 {
					t.Fatalf("empty mesh for %s", name)
				}
				for _, d := range built.Drawables {
					for _, p := range d.Parts {
						nPos := len(p.Mesh.Positions)
						if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
							t.Fatalf("attribute count mismatch in %s/%s: pos=%d norm=%d uv=%d",
								name, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
						}
						if len(p.Mesh.Indices)%3 != 0 {
							t.Fatalf("indices not multiple of 3 in %s/%s", name, p.Material.Name)
						}
						for i, v := range p.Mesh.Positions {
							if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
								math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
								math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
								t.Fatalf("non-finite position at %d in %s/%s: %v", i, name, p.Material.Name, v)
							}
						}
						for i, uv := range p.Mesh.UVs {
							if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
								math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
								t.Fatalf("non-finite uv at %d in %s/%s: %v", i, name, p.Material.Name, uv)
							}
						}
						for i, n := range p.Mesh.Normals {
							l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
							if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
								t.Fatalf("non-unit normal at %d in %s/%s: %v (len=%v)", i, name, p.Material.Name, n, l)
							}
						}
						for i, idx := range p.Mesh.Indices {
							if int(idx) >= nPos {
								t.Fatalf("index %d out of range (%d >= %d) in %s/%s", i, idx, nPos, name, p.Material.Name)
							}
						}
					}
				}
			})
		}
	}
}

func TestMeshLighthouseBeaconLitToggle(t *testing.T) {
	for _, style := range mlhbStyles() {
		litBuilt, litRep, err := mlhbBuildScene(mlhbOptions{Style: style, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("lit build %s: %v", style, err)
		}
		unlitBuilt, unlitRep, err := mlhbBuildScene(mlhbOptions{Style: style, Lit: false, Seed: 3})
		if err != nil {
			t.Fatalf("unlit build %s: %v", style, err)
		}

		litGlow := false
		for _, p := range litBuilt.Drawables[0].Parts {
			if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
				litGlow = true
			}
		}
		if !litGlow {
			t.Fatalf("style %s with -lit=true has no emissive material", style)
		}

		for _, p := range unlitBuilt.Drawables[0].Parts {
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("style %s with -lit=false unexpectedly has emissive material %s: %+v",
					style, p.Material.Name, p.Material.Emissive)
			}
		}

		if style == "firebeacon" && litRep.Triangles <= unlitRep.Triangles {
			t.Fatalf("firebeacon lit triangles (%d) should exceed unlit triangles (%d)",
				litRep.Triangles, unlitRep.Triangles)
		}
	}
}

func TestMeshLighthouseBeaconDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "lighthousebeacon",
			"-o", p,
			"-style", "breakwater",
			"-width", "4.0",
			"-depth", "3.6",
			"-height", "10.0",
			"-beacon-color", "green",
			"-seed", "99",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "style=breakwater") || !strings.Contains(out, "color=green") {
			t.Fatalf("unexpected plain output: %q", out)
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
		t.Fatalf("non-deterministic GLB output (lenA=%d, lenB=%d)", len(bytesA), len(bytesB))
	}

	// Verify requested non-uniform dimensions are honored cleanly.
	_, rep, err := mlhbBuildScene(mlhbOptions{
		Style:       "breakwater",
		Width:       4.0,
		Depth:       3.6,
		Height:      10.0,
		Lit:         true,
		BeaconColor: "green",
		Seed:        99,
	})
	if err != nil {
		t.Fatalf("mlhbBuildScene custom dims: %v", err)
	}
	if math.Abs(rep.Width-4.0) > 1e-3 || math.Abs(rep.Depth-3.6) > 1e-3 || math.Abs(rep.Height-10.0) > 1e-3 {
		t.Fatalf("unexpected custom dimensions: got %.4fx%.4fx%.4f, want 4.0x3.6x10.0",
			rep.Width, rep.Depth, rep.Height)
	}

	// Different seed should vary rock/flame geometry on firebeacon.
	outS1 := filepath.Join(dir, "s1.glb")
	outS2 := filepath.Join(dir, "s2.glb")
	if _, err := mlhbWriteGLB(outS1, mlhbOptions{Style: "firebeacon", Lit: true, Seed: 1}); err != nil {
		t.Fatalf("seed 1: %v", err)
	}
	if _, err := mlhbWriteGLB(outS2, mlhbOptions{Style: "firebeacon", Lit: true, Seed: 2}); err != nil {
		t.Fatalf("seed 2: %v", err)
	}
	b1, _ := os.ReadFile(outS1)
	b2, _ := os.ReadFile(outS2)
	if bytes.Equal(b1, b2) {
		t.Fatalf("expected different seeds to produce distinct firebeacon geometry")
	}
}

func TestMeshLighthouseBeaconErrors(t *testing.T) {
	dir := t.TempDir()
	goodOut := filepath.Join(dir, "beacon.glb")
	cases := [][]string{
		{"gen", "mesh", "lighthousebeacon"},
		{"gen", "mesh", "lighthousebeacon", "-o", goodOut, "extra"},
		{"gen", "mesh", "lighthousebeacon", "-o", filepath.Join(dir, "beacon.obj")},
		{"gen", "mesh", "lighthousebeacon", "-o", goodOut, "-style", "unknown"},
		{"gen", "mesh", "lighthousebeacon", "-o", goodOut, "-width", "-1"},
		{"gen", "mesh", "lighthousebeacon", "-o", goodOut, "-depth", "99"},
		{"gen", "mesh", "lighthousebeacon", "-o", goodOut, "-height", "0.1"},
		{"gen", "mesh", "lighthousebeacon", "-o", goodOut, "-beacon-color", "purple"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected error for args %v, got ExitOK", args)
		}
	}
}
