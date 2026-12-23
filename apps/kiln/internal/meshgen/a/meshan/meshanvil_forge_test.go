package meshan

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

func TestMeshAnvilForgeAllStylesJSON(t *testing.T) {
	cases := []struct {
		value        string
		style        string
		minMaterials int
		wantWidth    float64
		wantDepth    float64
		wantHeight   float64
	}{
		{"blacksmith", "blacksmith", 7, 1.15, 0.85, 0.96},
		{"runic-plinth", "dwarven", 7, 1.40, 0.95, 1.08},
		{"camp", "camp", 7, 1.05, 0.78, 0.88},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "anvil",
				"-o", outPath,
				"-style", tc.value,
				"-tools=true",
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh anvil %s exit %d, stderr=%s stdout=%s",
					tc.style, code, stderr.String(), stdout.String())
			}

			var doc manvfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.style || !doc.Tools || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if len(doc.Materials) < tc.minMaterials || doc.Submeshes != len(doc.Materials) ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if math.Abs(doc.Width-tc.wantWidth) > 1e-3 ||
				math.Abs(doc.Depth-tc.wantDepth) > 1e-3 ||
				math.Abs(doc.Height-tc.wantHeight) > 1e-3 {
				t.Fatalf("dimensions = %.4fx%.4fx%.4f, want %.4fx%.4fx%.4f",
					doc.Width, doc.Depth, doc.Height, tc.wantWidth, tc.wantDepth, tc.wantHeight)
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

func TestMeshAnvilForgeMeshValidity(t *testing.T) {
	for _, style := range manvfStyles() {
		for _, tools := range []bool{true, false} {
			for _, lit := range []bool{true, false} {
				name := style
				if tools {
					name += "_tools"
				} else {
					name += "_notools"
				}
				if lit {
					name += "_lit"
				} else {
					name += "_unlit"
				}
				t.Run(name, func(t *testing.T) {
					built, rep, err := manvfBuildScene(manvfOptions{
						Style: style,
						Tools: tools,
						Lit:   lit,
						Seed:  7,
					})
					if err != nil {
						t.Fatalf("manvfBuildScene(%s): %v", name, err)
					}
					if rep.Vertices == 0 || rep.Triangles == 0 {
						t.Fatalf("empty mesh for %s", name)
					}
					if math.Abs(rep.BoundsMin[1]) > 1e-4 {
						t.Fatalf("not grounded at y=0: BoundsMin[1]=%v", rep.BoundsMin[1])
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
}

func TestMeshAnvilForgeToolsAndLitToggle(t *testing.T) {
	for _, style := range manvfStyles() {
		withTools, withRep, err := manvfBuildScene(manvfOptions{Style: style, Tools: true, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("withTools %s: %v", style, err)
		}
		noTools, noToolsRep, err := manvfBuildScene(manvfOptions{Style: style, Tools: false, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("noTools %s: %v", style, err)
		}
		if withRep.Triangles <= noToolsRep.Triangles {
			t.Fatalf("style %s: tools=true tris (%d) should exceed tools=false tris (%d)",
				style, withRep.Triangles, noToolsRep.Triangles)
		}
		if len(noTools.Drawables) == 0 {
			t.Fatalf("style %s: noTools drawable missing", style)
		}

		unlitBuilt, _, err := manvfBuildScene(manvfOptions{Style: style, Tools: true, Lit: false, Seed: 3})
		if err != nil {
			t.Fatalf("unlit %s: %v", style, err)
		}

		litGlow := false
		for _, p := range withTools.Drawables[0].Parts {
			if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
				litGlow = true
			}
		}
		if !litGlow {
			t.Fatalf("style %s with -tools=true -lit=true has no emissive material", style)
		}

		for _, p := range unlitBuilt.Drawables[0].Parts {
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("style %s with -lit=false unexpectedly has emissive material %s: %+v",
					style, p.Material.Name, p.Material.Emissive)
			}
		}
	}
}

func TestMeshAnvilForgeDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "anvil",
			"-o", p,
			"-style", "runic-plinth",
			"-length", "1.6",
			"-depth", "1.1",
			"-height", "1.25",
			"-tools=true",
			"-lit=true",
			"-seed", "99",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "style=runic-plinth") || !strings.Contains(out, "tools=true") || !strings.Contains(out, "lit=true") {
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
	_, rep, err := manvfBuildScene(manvfOptions{
		Style:  "dwarven",
		Width:  1.6,
		Depth:  1.1,
		Height: 1.25,
		Tools:  true,
		Lit:    true,
		Seed:   99,
	})
	if err != nil {
		t.Fatalf("manvfBuildScene custom dims: %v", err)
	}
	if math.Abs(rep.Width-1.6) > 1e-3 || math.Abs(rep.Depth-1.1) > 1e-3 || math.Abs(rep.Height-1.25) > 1e-3 {
		t.Fatalf("unexpected custom dimensions: got %.4fx%.4fx%.4f, want 1.6x1.1x1.25",
			rep.Width, rep.Depth, rep.Height)
	}

	// Different seeds should vary organic bark/coal geometry.
	outS1 := filepath.Join(dir, "s1.glb")
	outS2 := filepath.Join(dir, "s2.glb")
	if _, err := manvfWriteGLB(outS1, manvfOptions{Style: "camp", Tools: true, Lit: true, Seed: 1}); err != nil {
		t.Fatalf("seed 1: %v", err)
	}
	if _, err := manvfWriteGLB(outS2, manvfOptions{Style: "camp", Tools: true, Lit: true, Seed: 2}); err != nil {
		t.Fatalf("seed 2: %v", err)
	}
	b1, _ := os.ReadFile(outS1)
	b2, _ := os.ReadFile(outS2)
	if bytes.Equal(b1, b2) {
		t.Fatalf("expected different seeds to produce distinct camp coal geometry")
	}
}

func TestMeshAnvilForgeErrors(t *testing.T) {
	dir := t.TempDir()
	goodOut := filepath.Join(dir, "anvil.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "anvil", "-style", "blacksmith"}},
		{"bad_extension", []string{"gen", "mesh", "anvil", "-style", "blacksmith", "-o", filepath.Join(dir, "anvil.obj")}},
		{"bad_style", []string{"gen", "mesh", "anvil", "-o", goodOut, "-style", "elven"}},
		{"length_too_small", []string{"gen", "mesh", "anvil", "-style", "blacksmith", "-o", goodOut, "-length", "0.05"}},
		{"depth_too_large", []string{"gen", "mesh", "anvil", "-style", "blacksmith", "-o", goodOut, "-depth", "99"}},
		{"height_negative", []string{"gen", "mesh", "anvil", "-style", "blacksmith", "-o", goodOut, "-height", "-1"}},
		{"positional_arg", []string{"gen", "mesh", "anvil", "-style", "blacksmith", "-o", goodOut, "extra"}},
		{"stand_with_station", []string{"gen", "mesh", "anvil", "-style", "camp", "-o", goodOut, "-stand"}},
		{"tools_with_london", []string{"gen", "mesh", "anvil", "-style", "london", "-o", goodOut, "-tools=false"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
