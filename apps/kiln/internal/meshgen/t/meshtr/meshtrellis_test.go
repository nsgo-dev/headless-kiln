package meshtr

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

func TestMeshTrellisAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name       string
		minSubmesh int
		expectMats []string
	}{
		{"arch", 6, []string{"trellis_timber_white", "trellis_timber_cedar", "trellis_wire_galvanized", "trellis_vine_wood", "trellis_foliage_green", "trellis_rose_crimson"}},
		{"vineyard", 5, []string{"trellis_timber_cedar", "trellis_wire_galvanized", "trellis_vine_wood", "trellis_foliage_green", "trellis_grape_purple"}},
		{"wall", 7, []string{"trellis_timber_cedar", "trellis_wire_galvanized", "trellis_vine_wood", "trellis_foliage_green", "trellis_rose_crimson", "trellis_terracotta", "trellis_soil_dark"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "trellis",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh trellis %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtrlsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Vines || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			for _, wantMat := range tc.expectMats {
				found := false
				for _, gotMat := range doc.Materials {
					if gotMat == wantMat {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.2 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mtrlsBuild(mtrlsOptions{
				Style: tc.name,
				Vines: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mtrlsBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if !mtrlsIsFinite(float64(v.X)) || !mtrlsIsFinite(float64(v.Y)) || !mtrlsIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mtrlsIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshTrellisVinesToggleAndDimensions(t *testing.T) {
	for _, style := range []string{"arch", "vineyard", "wall"} {
		_, withVines, err := mtrlsBuild(mtrlsOptions{Style: style, Vines: true, Seed: 7})
		if err != nil {
			t.Fatalf("withVines %s: %v", style, err)
		}
		_, bare, err := mtrlsBuild(mtrlsOptions{Style: style, Vines: false, Seed: 7})
		if err != nil {
			t.Fatalf("bare %s: %v", style, err)
		}
		if bare.Triangles >= withVines.Triangles {
			t.Fatalf("%s expected bare tris (%d) < vines tris (%d)", style, bare.Triangles, withVines.Triangles)
		}
		if bare.Submeshes >= withVines.Submeshes {
			t.Fatalf("%s expected bare submeshes (%d) < vines submeshes (%d)", style, bare.Submeshes, withVines.Submeshes)
		}
		if math.Abs(bare.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s bare trellis not grounded: %v", style, bare.BoundsMin)
		}
	}

	// Custom dimensions should scale overall bounding box while staying grounded.
	_, smallRep, err := mtrlsBuild(mtrlsOptions{Style: "arch", Width: 1.4, Depth: 0.7, Height: 2.0, Vines: false, Seed: 1})
	if err != nil {
		t.Fatalf("small arch: %v", err)
	}
	_, largeRep, err := mtrlsBuild(mtrlsOptions{Style: "arch", Width: 2.8, Depth: 1.4, Height: 3.6, Vines: false, Seed: 1})
	if err != nil {
		t.Fatalf("large arch: %v", err)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1]+1.0 {
		t.Fatalf("expected taller arch: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
	if (largeRep.BoundsMax[0] - largeRep.BoundsMin[0]) <= (smallRep.BoundsMax[0]-smallRep.BoundsMin[0])+1.0 {
		t.Fatalf("expected wider arch: small=%v..%v large=%v..%v", smallRep.BoundsMin[0], smallRep.BoundsMax[0], largeRep.BoundsMin[0], largeRep.BoundsMax[0])
	}
}

func TestMeshTrellisDeterminismAndErrors(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, tc := range []struct {
		path string
		seed string
	}{
		{outA, "99"},
		{outB, "99"},
		{outC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "trellis", "-style", "vineyard", "-seed", tc.seed, "-o", tc.path}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh trellis seed %s failed: %s", tc.seed, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.path) || !strings.Contains(stdout.String(), "style=vineyard") {
			t.Fatalf("unexpected text output: %q", stdout.String())
		}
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
		t.Fatalf("expected byte-identical GLBs for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLBs for different seeds")
	}

	// Usage errors
	badCases := [][]string{
		{"gen", "mesh", "trellis"},
		{"gen", "mesh", "trellis", "-o", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "trellis", "-o", filepath.Join(dir, "x.glb"), "-style", "pergola"},
		{"gen", "mesh", "trellis", "-o", filepath.Join(dir, "x.glb"), "-width", "0.1"},
		{"gen", "mesh", "trellis", "-o", filepath.Join(dir, "x.glb"), "-depth", "99"},
		{"gen", "mesh", "trellis", "-o", filepath.Join(dir, "x.glb"), "-height", "-2"},
	}
	for _, args := range badCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, code, stderr.String())
		}
	}
}
