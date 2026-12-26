package meshy

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshYachtBoatAllStylesJSON(t *testing.T) {
	cases := []struct {
		style        string
		minMaterials int
		expectPool   bool
	}{
		{"helipad-superyacht", 11, true},
		{"express", 10, false},
		{"explorer", 10, false},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "yacht",
				"-o", outPath,
				"-style", tc.style,
				"-width", "8.2",
				"-depth", "30.0",
				"-height", "11.0",
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh yacht %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mychbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.style || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if len(doc.Materials) < tc.minMaterials || doc.Submeshes != len(doc.Materials) || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if math.Abs(doc.BoundsMax[1]-11.0) > 0.6 {
				t.Fatalf("BoundsMax[1] = %v, want ~11.0", doc.BoundsMax[1])
			}

			hasPool := false
			for _, m := range doc.Materials {
				if m == "yacht_pool_water" {
					hasPool = true
				}
			}
			if hasPool != tc.expectPool {
				t.Fatalf("style %s hasPool=%v, want %v (materials=%v)", tc.style, hasPool, tc.expectPool, doc.Materials)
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

func TestMeshYachtBoatMeshValidity(t *testing.T) {
	for _, style := range mychbStyles() {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mychbBuildScene(mychbOptions{
				Style:  style,
				Width:  mychbDefaultWidth,
				Depth:  mychbDefaultDepth,
				Height: mychbDefaultHeight,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mychbBuildScene(%s): %v", style, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded at y=0 for %s: BoundsMin=%v", style, rep.BoundsMin)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s: pos=%d norm=%d uv=%d",
							style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("indices not multiple of 3 in %s/%s", style, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %d in %s/%s: %v", i, style, p.Material.Name, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s/%s: %v (len=%v)", i, style, p.Material.Name, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s/%s: %v", i, style, p.Material.Name, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("index %d out of range (%d >= %d) in %s/%s", i, idx, nPos, style, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func mychbMaterialEmitSum(built *scenemodel.Built, name string) (float32, bool) {
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == name {
				return p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z, true
			}
		}
	}
	return 0, false
}

func TestMeshYachtBoatDeterminismLitAndCustomDims(t *testing.T) {
	dir := t.TempDir()

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "yacht", "-o", p, "-style", "explorer", "-width", "9.5", "-depth", "36.0", "-height", "13.5", "-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=explorer") || !strings.Contains(stdout.String(), "9.50x36.00x13.50m") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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

	// Verify -lit toggle controls emissive on saloon windows, LED strips, and nav lights.
	builtLit, _, err := mychbBuildScene(mychbOptions{
		Style: mychbStyleSuperyacht, Width: 8.0, Depth: 32.0, Height: 12.0, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, _, err := mychbBuildScene(mychbOptions{
		Style: mychbStyleSuperyacht, Width: 8.0, Depth: 32.0, Height: 12.0, Lit: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("build dark: %v", err)
	}

	for _, matName := range []string{"yacht_saloon_glass", "yacht_led_strip", "yacht_nav_lights"} {
		litSum, okLit := mychbMaterialEmitSum(builtLit, matName)
		darkSum, okDark := mychbMaterialEmitSum(builtDark, matName)
		if !okLit || !okDark {
			t.Fatalf("material %s missing (lit=%v, dark=%v)", matName, okLit, okDark)
		}
		if litSum <= 0.5 || darkSum != 0 {
			t.Fatalf("material %s emissive mismatch: lit=%v dark=%v", matName, litSum, darkSum)
		}
	}

	// Verify custom dimensions scale overall X, Y, Z extents as expected.
	_, repSmall, err := mychbBuildScene(mychbOptions{
		Style: mychbStyleExpress, Width: 4.5, Depth: 16.0, Height: 5.5, Lit: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	_, repLarge, err := mychbBuildScene(mychbOptions{
		Style: mychbStyleExpress, Width: 11.0, Depth: 42.0, Height: 14.0, Lit: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build large: %v", err)
	}
	spanSmallX := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	spanLargeX := repLarge.BoundsMax[0] - repLarge.BoundsMin[0]
	spanSmallZ := repSmall.BoundsMax[2] - repSmall.BoundsMin[2]
	spanLargeZ := repLarge.BoundsMax[2] - repLarge.BoundsMin[2]
	if spanLargeX <= spanSmallX*1.8 || spanLargeZ <= spanSmallZ*2.0 || repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]*2.0 {
		t.Fatalf("custom dimensions did not scale bounds: small=(%.2f, %.2f, %.2f) large=(%.2f, %.2f, %.2f)",
			spanSmallX, repSmall.BoundsMax[1], spanSmallZ, spanLargeX, repLarge.BoundsMax[1], spanLargeZ)
	}
}

func TestMeshYachtBoatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht"},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", outPath, "extra"},
		{"gen", "mesh", "yacht", "-o", outPath, "-style", "unknown"},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", outPath, "-width", "1.0"},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", outPath, "-width", "99"},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", outPath, "-depth", "2.0"},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", outPath, "-depth", "200"},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", outPath, "-height", "0"},
		{"gen", "mesh", "yacht", "-style", "helipad-superyacht", "-o", outPath, "-height", "50"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
