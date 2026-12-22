package meshwa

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

func TestMeshWarehouseBayStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mwrhbStylePallet, 8},
		{mwrhbStyleCantilever, 7},
		{mwrhbStyleMezzanine, 8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "warehousebay",
				"-style", tc.name,
				"-material", "industrial",
				"-levels", "3",
				"-fill", "0.85",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwrhbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			defW, defD, defH := mwrhbDefaultDims(tc.name)
			built, _, err := mwrhbBuildScene(mwrhbOptions{
				Style:    tc.name,
				Material: mwrhbMatIndustrial,
				Width:    defW,
				Depth:    defD,
				Height:   defH,
				Levels:   3,
				Fill:     0.85,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mwrhbBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshWarehouseBayDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "warehousebay",
			"-style", "pallet",
			"-material", "logistics",
			"-width", "3.4",
			"-depth", "1.3",
			"-height", "5.0",
			"-levels", "4",
			"-fill", "0.75",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("pallet run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=pallet") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// -fill variation: empty (0.0) vs full (1.0) changes triangle counts for every style.
	for _, style := range []string{mwrhbStylePallet, mwrhbStyleCantilever, mwrhbStyleMezzanine} {
		w, d, h := mwrhbDefaultDims(style)
		_, repEmpty, err := mwrhbBuildScene(mwrhbOptions{
			Style: style, Material: mwrhbMatIndustrial, Width: w, Depth: d, Height: h, Levels: 3, Fill: 0.0, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("mwrhbBuildScene(%s empty): %v", style, err)
		}
		_, repFull, err := mwrhbBuildScene(mwrhbOptions{
			Style: style, Material: mwrhbMatIndustrial, Width: w, Depth: d, Height: h, Levels: 3, Fill: 1.0, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("mwrhbBuildScene(%s full): %v", style, err)
		}
		if repFull.Triangles <= repEmpty.Triangles {
			t.Fatalf("style %s: expected fill=1.0 (%d tris) > fill=0.0 (%d tris)", style, repFull.Triangles, repEmpty.Triangles)
		}
	}

	// -levels variation: 2 vs 5 levels increases geometry.
	_, repL2, err := mwrhbBuildScene(mwrhbOptions{
		Style: mwrhbStylePallet, Material: mwrhbMatIndustrial, Width: 3.0, Depth: 1.2, Height: 5.2, Levels: 2, Fill: 0.0, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mwrhbBuildScene levels=2: %v", err)
	}
	_, repL5, err := mwrhbBuildScene(mwrhbOptions{
		Style: mwrhbStylePallet, Material: mwrhbMatIndustrial, Width: 3.0, Depth: 1.2, Height: 5.2, Levels: 5, Fill: 0.0, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mwrhbBuildScene levels=5: %v", err)
	}
	if repL5.Triangles <= repL2.Triangles {
		t.Fatalf("expected levels=5 (%d tris) > levels=2 (%d tris)", repL5.Triangles, repL2.Triangles)
	}

	// -lit variation: toggling -lit=false removes emissive materials.
	_, repLit, err := mwrhbBuildScene(mwrhbOptions{
		Style: mwrhbStyleMezzanine, Material: mwrhbMatGalvanized, Width: 4.8, Depth: 3.6, Height: 4.4, Levels: 3, Fill: 0.6, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mwrhbBuildScene lit: %v", err)
	}
	_, repUnlit, err := mwrhbBuildScene(mwrhbOptions{
		Style: mwrhbStyleMezzanine, Material: mwrhbMatGalvanized, Width: 4.8, Depth: 3.6, Height: 4.4, Levels: 3, Fill: 0.6, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mwrhbBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit=true hasEmissive=true and lit=false hasEmissive=false; got %v / %v", repLit.HasEmissive, repUnlit.HasEmissive)
	}

	// Material presets produce distinct GLBs.
	outInd := filepath.Join(dir, "ind.glb")
	outWea := filepath.Join(dir, "wea.glb")
	if _, err := mwrhbWriteGLB(outInd, mwrhbOptions{
		Style: mwrhbStyleCantilever, Material: mwrhbMatIndustrial, Width: 3.6, Depth: 1.5, Height: 4.2, Levels: 3, Fill: 0.8, Lit: true, Seed: 2,
	}); err != nil {
		t.Fatalf("write industrial: %v", err)
	}
	if _, err := mwrhbWriteGLB(outWea, mwrhbOptions{
		Style: mwrhbStyleCantilever, Material: mwrhbMatWeathered, Width: 3.6, Depth: 1.5, Height: 4.2, Levels: 3, Fill: 0.8, Lit: true, Seed: 2,
	}); err != nil {
		t.Fatalf("write weathered: %v", err)
	}
	bInd, _ := os.ReadFile(outInd)
	bWea, _ := os.ReadFile(outWea)
	if bytes.Equal(bInd, bWea) {
		t.Fatalf("expected distinct GLBs for industrial vs weathered material presets")
	}
}

func TestMeshWarehouseBayValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "warehousebay"}},
		{"bad_style", []string{"gen", "mesh", "warehousebay", "-out", out, "-style", "unknown"}},
		{"bad_material", []string{"gen", "mesh", "warehousebay", "-out", out, "-material", "chrome"}},
		{"levels_low", []string{"gen", "mesh", "warehousebay", "-out", out, "-levels", "1"}},
		{"levels_high", []string{"gen", "mesh", "warehousebay", "-out", out, "-levels", "6"}},
		{"fill_low", []string{"gen", "mesh", "warehousebay", "-out", out, "-fill", "-0.1"}},
		{"fill_high", []string{"gen", "mesh", "warehousebay", "-out", out, "-fill", "1.5"}},
		{"width_low", []string{"gen", "mesh", "warehousebay", "-out", out, "-width", "0.5"}},
		{"depth_high", []string{"gen", "mesh", "warehousebay", "-out", out, "-depth", "99"}},
		{"height_low", []string{"gen", "mesh", "warehousebay", "-out", out, "-height", "1.0"}},
		{"positional_arg", []string{"gen", "mesh", "warehousebay", "-out", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("case %s: expected non-zero exit code, got ExitOK", tc.name)
			}
		})
	}
}
