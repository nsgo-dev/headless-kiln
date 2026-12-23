package meshhi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshHitchingPostStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		style          string
		expectTrough   bool
		expectLantern  bool
		expectMaterial []string
	}{
		{
			style:          "western",
			expectTrough:   true,
			expectLantern:  false,
			expectMaterial: []string{"hitching_timber", "hitching_iron", "hitching_brass", "hitching_stone", "hitching_rope", "hitching_water"},
		},
		{
			style:          "victorian",
			expectTrough:   false,
			expectLantern:  false,
			expectMaterial: []string{"hitching_iron", "hitching_brass", "hitching_stone", "hitching_rope"},
		},
		{
			style:          "tavern",
			expectTrough:   false,
			expectLantern:  true,
			expectMaterial: []string{"hitching_timber", "hitching_iron", "hitching_brass", "hitching_stone", "hitching_rope", "hitching_lantern_glow"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hitchingpost",
				"-style", tc.style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh hitchingpost %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mhtpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.style || doc.Trough != tc.expectTrough ||
				doc.Lantern != tc.expectLantern || !doc.Reins || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes != len(doc.Materials) {
				t.Fatalf("unexpected mesh stats for %s: %+v", tc.style, doc)
			}
			for _, wantMat := range tc.expectMaterial {
				if !mhtpHasMat(doc.Materials, wantMat) {
					t.Fatalf("style %s missing expected material %q in %v", tc.style, wantMat, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded at y=0: boundsMin=%v", tc.style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 0.8 {
				t.Fatalf("style %s height too small: boundsMax=%v", tc.style, doc.BoundsMax)
			}

			// Verify GLB loads cleanly via gltf.Load.
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.style, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mhtpBuildModel(mhtpOptions{
				Style:   tc.style,
				Trough:  tc.expectTrough,
				Reins:   true,
				Lantern: tc.expectLantern,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mhtpBuildModel %s: %v", tc.style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid counts verts=%d indices=%d", tc.style, part.Material.Name, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute length mismatch", tc.style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if !mhtpVec3Finite(v.X, v.Y, v.Z) {
							t.Fatalf("%s part %s non-finite vertex %v", tc.style, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						if !mhtpVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("%s part %s non-finite normal %v", tc.style, part.Material.Name, n)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.style, part.Material.Name, n, l)
						}
					}
					if part.Material.Name == "hitching_water" {
						if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
							t.Fatalf("%s water material must be AlphaBlend + DoubleSided, got %+v", tc.style, part.Material)
						}
					}
					if part.Material.Name == "hitching_lantern_glow" {
						if part.Material.Emissive.X <= 0 || part.Material.Emissive.Y <= 0 {
							t.Fatalf("%s lantern glow material must be emissive, got %+v", tc.style, part.Material.Emissive)
						}
					}
				}
			}
		})
	}
}

func TestMeshHitchingPostFlagsAndDimensions(t *testing.T) {
	// Western without trough and without reins has fewer triangles and no water/rope materials.
	_, fullRep, err := mhtpBuildModel(mhtpOptions{
		Style:   "western",
		Trough:  true,
		Reins:   true,
		Lantern: true,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("full western build: %v", err)
	}
	_, bareRep, err := mhtpBuildModel(mhtpOptions{
		Style:   "western",
		Trough:  false,
		Reins:   false,
		Lantern: false,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("bare western build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare western tris (%d) < full (%d)", bareRep.Triangles, fullRep.Triangles)
	}
	if mhtpHasMat(bareRep.Materials, "hitching_water") || mhtpHasMat(bareRep.Materials, "hitching_rope") || mhtpHasMat(bareRep.Materials, "hitching_lantern_glow") {
		t.Fatalf("bare western should not include water/rope/lantern materials: %v", bareRep.Materials)
	}
	if !mhtpHasMat(fullRep.Materials, "hitching_water") || !mhtpHasMat(fullRep.Materials, "hitching_lantern_glow") {
		t.Fatalf("full western should include water and lantern materials: %v", fullRep.Materials)
	}

	// Custom dimensions (-width, -depth, -height) alter bounds proportionally.
	_, smallRep, err := mhtpBuildModel(mhtpOptions{
		Style:  "western",
		Width:  1.6,
		Depth:  0.8,
		Height: 0.9,
		Trough: false,
		Reins:  false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("small western build: %v", err)
	}
	_, largeRep, err := mhtpBuildModel(mhtpOptions{
		Style:  "western",
		Width:  3.8,
		Depth:  1.5,
		Height: 1.5,
		Trough: false,
		Reins:  false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("large western build: %v", err)
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeSpanX <= smallSpanX+1.5 {
		t.Fatalf("expected wider rail span: small=%.3f large=%.3f", smallSpanX, largeSpanX)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1]+0.4 {
		t.Fatalf("expected taller rail height: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
}

func TestMeshHitchingPostDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mhtpOptions{
		Style:   "tavern",
		Trough:  true,
		Reins:   true,
		Lantern: true,
		Seed:    77,
	}
	if _, err := mhtpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhtpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("gen mesh hitchingpost output is not byte-for-byte deterministic")
	}
}

func TestMeshHitchingPostUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	badCases := [][]string{
		{"gen", "mesh", "hitchingpost"},
		{"gen", "mesh", "hitchingpost", "-o", out, "extra"},
		{"gen", "mesh", "hitchingpost", "-o", out, "-style", "spaceship"},
		{"gen", "mesh", "hitchingpost", "-o", out, "-width", "0.1"},
		{"gen", "mesh", "hitchingpost", "-o", out, "-depth", "9.9"},
		{"gen", "mesh", "hitchingpost", "-o", out, "-height", "0.2"},
	}
	for _, args := range badCases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}

	// Plain text output smoke check.
	var stdout, stderr bytes.Buffer
	okOut := filepath.Join(dir, "plain.glb")
	if code := Run([]string{"gen", "mesh", "hitchingpost", "-style", "victorian", "-o", okOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), okOut) || !strings.Contains(stdout.String(), "style=victorian") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func mhtpHasMat(mats []string, name string) bool {
	for _, m := range mats {
		if m == name {
			return true
		}
	}
	return false
}

func mhtpVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}
